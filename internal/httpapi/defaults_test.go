package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"monitoring/internal/model"
	"monitoring/internal/probe"
)

type defaultsReply struct {
	MaxRedirects int    `json:"max_redirects"`
	Timeout      int    `json:"timeout_seconds"`
	Follow       bool   `json:"follow_redirects"`
	Scope        string `json:"measure_scope"`
	Stored       bool   `json:"stored"`
}

// Le nombre maximal de redirections : sa valeur d'origine, ses bornes, et ce qu'un refus ne change pas.
func TestMaxRedirectsSetting(t *testing.T) {
	x := newScopeAPI(t)
	t.Cleanup(func() { probe.SetMaxRedirects(model.DefaultMaxRedirects) })
	saved := func() string {
		raw, _, err := x.store.Setting(t.Context(), "monitor_defaults")
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var d defaultsReply
	expect := func(what string, limit int, stored bool) {
		t.Helper()
		x.call("GET", "/api/settings/defaults", "", &d)
		if d.MaxRedirects != limit || d.Stored != stored || probe.MaxRedirects() != limit {
			t.Errorf("%s : %+v, limite appliquée %d ; attendu %d, enregistrées %v", what, d, probe.MaxRedirects(), limit, stored)
		}
	}
	x.call("DELETE", "/api/settings/defaults", "", nil)
	expect("rien d'enregistré", 9, false)
	x.call("PUT", "/api/settings/defaults", `{"timeout_seconds":20,"max_redirects":3}`, nil)
	expect("limite enregistrée", 3, true)

	// Hors des bornes : tout est refusé, y compris le délai valide de la même requête.
	before := saved()
	for _, bad := range []string{"0", "-1", "11", "1000", "2.5", `"3"`, "true", "[3]"} {
		code, body := x.raw("PUT", "/api/settings/defaults", `{"timeout_seconds":25,"max_redirects":`+bad+`}`)
		if _, err := strconv.Atoi(bad); code != http.StatusBadRequest || err == nil && !strings.Contains(body, "max_redirects doit être entre 1 et 10") {
			t.Errorf("%s : %d %s, attendu un refus qui donne les bornes", bad, code, body)
		}
		if after := saved(); after != before {
			t.Fatalf("%s : un refus a modifié les valeurs enregistrées\n%s\n%s", bad, before, after)
		}
	}
	expect("après les refus", 3, true)

	// Un programme écrit avant ce réglage ne le connaît pas : il ne le change pas.
	x.call("PUT", "/api/settings/defaults", `{"timeout_seconds":15}`, nil)
	if expect("enregistrement sans la limite", 3, true); d.Timeout != 15 {
		t.Errorf("les autres valeurs sont enregistrées : %+v", d)
	}
	for _, limit := range []int{1, 10} {
		x.call("PUT", "/api/settings/defaults", fmt.Sprintf(`{"max_redirects":%d}`, limit), nil)
		expect("bornes", limit, true)
	}
	x.call("DELETE", "/api/settings/defaults", "", nil)
	expect("valeurs d'origine", 9, false)

	// Des valeurs enregistrées par une version précédente.
	if err := x.store.SetSetting(t.Context(), "monitor_defaults", `{"interval_seconds":60,"timeout_seconds":12,"follow_redirects":true,"failure_threshold":3}`); err != nil {
		t.Fatal(err)
	}
	expect("anciennes valeurs", 9, true)
	x.call("PUT", "/api/settings/defaults", `{"timeout_seconds":12}`, nil)
	expect("anciennes valeurs enregistrées de nouveau", 9, true)
}

// Les valeurs par défaut d'une nouvelle URL ont une seule source. Pour chaque installation : ce que lisent les formulaires (administration
// et « Mes URL »), ce que reçoit une URL créée sans préciser ses réglages, ce qu'applique un test, et ce qu'un choix explicite change.
func TestNewURLDefaults(t *testing.T) {
	x := newAccessWorld(t)
	restore := func() { x.store.ResetMonitorDefaults(context.Background()) }
	t.Cleanup(restore)
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got.Add(1); r.URL.Path == "/" {
			http.Redirect(w, r, "/accueil", http.StatusMovedPermanently)
		}
	}))
	defer srv.Close()
	fields := []string{"interval_seconds", "timeout_seconds", "follow_redirects", "measure_scope", "browser_headers", "alert_enabled", "alert_slow",
		"failure_threshold", "max_dns_ms", "max_connect_ms", "max_tls_ms", "max_ttfb_ms", "max_download_ms", "max_total_ms"}
	pick := func(from map[string]any, but ...string) map[string]any {
		out := map[string]any{}
		for _, f := range fields {
			if !slices.Contains(but, f) {
				out[f] = from[f]
			}
		}
		return out
	}
	n := 0
	add := func(who string, more map[string]any) map[string]any {
		t.Helper()
		n++
		body := map[string]any{"url": fmt.Sprintf("https://test-acces-defauts%d.example/", n)}
		maps.Copy(body, more)
		code, out := x.call(who, "POST", "/api/monitors", body)
		if code != http.StatusCreated {
			t.Fatalf("ajout par %q, %v : %d %v", who, more, code, out)
		}
		if who == "eve" { // un espace a un nombre limité d'URL
			if code, out := x.call(who, "DELETE", "/api/monitors/"+out["id"].(string), nil); code != http.StatusNoContent {
				t.Fatalf("suppression par %q : %d %v", who, code, out)
			}
		}
		return out
	}
	// Une URL qui suit et une qui ne suit pas, créées avant tout le reste : aucun réglage ne les change ensuite.
	restore()
	old := []map[string]any{add("", map[string]any{"follow_redirects": true}), add("", map[string]any{"follow_redirects": false, "expected_status": "301"})}

	for _, tc := range []struct {
		name, saved string // saved : ce que l'administrateur a enregistré ("" : rien)
		follow      bool
		scope       string
		limit       float64
	}{
		{"installation neuve", "", true, "path", 9},
		{"suivi activé", `{"interval_seconds":120,"timeout_seconds":20,"follow_redirects":true,"measure_scope":"final","max_redirects":4,"browser_headers":false,
			"alert_enabled":true,"alert_slow":true,"failure_threshold":5,"max_dns_ms":50,"max_total_ms":900}`, true, "final", 4},
		{"suivi désactivé", `{"interval_seconds":300,"timeout_seconds":10,"follow_redirects":false,"measure_scope":"path","max_redirects":9,"browser_headers":true,
			"alert_enabled":true,"alert_slow":false,"failure_threshold":3}`, false, "path", 9},
		{"suivi désactivé dans une version précédente", `{"interval_seconds":600,"timeout_seconds":15,"follow_redirects":false,"browser_headers":true,
			"alert_enabled":true,"failure_threshold":3}`, false, "path", 9},
	} {
		if tc.saved == "" {
			restore()
		} else if err := x.store.SetSetting(t.Context(), "monitor_defaults", tc.saved); err != nil {
			t.Fatal(err)
		}
		_, page := x.call("chef", "GET", "/api/settings/defaults", nil)
		if page["follow_redirects"] != tc.follow || page["measure_scope"] != tc.scope || page["max_redirects"] != tc.limit || page["stored"] != (tc.saved != "") {
			t.Errorf("%s, valeurs lues par l'administration : %v", tc.name, page)
		}
		if _, mine := x.call("eve", "GET", "/api/spaces", nil); !reflect.DeepEqual(mine["defaults"], any(page)) {
			t.Errorf("%s, « Mes URL » part d'autres valeurs : %v au lieu de %v", tc.name, mine["defaults"], page)
		}
		// Un champ absent de la requête : l'API, donc l'import CSV et les scripts, un administrateur, un compte dans son espace.
		for _, who := range []string{"", "chef", "eve"} {
			if m := add(who, nil); !reflect.DeepEqual(pick(m), pick(page)) {
				t.Errorf("%s, URL ajoutée par %q : %v au lieu de %v", tc.name, who, pick(m), pick(page))
			}
			for _, chosen := range []bool{false, true} { // une valeur explicite l'emporte, et ne change rien d'autre
				m := add(who, map[string]any{"follow_redirects": chosen})
				if m["follow_redirects"] != chosen || !reflect.DeepEqual(pick(m, "follow_redirects"), pick(page, "follow_redirects")) {
					t.Errorf("%s, URL ajoutée par %q avec follow_redirects = %v : %v", tc.name, who, chosen, pick(m))
				}
			}
		}
		// Un test sans enregistrer part des mêmes valeurs.
		for _, try := range []struct {
			more   map[string]any
			follow bool
		}{{nil, tc.follow}, {map[string]any{"follow_redirects": false}, false}, {map[string]any{"follow_redirects": true}, true}} {
			body := map[string]any{"url": srv.URL + "/"}
			maps.Copy(body, try.more)
			got.Store(0)
			code, c := x.call("", "POST", "/api/probe", body)
			requests, scope, status := int32(1), "first_response", 301.0
			if try.follow {
				requests, scope, status = 2, tc.scope, 200
			}
			if code != 200 || got.Load() != requests || c["measure_scope"] != scope || c["status_code"] != status || (c["redirect_ignored"] == true) == try.follow {
				t.Errorf("%s, test avec %v : %d requêtes, %d %v", tc.name, try.more, got.Load(), code, c)
			}
		}
		for i, m := range old {
			if _, now := x.call("", "GET", "/api/monitors/"+m["id"].(string), nil); !reflect.DeepEqual(pick(now), pick(m)) {
				t.Errorf("%s, URL existante %d modifiée : %v au lieu de %v", tc.name, i, pick(now), pick(m))
			}
		}
	}

	// Le délai par défaut peut dépasser ce qu'un test accepte : absent, il est ramené à cette limite. Demandé, il est refusé.
	if code, out := x.call("", "PUT", "/api/settings/defaults", map[string]any{"timeout_seconds": 120}); code != 200 {
		t.Fatal(code, out)
	}
	for _, try := range []struct {
		more map[string]any
		want int
	}{{nil, 200}, {map[string]any{"timeout_seconds": 60}, 200}, {map[string]any{"timeout_seconds": 120}, 400}} {
		body := map[string]any{"url": srv.URL + "/accueil"}
		maps.Copy(body, try.more)
		if code, out := x.call("", "POST", "/api/probe", body); code != try.want {
			t.Errorf("test avec un délai par défaut de 120 s et %v : %d %v", try.more, code, out)
		}
	}
}

