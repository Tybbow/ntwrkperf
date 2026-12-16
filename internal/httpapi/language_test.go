package httpapi

import (
	"encoding/json"
	"mime"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
)

// La langue par défaut du site se règle dans l'administration, et chaque abonné a la sienne.
func TestLanguageSettingAndSubscriberLanguage(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	store := db.NewStore(conn)
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		conn.Exec(`DELETE FROM app_settings WHERE key = 'language'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-langue%'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@langue.example'`)
	}
	clean()
	t.Cleanup(clean)
	srv := mailtest.Start(t)
	s := New(store, "k", "", mail.Config{Host: srv.Host, Port: srv.Port, From: "n@langue.example", PublicURL: "https://suivi.example", Location: time.UTC})
	call := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	// Langue du site : français tant qu'aucune n'est choisie, puis celle de l'administration.
	if code, out := call("GET", "/api/site", ""); code != 200 || out["language"] != "fr" {
		t.Fatalf("site avant réglage : %d %v", code, out)
	}
	if code, out := call("PUT", "/api/settings/site", `{"language":"pt"}`); code != 200 || out["language"] != "pt" {
		t.Fatalf("réglage pt : %d %v", code, out)
	}
	if code, _ := call("PUT", "/api/settings/site", `{"language":"it"}`); code != 400 {
		t.Fatalf("langue inconnue : %d, attendu 400", code)
	}
	if code, _ := call("PUT", "/api/settings/site", `{}`); code != 400 {
		t.Fatalf("corps vide : %d, attendu 400", code)
	}
	// Le mode de présentation se règle toujours seul, sans toucher à la langue.
	if code, out := call("PUT", "/api/settings/site", `{"presentation":false}`); code != 200 || out["language"] != "pt" || out["presentation"] != false {
		t.Fatalf("mode seul : %d %v", code, out)
	}

	// Abonné : la langue de la page d'abonnement est retenue, sans écraser un choix déjà fait.
	g, err := store.CreateGroup(t.Context(), "test-langue Production", nil)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := call("POST", "/api/subscriptions", `{"email":"ana@langue.example","group_id":"`+g.ID.String()+`","language":"de-DE"}`); code != 200 {
		t.Fatalf("inscription : %d", code)
	}
	// Le mail de confirmation part dans la langue de la page d'abonnement.
	if msgs := srv.Messages(); len(msgs) != 1 {
		t.Fatalf("mail de confirmation : %d message(s)", len(msgs))
	} else if subj, err := new(mime.WordDecoder).DecodeHeader(msgs[0].Header("Subject")); err != nil ||
		subj != "Bestätigen Sie Ihre Alarme für die Gruppe „test-langue Production“" {
		t.Fatalf("sujet en allemand : %q %v", subj, err)
	} else if !strings.Contains(msgs[0].Body(), "bei jedem Ausfall der Gruppe „test-langue Production“") {
		t.Fatalf("corps en allemand : %q", msgs[0].Body())
	}
	subs, _ := store.ListSubscribers(t.Context())
	var token string
	for _, sub := range subs {
		if sub.Email == "ana@langue.example" {
			token = sub.Token
			if sub.Language != "de" {
				t.Fatalf("langue de l'abonné : %q, attendu de", sub.Language)
			}
		}
	}
	if code, out := call("POST", "/api/subscription/language", `{"token":"`+token+`","language":"es"}`); code != 200 || out["language"] != "es" {
		t.Fatalf("changement : %d %v", code, out)
	}
	if code, _ := call("POST", "/api/subscriptions", `{"email":"ana@langue.example","group_id":"`+g.ID.String()+`","language":"en"}`); code != 200 {
		t.Fatal("seconde inscription")
	}
	if code, out := call("GET", "/api/subscription?token="+token, ""); code != 200 || out["language"] != "es" {
		t.Fatalf("le choix de l'abonné ne doit pas être écrasé : %d %v", code, out)
	}
	if code, _ := call("POST", "/api/subscription/language", `{"token":"`+token+`","language":"it"}`); code != 400 {
		t.Fatalf("langue inconnue : %d, attendu 400", code)
	}
	if code, _ := call("POST", "/api/subscription/language", `{"token":"abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqr","language":"fr"}`); code != 404 {
		t.Fatalf("jeton inconnu : %d, attendu 404", code)
	}
}
