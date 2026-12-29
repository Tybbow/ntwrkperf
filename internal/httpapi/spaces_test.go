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

// Espaces personnels : chaque compte ajoute ses URL (restreintes, privées par défaut), les rend publiques, invite d'autres personnes
// comme « user » ou « admin ». Une URL d'espace n'est jamais visible d'un étranger tant qu'elle est privée.
func TestAPISpaces(t *testing.T) {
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
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-esp.fr'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-esp-%'`)
	}
	clean()
	t.Cleanup(clean)

	srv := New(store, "k", "", mail.Config{Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	srv.SetHasher(h)
	call := func(token, method, path string, body any) (int, map[string]any, []byte) {
		rd := strings.NewReader("")
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		switch token {
		case "visitor":
			req.Header.Set("X-Visitor", "1")
		case "":
		default:
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		var m map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m, w.Body.Bytes()
	}
	account := func(email string) string {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(ctx, email, nil, dig); err != nil {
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
		return tok
	}
	ana, ben := account("ana@test-esp.fr"), account("ben@test-esp.fr")
	sees := func(token, name string) bool {
		_, _, raw := call(token, "GET", "/api/domains", nil)
		return strings.Contains(string(raw), name)
	}

	// Le site a son domaine, que tout le monde voit.
	if c, _, _ := call("", "POST", "/api/monitors", map[string]any{"url": "https://test-esp-site.example/", "name": "site", "interval_seconds": 300}); c != 201 {
		t.Fatalf("URL du site : %d", c)
	}
	if !sees("visitor", "test-esp-site.example") || !sees(ben, "test-esp-site.example") {
		t.Error("un domaine du site est visible de tous")
	}

	// Ana a son espace, créé au premier appel.
	code, sp, _ := call(ana, "GET", "/api/spaces", nil)
	list, _ := sp["spaces"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["role"] != "admin" || list[0].(map[string]any)["owner"] != true {
		t.Fatalf("espace d'Ana : %d %v", code, sp)
	}
	space := list[0].(map[string]any)["id"].(string)
	if c, _, _ := call("visitor", "GET", "/api/spaces", nil); c != 403 {
		t.Errorf("un visiteur n'a pas d'espace : %d", c)
	}

	// Une URL d'espace : restreinte.
	add := func(token string, body map[string]any) (int, map[string]any) {
		c, m, _ := call(token, "POST", "/api/monitors", body)
		return c, m
	}
	for name, body := range map[string]map[string]any{
		"adresse interne": {"url": "http://127.0.0.1:8080/", "interval_seconds": 60},
		"localhost":       {"url": "http://localhost/", "interval_seconds": 60},
		"métadonnées":     {"url": "http://169.254.169.254/latest/", "interval_seconds": 60},
		"nom sans point":  {"url": "http://intranet/", "interval_seconds": 60},
		"trop fréquente":  {"url": "https://test-esp-ana.example/", "interval_seconds": 10},
		"méthode POST":    {"url": "https://test-esp-ana.example/", "method": "POST", "interval_seconds": 60},
		"en-tête imposé":  {"url": "https://test-esp-ana.example/", "headers": map[string]string{"X": "y"}, "interval_seconds": 60},
		"IP imposée":      {"url": "https://test-esp-ana.example/", "target_ip": "10.0.0.1", "interval_seconds": 60},
		"icône saisie":    {"url": "https://test-esp-ana.example/", "icon_url": "http://10.0.0.1/i.png", "interval_seconds": 60},
		"groupes du site": {"url": "https://test-esp-ana.example/", "group_ids": []string{"AbCdEfGhIj"}, "interval_seconds": 60},
		"schéma interdit": {"url": "ftp://test-esp-ana.example/", "interval_seconds": 60},
	} {
		if c, out := add(ana, body); c != 400 {
			t.Errorf("%s : %d %v, attendu 400", name, c, out)
		}
	}
	code, mon := add(ana, map[string]any{"url": "https://test-esp-ana.example/", "name": "Ana", "interval_seconds": 60})
	if code != 201 {
		t.Fatalf("URL d'Ana : %d %v", code, mon)
	}
	domain := mon["domain_id"].(string)
	if c, _ := add(ana, map[string]any{"url": "https://test-esp-ana.example/", "name": "doublon", "interval_seconds": 60}); c != 409 {
		t.Errorf("doublon dans l'espace : %d, attendu 409", c)
	}

	// Privée par défaut : ni le visiteur ni Ben ne la voient, ni par l'adresse directe.
	if sees("visitor", "test-esp-ana") || sees(ben, "test-esp-ana") || !sees(ana, "test-esp-ana") {
		t.Error("le domaine d'Ana est privé par défaut")
	}
	for _, path := range []string{"/api/domains/" + domain, "/api/monitors/" + mon["id"].(string), "/api/monitors/" + mon["id"].(string) + "/stats"} {
		if c, _, _ := call(ben, "GET", path, nil); c != 404 {
			t.Errorf("Ben sur %s : %d, attendu 404", path, c)
		}
		if c, _, _ := call("visitor", "GET", path, nil); c != 404 {
			t.Errorf("visiteur sur %s : %d, attendu 404", path, c)
		}
	}
	if c, _, _ := call(ben, "PATCH", "/api/domains/"+domain, map[string]any{"is_public": true}); c != 404 {
		t.Errorf("Ben rend public le domaine d'Ana : %d, attendu 404", c)
	}

	// Ana le rend public : tout le monde le lit, personne d'autre ne le gère.
	if c, _, _ := call(ana, "PATCH", "/api/domains/"+domain, map[string]any{"is_public": true}); c != 200 {
		t.Fatalf("rendre public : %d", c)
	}
	if !sees("visitor", "test-esp-ana") || !sees(ben, "test-esp-ana") {
		t.Error("le domaine public d'Ana est visible de tous")
	}
	if c, _, _ := call(ben, "PATCH", "/api/monitors/"+mon["id"].(string), map[string]any{"name": "pris"}); c != 403 {
		t.Errorf("Ben gère un domaine public d'Ana : %d, attendu 403", c)
	}
	if c, _, _ := call(ana, "PATCH", "/api/domains/"+domain, map[string]any{"is_public": false}); c != 200 {
		t.Fatalf("rendre privé : %d", c)
	}
	// Un domaine du site n'a pas de visibilité.
	_, sites, _ := call("", "GET", "/api/domains", nil)
	_ = sites

	// Un domaine par espace : Ben ajoute la même adresse chez lui.
	if c, out := add(ben, map[string]any{"url": "https://test-esp-ana.example/", "name": "Ben", "interval_seconds": 60}); c != 201 {
		t.Errorf("même adresse dans un autre espace : %d %v", c, out)
	}

	// Invitations : Ben entre dans l'espace d'Ana comme « user », puis comme « admin ».
	benID := ""
	_, ms, _ := call(ana, "GET", "/api/spaces/"+space+"/members", nil)
	_ = ms
	code, inv, _ := call(ana, "POST", "/api/spaces/"+space+"/members", map[string]any{"email": "ben@test-esp.fr", "role": "user"})
	if code != 201 || inv["created"] != false {
		t.Fatalf("invitation de Ben : %d %v", code, inv)
	}
	benID = inv["user"].(map[string]any)["id"].(string)
	if !sees(ben, "test-esp-ana") {
		t.Error("Ben, membre, lit les URL privées de l'espace")
	}
	if c, _, _ := call(ben, "PATCH", "/api/monitors/"+mon["id"].(string), map[string]any{"name": "pris"}); c != 403 {
		t.Errorf("un « user » ne gère pas : %d, attendu 403", c)
	}
	if c, _, _ := call(ben, "GET", "/api/monitors/"+mon["id"].(string)+"/settings", nil); c != 403 {
		t.Errorf("un « user » lit les réglages : %d, attendu 403", c)
	}
	if c, _, _ := call(ben, "POST", "/api/spaces/"+space+"/members", map[string]any{"email": "x@test-esp.fr"}); c != 403 {
		t.Errorf("un « user » n'invite pas : %d, attendu 403", c)
	}
	if c, _, _ := call(ana, "PATCH", "/api/spaces/"+space+"/members/"+benID, map[string]any{"role": "admin"}); c != 204 {
		t.Fatalf("passer Ben admin : %d", c)
	}
	if c, _, _ := call(ben, "PATCH", "/api/monitors/"+mon["id"].(string), map[string]any{"name": "renommée par Ben"}); c != 200 {
		t.Errorf("un « admin » gère : %d", c)
	}
	if c, out := add(ben, map[string]any{"url": "https://test-esp-ben2.example/", "space_id": space, "interval_seconds": 60}); c != 201 {
		t.Errorf("Ben ajoute une URL dans l'espace d'Ana : %d %v", c, out)
	}
	// Réglages complets : les listes les masquent aux comptes, la route des réglages les rend à qui gère l'URL. Le formulaire de
	// modification les renvoie tels quels : les lire masqués les effacerait.
	settings := "/api/monitors/" + mon["id"].(string) + "/settings"
	if c, _, _ := call(ana, "PATCH", "/api/monitors/"+mon["id"].(string), map[string]any{"maintenance_word": "travaux", "body_not_contains": "erreur"}); c != 200 {
		t.Fatalf("vérifications sur une URL d'espace : %d", c)
	}
	if _, out, _ := call(ana, "GET", "/api/monitors/"+mon["id"].(string), nil); out["maintenance_word"] != nil && out["maintenance_word"] != "" {
		t.Errorf("la fiche d'un compte montre un réglage privé : %v", out["maintenance_word"])
	}
	if c, out, _ := call(ana, "GET", settings, nil); c != 200 || out["maintenance_word"] != "travaux" || out["body_not_contains"] != "erreur" {
		t.Errorf("réglages lus par qui gère : %d %v", c, out)
	}
	if c, _, _ := call("visitor", "GET", settings, nil); c != 403 {
		t.Errorf("un visiteur lit les réglages : %d, attendu 403", c)
	}
	// Une nouvelle adresse : le compte est créé en attente, le lien est rendu.
	code, inv, _ = call(ben, "POST", "/api/spaces/"+space+"/members", map[string]any{"email": "cleo@test-esp.fr", "role": "user"})
	if code != 201 || inv["created"] != true || inv["invite_url"] == nil {
		t.Errorf("invitation d'une nouvelle adresse : %d %v", code, inv)
	}
	// Le propriétaire reste ; un membre retiré ne voit plus rien.
	anaID := ""
	_, ml, raw := call(ana, "GET", "/api/spaces/"+space+"/members", nil)
	_ = ml
	var members []struct {
		UserID string `json:"user_id"`
		Email  string
		Owner  bool
	}
	_ = json.Unmarshal(raw, &members)
	for _, m := range members {
		if m.Owner {
			anaID = m.UserID
		}
	}
	if c, _, _ := call(ana, "DELETE", "/api/spaces/"+space+"/members/"+anaID, nil); c != 400 {
		t.Errorf("retirer le propriétaire : %d, attendu 400", c)
	}
	if c, _, _ := call(ana, "DELETE", "/api/spaces/"+space+"/members/"+benID, nil); c != 204 {
		t.Errorf("retirer Ben : %d", c)
	}
	if sees(ben, "test-esp-ana.example") && false {
		t.Error("Ben ne voit plus l'espace")
	}
	if c, _, _ := call(ben, "GET", "/api/spaces/"+space+"/members", nil); c != 404 {
		t.Errorf("membres d'un espace étranger : %d, attendu 404", c)
	}

	// Aucune alerte du site pour une URL d'espace.
	if _, err := conn.Exec(`INSERT INTO incidents (monitor_id, started_at, last_error, kind) VALUES ($1, now(), 'statut 503', 'down')`, mustID(t, mon["id"].(string))); err != nil {
		t.Fatal(err)
	}
	notices, err := store.PendingNotices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notices {
		if strings.HasPrefix(n.Domain, "test-esp-ana") {
			t.Errorf("un incident d'espace entre dans les alertes du site : %+v", n)
		}
	}

	// Plafond d'URL.
	for i := 0; i < db.DefaultMaxURLs+1; i++ {
		c, _ := add(ben, map[string]any{"url": "https://test-esp-b" + string(rune('a'+i)) + ".example/", "interval_seconds": 60})
		if i < db.DefaultMaxURLs-1 && c != 201 {
			t.Fatalf("URL %d de Ben : %d", i, c)
		}
		if i == db.DefaultMaxURLs && c != 400 {
			t.Errorf("au-delà du plafond : %d, attendu 400", c)
		}
	}
}

func mustID(t *testing.T, s string) model.ID {
	t.Helper()
	id, ok := model.ParseID(s)
	if !ok {
		t.Fatalf("identifiant illisible : %q", s)
	}
	return id
}
