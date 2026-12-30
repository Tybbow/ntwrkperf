package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/secrets"
)

func TestMailSettingsAPI(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier, après le ménage des données
	store := db.NewStore(conn)
	box, _ := secrets.New("cle-de-test-pour-le-mail")
	store.Secrets = box
	ctx := context.Background()
	old, had, _ := store.Setting(ctx, "mail")
	t.Cleanup(func() {
		if had {
			store.SetSetting(ctx, "mail", old)
		} else {
			store.ResetMail(ctx)
		}
	})
	store.ResetMail(ctx)

	smtp := mailtest.Start(t)
	env := mail.Config{Host: "smtp.env.example", Port: 587, From: "env@exemple.com", Password: "pw-env", Location: time.UTC}
	s := New(store, "k", "", env)

	call := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		if strings.Contains(w.Body.String(), "pw-env") || strings.Contains(w.Body.String(), "TOPSECRET") {
			t.Fatalf("%s %s : un mot de passe est renvoyé : %s", method, path, w.Body.String())
		}
		return w.Code, out
	}

	// Tant que rien n'est enregistré : le .env, mot de passe signalé sans être montré.
	code, out := call("GET", "/api/settings/mail", "")
	if code != 200 || out["source"] != "env" || out["host"] != "smtp.env.example" || out["password_set"] != true {
		t.Fatalf("GET initial : %d %v", code, out)
	}

	// Enregistrer avec un identifiant, mot de passe saisi : chiffré, jamais renvoyé.
	code, out = call("PUT", "/api/settings/mail", `{"host":"smtp.base.example","port":587,"user":"n@exemple.com","password":"TOPSECRET","from":"ntwrkperf <n@exemple.com>","public_url":"https://suivi.exemple.com"}`)
	if code != 200 || out["source"] != "database" || out["host"] != "smtp.base.example" || out["password_set"] != true || out["from"] != "n@exemple.com" {
		t.Fatalf("PUT : %d %v", code, out)
	}
	// Mot de passe vide à la modification : conservé pour le même compte d'envoi (voir saved_password_test.go pour les autres).
	code, out = call("PUT", "/api/settings/mail", `{"host":"smtp.base.example","port":587,"user":"n@exemple.com","password":"","from":"Suivi <n@exemple.com>"}`)
	cfg, _, _ := store.MailConfig(ctx, env)
	if code != 200 || cfg.Password != "TOPSECRET" || cfg.FromName != "Suivi" {
		t.Fatalf("mot de passe non conservé : %d %v %+v", code, out, cfg)
	}
	// Valeur invalide : refusée avec un message.
	if code, _ = call("PUT", "/api/settings/mail", `{"host":"smtp.exemple.com:587","from":"a@exemple.com"}`); code != http.StatusBadRequest {
		t.Errorf("serveur avec port : %d", code)
	}

	// Test d'envoi avec les valeurs du formulaire, sans rien enregistrer.
	body := `{"to":"ana@exemple.com","config":{"host":"` + smtp.Host + `","port":` + strconv.Itoa(smtp.Port) + `,"from":"alerte@exemple.com"}}`
	if code, out = call("POST", "/api/settings/mail/test", body); code != 200 {
		t.Fatalf("test : %d %v", code, out)
	}
	if msgs := smtp.Messages(); len(msgs) != 1 || msgs[0].To[0] != "ana@exemple.com" || msgs[0].From != "alerte@exemple.com" {
		t.Fatalf("mails reçus : %+v", msgs)
	}
	if cfg, _, _ := store.MailConfig(ctx, env); cfg.Host != "smtp.base.example" {
		t.Errorf("le test a modifié les réglages enregistrés : %+v", cfg)
	}
	// Test sans serveur : message clair.
	if code, _ = call("POST", "/api/settings/mail/test", `{"to":"ana@exemple.com","config":{"host":""}}`); code != http.StatusBadRequest {
		t.Errorf("test sans serveur : %d", code)
	}

	// Retour au .env.
	code, out = call("DELETE", "/api/settings/mail", "")
	if code != 200 || out["source"] != "env" || out["host"] != "smtp.env.example" {
		t.Fatalf("DELETE : %d %v", code, out)
	}
}
