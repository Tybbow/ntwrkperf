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

func TestAlertTextForSlownessAndCertificates(t *testing.T) {
	cfg := mail.Config{PublicURL: "https://suivi.example", Location: time.UTC}
	now := time.Now()
	res := now.Add(-5 * time.Minute)
	opens := []db.Notice{{MonitorID: 1, MonitorName: "API", URL: "https://a.example/api", DomainID: 1, Domain: "a.example", Kind: "slow",
		StartedAt: now.Add(-10 * time.Minute), FailureThreshold: 3, LastError: "Plus lent que d'habitude : 2,4 s au lieu de 450 ms en général"}}
	resolves := []db.Notice{{MonitorID: 2, MonitorName: "Accueil", URL: "https://b.example/", DomainID: 2, Domain: "b.example", Kind: "slow",
		StartedAt: now.Add(-time.Hour), ResolvedAt: &res}}
	certs := []db.CertNotice{{ID: 1, MonitorID: 3, MonitorName: "Site", URL: "https://c.example/", DomainID: 3, Domain: "c.example",
		NotAfter: now.Add(5*24*time.Hour + time.Hour), Level: "crit"}}

	body := alertBody(cfg, opens, resolves, certs, nil, false, 0, 3)
	for _, want := range []string{
		"Lenteur : a.example", "Lent depuis ", "(3 mesures consécutives)", "Cause : Plus lent que d’habitude : 2,4 s au lieu de 450 ms en général",
		"Certificat : c.example", ", dans 6 jours : urgent", "Temps de réponse normal : b.example", "après 55 min de lenteur",
		"Détail : https://suivi.example/monitors/",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("texte sans %q :\n%s", want, body)
		}
	}
	if strings.Contains(body, "Panne :") || strings.Contains(body, "Rétabli :") {
		t.Errorf("rien n'est une panne :\n%s", body)
	}
	if got := alertSubject("fr", opens, resolves, certs, false, 0); got != "Lenteur : a.example - certificat : c.example - temps de réponse normal : b.example" {
		t.Errorf("objet = %q", got)
	}
	if got := certLine("fr", db.CertNotice{NotAfter: now.Add(20 * 24 * time.Hour), Level: "warn"}, now); !strings.Contains(got, "dans 20 jours : à renouveler") {
		t.Errorf("orange : %q", got)
	}

	// Un message de canal annonce la lenteur : statut slow, événements typés, fin du certificat pour un webhook.
	msg := composeChannel(cfg, opens, resolves, certs, nil, false, 0, 3)
	if msg.Status != "slow" || len(msg.Alerts) != 3 || msg.Alerts[0].Event != "slow" || msg.Alerts[1].Event != "certificate" ||
		msg.Alerts[1].ExpiresAt == nil || msg.Alerts[1].Level != "crit" || msg.Alerts[2].Event != "slow_resolved" {
		t.Errorf("message de canal : %+v", msg)
	}

	// Orange puis rouge entre deux passages : une seule ligne, la plus urgente.
	if got := dedupeCerts([]db.CertNotice{{MonitorID: 1, Level: "warn"}, {MonitorID: 1, Level: "crit"}, {MonitorID: 2, Level: "warn"}}); len(got) != 2 || got[0].Level != "crit" {
		t.Errorf("dedupeCerts : %+v", got)
	}
}

