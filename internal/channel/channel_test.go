package channel

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// capture démarre un faux service qui répond code et garde la dernière requête reçue.
type capture struct {
	srv  *httptest.Server
	path string
	hdr  http.Header
	body []byte
}

func newCapture(t *testing.T, code int, reply string) *capture {
	c := &capture{}
	c.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.path, c.hdr = r.URL.Path, r.Header.Clone()
		c.body, _ = io.ReadAll(r.Body)
		w.WriteHeader(code)
		io.WriteString(w, reply)
	}))
	t.Cleanup(c.srv.Close)
	return c
}

func (c *capture) json(t *testing.T) map[string]any {
	var m map[string]any
	if err := json.Unmarshal(c.body, &m); err != nil {
		t.Fatalf("corps non JSON : %q", c.body)
	}
	return m
}

var msg = Message{
	Status: "down", Title: "Panne : exemple.fr", Text: "Panne : exemple.fr\n  Accueil <b> & co", Link: "https://suivi.example/monitors/abc",
	Alerts: []Alert{{Event: "down", Domain: "exemple.fr", MonitorID: "abc", Name: "Accueil", URL: "https://exemple.fr/", Cause: "timeout"}},
}

func TestWebhookJSONAndSignature(t *testing.T) {
	c := newCapture(t, 200, "ok")
	if err := Send(context.Background(), "webhook", Config{URL: c.srv.URL + "/hook", Secret: "cle-hmac"}, msg); err != nil {
		t.Fatal(err)
	}
	m := c.json(t)
	if m["source"] != "ntwrkperf" || m["status"] != "down" || m["title"] != "Panne : exemple.fr" {
		t.Errorf("charge utile : %v", m)
	}
	alerts := m["alerts"].([]any)
	if len(alerts) != 1 || alerts[0].(map[string]any)["event"] != "down" || alerts[0].(map[string]any)["domain"] != "exemple.fr" {
		t.Errorf("alertes : %v", alerts)
	}
	mac := hmac.New(sha256.New, []byte("cle-hmac"))
	mac.Write(c.body)
	if got, want := c.hdr.Get("X-Ntwrkperf-Signature"), "sha256="+hex.EncodeToString(mac.Sum(nil)); got != want {
		t.Errorf("signature = %q, attendu %q", got, want)
	}
	// Sans clé : pas de signature.
	if err := Send(context.Background(), "webhook", Config{URL: c.srv.URL}, msg); err != nil {
		t.Fatal(err)
	}
	if c.hdr.Get("X-Ntwrkperf-Signature") != "" {
		t.Error("aucune signature sans clé")
	}
}

func TestSlackDiscordTeams(t *testing.T) {
	c := newCapture(t, 204, "")
	if err := Send(context.Background(), "slack", Config{URL: c.srv.URL}, msg); err != nil {
		t.Fatal(err)
	}
	text := c.json(t)["text"].(string)
	if !strings.HasPrefix(text, "*Panne : exemple.fr*\n") || !strings.Contains(text, "&lt;b&gt; &amp; co") {
		t.Errorf("slack : %q", text)
	}

	long := msg
	long.Text = strings.Repeat("é", 3000)
	if err := Send(context.Background(), "discord", Config{URL: c.srv.URL}, long); err != nil {
		t.Fatal(err)
	}
	d := c.json(t)
	if n := len([]rune(d["content"].(string))); n != 2000 {
		t.Errorf("discord : %d caractères, attendu 2000", n)
	}
	if mentions := d["allowed_mentions"].(map[string]any)["parse"].([]any); len(mentions) != 0 {
		t.Errorf("discord ne doit mentionner personne : %v", mentions)
	}

	if err := Send(context.Background(), "teams", Config{URL: c.srv.URL}, msg); err != nil {
		t.Fatal(err)
	}
	card := c.json(t)["attachments"].([]any)[0].(map[string]any)
	if card["contentType"] != "application/vnd.microsoft.card.adaptive" {
		t.Errorf("teams : %v", card)
	}
	body := card["content"].(map[string]any)["body"].([]any)
	if body[0].(map[string]any)["text"] != "Panne : exemple.fr" {
		t.Errorf("teams : titre %v", body[0])
	}
}

