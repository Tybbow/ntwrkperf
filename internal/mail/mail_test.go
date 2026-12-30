package mail

import (
	"context"
	"net/smtp"
	"strings"
	"testing"
	"time"

	"monitoring/internal/mail/mailtest"
)

func TestSend(t *testing.T) {
	srv := mailtest.Start(t)
	c := Config{Host: srv.Host, Port: srv.Port, From: "notification@exemple.com", FromName: "Monitoring",
		PublicURL: "https://monitoring.exemple.com", Location: time.UTC}
	err := c.Send(context.Background(), Message{To: "ana@exemple.com", Subject: "Rétabli : exemple.com",
		Body: "Ligne accentuée : déjà vu.\nDeuxième ligne", Unsubscribe: c.Link("/abonnement?jeton=abc")})
	if err != nil {
		t.Fatal(err)
	}
	msgs := srv.Messages()
	if len(msgs) != 1 {
		t.Fatalf("%d mails reçus", len(msgs))
	}
	m := msgs[0]
	if m.From != "notification@exemple.com" || len(m.To) != 1 || m.To[0] != "ana@exemple.com" {
		t.Errorf("enveloppe : %+v", m)
	}
	if got := m.Header("From"); got != `"Monitoring" <notification@exemple.com>` {
		t.Errorf("From = %q", got)
	}
	if got := m.Header("Subject"); !strings.HasPrefix(got, "=?utf-8?q?") {
		t.Errorf("sujet non encodé : %q", got)
	}
	if got := m.Header("List-Unsubscribe"); got != "<https://monitoring.exemple.com/abonnement?jeton=abc>" {
		t.Errorf("List-Unsubscribe = %q", got)
	}
	if got := m.Body(); got != "Ligne accentuée : déjà vu.\nDeuxième ligne" {
		t.Errorf("corps = %q", got)
	}
}

