package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"monitoring/internal/model"
	"monitoring/internal/probe"
)

type defaultsReply struct {
	MaxRedirects int  `json:"max_redirects"`
	Timeout      int  `json:"timeout_seconds"`
	Follow       bool `json:"follow_redirects"`
	Stored       bool `json:"stored"`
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

// La limite est celle de l'installation : elle ne se lit et ne se change que dans l'administration.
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