// Enregistrer les valeurs par défaut sans parler des redirections ne change pas ce qui est enregistré pour elles : un script écrit quand
// le suivi était désactivé d'origine garde le choix de l'administrateur. Les autres champs absents reprennent leur valeur d'origine.
func TestSavedRedirectChoicesSurviveOtherChanges(t *testing.T) {
	x := newScopeAPI(t)
	t.Cleanup(func() { probe.SetMaxRedirects(model.DefaultMaxRedirects) })
	x.call("DELETE", "/api/settings/defaults", "", nil)
	for _, step := range []struct {
		body string
		want defaultsReply
	}{
		{`{"timeout_seconds":20}`, defaultsReply{9, 20, true, "path", true}}, // rien d'enregistré : les valeurs d'origine
		{`{"follow_redirects":false,"measure_scope":"final","max_redirects":5}`, defaultsReply{5, 10, false, "final", true}},
		{`{"timeout_seconds":25}`, defaultsReply{5, 25, false, "final", true}},
		{`{"max_redirects":6}`, defaultsReply{6, 10, false, "final", true}},
		{`{"follow_redirects":null}`, defaultsReply{6, 10, false, "final", true}}, // null ne choisit rien
		{`{"follow_redirects":true}`, defaultsReply{6, 10, true, "final", true}},
		{`{"measure_scope":"path"}`, defaultsReply{6, 10, true, "path", true}},
	} {
		var d defaultsReply
		x.call("PUT", "/api/settings/defaults", step.body, &d)
		if d != step.want {
			t.Errorf("%s : %+v, attendu %+v", step.body, d, step.want)
		}
	}
	var d defaultsReply
	x.call("DELETE", "/api/settings/defaults", "", &d)
	if want := (defaultsReply{9, 10, true, "path", false}); d != want {
		t.Errorf("retour aux valeurs d'origine : %+v", d)
	}
}

