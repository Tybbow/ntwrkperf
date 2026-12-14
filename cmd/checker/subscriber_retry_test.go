package main

import (
	"context"
	"os"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// Un mail d'alerte part pour un abonné et échoue pour un autre (refus passager) : la reprise n'envoie qu'à celui qui n'a rien
// reçu, et le premier ne reçoit pas l'alerte deux fois.
func TestSubscriberPartialFailureIsRetried(t *testing.T) {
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
		conn.Exec(`DELETE FROM domains WHERE name = 'reprise.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@reprise.example'`)
	}
	cleanup()
	defer cleanup()

	m := model.Monitor{Name: "Accueil", URL: "https://reprise.example/", Enabled: true, AlertEnabled: true, FailureThreshold: 3}
	if err := store.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	if err := store.StartIncident(ctx, m.ID, "down", "timeout", time.Now().Add(-3*time.Minute)); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"ana@reprise.example", "bob@reprise.example"} {
		res, err := store.Subscribe(ctx, email, m.DomainID, false, mail.Token())
		if err != nil {
			t.Fatal(err)
		}
		if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
			t.Fatal(err)
		}
	}
	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@reprise.example", FromName: "Monitoring",
		PublicURL: "https://suivi.example", Location: time.UTC}
	received := func(addr string) int {
		n := 0
		for _, msg := range srv.Messages() {
			if msg.To[0] == addr {
				n++
			}
		}
		return n
	}

	srv.RejectOnly("bob@reprise.example", 451)
	if err := notifyOnce(ctx, store, cfg); err == nil {
		t.Fatal("un refus passager doit demander une reprise")
	}
	if received("ana@reprise.example") != 1 || received("bob@reprise.example") != 0 {
		t.Fatalf("premier passage : ana %d, bob %d", received("ana@reprise.example"), received("bob@reprise.example"))
	}
	if inc, _ := store.OpenIncident(ctx, m.ID); inc == nil {
		t.Fatal("incident disparu")
	}

	srv.RejectOnly("", 0)
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if received("ana@reprise.example") != 1 || received("bob@reprise.example") != 1 {
		t.Fatalf("reprise : ana %d (attendu 1), bob %d (attendu 1)", received("ana@reprise.example"), received("bob@reprise.example"))
	}
	var left int
	conn.QueryRow(`SELECT count(*) FROM subscriber_deliveries d JOIN subscribers s ON s.id = d.subscriber_id
		WHERE s.email LIKE '%@reprise.example'`).Scan(&left)
	if left != 0 {
		t.Fatalf("envois notés restants après l'annonce : %d", left)
	}
	if notices, _ := store.PendingNotices(ctx); len(notices) != 0 {
		for _, n := range notices {
			if n.MonitorID == m.ID {
				t.Fatalf("l'ouverture reste en attente : %+v", n)
			}
		}
	}
}
