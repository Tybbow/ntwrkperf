package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

func TestGroups(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := NewStore(conn)
	ctx := context.Background()
	clean := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-groupe%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-groupe-%.example'`)
	}
	clean()
	t.Cleanup(clean)

	var doms []model.ID
	for _, n := range []string{"a", "b", "c"} {
		m := &model.Monitor{Name: n, URL: "https://test-groupe-" + n + ".example/", Enabled: true}
		if err := s.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		doms = append(doms, m.DomainID)
	}

	g, err := s.CreateGroup(ctx, "  test-groupe   Production ", nil)
	if err != nil || g.Name != "test-groupe Production" || len(g.DomainIDs) != 0 {
		t.Fatalf("création : %+v %v (espaces de début, de fin et doublons retirés)", g, err)
	}
	if _, err := s.CreateGroup(ctx, "TEST-GROUPE PRODUCTION", nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nom en double (majuscules comprises) : %v, attendu ErrInvalid", err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 61)} {
		if _, err := s.CreateGroup(ctx, bad, nil); !errors.Is(err, ErrInvalid) {
			t.Fatalf("nom %q : %v, attendu ErrInvalid", bad, err)
		}
	}
	g2, err := s.CreateGroup(ctx, "test-groupe Clients", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Renommer : mêmes règles qu'à la création, les domaines restent, un changement de casse de son propre nom est permis.
	if r, err := s.RenameGroup(ctx, g2.ID, " test-groupe   Partenaires "); err != nil || r.Name != "test-groupe Partenaires" {
		t.Fatalf("renommage : %+v %v", r, err)
	}
	if r, err := s.RenameGroup(ctx, g2.ID, "TEST-GROUPE PARTENAIRES"); err != nil || r.Name != "TEST-GROUPE PARTENAIRES" {
		t.Fatalf("même nom, autre casse : %+v %v", r, err)
	}
	if _, err := s.RenameGroup(ctx, g2.ID, "test-groupe production"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nom d'un autre groupe : %v, attendu ErrInvalid", err)
	}
	if _, err := s.RenameGroup(ctx, g2.ID, "  "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nom vide : %v, attendu ErrInvalid", err)
	}
	if _, err := s.RenameGroup(ctx, model.ID(999999999), "test-groupe Autre"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("groupe inconnu : %v, attendu sql.ErrNoRows", err)
	}
	if _, err := s.RenameGroup(ctx, g2.ID, "test-groupe Clients"); err != nil {
		t.Fatal(err)
	}

	// Remplacer les domaines : ajouter, retirer, vider. Un domaine peut être dans plusieurs groupes.
	got, err := s.SetGroupDomains(ctx, g.ID, []model.ID{doms[0], doms[1], doms[0]}) // doublon ignoré
	if err != nil || len(got.DomainIDs) != 2 {
		t.Fatalf("deux domaines : %+v %v", got, err)
	}
	if _, err := s.SetGroupDomains(ctx, g2.ID, []model.ID{doms[1], doms[2]}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.SetGroupDomains(ctx, g.ID, []model.ID{doms[1]}); !slices.Equal(got.DomainIDs, []model.ID{doms[1]}) {
		t.Fatalf("après retrait : %v", got.DomainIDs)
	}
	if _, err := s.SetGroupDomains(ctx, g.ID, []model.ID{doms[1], model.ID(999999999)}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("domaine inconnu : %v, attendu ErrInvalid", err)
	}
	if _, err := s.SetGroupDomains(ctx, model.ID(999999999), nil); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("groupe inconnu : %v, attendu sql.ErrNoRows", err)
	}

	list, err := s.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	members := map[string][]model.ID{}
	for _, x := range list {
		if strings.HasPrefix(x.Name, "test-groupe") {
			names = append(names, x.Name)
			members[x.Name] = x.DomainIDs
		}
	}
	if !slices.Equal(names, []string{"test-groupe Clients", "test-groupe Production"}) {
		t.Fatalf("ordre ou contenu de la liste : %v", names)
	}
	if len(members["test-groupe Clients"]) != 2 || len(members["test-groupe Production"]) != 1 {
		t.Fatalf("membres : %v", members)
	}

	// Supprimer un domaine le retire des groupes. Supprimer un groupe ne touche pas aux domaines.
	if _, err := conn.Exec(`DELETE FROM domains WHERE id = $1`, doms[2]); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListGroups(ctx)
	for _, x := range list {
		if x.Name == "test-groupe Clients" && !slices.Equal(x.DomainIDs, []model.ID{doms[1]}) {
			t.Fatalf("après suppression du domaine : %v", x.DomainIDs)
		}
	}
	if err := s.DeleteGroup(ctx, g2.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGroup(ctx, g2.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("second DELETE : %v, attendu sql.ErrNoRows", err)
	}
	var n int
	conn.QueryRow(`SELECT count(*) FROM domains WHERE id = $1`, doms[1]).Scan(&n)
	if n != 1 {
		t.Fatal("la suppression du groupe a supprimé un domaine")
	}
}

// Règles d'alerte d'un groupe : valeurs d'origine, enregistrement, refus d'une règle inconnue, domaines supprimés.
func TestGroupAlertsAndSubscribers(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := NewStore(conn)
	ctx := context.Background()
	clean := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-regles%'`)
		conn.Exec(`DELETE FROM domains WHERE name = 'test-regles.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@regles.example'`)
	}
	clean()
	t.Cleanup(clean)
	m := &model.Monitor{Name: "a", URL: "https://test-regles.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	g, err := s.CreateGroup(ctx, "test-regles A", nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.Alerts.Down || g.Alerts.Slow || g.Alerts.DownDomain != "any" || g.Alerts.DownGroup != "any" || g.Alerts.SlowDomain != "any" || g.Alerts.SlowGroup != "any" {
		t.Fatalf("valeurs d'origine : %+v", g.Alerts)
	}
	want := model.GroupAlerts{Down: true, Slow: true, DownDomain: "all", DownGroup: "any", SlowDomain: "any", SlowGroup: "all"}
	got, err := s.SetGroupAlerts(ctx, g.ID, want)
	if err != nil || got.Alerts != want {
		t.Fatalf("enregistrement : %+v %v", got.Alerts, err)
	}
	if list, _ := s.ListGroups(ctx); func() bool {
		for _, x := range list {
			if x.ID == g.ID {
				return x.Alerts != want
			}
		}
		return true
	}() {
		t.Fatal("la liste ne relit pas les règles")
	}
	bad := want
	bad.DownGroup = "peut-etre"
	if _, err := s.SetGroupAlerts(ctx, g.ID, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("règle inconnue : %v, attendu ErrInvalid", err)
	}
	if _, err := s.SetGroupAlerts(ctx, model.ID(999999999), want); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("groupe inconnu : %v, attendu sql.ErrNoRows", err)
	}

	// Tous les groupes sont lus pour l'évaluation, même sans domaine à eux : ils peuvent avoir des sous-groupes.
	if sets, _ := s.AlertGroups(ctx); !func() bool {
		for _, x := range sets {
			if x.ID == g.ID && len(x.Domains) == 0 {
				return true
			}
		}
		return false
	}() {
		t.Fatal("un groupe sans domaine est lu, sans domaine")
	}
	if _, err := s.SetGroupDomains(ctx, g.ID, []model.ID{m.DomainID}); err != nil {
		t.Fatal(err)
	}
	sets, err := s.AlertGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range sets {
		if x.ID == g.ID {
			found = true
			if len(x.Domains) != 1 || len(x.Domains[0].Monitors) != 1 || x.Domains[0].Monitors[0].ID != m.ID || x.Alerts != want {
				t.Fatalf("groupe évalué : %+v", x)
			}
		}
	}
	if !found {
		t.Fatal("groupe absent de AlertGroups")
	}

	// Incidents de groupe : un seul ouvert à la fois.
	at := time.Now().Add(-time.Minute)
	if err := s.StartGroupIncident(ctx, g.ID, "down", "1 domaine sur 1 : test-regles.example", at); err != nil {
		t.Fatal(err)
	}
	if err := s.StartGroupIncident(ctx, g.ID, "slow", "doublon", at); err != nil {
		t.Fatal(err)
	}
	open, _ := s.OpenGroupIncidents(ctx)
	if i, ok := open[g.ID]; !ok || i.Kind != "down" || i.GroupName != "test-regles A" {
		t.Fatalf("incident ouvert : %+v", open[g.ID])
	}
	list, _ := s.ListGroupIncidents(ctx, "open", g.ID, nil, nil, 10)
	if len(list) != 1 {
		t.Fatalf("%d incidents ouverts, attendu 1", len(list))
	}
	if err := s.ResolveGroupIncident(ctx, list[0].ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.ListGroupIncidents(ctx, "resolved", g.ID, nil, nil, 10); len(l) != 1 || l[0].ResolvedAt == nil {
		t.Fatalf("incident résolu : %+v", l)
	}
	if l, _ := s.ListGroupIncidents(ctx, "open", g.ID, nil, nil, 10); len(l) != 0 {
		t.Fatalf("rien d'ouvert : %+v", l)
	}

	// Abonnés à un groupe : lus avec leurs groupes, supprimés quand ils ne suivent plus rien.
	res, err := s.SubscribeGroup(ctx, "ana@regles.example", g.ID, "tok-regles-1")
	if err != nil || !res.Created || !res.Added || res.Domain != "test-regles A" {
		t.Fatalf("abonnement : %+v %v", res, err)
	}
	if again, _ := s.SubscribeGroup(ctx, "ana@regles.example", g.ID, "tok-regles-2"); again.Added {
		t.Fatal("un second abonnement au même groupe ne doit rien ajouter")
	}
	if _, err := s.SubscribeGroup(ctx, "ana@regles.example", model.ID(999999999), "tok-regles-3"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("groupe inconnu : %v, attendu sql.ErrNoRows", err)
	}
	sub, err := s.SubscriberByToken(ctx, "tok-regles-1")
	if err != nil || len(sub.Groups) != 1 || sub.Groups[0].ID != g.ID || len(sub.Domains) != 0 {
		t.Fatalf("abonné : %+v %v", sub, err)
	}
	if err := s.UnsubscribeGroup(ctx, "tok-regles-1", g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SubscriberByToken(ctx, "tok-regles-1"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("un abonné qui ne suit plus rien est supprimé : %v", err)
	}
	// Un groupe supprimé emporte ses abonnements et ses incidents.
	if _, err := s.SubscribeGroup(ctx, "bob@regles.example", g.ID, "tok-regles-4"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteGroup(ctx, g.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	conn.QueryRow(`SELECT count(*) FROM subscriber_groups WHERE group_id = $1`, g.ID).Scan(&n)
	if n != 0 {
		t.Fatal("abonnements au groupe supprimé encore présents")
	}
}