// Lenteur par rapport au temps habituel, maintenance, et certificat : de la mesure au mail.
func TestSlownessMaintenanceAndCertificateFlow(t *testing.T) {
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
	old, had, _ := store.Setting(ctx, "alerts")
	cleanup := func() {
		conn.Exec(`DELETE FROM domains WHERE name = 'lenteur.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@lenteur.example'`)
		if had {
			store.SetSetting(ctx, "alerts", old)
		} else {
			store.ResetAlertGlobals(ctx)
		}
	}
	cleanup()
	defer cleanup()
	store.ResetAlertGlobals(ctx)

	// Lenteurs seulement : pas d'alerte de panne sur cette URL.
	m := model.Monitor{Name: "API", URL: "https://lenteur.example/api", Enabled: true, AlertEnabled: false, AlertSlow: true, FailureThreshold: 2}
	if err := store.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	res, err := store.Subscribe(ctx, "ana@lenteur.example", 0, true, mail.Token())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
		t.Fatal(err)
	}

	// Deux jours de mesures autour de 100 ms : le temps habituel est connu et l'apprentissage terminé.
	for i := 0; i < 60; i++ {
		c := model.Check{MonitorID: m.ID, Success: true, StatusCode: 200, TotalMs: 95 + float64(i%11),
			CheckedAt: time.Now().Add(-time.Duration(i+1) * 45 * time.Minute)}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RefreshBaselines(ctx); err != nil {
		t.Fatal(err)
	}
	b, err := store.GetBaseline(ctx, m.ID)
	if err != nil || b == nil || !b.Ready || b.P50Ms < 90 || b.P50Ms > 110 {
		t.Fatalf("temps habituel : %+v %v", b, err)
	}

	s := NewScheduler(store, time.Second)
	s.syncAlerts(ctx)
	rec := func(total float64, maintenance bool) model.Check {
		c := model.Check{MonitorID: m.ID, Success: true, StatusCode: 200, TotalMs: total, Maintenance: maintenance, CheckedAt: time.Now()}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
		s.trackIncident(ctx, m, c)
		return c
	}

	// Une mesure lente ne suffit pas (2 de suite), et un écart de quelques ms n'est pas une lenteur.
	rec(110, false)
	rec(4000, false)
	if inc, _ := store.OpenIncident(ctx, m.ID); inc != nil {
		t.Fatalf("incident ouvert après une seule mesure lente : %+v", inc)
	}
	rec(4200, false)
	inc, _ := store.OpenIncident(ctx, m.ID)
	if inc == nil || inc.Kind != "slow" || !strings.Contains(inc.LastError, "Plus lent que d'habitude") {
		t.Fatalf("incident de lenteur attendu : %+v", inc)
	}

	// Maintenance : l'incident n'est ni fermé ni modifié.
	rec(9000, true)
	if inc2, _ := store.OpenIncident(ctx, m.ID); inc2 == nil || inc2.ID != inc.ID || inc2.LastError != inc.LastError {
		t.Fatalf("la maintenance ne doit rien changer : %+v", inc2)
	}

	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@lenteur.example", FromName: "Monitoring", PublicURL: "https://suivi.example", Location: time.UTC}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got := srv.Messages(); len(got) != 1 || !strings.Contains(got[0].Body(), "Lenteur : lenteur.example") ||
		!strings.Contains(got[0].Header("Subject"), "=?utf-8?q?") && !strings.Contains(got[0].Header("Subject"), "Lenteur") {
		t.Fatalf("mail de lenteur : %+v", got)
	}

	// Retour à la normale : un mail, une fois.
	rec(105, false)
	if inc3, _ := store.OpenIncident(ctx, m.ID); inc3 != nil {
		t.Fatalf("l'incident devait se fermer : %+v", inc3)
	}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got := srv.Messages(); len(got) != 2 || !strings.Contains(got[1].Body(), "Temps de réponse normal : lenteur.example") {
		t.Fatalf("mail de retour à la normale : %d mail(s)", len(got))
	}

	// Les lenteurs ne sont pas annoncées quand la case est décochée : l'incident reste noté, sans mail.
	m.AlertSlow, m.AlertEnabled = false, true
	if err := store.UpdateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	m.FailureThreshold = 1
	s.trackIncident(ctx, m, model.Check{MonitorID: m.ID, Success: true, TotalMs: 1, CheckedAt: time.Now()}) // sans effet
	if err := store.StartIncident(ctx, m.ID, "slow", "Au-delà du seuil : Total", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got := srv.Messages(); len(got) != 2 {
		t.Fatalf("lenteur d'une URL qui n'alerte que sur les pannes : %d mail(s) de trop", len(got)-2)
	}
	store.ResolveIncident(ctx, mustOpen(t, store, m.ID).ID, time.Now())

	// Certificat : une alerte par seuil et par certificat, un mail chacune.
	m.AlertEnabled = true
	g := model.DefaultAlertGlobals()
	if err := store.SetAlertGlobals(ctx, g); err != nil {
		t.Fatal(err)
	}
	s.syncAlerts(ctx)
	end := time.Now().Add(20 * 24 * time.Hour)
	cert := func(e time.Time) {
		seen := []model.DestCert{{Step: 1, Host: "lenteur.example", Port: "443", Issuer: "Autorité A", NotAfter: e, SHA256: e.String()}}
		if !s.keepCerts(ctx, m, seen, time.Now()) {
			t.Fatal("certificat non enregistré")
		}
		s.certAlerts(ctx, m, seen)
	}
	cert(time.Now().Add(90 * 24 * time.Hour)) // loin : rien
	cert(end)                                 // orange
	cert(end)                                 // déjà noté
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	got := srv.Messages()
	if len(got) != 3 || !strings.Contains(got[2].Body(), "Certificat : lenteur.example") || !strings.Contains(got[2].Body(), "à renouveler") {
		t.Fatalf("alerte orange : %d mail(s)", len(got))
	}
	end2 := time.Now().Add(3 * 24 * time.Hour)
	cert(end2) // rouge
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got = srv.Messages(); len(got) != 4 || !strings.Contains(got[3].Body(), "urgent") {
		t.Fatalf("alerte rouge : %d mail(s)", len(got))
	}
	// Certificat renouvelé (autre date de fin) puis de nouveau sous le seuil : l'alerte repart.
	cert(time.Now().Add(25 * 24 * time.Hour))
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got = srv.Messages(); len(got) != 5 {
		t.Fatalf("certificat renouvelé : %d mail(s), 5 attendus", len(got))
	}
	// Alertes de certificat désactivées : rien.
	g.CertAlerts = false
	store.SetAlertGlobals(ctx, g)
	s.syncAlerts(ctx)
	cert(time.Now().Add(2 * 24 * time.Hour))
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if got = srv.Messages(); len(got) != 5 {
		t.Fatalf("alertes de certificat désactivées : %d mail(s)", len(got))
	}
}

func mustOpen(t *testing.T, store *db.Store, id model.ID) *model.Incident {
	t.Helper()
	i, err := store.OpenIncident(context.Background(), id)
	if err != nil || i == nil {
		t.Fatalf("incident ouvert attendu : %v %v", i, err)
	}
	return i
}