func TestTelegram(t *testing.T) {
	c := newCapture(t, 200, `{"ok":true}`)
	old := telegramAPI
	telegramAPI = c.srv.URL
	defer func() { telegramAPI = old }()
	if err := Send(context.Background(), "telegram", Config{Token: "123:ABC", ChatID: "-1001"}, msg); err != nil {
		t.Fatal(err)
	}
	if c.path != "/bot123:ABC/sendMessage" {
		t.Errorf("chemin = %q", c.path)
	}
	m := c.json(t)
	if m["chat_id"] != "-1001" || !strings.HasPrefix(m["text"].(string), "Panne : exemple.fr\n\n") {
		t.Errorf("charge utile : %v", m)
	}

	// La raison du refus est la seule explication : elle est reprise, sans le jeton.
	bad := newCapture(t, 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`)
	telegramAPI = bad.srv.URL
	err := Send(context.Background(), "telegram", Config{Token: "123:ABC", ChatID: "x"}, msg)
	if err == nil || !strings.Contains(err.Error(), "chat not found") || strings.Contains(err.Error(), "123:ABC") {
		t.Errorf("erreur = %v", err)
	}
}

func TestNtfy(t *testing.T) {
	c := newCapture(t, 200, "{}")
	if err := Send(context.Background(), "ntfy", Config{URL: c.srv.URL + "/mon-sujet", Token: "tk_secret"}, msg); err != nil {
		t.Fatal(err)
	}
	if c.path != "/" {
		t.Errorf("la publication JSON va à la racine du serveur, pas à %q", c.path)
	}
	m := c.json(t)
	if m["topic"] != "mon-sujet" || m["title"] != "Panne : exemple.fr" || m["priority"] != float64(4) || m["click"] != msg.Link {
		t.Errorf("charge utile : %v", m)
	}
	if c.hdr.Get("Authorization") != "Bearer tk_secret" {
		t.Errorf("Authorization = %q", c.hdr.Get("Authorization"))
	}
	// Un suivi arrêté sans retour à la normale n'a pas le signe d'un rétablissement.
	closed := msg
	closed.Status = "closed"
	if err := Send(context.Background(), "ntfy", Config{URL: c.srv.URL + "/mon-sujet"}, closed); err != nil {
		t.Fatal(err)
	}
	if tags := c.json(t)["tags"]; !reflect.DeepEqual(tags, []any{"information_source"}) {
		t.Errorf("signe d'un suivi arrêté : %v", tags)
	}
	// Serveur sous un chemin : le sujet reste le dernier élément.
	if err := Send(context.Background(), "ntfy", Config{URL: c.srv.URL + "/ntfy/alertes/"}, TestMessage("fr")); err != nil {
		t.Fatal(err)
	}
	if c.path != "/ntfy/" || c.json(t)["topic"] != "alertes" {
		t.Errorf("chemin %q, sujet %v", c.path, c.json(t)["topic"])
	}
}

// Une erreur ne contient jamais l'adresse : celle d'un webhook ou le jeton d'un bot sont des secrets.
func TestErrorsNeverLeakSecrets(t *testing.T) {
	secret := "/services/T000/B000/XXXXSECRETXXXX"
	cases := map[string]*capture{
		"refus":       newCapture(t, 403, "forbidden: secret-interne"),
		"introuvable": newCapture(t, 404, "no such hook"),
		"serveur":     newCapture(t, 500, "boom "+secret),
		"redirection": newCapture(t, 302, ""),
	}
	for name, c := range cases {
		err := Send(context.Background(), "slack", Config{URL: c.srv.URL + secret}, msg)
		if err == nil {
			t.Fatalf("%s : une réponse en erreur doit échouer", name)
		}
		for _, leak := range []string{"SECRET", "secret-interne", "T000", c.srv.URL, "127.0.0.1"} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("%s : l'erreur %q contient %q", name, err, leak)
			}
		}
	}
	// Destination injoignable : l'erreur réseau de Go cite l'adresse, pas la nôtre.
	dead := newCapture(t, 200, "")
	url := dead.srv.URL + secret
	dead.srv.Close()
	err := Send(context.Background(), "slack", Config{URL: url}, msg)
	if err == nil || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "T000") {
		t.Errorf("destination injoignable : %v", err)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	target := newCapture(t, 200, "")
	redirect := httptest.NewServer(http.RedirectHandler(target.srv.URL, http.StatusTemporaryRedirect))
	defer redirect.Close()
	if err := Send(context.Background(), "webhook", Config{URL: redirect.URL}, msg); err == nil {
		t.Error("une redirection doit être refusée")
	}
	if target.body != nil {
		t.Error("le message ne doit pas suivre la redirection")
	}
}

func TestClean(t *testing.T) {
	good := map[string]Config{
		"webhook":  {URL: "https://exemple.fr/hook", Secret: "k", Token: "à retirer", ChatID: "à retirer"},
		"slack":    {URL: "https://hooks.slack.com/services/x", Secret: "à retirer"},
		"discord":  {URL: " https://discord.com/api/webhooks/1/x "},
		"teams":    {URL: "https://prod.workflows.example/x"},
		"telegram": {Token: "1:A", ChatID: "-100", URL: "à retirer"},
		"ntfy":     {URL: "https://ntfy.sh/sujet", Token: "tk"},
	}
	for kind, c := range good {
		if err := c.Clean(kind); err != nil {
			t.Errorf("%s : %v", kind, err)
		}
		if kind != "telegram" && (c.ChatID != "" || (kind != "webhook" && c.Secret != "")) {
			t.Errorf("%s : champs inutiles conservés : %+v", kind, c)
		}
		if kind == "telegram" && c.URL != "" {
			t.Errorf("telegram garde une adresse : %+v", c)
		}
	}
	bad := map[string]Config{
		"slack":    {URL: "ftp://x"},
		"webhook":  {},
		"teams":    {URL: "pas une adresse"},
		"telegram": {Token: "1:A"},
		"ntfy":     {URL: "https://ntfy.sh/"},
		"inconnu":  {URL: "https://x"},
	}
	for kind, c := range bad {
		if err := c.Clean(kind); err == nil {
			t.Errorf("%s : %+v devrait être refusé", kind, c)
		}
	}
	// Modification : un secret laissé vide est repris de l'enregistré.
	merged := Config{ChatID: "-200"}.Merge(Config{Token: "1:A", ChatID: "-100"})
	if merged.Token != "1:A" || merged.ChatID != "-200" {
		t.Errorf("fusion : %+v", merged)
	}
	if h := (Config{URL: "https://hooks.slack.com/services/T0/B0/XX"}).Hint("slack"); h != "hooks.slack.com" {
		t.Errorf("repère = %q", h)
	}
}
