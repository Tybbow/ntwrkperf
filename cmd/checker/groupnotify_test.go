package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// Incidents de groupe de bout en bout : évaluation d'après les mesures, annonce par mail et par canal, retour à la normale.
func TestGroupIncidentsEndToEnd(t *testing.T) {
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
	box, _ := secrets.New("cle-de-test-pour-les-groupes")
	store.Secrets = box
	ctx := context.Background()
	cleanup := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-grp-%'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('grp-a.example', 'grp-b.example')`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@grp.example'`)
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-grp-%'`)
	}
	cleanup()
	defer cleanup()

	// Deux domaines d'une URL chacun, sans alerte propre : seul le groupe alerte. Seuil de 3 mesures.
	mk := func(url string) model.Monitor {
		m := model.Monitor{Name: "Accueil", URL: url, Enabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a, b := mk("https://grp-a.example/"), mk("https://grp-b.example/")
	at := time.Now().Add(-10 * time.Minute)
	add := func(m model.Monitor, ok bool, n int) {
		for i := 0; i < n; i++ {
			at = at.Add(10 * time.Second)
			c := model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: 200, TotalMs: 50}
			if !ok {
				c.StatusCode, c.Error = 0, "timeout"
			}
			if err := store.InsertCheck(ctx, &c); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(a, true, 3)
	add(b, true, 3)

	g, err := store.CreateGroup(ctx, "test-grp-Production", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGroupDomains(ctx, g.ID, []model.ID{a.DomainID, b.DomainID}); err != nil {
		t.Fatal(err)
	}
	// Le groupe est en panne quand tous ses domaines le sont (ET), un domaine l'est dès qu'une de ses URL l'est.
	alerts := model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "all", SlowDomain: "any", SlowGroup: "any"}
	if _, err := store.SetGroupAlerts(ctx, g.ID, alerts); err != nil {
		t.Fatal(err)
	}

	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@grp.example", FromName: "Monitoring",
		PublicURL: "https://suivi.example", Location: time.UTC}
	sub := func(email string, group model.ID, all, confirm bool) {
		var res db.Subscription
		var err error
		if all {
			res, err = store.Subscribe(ctx, email, 0, true, mail.Token())
		} else {
			res, err = store.SubscribeGroup(ctx, email, group, mail.Token())
		}
		if err != nil {
			t.Fatal(err)
		}
		if confirm {
			if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
				t.Fatal(err)
			}
		}
	}
	sub("ana@grp.example", g.ID, false, true) // suit le groupe
	sub("tout@grp.example", 0, true, true)    // suit tous les domaines
	sub("non-confirme@grp.example", g.ID, false, false)
	f := &fakeSend{got: map[string][]channel.Message{}, fail: map[string]bool{}}
	const urlGroup, urlOther = "https://canal-groupe.example/h", "https://canal-autre.example/h"
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-grp-canal", Kind: "webhook", Enabled: true, GroupIDs: []model.ID{g.ID}, Config: channel.Config{URL: urlGroup}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-grp-autre", Kind: "webhook", Enabled: true, DomainIDs: []model.ID{a.DomainID}, Config: channel.Config{URL: urlOther}}); err != nil {
		t.Fatal(err)
	}
	s := NewScheduler(store, time.Second)
	wait := map[model.ID]*retry{}

	open := func() (model.GroupIncident, bool) {
		m, err := store.OpenGroupIncidents(ctx)
		if err != nil {
			t.Fatal(err)
		}
		i, ok := m[g.ID]
		return i, ok
	}

	// Tout va bien, ou seul le domaine A tombe : en ET, le groupe n'est pas en panne.
	s.evalGroups(ctx)
	if _, ok := open(); ok {
		t.Fatal("incident ouvert alors que tout va bien")
	}
	add(a, false, 3)
	s.evalGroups(ctx)
	if _, ok := open(); ok {
		t.Fatal("un seul domaine sur deux en panne : pas d'incident en ET")
	}

	// B tombe à son tour : le groupe est en panne.
	add(b, false, 3)
	s.evalGroups(ctx)
	inc, ok := open()
	if !ok || inc.Kind != "down" || inc.Detail != "2 domaines sur 2 : grp-a.example, grp-b.example" {
		t.Fatalf("incident de groupe : %+v %v", inc, ok)
	}
	s.evalGroups(ctx) // un second passage ne double rien
	if list, _ := store.ListGroupIncidents(ctx, "", g.ID, nil, nil, 10); len(list) != 1 {
		t.Fatalf("%d incidents, attendu 1", len(list))
	}

	// Mails : l'abonné du groupe et celui de tous les domaines, pas l'adresse non confirmée.
	if err := notifyGroups(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	got := map[string]mailtest.Msg{}
	for _, m := range srv.Messages() {
		got[m.To[0]] = m
	}
	if len(got) != 2 || got["non-confirme@grp.example"].To != nil {
		t.Fatalf("2 mails attendus, reçus : %v", keys(got))
	}
	body := got["ana@grp.example"].Body()
	for _, want := range []string{"Panne du groupe : test-grp-Production", "2 domaines sur 2 : grp-a.example, grp-b.example",
		"Détail : https://suivi.example/domaines?groupe=" + g.ID.String(), "abonné aux alertes des groupes : test-grp-Production"} {
		if !strings.Contains(body, want) {
			t.Errorf("mail d'Ana sans %q :\n%s", want, body)
		}
	}
	if subj := got["ana@grp.example"].Header("Subject"); !strings.Contains(subj, "Panne") || !strings.Contains(subj, "groupe test-grp-Production") {
		t.Errorf("sujet : %q", subj)
	}
	if err := notifyGroups(ctx, store, cfg); err != nil || len(srv.Messages()) != 2 {
		t.Fatalf("second passage : %v, %d mails (aucun nouveau attendu)", err, len(srv.Messages()))
	}

	// Canaux : celui du groupe reçoit l'annonce, celui d'un seul domaine non.
	channelsOnce(ctx, store, cfg, f.send, wait)
	channelsOnce(ctx, store, cfg, f.send, wait)
	if len(f.got[urlOther]) != 0 {
		t.Errorf("le canal d'un domaine seul ne suit pas le groupe : %d messages", len(f.got[urlOther]))
	}
	if m := f.got[urlGroup]; len(m) != 1 || m[0].Status != "down" || len(m[0].Alerts) != 1 ||
		m[0].Alerts[0].Event != "group_down" || m[0].Alerts[0].Name != "test-grp-Production" || m[0].Alerts[0].Domain != "" {
		t.Fatalf("canal du groupe : %+v", m)
	}

	// B se rétablit : le groupe aussi, annoncé une fois par mail et par canal.
	add(b, true, 1)
	s.evalGroups(ctx)
	if _, ok := open(); ok {
		t.Fatal("l'incident doit se fermer quand un domaine redevient disponible")
	}
	if err := notifyGroups(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.Messages()); n != 4 {
		t.Fatalf("%d mails, attendu 4 (deux pannes, deux retours)", n)
	}
	for _, m := range srv.Messages()[2:] {
		if !strings.Contains(m.Body(), "Rétabli : groupe test-grp-Production") {
			t.Errorf("mail de retour :\n%s", m.Body())
		}
	}
	channelsOnce(ctx, store, cfg, f.send, wait)
	channelsOnce(ctx, store, cfg, f.send, wait)
	if m := f.got[urlGroup]; len(m) != 2 || m[1].Alerts[0].Event != "group_resolved" || m[1].Alerts[0].ResolvedAt == nil {
		t.Fatalf("canal du groupe après le retour : %+v", m)
	}

	// Alertes coupées pendant un incident : l'incident se ferme sans annonce de plus.
	add(b, false, 3)
	s.evalGroups(ctx)
	if _, ok := open(); !ok {
		t.Fatal("le groupe devait retomber en panne")
	}
	alerts.Down = false
	if _, err := store.SetGroupAlerts(ctx, g.ID, alerts); err != nil {
		t.Fatal(err)
	}
	s.evalGroups(ctx)
	if _, ok := open(); ok {
		t.Fatal("alerte de panne coupée : l'incident doit se fermer")
	}
	if err := notifyGroups(ctx, store, cfg); err != nil || len(srv.Messages()) != 4 {
		t.Fatalf("aucune annonce pour une alerte coupée : %v, %d mails", err, len(srv.Messages()))
	}
}
