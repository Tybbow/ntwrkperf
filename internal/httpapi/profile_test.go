package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

// Le pseudo : choisi en acceptant l'invitation (facultatif), changé ou effacé depuis le compte, vérifié à chaque fois.
func TestAPIDisplayName(t *testing.T) {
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
	box, _ := secrets.New("une-clé-de-test-assez-longue-1234")
	store.Secrets = box
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() { conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-pseudo.fr'`) }
	clean()
	t.Cleanup(clean)

	srv := New(store, "k", "", mail.Config{})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	srv.SetHasher(h)
	call := func(token, method, path string, body any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		req.Header.Set("X-API-Key", "k")
		if token != "" {
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	invite := func(email string) string {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(t.Context(), email, nil, dig); err != nil {
			t.Fatal(err)
		}
		return plain
	}

	// Un pseudo refusé ne consomme pas l'invitation.
	plain := invite("ana@test-pseudo.fr")
	for _, bad := range []string{"a", strings.Repeat("x", 31), "Ana <b>", "Ana; DROP"} {
		if c, _ := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": plain, "password": "un mot de passe solide", "display_name": bad}); c != 400 {
			t.Errorf("pseudo %q : %d, attendu 400", bad, c)
		}
	}
	c, out := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": plain, "password": "un mot de passe solide", "display_name": "  Ana   la  Rapide "})
	if c != 200 {
		t.Fatalf("invitation acceptée avec un pseudo : %d %v", c, out)
	}
	user := out["user"].(map[string]any)
	if user["display_name"] != "Ana la Rapide" {
		t.Errorf("pseudo mis en forme : %v", user["display_name"])
	}
	token := out["token"].(string)
	if _, me := call(token, "GET", "/api/auth/me", nil); me["user"].(map[string]any)["display_name"] != "Ana la Rapide" {
		t.Errorf("me : %v", me)
	}

	// Sans pseudo : vide, l'initiale de l'adresse sert.
	plain = invite("bob@test-pseudo.fr")
	if c, out = call("", "POST", "/api/auth/invite/accept", map[string]any{"token": plain, "password": "un mot de passe solide"}); c != 200 || out["user"].(map[string]any)["display_name"] != "" {
		t.Errorf("sans pseudo : %d %v", c, out)
	}
	bobToken := out["token"].(string)

	// Changer, refuser, effacer.
	if c, out = call(bobToken, "POST", "/api/auth/profile", map[string]any{"display_name": "Bob"}); c != 200 || out["user"].(map[string]any)["display_name"] != "Bob" {
		t.Errorf("changer : %d %v", c, out)
	}
	if c, _ = call(bobToken, "POST", "/api/auth/profile", map[string]any{"display_name": "B"}); c != 400 {
		t.Errorf("pseudo trop court : %d", c)
	}
	if c, out = call(bobToken, "POST", "/api/auth/profile", map[string]any{"display_name": "  "}); c != 200 || out["user"].(map[string]any)["display_name"] != "" {
		t.Errorf("effacer : %d %v", c, out)
	}
	if c, _ = call("", "POST", "/api/auth/profile", map[string]any{"display_name": "Zoé"}); c != 403 {
		t.Errorf("sans session : %d, attendu 403", c)
	}
	if c, out = call(bobToken, "POST", "/api/auth/profile", map[string]any{"display_name": "Zoé-Léa d'Été"}); c != 200 || out["user"].(map[string]any)["display_name"] != "Zoé-Léa d'Été" {
		t.Errorf("lettres accentuées : %d %v", c, out)
	}
}
