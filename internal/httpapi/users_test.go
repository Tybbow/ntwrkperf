package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Comptes : invitation, mot de passe, connexion, session, droits d'un compte ordinaire et d'un administrateur.
func TestAPIAccounts(t *testing.T) {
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
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-comptes.fr'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-comptes%'`)
	}
	clean()
	t.Cleanup(clean)

	srv := New(store, "k", "", mail.Config{Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	call := func(token, method, path string, body any) (int, map[string]any) {
		var rd *strings.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		} else {
			rd = strings.NewReader("")
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		if token != "" {
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	// Sans PASSWORD_PEPPER, les comptes sont désactivés.
	if c, _ := call("", "POST", "/api/auth/login", map[string]any{"email": "a@test-comptes.fr", "password": "x"}); c != 503 {
		t.Fatalf("sans poivre : %d, attendu 503", c)
	}
	srv.SetHasher(h)

	// Un groupe, un compte invité (sans mail réglé : le lien est rendu).
	code, g := call("", "POST", "/api/user-groups", map[string]any{"name": "test-comptes équipe"})
	if code != 201 {
		t.Fatalf("groupe : %d %v", code, g)
	}
	code, cu := call("", "POST", "/api/users", map[string]any{"email": "Alice@Test-Comptes.fr", "groups": []string{g["id"].(string)}})
	if code != 201 || cu["mail_sent"] != false || cu["invite_url"] == nil {
		t.Fatalf("création : %d %v", code, cu)
	}
	link := cu["invite_url"].(string)
	if !strings.Contains(link, "/invitation?token=") {
		t.Fatalf("lien d'invitation : %q", link)
	}
	token := link[strings.Index(link, "token=")+6:]

	// Un compte en attente ne se connecte pas, et la réponse est la même qu'un mot de passe faux ou une adresse inconnue.
	msgs := map[string]bool{}
	for _, in := range []map[string]any{
		{"email": "alice@test-comptes.fr", "password": "peu importe"},
		{"email": "inconnue@test-comptes.fr", "password": "peu importe"},
	} {
		c, out := call("", "POST", "/api/auth/login", in)
		if c != 401 {
			t.Fatalf("connexion refusée : %d", c)
		}
		msgs[out["error"].(string)] = true
	}
	if len(msgs) != 1 {
		t.Errorf("les refus doivent se ressembler : %v", msgs)
	}

	// Invitation : adresse, mot de passe trop court, puis bon mot de passe ; la session s'ouvre.
	if c, out := call("", "GET", "/api/auth/invite?token="+token, nil); c != 200 || out["email"] != "alice@test-comptes.fr" {
		t.Fatalf("invitation : %d %v", c, out)
	}
	if c, _ := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": token, "password": "court"}); c != 400 {
		t.Errorf("mot de passe trop court : %d", c)
	}
	code, sess := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": token, "password": "un mot de passe solide"})
	if code != 200 || sess["token"] == nil {
		t.Fatalf("acceptation : %d %v", code, sess)
	}
	if c, _ := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": token, "password": "un mot de passe solide"}); c != 404 {
		t.Errorf("invitation déjà utilisée : %d", c)
	}
	code, in := call("", "POST", "/api/auth/login", map[string]any{"email": "ALICE@test-comptes.fr", "password": "un mot de passe solide"})
	if code != 200 {
		t.Fatalf("connexion : %d %v", code, in)
	}
	tok := in["token"].(string)

	// Un compte ordinaire lit, mais n'écrit pas et ne gère pas les comptes.
	if c, out := call(tok, "GET", "/api/auth/me", nil); c != 200 || out["user"] == nil {
		t.Fatalf("me : %d %v", c, out)
	}
	if c, _ := call(tok, "GET", "/api/domains", nil); c != 200 {
		t.Errorf("lecture : %d", c)
	}
	if c, _ := call(tok, "POST", "/api/groups", map[string]any{"name": "test-comptes-x"}); c != 403 {
		t.Errorf("écriture par un compte ordinaire : %d, attendu 403", c)
	}
	if c, _ := call(tok, "GET", "/api/users", nil); c != 403 {
		t.Errorf("liste des comptes par un compte ordinaire : %d, attendu 403", c)
	}
	if c, _ := call(tok, "POST", "/api/users", map[string]any{"email": "b@test-comptes.fr"}); c != 403 {
		t.Errorf("création d'un compte par un compte ordinaire : %d, attendu 403", c)
	}

	// Un administrateur (groupe administrateur) gère les comptes, jamais le sien.
	groups, _ := store.ListUserGroups(t.Context())
	var adminGroup string
	for _, ug := range groups {
		if ug.Admin {
			adminGroup = ug.ID.String()
		}
	}
	code, bob := call("", "POST", "/api/users", map[string]any{"email": "bob@test-comptes.fr", "groups": []string{adminGroup}})
	if code != 201 {
		t.Fatalf("bob : %d %v", code, bob)
	}
	bl := bob["invite_url"].(string)
	_, bs := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": bl[strings.Index(bl, "token=")+6:], "password": "un autre mot de passe"})
	btok := bs["token"].(string)
	if c, list := call(btok, "GET", "/api/users", nil); c != 200 || list == nil {
		// la liste est un tableau JSON : le décodage dans une map échoue, seul le code compte ici
		if c != 200 {
			t.Errorf("liste par un administrateur : %d", c)
		}
	}
	buid := bs["user"].(map[string]any)["id"].(string)
	if c, _ := call(btok, "DELETE", "/api/users/"+buid, nil); c != 400 {
		t.Errorf("supprimer son propre compte : %d, attendu 400", c)
	}

	// Déconnexion : la session ne marche plus.
	if c, _ := call(tok, "POST", "/api/auth/logout", nil); c != 204 {
		t.Errorf("déconnexion : %d", c)
	}
	if c, _ := call(tok, "GET", "/api/auth/me", nil); c != 401 {
		t.Errorf("session fermée : %d, attendu 401", c)
	}
	// Réinvitation d'un compte qui a déjà son mot de passe : refusée.
	aliceID := in["user"].(map[string]any)["id"].(string)
	if c, _ := call("", "POST", "/api/users/"+aliceID+"/invite", nil); c != 400 {
		t.Errorf("renvoi d'invitation à un compte actif : %d, attendu 400", c)
	}
}
