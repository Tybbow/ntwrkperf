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

// Abonnements d'un compte : il choisit parmi ce qu'il voit, l'adresse est confirmée d'emblée, et un abonnement à ce qu'il ne
// voit pas (posé par l'adresse seule) n'est pas touché.
func TestAPIAccountSubscriptions(t *testing.T) {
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
	ctx := t.Context()
	clean := func() {
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@test-abos.fr'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-abos.fr'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-abos-%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-abos-%'`)
	}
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
	account := func(email string) (string, model.ID) {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(ctx, email, nil, dig); err != nil {
			t.Fatal(err)
		}
		_, out := call("", "POST", "/api/auth/invite/accept", map[string]any{"token": plain, "password": "un mot de passe solide"})
		return out["token"].(string), model.ID(0)
	}
	tokDan, _ := account("dan@test-abos.fr")
	tokEve, _ := account("eve@test-abos.fr")
	// Eve a un espace avec un domaine privé : Dan ne le voit pas.
	var eveID model.ID
	if err := conn.QueryRow(`SELECT id FROM users WHERE email = 'eve@test-abos.fr'`).Scan(&eveID); err != nil {
		t.Fatal(err)
	}
	space, err := store.EnsureSpace(ctx, eveID)
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string, space model.ID) model.Monitor {
		m := model.Monitor{Name: name, URL: "https://" + name + ".example/", Enabled: true, FailureThreshold: 3, SpaceID: space}
		if err := store.CreateMonitor(ctx, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	site1, site2, hidden := mk("test-abos-un", 0), mk("test-abos-deux", 0), mk("test-abos-prive", space)
	if err := store.SetDomainPublic(ctx, hidden.DomainID, false); err != nil {
		t.Fatal(err)
	}
	g, err := store.CreateGroup(ctx, "test-abos-groupe", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Dan s'était abonné par le formulaire à un domaine qu'il ne voit pas : ça ne change pas.
	if _, err := store.Subscribe(ctx, "dan@test-abos.fr", hidden.DomainID, false, "jeton-test-abos"); err != nil {
		t.Fatal(err)
	}

	if c, out := call(tokDan, "GET", "/api/auth/subscriptions", nil); c != 200 || len(out["domain_ids"].([]any)) != 1 {
		t.Fatalf("lecture : %d %v", c, out)
	}
	if c, _ := call("", "GET", "/api/auth/subscriptions", nil); c != 403 {
		t.Errorf("sans compte : %d, attendu 403", c)
	}
	if c, _ := call(tokDan, "PUT", "/api/auth/subscriptions", map[string]any{"domain_ids": []string{hidden.DomainID.String()}}); c != 404 {
		t.Errorf("un domaine qu'il ne voit pas : %d, attendu 404", c)
	}
	c, out := call(tokDan, "PUT", "/api/auth/subscriptions", map[string]any{"domain_ids": []string{site1.DomainID.String(), site2.DomainID.String()}, "group_ids": []string{g.ID.String()}})
	if c != 200 || len(out["domain_ids"].([]any)) != 3 || len(out["group_ids"].([]any)) != 1 { // 2 choisis + 1 caché conservé
		t.Fatalf("enregistrement : %d %v", c, out)
	}
	confirmed, _ := store.ConfirmedSubscribers(ctx)
	found := false
	for _, s := range confirmed {
		if s.Email == "dan@test-abos.fr" {
			found = s.Confirmed && len(s.Domains) == 3 && len(s.Groups) == 1
		}
	}
	if !found {
		t.Errorf("l'adresse du compte doit être confirmée d'emblée avec ses abonnements : %+v", confirmed)
	}
	// Retirer un domaine, garder le groupe.
	if c, out = call(tokDan, "PUT", "/api/auth/subscriptions", map[string]any{"domain_ids": []string{site1.DomainID.String()}, "group_ids": []string{g.ID.String()}}); c != 200 || len(out["domain_ids"].([]any)) != 2 {
		t.Errorf("retrait : %d %v", c, out)
	}
	// Tout retirer : l'abonnement caché reste, donc l'abonné aussi.
	if c, out = call(tokDan, "PUT", "/api/auth/subscriptions", map[string]any{}); c != 200 || len(out["domain_ids"].([]any)) != 1 || len(out["group_ids"].([]any)) != 0 {
		t.Errorf("tout retirer : %d %v", c, out)
	}
	// Eve : rien d'autre qu'elle-même ; tout retirer supprime l'abonné.
	if c, _ := call(tokEve, "PUT", "/api/auth/subscriptions", map[string]any{"domain_ids": []string{site1.DomainID.String()}}); c != 200 {
		t.Fatalf("Eve : %d", c)
	}
	if c, _ = call(tokEve, "PUT", "/api/auth/subscriptions", map[string]any{}); c != 200 {
		t.Fatalf("Eve vide : %d", c)
	}
	var n int
	conn.QueryRow(`SELECT count(*) FROM subscribers WHERE email = 'eve@test-abos.fr'`).Scan(&n)
	if n != 0 {
		t.Errorf("un abonné sans abonnement doit disparaître : %d", n)
	}
}
