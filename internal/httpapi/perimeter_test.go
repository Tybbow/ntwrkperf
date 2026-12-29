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

// Deux équipes, chacune son groupe de domaines : l'équipe A ne voit rien de l'équipe B en mode privé, ni dans les listes, ni par l'adresse
// directe. Un compte gère seulement les domaines que son groupe ouvre en « manage ».
func TestAPIPerimeter(t *testing.T) {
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
		store.SetPrivate(context.Background(), false) // t.Context() est déjà annulé quand le nettoyage s'exécute
		conn.Exec(`DELETE FROM users WHERE email LIKE '%@test-peri.fr'`)
		conn.Exec(`DELETE FROM user_groups WHERE name LIKE 'test-peri%'`)
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-peri%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-peri-%'`)
	}
	clean()
	t.Cleanup(clean)

	mk := func(url string) *model.Monitor {
		m := &model.Monitor{Name: "m " + url, URL: url, Enabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(`INSERT INTO incidents (monitor_id, started_at, last_error, kind) VALUES ($1, now(), 'statut 503', 'down')`, m.ID); err != nil {
			t.Fatal(err)
		}
		return m
	}
	mA, mB, mU := mk("https://test-peri-a.example/"), mk("https://test-peri-b.example/"), mk("https://test-peri-u.example/")
	gA, _ := store.CreateGroup(ctx, "test-peri A", nil)
	gB, _ := store.CreateGroup(ctx, "test-peri B", nil)
	store.SetGroupDomains(ctx, gA.ID, []model.ID{mA.DomainID})
	store.SetGroupDomains(ctx, gB.ID, []model.ID{mB.DomainID})

	srv := New(store, "k", "", mail.Config{Location: time.UTC})
	h, _ := auth.NewHasher("un-poivre-assez-long-1234")
	srv.SetHasher(h)
	call := func(token, method, path string, body any) (int, []byte) {
		rd := strings.NewReader("")
		if body != nil {
			b, _ := json.Marshal(body)
			rd = strings.NewReader(string(b))
		}
		req := httptest.NewRequest(method, path, rd)
		req.Header.Set("X-API-Key", "k")
		if token != "" {
			req.Header.Set("X-User-Token", token)
		}
		w := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}

	// Groupes d'utilisateurs : A gère le groupe A, B lit le groupe B. Un niveau ou un groupe inconnu est refusé.
	ugA, err := store.SaveUserGroup(ctx, 0, "test-peri équipe A", "", []model.GroupAccess{{GroupID: gA.ID, Level: "manage"}})
	if err != nil {
		t.Fatal(err)
	}
	ugB, err := store.SaveUserGroup(ctx, 0, "test-peri équipe B", "", []model.GroupAccess{{GroupID: gB.ID, Level: "read"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveUserGroup(ctx, 0, "test-peri X", "", []model.GroupAccess{{GroupID: gA.ID, Level: "root"}}); err == nil {
		t.Error("un niveau inconnu doit être refusé")
	}
	if _, err := store.SaveUserGroup(ctx, 0, "test-peri Y", "", []model.GroupAccess{{GroupID: 999999999, Level: "read"}}); err == nil {
		t.Error("un groupe de domaines inconnu doit être refusé")
	}
	if code, out := call("", "GET", "/api/user-groups", nil); code != 200 || !strings.Contains(string(out), `"level":"manage"`) {
		t.Fatalf("liste des groupes d'utilisateurs : %d %s", code, out)
	}

	groups, _ := store.ListUserGroups(ctx)
	var adminGroup model.ID
	for _, g := range groups {
		if g.Admin {
			adminGroup = g.ID
		}
	}
	account := func(email string, group model.ID) string {
		plain, dig, _ := auth.Token()
		if _, err := store.CreateUser(ctx, email, []model.ID{group}, dig); err != nil {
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
	alice, bob, carol := account("alice@test-peri.fr", ugA), account("bob@test-peri.fr", ugB), account("carol@test-peri.fr", adminGroup)

	names := func(raw []byte) []string {
		var list []struct{ Name string }
		_ = json.Unmarshal(raw, &list)
		var out []string
		for _, d := range list {
			if strings.HasPrefix(d.Name, "test-peri-") {
				out = append(out, d.Name)
			}
		}
		return out
	}
	dA, dB, dU := "test-peri-a.example", "test-peri-b.example", "test-peri-u.example"

	// Mode interne : tout le monde lit tout, mais un compte ne gère que ce que son groupe ouvre.
	_, raw := call(alice, "GET", "/api/domains", nil)
	if n := names(raw); len(n) != 3 {
		t.Errorf("mode interne : un compte lit tout, %v", n)
	}
	if c, _ := call(alice, "PATCH", "/api/monitors/"+mA.ID.String(), map[string]any{"name": "renommée"}); c != 200 {
		t.Errorf("Alice gère le domaine A : %d", c)
	}
	if c, _ := call(alice, "PATCH", "/api/monitors/"+mB.ID.String(), map[string]any{"name": "volée"}); c != 403 {
		t.Errorf("Alice ne gère pas le domaine B : %d, attendu 403", c)
	}
	// Maintenances : lecture comprise, réservées à qui gère l'URL.
	preview := map[string]any{"name": "x", "timezone": "Europe/Paris", "rule": map[string]any{"kind": "once", "duration_minutes": 30}, "immediate": true}
	if c, _ := call(alice, "GET", "/api/monitors/"+mA.ID.String()+"/maintenance", nil); c != 200 {
		t.Errorf("Alice lit les maintenances de son URL : %d", c)
	}
	for who, tok := range map[string]string{"Alice (autre équipe)": alice, "Bob (lecture seule)": bob} {
		if c, _ := call(tok, "GET", "/api/monitors/"+mB.ID.String()+"/maintenance", nil); c != 403 {
			t.Errorf("%s lit les maintenances de B : %d, attendu 403", who, c)
		}
		for _, path := range []string{"/maintenance", "/maintenance/preview"} {
			if c, _ := call(tok, "POST", "/api/monitors/"+mB.ID.String()+path, preview); c != 403 {
				t.Errorf("%s sur POST %s de B : %d, attendu 403", who, path, c)
			}
		}
	}
	if c, _ := call(bob, "PATCH", "/api/monitors/"+mB.ID.String(), map[string]any{"name": "volée"}); c != 403 {
		t.Errorf("Bob lit le domaine B sans le gérer : %d, attendu 403", c)
	}
	for _, path := range []string{"/api/users", "/api/subscribers", "/api/groups/alerts", "/api/settings/mail", "/api/credentials", "/api/channels", "/api/admin/system"} {
		if c, _ := call(alice, "GET", path, nil); c != 403 {
			t.Errorf("%s par un compte ordinaire : %d, attendu 403", path, c)
		}
	}
	// Un compte teste une URL avec les restrictions d'un espace : ni adresse interne, ni POST, ni en-tête.
	for _, in := range []map[string]any{
		{"url": "http://127.0.0.1:1/"},
		{"url": "https://example.com/", "method": "POST"},
		{"url": "https://example.com/", "headers": map[string]string{"X-A": "b"}},
		{"url": "https://example.com/", "target_ip": "192.0.2.1"},
	} {
		if c, out := call(alice, "POST", "/api/probe", in); c != 400 {
			t.Errorf("POST /api/probe %v par un compte ordinaire : %d %s, attendu 400", in, c, out)
		}
	}
	// Les réglages complets d'une URL du site restent à l'administration, même pour un compte qui la gère.
	if c, _ := call(alice, "GET", "/api/monitors/"+mA.ID.String()+"/settings", nil); c != 403 {
		t.Errorf("Alice lit les réglages d'une URL du site : %d, attendu 403", c)
	}
	if c, _ := call(carol, "GET", "/api/users", nil); c != 200 {
		t.Errorf("un administrateur lit les comptes : %d", c)
	}

	// Mode privé.
	if err := store.SetPrivate(ctx, true); err != nil {
		t.Fatal(err)
	}
	srv.resetMode()
	one := func(who, token string, want string, others ...string) {
		t.Helper()
		_, raw := call(token, "GET", "/api/domains", nil)
		got := names(raw)
		if len(got) != 1 || got[0] != want {
			t.Errorf("%s voit %v, attendu seulement %s", who, got, want)
		}
		for _, o := range others {
			if strings.Contains(string(raw), o) {
				t.Errorf("%s voit %s", who, o)
			}
		}
	}
	one("Alice", alice, dA, dB, dU)
	one("Bob", bob, dB, dA, dU)
	for _, tok := range []string{carol, ""} {
		if _, raw := call(tok, "GET", "/api/domains", nil); len(names(raw)) != 3 {
			t.Errorf("un administrateur et un script voient tout : %v", names(raw))
		}
	}
	_ = dU

	// Adresses directes : une URL ou un domaine d'une autre équipe est introuvable, sur toutes les routes.
	for _, path := range []string{
		"/api/domains/" + mB.DomainID.String(), "/api/domains/" + mB.DomainID.String() + "/series", "/api/domains/" + mB.DomainID.String() + "/stats", "/api/domains/" + mB.DomainID.String() + "/icon",
		"/api/monitors/" + mB.ID.String(), "/api/monitors/" + mB.ID.String() + "/checks", "/api/monitors/" + mB.ID.String() + "/stats",
		"/api/monitors/" + mB.ID.String() + "/series", "/api/monitors/" + mB.ID.String() + "/export", "/api/monitors/" + mB.ID.String() + "/errors",
		"/api/monitors/" + mB.ID.String() + "/codes", "/api/monitors/" + mB.ID.String() + "/alert",
		"/api/domains/" + mU.DomainID.String(), "/api/monitors/" + mU.ID.String(),
	} {
		if c, _ := call(alice, "GET", path, nil); c != 404 {
			t.Errorf("Alice sur %s : %d, attendu 404", path, c)
		}
	}
	for _, path := range []string{"/api/domains/" + mA.DomainID.String(), "/api/monitors/" + mA.ID.String(), "/api/monitors/" + mA.ID.String() + "/stats"} {
		if c, _ := call(alice, "GET", path, nil); c != 200 {
			t.Errorf("Alice sur son domaine %s : %d", path, c)
		}
	}
	if c, _ := call(alice, "PATCH", "/api/monitors/"+mB.ID.String(), map[string]any{"name": "volée"}); c != 404 {
		t.Errorf("écrire chez l'autre équipe en mode privé : %d, attendu 404", c)
	}
	if c, _ := call(bob, "PATCH", "/api/monitors/"+mB.ID.String(), map[string]any{"name": "volée"}); c != 403 {
		t.Errorf("Bob lit B sans le gérer : %d, attendu 403", c)
	}

	// Listes : URL, incidents, groupes, vue d'ensemble, séries.
	_, raw = call(alice, "GET", "/api/monitors", nil)
	if strings.Contains(string(raw), "test-peri-b") || strings.Contains(string(raw), "test-peri-u") || !strings.Contains(string(raw), "test-peri-a") {
		t.Errorf("liste des URL d'Alice : %s", raw)
	}
	for _, path := range []string{"/api/domains/stats?range=7d", "/api/domains/stats?range=7d&fields=counts"} { // identifiants seulement
		_, raw = call(alice, "GET", path, nil)
		if strings.Contains(string(raw), mB.DomainID.String()) || strings.Contains(string(raw), mU.DomainID.String()) || !strings.Contains(string(raw), mA.DomainID.String()) {
			t.Errorf("%s d'Alice : %s", path, raw)
		}
	}
	_, raw = call(alice, "GET", "/api/incidents", nil)
	if strings.Contains(string(raw), "test-peri-b") || strings.Contains(string(raw), "test-peri-u") || !strings.Contains(string(raw), "test-peri-a") {
		t.Errorf("incidents d'Alice : %s", raw)
	}
	_, raw = call(alice, "GET", "/api/groups", nil)
	if strings.Contains(string(raw), "test-peri B") || !strings.Contains(string(raw), "test-peri A") {
		t.Errorf("groupes d'Alice : %s", raw)
	}
	_, raw = call(alice, "GET", "/api/groups/overview", nil)
	// Ni nom ni identifiant hors de son périmètre, explication de l'état comprise (why).
	if strings.Contains(string(raw), "test-peri B") || strings.Contains(string(raw), "test-peri-b") || strings.Contains(string(raw), "test-peri-u") ||
		strings.Contains(string(raw), mB.DomainID.String()) || strings.Contains(string(raw), mU.DomainID.String()) || !strings.Contains(string(raw), `"why"`) {
		t.Errorf("vue des groupes d'Alice : %s", raw)
	}
	// Dépendances : celle de A vers B (hors de son périmètre) n'existe pas pour Alice, et elle ne peut pas en écrire.
	dAB, err := store.CreateDependency(ctx, gA.ID, gB.ID, "", true)
	if err != nil {
		t.Fatal(err)
	}
	_, raw = call(alice, "GET", "/api/groups/dependencies", nil)
	if strings.Contains(string(raw), dAB.ID.String()) || strings.Contains(string(raw), gB.ID.String()) || !strings.Contains(string(raw), `"enabled":true`) {
		t.Errorf("dépendances d'Alice : %s", raw)
	}
	if _, raw = call("", "GET", "/api/groups/dependencies", nil); !strings.Contains(string(raw), dAB.ID.String()) {
		t.Errorf("dépendances sans périmètre : %s", raw)
	}
	if c, _ := call(alice, "POST", "/api/groups/dependencies", map[string]any{"group_id": gA.ID.String(), "depends_on": gB.ID.String()}); c != 403 {
		t.Errorf("Alice ajoute une dépendance : %d, attendu 403", c)
	}
	if c, _ := call(alice, "DELETE", "/api/groups/dependencies/"+dAB.ID.String(), nil); c != 403 {
		t.Errorf("Alice supprime une dépendance : %d, attendu 403", c)
	}
	_, raw = call(alice, "GET", "/api/domains/series?range=24h", nil)
	if strings.Contains(string(raw), mB.DomainID.String()) || strings.Contains(string(raw), mU.DomainID.String()) {
		t.Errorf("séries d'Alice : %s", raw)
	}
	var ov struct{ Domains, Monitors, OpenIncidents int }
	_, raw = call(alice, "GET", "/api/overview", nil)
	_ = json.Unmarshal(raw, &ov)
	if ov.Monitors != 1 {
		t.Errorf("vue d'ensemble d'Alice : %s", raw)
	}
	var all struct{ Domains int }
	_, raw = call("", "GET", "/api/overview", nil)
	_ = json.Unmarshal(raw, &all)
	if all.Domains < 3 {
		t.Errorf("vue d'ensemble complète : %s", raw)
	}
	// Alice compte moins de domaines que l'ensemble.
	var mine struct{ Domains int }
	_ = json.Unmarshal([]byte(strings.TrimSpace(func() string { _, r := call(alice, "GET", "/api/overview", nil); return string(r) }())), &mine)
	if mine.Domains != 1 {
		t.Errorf("Alice compte %d domaines, attendu 1", mine.Domains)
	}
}