// La limite est celle de l'installation : elle ne se change que dans l'administration.
func TestMaxRedirectsBelongsToTheInstallation(t *testing.T) {
	x := newAccessWorld(t)
	clean := func() {
		x.store.ResetMonitorDefaults(context.Background())
		probe.SetMaxRedirects(model.DefaultMaxRedirects)
	}
	clean()
	t.Cleanup(clean)
	for _, who := range []string{"visiteur", "tom", "lea", "eve"} {
		for _, method := range []string{"GET", "PUT", "DELETE"} {
			if code, out := x.call(who, method, "/api/settings/defaults", map[string]any{"max_redirects": 2}); code != 401 && code != 403 {
				t.Errorf("%s, %s : %d %v", who, method, code, out)
			}
		}
	}
	if probe.MaxRedirects() != 9 {
		t.Errorf("limite changée par un compte : %d", probe.MaxRedirects())
	}
	for i, who := range []string{"chef", ""} { // un administrateur, puis un programme qui a la clé de l'installation
		if code, out := x.call(who, "PUT", "/api/settings/defaults", map[string]any{"max_redirects": 4 + i}); code != 200 || probe.MaxRedirects() != 4+i {
			t.Errorf("%q : %d %v, limite %d", who, code, out, probe.MaxRedirects())
		}
	}
	// Une URL ne porte pas de limite à elle : le champ n'existe ni à l'ajout, ni à la modification, ni au test.
	for _, call := range [][2]string{{"POST", "/api/monitors"}, {"POST", "/api/probe"}, {"PATCH", "/api/monitors/" + x.secret.ID.String()}} {
		if code, out := x.call("eve", call[0], call[1], map[string]any{"url": "https://exemple.fr/", "max_redirects": 10}); code != 400 {
			t.Errorf("%s %s avec max_redirects : %d %v", call[0], call[1], code, out)
		}
	}
}

