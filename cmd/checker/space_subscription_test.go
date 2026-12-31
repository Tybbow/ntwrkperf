package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// Les alertes du site écartent les domaines d'un espace, rendus publics ou non : un abonnement à l'un d'eux n'envoie aucun
// e-mail. C'est pourquoi l'API n'en accepte plus de nouveau. Si ces alertes venaient à couvrir les espaces, ce test échouerait.
func TestSpaceSubscriptionSendsNothing(t *testing.T) {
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
	cleanup := func() {
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'abo-%.example'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@abo.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@abo.example'`)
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
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@abo.example", PublicURL: "https://suivi.example", Location: time.UTC}

	user, err := store.CreateUser(ctx, "ana@abo.example", nil, "empreinte-abo")
	must(err)
	space, err := store.EnsureSpace(ctx, user.ID)
	must(err)
	mk := func(url string, space model.ID) model.Monitor {
		t.Helper()
		m := model.Monitor{Name: url, URL: url, Enabled: true, AlertEnabled: true, FailureThreshold: 3, SpaceID: space}
		must(store.CreateMonitor(ctx, &m))
		return m
	}
	private, public, site := mk("https://abo-prive.example/", space), mk("https://abo-public.example/", space), mk("https://abo-site.example/", 0)
	must(store.SetDomainPublic(ctx, public.DomainID, true))

	// Écrit en base : c'est l'état qu'une version précédente pouvait laisser.
	var sub model.ID
	must(conn.QueryRow(`INSERT INTO subscribers (email, token, confirmed_at, all_domains) VALUES ('ana@abo.example', 'jeton-abo', now(), false)
		RETURNING id`).Scan(&sub))
	for _, m := range []model.Monitor{private, public, site} {
		_, err = conn.Exec(`INSERT INTO subscriptions (subscriber_id, domain_id, granted) VALUES ($1, $2, true)`, sub, m.DomainID)
		must(err)
		_, err = conn.Exec(`INSERT INTO incidents (monitor_id, kind, started_at, last_error) VALUES ($1, 'down', now() - interval '5 minutes', 'statut 503')`, m.ID)
		must(err)
		_, err = conn.Exec(`INSERT INTO cert_alerts (monitor_id, not_after, level) VALUES ($1, now() + interval '3 days', '7')`, m.ID)
		must(err)
	}
	must(notifyOnce(ctx, store, cfg))
	msgs := srv.Messages()
	if len(msgs) != 1 {
		t.Fatalf("un e-mail attendu, pour le domaine du site : %d", len(msgs))
	}
	body := msgs[0].Body()
	if !strings.Contains(body, "abo-site.example") || strings.Contains(body, "abo-prive.example") || strings.Contains(body, "abo-public.example") {
		t.Errorf("domaines cités : %s", body)
	}
}
