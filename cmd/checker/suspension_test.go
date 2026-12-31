package main

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// La suspension d'un espace : plus de contrôle ni d'alerte, aucun rétablissement annoncé, et après la réactivation les seuils se
// comptent sur des mesures nouvelles. La pause de chaque URL est gardée.
func TestSpaceSuspension(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	store := db.NewStore(conn)
	ctx := context.Background()
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	cleanup := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-susp-%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'susp-%.example'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@susp.example'`)
	}
	cleanup()
	defer cleanup()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@susp.example", PublicURL: "https://suivi.example", Location: time.UTC}

	hasher, _ := auth.NewHasher("un-poivre-assez-long-1234")
	plain, dig, _ := auth.Token()
	_, err = store.CreateUser(ctx, "ana@susp.example", nil, dig)
	must(err)
	hash, _ := hasher.Hash("un mot de passe solide")
	ana, err := store.AcceptInvite(ctx, auth.Digest(plain), hash)
	must(err)
	space, err := store.EnsureSpace(ctx, ana)
	must(err)
	must(store.SetAlertPrefs(ctx, ana, db.AlertPrefs{Enabled: true, URLs: true, Groups: true}))

	mk := func(url string, space model.ID, enabled bool) model.Monitor {
		t.Helper()
		m := model.Monitor{Name: url, URL: url, Enabled: enabled, AlertEnabled: true, FailureThreshold: 3, SpaceID: space}
		must(store.CreateMonitor(ctx, &m))
		return m
	}
	// Deux URL d'espace rendues publiques (l'une en panne, l'autre saine), une en pause, deux URL du site.
	mine, fine := mk("https://susp-espace.example/", space, true), mk("https://susp-saine.example/", space, true)
	paused := mk("https://susp-pause.example/", space, false)
	siteA, siteC := mk("https://susp-a.example/", 0, true), mk("https://susp-c.example/", 0, true)
	must(store.SetDomainPublic(ctx, mine.DomainID, true))
	must(store.SetDomainPublic(ctx, fine.DomainID, true))

	group := func(name, rule string, domains ...model.ID) model.ID {
		t.Helper()
		g, err := store.CreateGroup(ctx, name, nil)
		must(err)
		// Écrit en base : un domaine d'espace ne s'ajoute plus à un groupe, mais une installation peut en garder.
		for _, d := range domains {
			_, err = conn.Exec(`INSERT INTO domain_group_members (group_id, domain_id) VALUES ($1, $2)`, g.ID, d)
			must(err)
		}
		_, err = store.SetGroupAlerts(ctx, g.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: rule, SlowDomain: "any", SlowGroup: "any"})
		must(err)
		return g.ID
	}
	// « seul » : sa panne vient de la seule URL suspendue (A va bien). « un » : sa panne vient du site.
	all := group("test-susp-seul", "any", siteA.DomainID, mine.DomainID)
	one := group("test-susp-un", "any", siteC.DomainID, fine.DomainID)

	at := time.Now().Add(-10 * time.Minute)
	measure := func(m model.Monitor, ok bool) model.Check {
		t.Helper()
		at = at.Add(time.Second)
		c := model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: 200, TotalMs: 50}
		if !ok {
			c.StatusCode, c.Error = 503, "statut 503"
		}
		must(store.InsertCheck(ctx, &c))
		return c
	}
	for range 3 {
		measure(mine, false)
		measure(fine, true)
		measure(siteA, true)
		measure(siteC, false)
	}
	must(store.StartIncident(ctx, mine.ID, "down", "statut 503", time.Now().Add(time.Second)))
	s := NewScheduler(store, time.Second)
	s.evalGroups(ctx)
	incidents := func(g model.ID) []model.GroupIncident {
		t.Helper()
		list, err := store.ListGroupIncidents(ctx, "", g, nil, nil, 10)
		must(err)
		return list
	}
	if a, b := incidents(all), incidents(one); len(a) != 1 || len(b) != 1 {
		t.Fatalf("un incident par groupe attendu : %d et %d", len(a), len(b))
	}

	// Suspension.
	since, changed, err := store.SetSpaceSuspension(ctx, space, true, "chef@susp.example")
	if err != nil || !changed || since == nil {
		t.Fatalf("suspension : %v %v %v", since, changed, err)
	}
	if _, changed, err = store.SetSpaceSuspension(ctx, space, true, ""); err != nil || changed {
		t.Fatalf("une seconde suspension ne change rien : %v %v", changed, err)
	}
	listed := func() []model.ID {
		t.Helper()
		list, err := store.ListEnabledMonitors(ctx)
		must(err)
		var ids []model.ID
		for _, m := range list {
			ids = append(ids, m.ID)
		}
		return ids
	}
	if ids := listed(); slices.Contains(ids, mine.ID) || slices.Contains(ids, fine.ID) || !slices.Contains(ids, siteA.ID) {
		t.Fatalf("URL contrôlées pendant la suspension : %v", ids)
	}
	got, err := store.GetMonitor(ctx, mine.ID)
	must(err)
	if !got.Suspended || !got.Enabled || model.ComputeStatus(got, nil, time.Now()) != model.StatusPaused {
		t.Errorf("URL suspendue : %+v", got)
	}
	var reason string
	must(conn.QueryRow(`SELECT closed_reason FROM incidents WHERE monitor_id = $1 AND resolved_at IS NOT NULL`, mine.ID).Scan(&reason))
	if reason != model.ClosedSuspended {
		t.Errorf("incident de l'URL : raison %q", reason)
	}
	must(store.StartIncident(ctx, mine.ID, "down", "mesure partie avant", time.Now()))
	if inc, err := store.OpenIncident(ctx, mine.ID); err != nil || inc != nil {
		t.Errorf("incident ouvert sur un espace suspendu : %+v %v", inc, err)
	}
	s.evalGroups(ctx)
	if a := incidents(all); len(a) != 1 || a[0].ResolvedAt == nil || a[0].ClosedReason != model.ClosedSuspended {
		t.Errorf("groupe qui n'était en panne que par l'URL suspendue : %+v", a)
	}
	if b := incidents(one); len(b) != 1 || b[0].ResolvedAt != nil {
		t.Errorf("groupe en panne du fait du site : %+v", b)
	}
	pending, err := store.PendingGroupNotices(ctx)
	must(err)
	for _, n := range pending {
		if n.GroupID == all {
			t.Errorf("annonce d'un incident fermé par la suspension : %+v", n)
		}
	}
	// L'autre groupe se rétablit pour de bon : ce retour à la normale reste annoncé comme tel.
	for range 3 {
		measure(siteC, true)
	}
	s.evalGroups(ctx)
	if b := incidents(one); len(b) != 1 || b[0].ResolvedAt == nil || b[0].ClosedReason != "" {
		t.Errorf("rétablissement du site pendant une suspension : %+v", b)
	}
	must(notifyAccounts(ctx, store, cfg))
	if n := len(srv.Messages()); n != 0 {
		t.Errorf("%d e-mail(s) d'alerte pendant la suspension", n)
	}

	// Réactivation.
	if _, changed, err = store.SetSpaceSuspension(ctx, space, false, ""); err != nil || !changed {
		t.Fatalf("réactivation : %v %v", changed, err)
	}
	if ids := listed(); !slices.Contains(ids, mine.ID) || slices.Contains(ids, paused.ID) {
		t.Fatalf("après la réactivation, l'URL en pause le reste : %v", ids)
	}
	must(notifyAccounts(ctx, store, cfg))
	if n := len(srv.Messages()); n != 0 {
		t.Errorf("%d e-mail(s) sur les incidents d'avant la réactivation", n)
	}
	// Les échecs d'avant ne comptent plus : il en faut trois nouveaux.
	at = time.Now()
	s.trackIncident(ctx, mine, measure(mine, false))
	if inc, err := store.OpenIncident(ctx, mine.ID); err != nil || inc != nil {
		t.Fatalf("incident ouvert sur des mesures d'avant la suspension : %+v %v", inc, err)
	}
	var resumed time.Time
	must(conn.QueryRow(`SELECT resumed_at FROM user_groups WHERE id = $1`, space).Scan(&resumed))
	s.trackIncident(ctx, mine, measure(mine, false))
	s.trackIncident(ctx, mine, measure(mine, false))
	inc, err := store.OpenIncident(ctx, mine.ID)
	if err != nil || inc == nil || inc.StartedAt.Before(resumed) {
		t.Fatalf("panne après la réactivation : %+v %v", inc, err)
	}
	must(notifyAccounts(ctx, store, cfg))
	if n := len(srv.Messages()); n != 1 {
		t.Errorf("%d e-mail(s), attendu 1 pour la nouvelle panne", n)
	}
}
