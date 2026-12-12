package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/rdap"
)

// De la lecture RDAP au mail : la date de fin d'un nom de domaine est lue une fois par jour, une alerte part au seuil
// orange et une au seuil rouge, jamais deux fois la même, et rien n'est interrogé si l'alerte est coupée.
func TestDomainExpiryFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier
	store := db.NewStore(conn)
	ctx := context.Background()
	old, had, _ := store.Setting(ctx, "alerts")
	cleanup := func() {
		conn.Exec(`DELETE FROM domains WHERE name = 'expiration.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@expiration.example'`)
	}
	cleanup()
	t.Cleanup(func() {
		cleanup()
		if had {
			store.SetSetting(ctx, "alerts", old)
		} else {
			store.ResetAlertGlobals(ctx)
		}
	})
	g := model.DefaultAlertGlobals()
	store.SetAlertGlobals(ctx, g)

	m := model.Monitor{Name: "Accueil", URL: "https://www.expiration.example/", Enabled: true, AlertEnabled: true, FailureThreshold: 1}
	if err := store.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	res, err := store.Subscribe(ctx, "ana@expiration.example", 0, true, mail.Token())
	if err != nil {
		t.Fatal(err)
	}
	store.ConfirmSubscriber(ctx, res.Subscriber.Token)

	// Un faux registre : le domaine expire dans `days` jours.
	var days atomic.Int64
	var asked atomic.Int32
	days.Store(20)
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Path != "/domain/expiration.example" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"events":[{"eventAction":"expiration","eventDate":%q}]}`,
			time.Now().Add(time.Duration(days.Load())*24*time.Hour).UTC().Format(time.RFC3339))
	}))
	defer reg.Close()
	iana := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"services":[[["example"],["%s/"]]]}`, reg.URL)
	}))
	defer iana.Close()
	client := rdap.NewClient()
	client.BootstrapURL = iana.URL

	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@expiration.example", FromName: "Monitoring", PublicURL: "https://suivi.example", Location: time.UTC}
	// Vider d'abord ce que d'autres tests auraient laissé à annoncer.
	notifyOnce(ctx, store, cfg)
	base := len(srv.Messages())

	// Première lecture : le domaine est sous le seuil orange (30 jours), une alerte part.
	expiryOnce(ctx, store, client)
	var expires *time.Time
	var status string
	conn.QueryRow(`SELECT expires_at, expiry_status FROM domains WHERE name = 'expiration.example'`).Scan(&expires, &status)
	if expires == nil || status != "" || time.Until(*expires) < 19*24*time.Hour || time.Until(*expires) > 21*24*time.Hour {
		t.Fatalf("date lue : %v (%q)", expires, status)
	}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	got := srv.Messages()[base:]
	if len(got) != 1 || !strings.Contains(got[0].Body(), "Nom de domaine : expiration.example") || !strings.Contains(got[0].Body(), "à renouveler") {
		t.Fatalf("alerte orange : %d mail(s) %v", len(got), got)
	}
	// Relu le lendemain : rien de nouveau, la même alerte n'est pas renvoyée.
	conn.Exec(`UPDATE domains SET expiry_checked_at = now() - interval '2 days' WHERE name = 'expiration.example'`)
	n := asked.Load()
	expiryOnce(ctx, store, client)
	if asked.Load() == n {
		t.Fatal("le domaine n'a pas été relu après un jour")
	}
	notifyOnce(ctx, store, cfg)
	if got = srv.Messages()[base:]; len(got) != 1 {
		t.Fatalf("alerte répétée : %d mail(s)", len(got))
	}
	// Une lecture récente n'est pas refaite : le registre n'est pas interrogé à chaque passage.
	n = asked.Load()
	expiryOnce(ctx, store, client)
	if asked.Load() != n {
		t.Fatal("domaine relu avant un jour")
	}
	// Sous le seuil rouge : une seconde alerte.
	days.Store(3)
	conn.Exec(`UPDATE domains SET expiry_checked_at = now() - interval '2 days' WHERE name = 'expiration.example'`)
	expiryOnce(ctx, store, client)
	notifyOnce(ctx, store, cfg)
	if got = srv.Messages()[base:]; len(got) != 2 || !strings.Contains(got[1].Body(), "urgent") {
		t.Fatalf("alerte rouge : %d mail(s)", len(got))
	}
	// Une erreur du registre garde la date connue.
	reg.Close()
	conn.Exec(`UPDATE domains SET expiry_checked_at = now() - interval '2 days' WHERE name = 'expiration.example'`)
	expiryOnce(ctx, store, client)
	conn.QueryRow(`SELECT expires_at, expiry_status FROM domains WHERE name = 'expiration.example'`).Scan(&expires, &status)
	if expires == nil || status != "error" {
		t.Fatalf("après une erreur : %v (%q), la date doit rester", expires, status)
	}
	// Alerte coupée : le registre n'est plus interrogé du tout.
	g.DomainAlerts = false
	store.SetAlertGlobals(ctx, g)
	conn.Exec(`UPDATE domains SET expiry_checked_at = now() - interval '2 days' WHERE name = 'expiration.example'`)
	expiryOnce(ctx, store, client) // le faux registre est fermé : une interrogation serait une erreur
	conn.QueryRow(`SELECT expiry_status FROM domains WHERE name = 'expiration.example'`).Scan(&status)
	var checked time.Time
	conn.QueryRow(`SELECT expiry_checked_at FROM domains WHERE name = 'expiration.example'`).Scan(&checked)
	if time.Since(checked) < time.Hour {
		t.Fatal("alerte coupée : le registre a quand même été interrogé")
	}
}

