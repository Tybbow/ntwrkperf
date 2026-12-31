package httpapi

import (
	"context"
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

// Une clé d'API personnelle lit ce que voit son compte, et rien d'autre : jamais d'écriture, jamais le compte ni les réglages, même
// pour un administrateur.
func TestAPIKeys(t *testing.T) {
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
	ctx := t.Context()
	clean := func() {
		store.SetPrivate(context.Background(), false)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-cle-%'`)
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-cle.fr'`) // ses espaces et ses clés partent avec
	}
	clean()
	t.Cleanup(clean)

	srv := New(store, "k", "", mail.Config{Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	srv.SetHasher(h)
	// call : comme le serveur web. who : « token » d'une session ou « key » personnelle.
	call := func(header, who, method, path string, body any) (int, []byte) {
		rd := strings.NewReader("")
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		if header != "" {
			req.Header.Set(header, who)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}

	groups, _ := store.ListUserGroups(ctx)
	var adminGroup model.ID
	for _, g := range groups {
		if g.Admin {
			adminGroup = g.ID
		}
	}
	account := func(email string, group ...model.ID) (model.ID, string) {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(ctx, email, group, dig); err != nil {
			t.Fatal(err)
		}
		hash, _ := h.Hash("un mot de passe solide")
		id, err := store.AcceptInvite(ctx, auth.Digest(plain), hash)
		if err != nil {
			t.Fatal(err)
		}
		tok, tdig, _ := auth.Token()
		if err := store.OpenSession(ctx, id, tdig); err != nil {
			t.Fatal(err)
		}
		return id, tok
	}
	alice, aliceTok := account("alice@test-cle.fr")
	_, bobTok := account("bob@test-cle.fr")
	_, rootTok := account("root@test-cle.fr", adminGroup)

	// Alice a un domaine privé dans son espace.
	space, err := store.EnsureSpace(ctx, alice)
	if err != nil {
		t.Fatal(err)
	}
	m := &model.Monitor{Name: "privée", URL: "https://test-cle-alice.example/", Enabled: true, FailureThreshold: 3, SpaceID: space}
	if err := store.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}

	type key struct {
		ID         string  `json:"id"`
		Key        string  `json:"key"`
		Name       string  `json:"name"`
		LastUsedAt *string `json:"last_used_at"`
	}
	create := func(token, name string) (int, key) {
		code, out := call(userTokenHeader, token, "POST", "/api/auth/keys", map[string]string{"name": name})
		var k key
		json.Unmarshal(out, &k)
		return code, k
	}
	list := func(token string) []key {
		code, out := call(userTokenHeader, token, "GET", "/api/auth/keys", nil)
		if code != 200 || strings.Contains(string(out), APIKeyPrefix) || strings.Contains(string(out), "digest") {
			t.Fatalf("liste des clés : %d %s", code, out)
		}
		var v struct {
			Keys []key `json:"keys"`
		}
		json.Unmarshal(out, &v)
		return v.Keys
	}

	if code, _ := create(aliceTok, "  "); code != 400 {
		t.Errorf("un nom vide doit être refusé : %d", code)
	}
	code, k := create(aliceTok, "  script   du soir ")
	if code != 201 || !strings.HasPrefix(k.Key, APIKeyPrefix) || len(k.Key) != 47 || k.Name != "script du soir" {
		t.Fatalf("création : %d %+v", code, k)
	}
	var stored string
	if err := conn.QueryRow(`SELECT key_digest FROM user_api_keys WHERE user_id = $1`, alice).Scan(&stored); err != nil || stored != auth.Digest(k.Key) {
		t.Fatalf("la base ne doit garder que l'empreinte : %q %v", stored, err)
	}
	if l := list(aliceTok); len(l) != 1 || l[0].LastUsedAt != nil {
		t.Fatalf("liste avant usage : %+v", l)
	}
	if l := list(bobTok); len(l) != 0 {
		t.Errorf("les clés d'Alice ne sont pas à Bob : %+v", l)
	}

	mon, dom := "/api/monitors/"+m.ID.String(), "/api/domains/"+m.DomainID.String()
	reads := []string{"/api/domains", dom, mon, mon + "/stats?range=yesterday&tz=Europe/Paris", mon + "/export?range=yesterday&tz=Europe/Paris&format=csv"}
	for _, p := range reads {
		if code, out := call(userKeyHeader, k.Key, "GET", p, nil); code != 200 {
			t.Errorf("la clé doit lire %s : %d %s", p, code, out)
		}
	}
	if l := list(aliceTok); l[0].LastUsedAt == nil {
		t.Error("la dernière utilisation doit être notée")
	}
	// Ni écriture, ni compte, ni espaces, ni réglages, ni maintenances.
	for _, c := range [][2]string{{"PATCH", mon}, {"DELETE", mon}, {"POST", mon + "/poll"}, {"PATCH", dom}, {"POST", "/api/monitors"},
		{"GET", "/api/auth/keys"}, {"POST", "/api/auth/keys"}, {"GET", "/api/auth/account"}, {"GET", "/api/auth/me"}, {"GET", "/api/spaces"},
		{"GET", mon + "/settings"}, {"GET", mon + "/maintenance"}, {"GET", "/api/users"}, {"GET", "/api/settings/mail"}} {
		if code, out := call(userKeyHeader, k.Key, c[0], c[1], nil); code != 403 {
			t.Errorf("%s %s doit être refusé à une clé : %d %s", c[0], c[1], code, out)
		}
	}
	// Le périmètre est celui du compte : Bob ne lit pas le domaine privé d'Alice, l'administrateur si, mais toujours sans écrire.
	_, bobKey := create(bobTok, "bob")
	for _, p := range []string{dom, mon, mon + "/export"} {
		if code, _ := call(userKeyHeader, bobKey.Key, "GET", p, nil); code != 404 {
			t.Errorf("la clé de Bob ne doit pas voir %s : %d", p, code)
		}
	}
	if _, out := call(userKeyHeader, bobKey.Key, "GET", "/api/domains", nil); strings.Contains(string(out), "test-cle-alice") {
		t.Errorf("le domaine d'Alice ne doit pas être dans la liste de Bob : %s", out)
	}
	// La clé d'un administrateur lit le site, pas le domaine privé d'un espace dont il n'est pas membre.
	_, rootKey := create(rootTok, "root")
	for _, p := range []string{dom, mon, mon + "/export"} {
		if code, _ := call(userKeyHeader, rootKey.Key, "GET", p, nil); code != 404 {
			t.Errorf("la clé d'un administrateur ne doit pas voir %s : %d", p, code)
		}
	}
	home := &model.Monitor{Name: "site", URL: "https://test-cle-site.example/", Enabled: true, FailureThreshold: 3}
	if err := store.CreateMonitor(ctx, home); err != nil {
		t.Fatal(err)
	}
	site := "/api/monitors/" + home.ID.String()
	for _, p := range []string{"/api/domains", "/api/domains/" + home.DomainID.String(), site, site + "/export?range=yesterday&tz=Europe/Paris&format=csv"} {
		if code, out := call(userKeyHeader, rootKey.Key, "GET", p, nil); code != 200 {
			t.Errorf("la clé d'un administrateur lit le site : %s %d %s", p, code, out)
		}
	}
	for _, c := range [][2]string{{"DELETE", site}, {"GET", "/api/users"}, {"GET", "/api/settings/mail"}} {
		if code, _ := call(userKeyHeader, rootKey.Key, c[0], c[1], nil); code != 403 {
			t.Errorf("la clé d'un administrateur reste en lecture seule : %s %s %d", c[0], c[1], code)
		}
	}
	// Une clé inconnue est refusée, même accompagnée d'une session valide.
	if code, _ := call(userKeyHeader, APIKeyPrefix+"inconnue", "GET", "/api/domains", nil); code != 401 {
		t.Errorf("clé inconnue : %d", code)
	}

	// Le plafond, puis la révocation : par son propriétaire seulement, et immédiate.
	for i := len(list(aliceTok)); i < db.APIKeysMax; i++ {
		if code, _ := create(aliceTok, "autre"); code != 201 {
			t.Fatalf("création %d : %d", i, code)
		}
	}
	if code, _ := create(aliceTok, "de trop"); code != 400 {
		t.Errorf("au-delà du plafond : %d", code)
	}
	if code, _ := call(userTokenHeader, bobTok, "DELETE", "/api/auth/keys/"+k.ID, nil); code != 404 {
		t.Errorf("Bob ne révoque pas la clé d'Alice : %d", code)
	}
	if code, _ := call(userTokenHeader, aliceTok, "DELETE", "/api/auth/keys/"+k.ID, nil); code != 204 {
		t.Fatalf("révocation : %d", code)
	}
	if code, _ := call(userKeyHeader, k.Key, "GET", "/api/domains", nil); code != 401 {
		t.Errorf("une clé révoquée ne lit plus rien : %d", code)
	}
	if err := store.DeleteAccount(ctx, alice); err != nil {
		t.Fatal(err)
	}
	var left int
	conn.QueryRow(`SELECT count(*) FROM user_api_keys WHERE user_id = $1`, alice).Scan(&left)
	if left != 0 {
		t.Errorf("les clés partent avec le compte : %d", left)
	}
}