func TestSendRefusesPasswordInClear(t *testing.T) {
	srv := mailtest.Start(t) // sans STARTTLS
	c := Config{Host: srv.Host, Port: srv.Port, User: "u", Password: "secret", From: "a@exemple.com", Location: time.UTC}
	err := c.Send(context.Background(), Message{To: "b@exemple.com", Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "chiffrement") {
		t.Fatalf("le mot de passe ne doit pas partir en clair : %v", err)
	}
}

func TestPermanent(t *testing.T) {
	srv := mailtest.Start(t)
	srv.RejectRcpt = 550
	c := Config{Host: srv.Host, Port: srv.Port, From: "a@exemple.com", Location: time.UTC}
	err := c.Send(context.Background(), Message{To: "inconnu@exemple.com", Subject: "x", Body: "y"})
	if err == nil || !Permanent(err) {
		t.Fatalf("refus 550 attendu comme définitif : %v", err)
	}
}

func TestNormalizeAddress(t *testing.T) {
	for in, want := range map[string]string{
		" Ana.Martin@Exemple.COM ": "ana.martin@exemple.com",
		"ana@exemple":              "",
		"Ana <ana@exemple.com>":    "",
		"pas une adresse":          "",
	} {
		got, err := NormalizeAddress(in)
		if (err != nil) != (want == "") || got != want {
			t.Errorf("NormalizeAddress(%q) = %q, %v", in, got, err)
		}
	}
}

func TestNew(t *testing.T) {
	c, err := New(Input{Host: " smtp.exemple.com ", User: "notif@exemple.com", PublicURL: "https://suivi.exemple.com/"})
	if err != nil {
		t.Fatal(err)
	}
	if c.Host != "smtp.exemple.com" || c.Port != 465 || c.From != "notif@exemple.com" || c.FromName != "ntwrkperf" ||
		c.PublicURL != "https://suivi.exemple.com" || c.Location.String() != "Europe/Paris" || !c.Configured() {
		t.Errorf("valeurs par défaut : %+v", c)
	}
	if c.Sender() != "notif@exemple.com" {
		t.Errorf("Sender = %q", c.Sender())
	}
	c, _ = New(Input{Host: "h", From: "Équipe <a@exemple.com>"})
	if c.FromName != "Équipe" || c.From != "a@exemple.com" || c.Sender() != "Équipe <a@exemple.com>" {
		t.Errorf("expéditeur nommé : %+v %q", c, c.Sender())
	}
	if _, err := New(Input{Host: "h", From: "pas une adresse"}); err == nil {
		t.Error("expéditeur invalide accepté")
	}
	if _, err := New(Input{Host: "h", Port: 99999}); err == nil {
		t.Error("port invalide accepté")
	}
}

// FromEnv ne lit plus que PUBLIC_URL ; Legacy lit les anciennes variables pour l'import unique.
// Le compte d'un mot de passe enregistré : serveur, port (qui décide du chiffrement) et identifiant.
func TestSameAccount(t *testing.T) {
	account := func(host string, port int, user string) Config {
		c, err := New(Input{Host: host, Port: port, User: user, From: "a@exemple.fr"})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	saved := account("smtp.example", 465, "n@exemple.fr")
	for _, c := range []struct {
		host string
		port int
		user string
		want bool
	}{
		{"smtp.example", 465, "n@exemple.fr", true},
		{" SMTP.example ", 0, " n@exemple.fr ", true}, // 0 : le port par défaut, 465
		{"smtp.example", 587, "n@exemple.fr", false},
		{"smtp.autre.example", 465, "n@exemple.fr", false},
		{"smtp.example", 465, "N@exemple.fr", false},
		{"smtp.example", 465, "", false},
	} {
		if got := account(c.host, c.port, c.user).SameAccount(saved); got != c.want {
			t.Errorf("%s:%d (%s) : %v, attendu %v", c.host, c.port, c.user, got, c.want)
		}
	}
}

func TestFromEnvAndLegacy(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://suivi.exemple.com/")
	t.Setenv("SMTP_HOST", "")
	cfg, err := FromEnv()
	if err != nil || cfg.PublicURL != "https://suivi.exemple.com" || cfg.Configured() {
		t.Fatalf("FromEnv : %+v %v", cfg, err)
	}
	if _, ok, err := Legacy(); ok || err != nil {
		t.Fatalf("SMTP_HOST vide : %v %v", ok, err)
	}

	t.Setenv("SMTP_HOST", " smtp.exemple.com ")
	t.Setenv("SMTP_PORT", "587")
	t.Setenv("SMTP_USER", "alertes@exemple.com")
	t.Setenv("SMTP_PASSWORD", "secret")
	t.Setenv("SMTP_FROM", "ntwrkperf <alertes@exemple.com>")
	t.Setenv("MAIL_TZ", "Europe/Brussels")
	in, ok, err := Legacy()
	if err != nil || !ok || in.Host != "smtp.exemple.com" || in.Port != 587 || in.User != "alertes@exemple.com" ||
		in.Password != "secret" || in.From != "ntwrkperf <alertes@exemple.com>" || in.Timezone != "Europe/Brussels" ||
		in.PublicURL != "" {
		t.Fatalf("Legacy : %+v %v %v", in, ok, err)
	}
	if cfg, err := FromEnv(); err != nil || cfg.Configured() {
		t.Fatalf("FromEnv ignore SMTP_* : %+v %v", cfg, err)
	}

	t.Setenv("SMTP_PORT", "abc")
	if _, ok, err := Legacy(); ok || err == nil {
		t.Fatalf("port invalide : %v %v", ok, err)
	}
}

// Le mécanisme suit ce que le serveur annonce : PLAIN de préférence, sinon LOGIN (serveurs Exchange).
func TestPickAuth(t *testing.T) {
	for offered, want := range map[string]string{
		"LOGIN PLAIN":       "PLAIN",
		"PLAIN":             "PLAIN",
		"GSSAPI NTLM LOGIN": "LOGIN",
		"login":             "LOGIN",
	} {
		a, err := pickAuth(offered, "u@exemple.com", "pw", "smtp.exemple.com")
		if err != nil {
			t.Fatalf("%q : %v", offered, err)
		}
		mech, _, err := a.Start(&smtp.ServerInfo{Name: "smtp.exemple.com", TLS: true, Auth: strings.Fields(offered)})
		if err != nil || mech != want {
			t.Errorf("%q : %s %v, attendu %s", offered, mech, err, want)
		}
	}
	if _, err := pickAuth("GSSAPI NTLM", "u", "pw", "h"); err == nil || !strings.Contains(err.Error(), "GSSAPI, NTLM") {
		t.Errorf("sans PLAIN ni LOGIN : %v", err)
	}
	if _, err := pickAuth("", "u", "pw", "h"); err == nil {
		t.Error("sans AUTH annoncé : une erreur est attendue")
	}
}

func TestLoginAuth(t *testing.T) {
	a := &loginAuth{user: "alertes@exemple.com", password: "mot-de-passe-fictif", host: "smtp.exemple.com"}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "smtp.exemple.com", TLS: false}); err == nil {
		t.Fatal("LOGIN sur une connexion non chiffrée : le mot de passe ne doit pas partir")
	}
	if _, _, err := a.Start(&smtp.ServerInfo{Name: "autre.exemple.com", TLS: true}); err == nil {
		t.Fatal("nom de serveur inattendu accepté")
	}
	if mech, ir, err := a.Start(&smtp.ServerInfo{Name: "smtp.exemple.com", TLS: true}); err != nil || mech != "LOGIN" || ir != nil {
		t.Fatalf("Start : %s %v %v", mech, ir, err)
	}
	for q, want := range map[string]string{"Username:": "alertes@exemple.com", "Password:": "mot-de-passe-fictif", "username": "alertes@exemple.com"} {
		if got, err := a.Next([]byte(q), true); err != nil || string(got) != want {
			t.Errorf("%q : %q %v", q, got, err)
		}
	}
	if _, err := a.Next([]byte("Autre chose"), true); err == nil {
		t.Error("question inconnue acceptée")
	}
	if got, err := a.Next(nil, false); got != nil || err != nil {
		t.Errorf("fin : %q %v", got, err)
	}
}
