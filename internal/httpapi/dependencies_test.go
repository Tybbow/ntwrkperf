package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Recette du lot B : Boutique → API → Authentification, Paiement sans relation. Authentification en échec. Les dépendances
// signalent un impact potentiel (direct pour l'API, indirect pour la Boutique) sans changer aucun état, aucun incident.
// Refusés : un groupe qui dépend de lui-même, un doublon, une boucle (avec son chemin), un groupe inconnu. Un groupe
// supprimé emporte ses dépendances ; la couche coupée ne rend plus rien.
func TestDependenciesAPI(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-dep %'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-dep-%.example'`)
		conn.Exec(`DELETE FROM app_settings WHERE key = 'map_dependencies'`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	ids := map[string]model.ID{}
	for name, ok := range map[string]bool{"auth": false, "api": true, "boutique": true, "paiement": true} {
		m := &model.Monitor{Name: name, URL: "https://test-dep-" + name + ".example/", Enabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		c := model.Check{MonitorID: m.ID, CheckedAt: time.Now(), Success: ok, StatusCode: 200, TotalMs: 40}
		if !ok {
			c.StatusCode, c.Error = 503, "statut 503"
		}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
		g, err := store.CreateGroup(ctx, "test-dep "+name, nil)
		if err != nil {
			t.Fatal(err)
		}
		store.SetGroupDomains(ctx, g.ID, []model.ID{m.DomainID})
		ids[name] = g.ID
	}

	s := New(store, "k", "", mail.Config{})
	call := func(method, path, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	add := func(a, b string, extra string) (int, []byte) {
		return call("POST", "/api/groups/dependencies", `{"group_id":"`+ids[a].String()+`","depends_on":"`+ids[b].String()+`"`+extra+`}`)
	}
	statuses := func() string { // l'état de chaque groupe de l'essai, tel que la liste le montre
		_, raw := call("GET", "/api/groups/overview", "")
		var list []struct{ Name, Status string }
		json.Unmarshal(raw, &list)
		var b strings.Builder
		for _, g := range list {
			if strings.HasPrefix(g.Name, "test-dep ") {
				b.WriteString(g.Name + "=" + g.Status + " ")
			}
		}
		return b.String()
	}
	var incidents0 int
	conn.QueryRow(`SELECT count(*) FROM group_incidents`).Scan(&incidents0)
	before := statuses()

	// Aucune dépendance : la couche est proposée, vide.
	if code, raw := call("GET", "/api/groups/dependencies", ""); code != 200 || !strings.Contains(string(raw), `"enabled":true`) {
		t.Fatalf("lecture : %d %s", code, raw)
	}
	var d struct {
		ID       string `json:"id"`
		Required bool   `json:"required"`
		Label    string `json:"label"`
	}
	code, raw := add("api", "auth", `,"label":"jetons"`)
	if json.Unmarshal(raw, &d); code != 201 || !d.Required || d.Label != "jetons" {
		t.Fatalf("API → Authentification : %d %s", code, raw)
	}
	if code, raw = add("boutique", "api", `,"required":false`); code != 201 {
		t.Fatalf("Boutique → API : %d %s", code, raw)
	}
	if code, raw = add("api", "auth", ""); code != 400 || !strings.Contains(string(raw), "déjà") {
		t.Fatalf("doublon : %d %s", code, raw)
	}
	if code, raw = add("api", "api", ""); code != 400 || !strings.Contains(string(raw), "lui-même") {
		t.Fatalf("auto-référence : %d %s", code, raw)
	}
	if code, raw = add("auth", "boutique", ""); code != 400 || !strings.Contains(string(raw), "test-dep auth → test-dep boutique → test-dep api → test-dep auth") {
		t.Fatalf("boucle refusée avec son chemin : %d %s", code, raw)
	}
	if code, raw = call("POST", "/api/groups/dependencies", `{"group_id":"`+ids["api"].String()+`","depends_on":"`+model.ID(999999999).String()+`"}`); code != 400 {
		t.Fatalf("groupe inconnu : %d %s", code, raw)
	}
	if code, raw = call("POST", "/api/groups/dependencies", `{"group_id":"`+ids["api"].String()+`","depends_on":"`+ids["paiement"].String()+`","label":"`+strings.Repeat("x", 121)+`"}`); code != 400 {
		t.Fatalf("libellé trop long : %d %s", code, raw)
	}

	// Les impacts : l'API directement (indispensable), la Boutique indirectement (chemin facultatif), le Paiement jamais.
	var view struct {
		Enabled bool `json:"enabled"`
		Edges   []struct {
			ID string `json:"id"`
		} `json:"edges"`
		Impacts []struct {
			Group    string   `json:"group_id"`
			Target   string   `json:"target_id"`
			Status   string   `json:"target_status"`
			Path     []string `json:"path"`
			Required bool     `json:"required"`
		} `json:"impacts"`
	}
	_, raw = call("GET", "/api/groups/dependencies", "")
	json.Unmarshal(raw, &view)
	got := map[string]string{}
	for _, i := range view.Impacts {
		got[i.Group] = strings.Join(i.Path, ">") + " " + i.Status
		if i.Group == ids["boutique"].String() && i.Required {
			t.Errorf("le chemin de la Boutique passe par une dépendance facultative : %+v", i)
		}
	}
	want := map[string]string{
		ids["api"].String():      ids["api"].String() + ">" + ids["auth"].String() + " down",
		ids["boutique"].String(): ids["boutique"].String() + ">" + ids["api"].String() + ">" + ids["auth"].String() + " down",
	}
	if len(view.Edges) < 2 || len(got) != len(want) || got[ids["api"].String()] != want[ids["api"].String()] || got[ids["boutique"].String()] != want[ids["boutique"].String()] {
		t.Fatalf("impacts : %s", raw)
	}

	// Rien n'a changé : ni les états mesurés, ni les incidents de groupe.
	var incidents1 int
	conn.QueryRow(`SELECT count(*) FROM group_incidents`).Scan(&incidents1)
	if after := statuses(); after != before || incidents1 != incidents0 {
		t.Fatalf("les dépendances ont changé un état ou un incident : %q → %q, incidents %d → %d", before, after, incidents0, incidents1)
	}

	// Modifier, supprimer une relation : l'impact indirect disparaît avec elle.
	if code, raw = call("PATCH", "/api/groups/dependencies/"+d.ID, `{"required":false,"label":"sessions"}`); code != 200 || !strings.Contains(string(raw), `"label":"sessions"`) {
		t.Fatalf("modification : %d %s", code, raw)
	}
	if code, _ = call("PATCH", "/api/groups/dependencies/"+d.ID, `{}`); code != 400 {
		t.Fatalf("modification vide : %d", code)
	}
	if code, _ = call("DELETE", "/api/groups/dependencies/"+d.ID, ""); code != 204 {
		t.Fatalf("suppression : %d", code)
	}
	if code, _ = call("DELETE", "/api/groups/dependencies/"+d.ID, ""); code != 404 {
		t.Fatalf("suppression répétée : %d", code)
	}
	_, raw = call("GET", "/api/groups/dependencies", "")
	if json.Unmarshal(raw, &view); len(view.Impacts) != 0 {
		t.Fatalf("après suppression : %s", raw)
	}

	// Un groupe supprimé emporte ses dépendances.
	call("DELETE", "/api/groups/"+ids["boutique"].String(), "")
	var left int
	conn.QueryRow(`SELECT count(*) FROM group_dependencies WHERE group_id = $1 OR depends_on = $1`, ids["boutique"]).Scan(&left)
	if left != 0 {
		t.Fatalf("dépendances orphelines : %d", left)
	}

	// La couche coupée : plus rien n'est rendu, les dépendances restent déclarées.
	add("api", "paiement", "")
	if code, raw = call("PUT", "/api/settings/site", `{"dependencies":false}`); code != 200 || !strings.Contains(string(raw), `"dependencies":false`) {
		t.Fatalf("couper la couche : %d %s", code, raw)
	}
	if _, raw = call("GET", "/api/groups/dependencies", ""); !strings.Contains(string(raw), `"enabled":false,"edges":[],"impacts":[]`) {
		t.Fatalf("couche coupée : %s", raw)
	}
	call("PUT", "/api/settings/site", `{"dependencies":true}`)
	if _, raw = call("GET", "/api/groups/dependencies", ""); !strings.Contains(string(raw), ids["paiement"].String()) {
		t.Fatalf("couche rétablie : %s", raw)
	}
}