// La limite s'applique à chaque contrôle demandé à l'API : le test sans enregistrer et le contrôle immédiat d'une URL déjà créée.
func TestMaxRedirectsAppliesToManualChecks(t *testing.T) {
	x := newScopeAPI(t)
	t.Cleanup(func() { probe.SetMaxRedirects(model.DefaultMaxRedirects) })
	x.call("DELETE", "/api/settings/defaults", "", nil)
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := got.Add(1)
		http.Redirect(w, r, fmt.Sprintf("/%d?ticket=%d", n, n), http.StatusFound)
	}))
	defer srv.Close()
	type reply struct {
		Success   bool   `json:"success"`
		Redirects int    `json:"redirects"`
		Error     string `json:"error"`
		Phase     string `json:"failed_phase"`
		Step      int    `json:"failed_step"`
	}
	// Créées dans la base : l'ajout par l'API lance la recherche de l'icône, dont les requêtes arriveraient au même serveur.
	add := func(page string) model.Monitor {
		m := model.Monitor{Name: page, URL: srv.URL + "/" + page, Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, FollowRedirects: true, FailureThreshold: 3}
		if err := x.store.CreateMonitor(t.Context(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	before := add("avant")
	x.call("PUT", "/api/settings/defaults", `{"max_redirects":2}`, nil)
	after := add("apres")
	for name, call := range map[string][2]string{
		"test sans enregistrer":      {"/api/probe", `{"url":"` + srv.URL + `/","follow_redirects":true}`},
		"requête finale":             {"/api/probe", `{"url":"` + srv.URL + `/","follow_redirects":true,"measure_scope":"final"}`},
		"URL créée avant le réglage": {"/api/monitors/" + before.ID.String() + "/poll", ""},
		"URL créée après le réglage": {"/api/monitors/" + after.ID.String() + "/poll", ""},
		"redirections non suivies":   {"/api/probe", `{"url":"` + srv.URL + `/","follow_redirects":false}`},
	} {
		got.Store(0)
		var c reply
		x.call("POST", call[0], call[1], &c)
		if name == "redirections non suivies" {
			if got.Load() != 1 || c.Redirects != 0 || c.Step != 0 {
				t.Errorf("%s : %d requêtes, %+v", name, got.Load(), c)
			}
			continue
		}
		if got.Load() != 3 || c.Success || c.Redirects != 2 || c.Phase != "redirect" || c.Step != 3 || !strings.Contains(c.Error, "la limite de 2 redirections") {
			t.Errorf("%s : %d requêtes, %+v ; attendu 3 requêtes et un arrêt à la troisième étape", name, got.Load(), c)
		}
	}
	// Ce qui est enregistré se relit pareil dans l'historique et dans l'export.
	var history []reply
	x.call("GET", "/api/monitors/"+before.ID.String()+"/checks", "", &history)
	if len(history) != 1 || history[0].Redirects != 2 || history[0].Phase != "redirect" || !strings.Contains(history[0].Error, "la limite de 2 redirections") {
		b, _ := json.Marshal(history)
		t.Errorf("historique : %s", b)
	}
}