// Le texte et le message des connecteurs pour un nom de domaine : pas d'URL, le sujet dit « Nom de domaine ».
func TestDomainExpiryText(t *testing.T) {
	exp := time.Now().Add(5 * 24 * time.Hour)
	certs := []db.CertNotice{
		{ID: 1, DomainID: 7, Domain: "exemple.fr", NotAfter: exp, Level: "crit", Kind: "domain"},
		{ID: 2, DomainID: 7, Domain: "exemple.fr", NotAfter: exp, Level: "warn", Kind: "domain"}, // doublon moins urgent
		{ID: 3, MonitorID: 9, MonitorName: "API", URL: "https://exemple.fr/api", DomainID: 7, Domain: "exemple.fr", NotAfter: exp, Level: "warn", Kind: "certificate"},
	}
	certs = dedupeCerts(certs)
	if len(certs) != 2 {
		t.Fatalf("%d alertes après regroupement, attendu 2 (un domaine, un certificat)", len(certs))
	}
	cfg := mail.Config{Location: time.UTC}
	body := alertBody(cfg, nil, nil, certs, nil, false, 0, 0)
	if !strings.Contains(body, "Nom de domaine : exemple.fr\n  Expire le") || !strings.Contains(body, "urgent") || !strings.Contains(body, "Certificat : exemple.fr") {
		t.Fatalf("texte :\n%s", body)
	}
	if subj := alertSubject("fr", nil, nil, certs, false, 0); subj != "Certificat : exemple.fr - nom de domaine : exemple.fr" {
		t.Fatalf("sujet : %q", subj)
	}
	msg := composeChannel(cfg, nil, nil, certs, nil, false, 0, 0)
	if msg.Status != "certificate" && msg.Status != "domain" {
		t.Fatalf("statut : %q", msg.Status)
	}
	var found bool
	for _, a := range msg.Alerts {
		if a.Event == "domain" {
			found = a.URL == "" && a.MonitorID == "" && a.ExpiresAt != nil && a.Level == "crit"
		}
	}
	if !found {
		t.Fatalf("alerte « domain » absente ou avec une URL : %+v", msg.Alerts)
	}
}
