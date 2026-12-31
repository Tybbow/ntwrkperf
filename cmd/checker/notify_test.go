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

// Base de test dédiée (TEST_DATABASE_URL), jamais celle de production : le test crée et supprime ses données.
func TestNotifyOnce(t *testing.T) {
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
		conn.Exec(`DELETE FROM domains WHERE name IN ('notif-a.example', 'notif-b.example')`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@notif.example'`)
	}
	cleanup()
	defer cleanup()

	mk := func(name, url string) model.Monitor {
		m := model.Monitor{Name: name, URL: url, Enabled: true, AlertEnabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a1, a2 := mk("Accueil", "https://notif-a.example/"), mk("API", "https://notif-a.example/api")
	b1 := mk("Accueil", "https://notif-b.example/")
	since := time.Now().Add(-3 * time.Minute)
	// Dernière requête de a1 : sans réponse, coupée pendant la négociation TLS. C'est le moteur de mesure qui le dit, pas les durées.
	cut, _ := model.PhaseReport{Executed: [6]bool{true, true, false, true}, Stop: model.PhaseTLS, Interrupted: true}.Encode()
	if err := store.InsertCheck(ctx, &model.Check{MonitorID: a1.ID, CheckedAt: time.Now(), Error: "timeout", Scope: model.ScopeFirst, Redirects: new(int),
		PhaseSet: &cut, DNSMs: 12, ConnectMs: 30, TLSMs: 10000, TotalMs: 10042}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []model.Monitor{a1, a2, b1} {
		if err := store.StartIncident(ctx, m.ID, "down", "timeout", since); err != nil {
			t.Fatal(err)
		}
	}
	sub := func(email string, domainID model.ID, all, confirm bool) {
		res, err := store.Subscribe(ctx, email, domainID, all, mail.Token())
		if err != nil {
			t.Fatal(err)
		}
		if confirm {
			if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
				t.Fatal(err)
			}
		}
	}
	sub("ana@notif.example", a1.DomainID, false, true) // domaine A seulement
	sub("tout@notif.example", 0, true, true)           // tous les domaines
	sub("pas-confirme@notif.example", b1.DomainID, false, false)

	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "notification@notif.example", FromName: "Monitoring",
		PublicURL: "https://monitoring.notif.example", Location: time.UTC}

	journal := captureJournal(t, "trace")
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	// Chaque mail a sa tentative et son acceptation par le serveur d'envoi, sans adresse.
	journal.want("notify.delivery_started", "channel_type=mail")
	journal.want("notify.delivery_accepted", "channel_type=mail", "outcome=accepted")
	if all := journal.files() + journal.stderr(); strings.Contains(all, "notif.example") || strings.Contains(all, "@") {
		t.Errorf("les journaux des mails contiennent une adresse :\n%s", all)
	}
	got := map[string]mailtest.Msg{}
	for _, m := range srv.Messages() {
		got[m.To[0]] = m
	}
	if len(got) != 2 {
		t.Fatalf("2 mails attendus (pas d'envoi à une adresse non confirmée), reçus : %v", keys(got))
	}
	ana := got["ana@notif.example"]
	body := ana.Body()
	for _, want := range []string{
		"Panne : notif-a.example", "Accueil\n  https://notif-a.example/", "API\n  https://notif-a.example/api",
		"(3 échecs consécutifs)", "Cause : timeout, phase TLS", "Mesures : DNS 12 ms, TCP 30 ms, TLS 10,0 s",
		"Détail : https://monitoring.notif.example/monitors/", "Gérer ou arrêter ces alertes : https://monitoring.notif.example/abonnement?jeton=",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("mail d'Ana sans %q :\n%s", want, body)
		}
	}
	if strings.Contains(body, "notif-b.example") {
		t.Errorf("Ana ne suit pas notif-b.example :\n%s", body)
	}
	if s := got["tout@notif.example"].Body(); !strings.Contains(s, "Panne : notif-a.example") || !strings.Contains(s, "Panne : notif-b.example") {
		t.Errorf("l'abonné à tous les domaines doit recevoir les deux :\n%s", s)
	}
	if n, _ := store.PendingNotices(ctx); len(n) != 0 {
		t.Fatalf("incidents encore en attente : %d", len(n))
	}

	// Second passage sans nouveauté : aucun mail.
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	if n := len(srv.Messages()); n != 2 {
		t.Fatalf("aucun nouveau mail attendu, total %d", n)
	}

	// Retour à la normale de a1 : un mail « Rétabli » pour Ana et pour l'abonné à tout.
	open, err := store.OpenIncident(ctx, a1.ID)
	if err != nil || open == nil {
		t.Fatal("incident de a1 introuvable", err)
	}
	if err := store.ResolveIncident(ctx, open.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := notifyOnce(ctx, store, cfg); err != nil {
		t.Fatal(err)
	}
	msgs := srv.Messages()[2:]
	if len(msgs) != 2 {
		t.Fatalf("2 mails « Rétabli » attendus, reçus %d", len(msgs))
	}
	for _, m := range msgs {
		if !strings.Contains(m.Body(), "Rétabli : notif-a.example") || !strings.Contains(m.Body(), "après 3 min de panne") {
			t.Errorf("mail de retour inattendu :\n%s", m.Body())
		}
	}
}

func TestAlertSubject(t *testing.T) {
	n := func(id model.ID, d string) db.Notice { return db.Notice{DomainID: id, Domain: d} }
	cases := []struct {
		opens, resolves []db.Notice
		want            string
	}{
		{[]db.Notice{n(1, "a.fr")}, nil, "Panne : a.fr"},
		{[]db.Notice{n(1, "a.fr"), n(1, "a.fr")}, nil, "Panne : a.fr (2 URL)"},
		{[]db.Notice{n(1, "a.fr"), n(2, "b.fr"), n(3, "c.fr"), n(4, "d.fr")}, nil, "Panne : 4 domaines (a.fr, b.fr, c.fr, …)"},
		{nil, []db.Notice{n(1, "a.fr")}, "Rétabli : a.fr"},
		{[]db.Notice{n(1, "a.fr")}, []db.Notice{n(2, "b.fr")}, "Panne : a.fr - rétabli : b.fr"},
	}
	for _, c := range cases {
		if got := alertSubject("fr", c.opens, c.resolves, nil, false, 0); got != c.want {
			t.Errorf("alertSubject = %q, attendu %q", got, c.want)
		}
	}
	if got := alertSubject("fr", []db.Notice{n(1, "a.fr")}, nil, nil, true, 12); got != "Panne générale probable : 12 domaines en panne" {
		t.Errorf("panne générale : %q", got)
	}
}

func keys(m map[string]mailtest.Msg) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Le sujet et le corps d'un mail d'alerte suivent la langue : chaque langue a ses mots et ses nombres.
func TestAlertTranslated(t *testing.T) {
	opens := []db.Notice{{DomainID: 1, Domain: "a.example", MonitorName: "Accueil", URL: "https://a.example/", Kind: "down",
		StartedAt: time.Now().Add(-5 * time.Minute), FailureThreshold: 3, LastError: "statut 503"}}
	cases := map[string]struct{ subject, body string }{
		"fr": {"Panne : a.example", "En panne depuis"},
		"en": {"Outage: a.example", "Down since"},
		"de": {"Ausfall: a.example", "Ausgefallen seit"},
		"es": {"Caída: a.example", "Caída desde"},
		"pt": {"Falha: a.example", "Em falha desde"},
	}
	for lang, want := range cases {
		cfg := mail.Config{Location: time.UTC, Lang: lang}
		if got := alertSubject(lang, opens, nil, nil, false, 0); got != want.subject {
			t.Errorf("%s : sujet %q, attendu %q", lang, got, want.subject)
		}
		if got := alertBody(cfg, opens, nil, nil, nil, false, 0, 0); !strings.Contains(got, want.body) {
			t.Errorf("%s : le corps ne contient pas %q :\n%s", lang, want.body, got)
		}
	}
	if got := alertSubject("de", append(opens, db.Notice{DomainID: 2, Domain: "b.example", Kind: "slow"}), nil, nil, false, 0); !strings.Contains(got, "Verlangsamung") {
		t.Errorf("de : %q", got)
	}
}

// La cause d'une lenteur, enregistrée en français, est réécrite dans la langue du mail.
func TestSlowCauseTranslated(t *testing.T) {
	fr := "Plus lent que d'habitude : 1,2 s au lieu de 300 ms en général"
	if got := slowCause("fr", fr); got != "Plus lent que d’habitude : 1,2 s au lieu de 300 ms en général" { // texte enregistré tel quel, rendu avec l’apostrophe typographique des mails
		t.Errorf("fr : %q", got)
	}
	if got := slowCause("en", fr); got != "Slower than usual: 1.2 s instead of 300 ms on average" {
		t.Errorf("en : %q", got)
	}
	over := "Au-delà du seuil : Connexion, TTFB (le total est aussi plus lent que d'habitude : 2,0 s au lieu de 400 ms)"
	if got := slowCause("de", over); !strings.Contains(got, "Verbindung, TTFB") || !strings.Contains(got, "statt 400 ms") {
		t.Errorf("de : %q", got)
	}
	if got := slowCause("en", "autre chose"); got != "autre chose" {
		t.Errorf("un texte d'une autre forme reste tel quel : %q", got)
	}
}

// Un certificat qui change d'autorité s'annonce avec l'ancienne et la nouvelle, et ne se fond pas avec une alerte d'expiration
// de la même URL.
func TestCertChangeNotice(t *testing.T) {
	exp := time.Date(2027, 1, 12, 10, 0, 0, 0, time.UTC)
	changed := db.CertNotice{MonitorID: 1, Domain: "a.example", NotAfter: exp, Level: "changed", Kind: "certificate", Detail: "Let's Encrypt → Sectigo"}
	if got := certLine("fr", changed, exp.Add(-48*time.Hour)); !strings.Contains(got, "Let's Encrypt → Sectigo") || !strings.Contains(got, "12/01/2027") {
		t.Errorf("ligne : %q", got)
	}
	warn := changed
	warn.Level, warn.Detail = "warn", ""
	if got := dedupeCerts([]db.CertNotice{warn, changed}); len(got) != 2 {
		t.Errorf("deux alertes différentes : %+v", got)
	}
}
