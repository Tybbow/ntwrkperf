package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

type scopeAPI struct {
	t     *testing.T
	store *db.Store
	srv   *Server
}

func newScopeAPI(t *testing.T) *scopeAPI {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	old, had, err := store.Setting(t.Context(), "monitor_defaults")
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'perimetre-api%' OR name = '127.0.0.1'`)
		conn.Exec(`DELETE FROM checks_hourly`)
		conn.Exec(`DELETE FROM checks_daily`)
		conn.Exec(`DELETE FROM rollup_dirty`)
	}
	clean()
	t.Cleanup(func() {
		clean()
		if had {
			store.SetSetting(context.Background(), "monitor_defaults", old)
		} else {
			store.ResetMonitorDefaults(context.Background())
		}
		conn.Close()
	})
	return &scopeAPI{t: t, store: store, srv: New(store, "k", "", mail.Config{})}
}

func (x *scopeAPI) raw(method, path, body string) (int, string) {
	x.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-API-Key", "k")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	x.srv.Handler().ServeHTTP(w, req)
	return w.Code, w.Body.String()
}

// call envoie une requête qui doit réussir et lit sa réponse.
func (x *scopeAPI) call(method, path, body string, out any) {
	x.t.Helper()
	code, got := x.raw(method, path, body)
	if code >= 300 {
		x.t.Fatalf("%s %s : %d %s", method, path, code, got)
	}
	if out != nil {
		if err := json.Unmarshal([]byte(got), out); err != nil {
			x.t.Fatalf("%s %s : %v : %.300s", method, path, err, got)
		}
	}
}

// Le réglage : absent d'un ajout, c'est la valeur par défaut ; absent d'une modification, rien ne change.
func TestMeasureScopeSetting(t *testing.T) {
	x := newScopeAPI(t)
	type view struct {
		ID     model.ID `json:"id"`
		Scope  string   `json:"measure_scope"`
		Follow bool     `json:"follow_redirects"`
		Origin string   `json:"scope_origin"`
	}
	add := func(path, extra string) (v view) {
		x.call("POST", "/api/monitors", `{"url":"https://perimetre-api.example/`+path+`"`+extra+`}`, &v)
		return v
	}
	x.call("DELETE", "/api/settings/defaults", "", nil)
	if v := add("a", ""); v.Scope != "path" {
		t.Errorf("par défaut : %+v, attendu le parcours complet", v)
	}
	v := add("b", `,"measure_scope":"final"`)
	if v.Scope != "final" {
		t.Errorf("choisi à l'ajout : %+v", v)
	}
	x.call("PATCH", "/api/monitors/"+v.ID.String(), `{"name":"Autre nom"}`, &v)
	if v.Scope != "final" {
		t.Errorf("une modification qui n'en parle pas l'a changé : %+v", v)
	}
	x.call("PATCH", "/api/monitors/"+v.ID.String(), `{"follow_redirects":false}`, &v)
	if v.Scope != "final" || v.Follow {
		t.Errorf("sans suivi, le réglage se garde : %+v", v)
	}
	x.call("PATCH", "/api/monitors/"+v.ID.String(), `{"follow_redirects":true,"measure_scope":"path"}`, &v)
	if v.Scope != "path" || !v.Follow {
		t.Errorf("modifié : %+v", v)
	}
	// Le périmètre d'avant le premier changement se lit et ne se règle pas : renvoyer la fiche entière reste possible.
	if v.Origin != "final" {
		t.Errorf("périmètre d'origine : %q, attendu final (celui de l'ajout)", v.Origin)
	}
	x.call("PATCH", "/api/monitors/"+v.ID.String(), `{"name":"Encore un nom","scope_origin":"first_response"}`, &v)
	if v.Origin != "final" {
		t.Errorf("périmètre d'origine modifié par une requête : %q", v.Origin)
	}
	if v := add("f", `,"scope_origin":"final"`); v.Origin != "" {
		t.Errorf("URL jamais modifiée avec un périmètre d'origine : %q", v.Origin)
	}
	for _, bad := range []string{`""`, `"finale"`, `"first_response"`, `2`} {
		if code, body := x.raw("PATCH", "/api/monitors/"+v.ID.String(), `{"measure_scope":`+bad+`}`); code != 400 {
			t.Errorf("%s accepté : %d %s", bad, code, body)
		}
	}

	var d struct {
		Scope  string `json:"measure_scope"`
		Stored bool   `json:"stored"`
	}
	x.call("GET", "/api/settings/defaults", "", &d)
	if d.Scope != "path" || d.Stored {
		t.Errorf("valeurs d'origine : %+v", d)
	}
	x.call("PUT", "/api/settings/defaults", `{"follow_redirects":true,"measure_scope":"final"}`, &d)
	if d.Scope != "final" || !d.Stored {
		t.Errorf("valeurs enregistrées : %+v", d)
	}
	if v := add("c", ""); v.Scope != "final" || !v.Follow {
		t.Errorf("une nouvelle URL prend les valeurs enregistrées : %+v", v)
	}
	if v := add("d", `,"measure_scope":"path"`); v.Scope != "path" {
		t.Errorf("le choix fait à l'ajout l'emporte : %+v", v)
	}
	if code, body := x.raw("PUT", "/api/settings/defaults", `{"measure_scope":"tout"}`); code != 400 || !strings.Contains(body, "measure_scope") {
		t.Errorf("valeur par défaut inconnue : %d %s", code, body)
	}
	// Des valeurs enregistrées avant ce réglage.
	if err := x.store.SetSetting(t.Context(), "monitor_defaults", `{"interval_seconds":60,"timeout_seconds":10,"follow_redirects":true,"failure_threshold":3}`); err != nil {
		t.Fatal(err)
	}
	x.call("GET", "/api/settings/defaults", "", &d)
	if d.Scope != "path" {
		t.Errorf("anciennes valeurs par défaut : %+v", d)
	}
	if v := add("e", ""); v.Scope != "path" {
		t.Errorf("URL ajoutée avec les anciennes valeurs par défaut : %+v", v)
	}
}

// Une mesure faite pour de vrai se lit de la même façon dans chaque réponse de l'API et dans l'export, et les durées tombent autour de
// celles que le serveur a imposées.
func TestRedirectedCheckReadsTheSameEverywhere(t *testing.T) {
	x := newScopeAPI(t)
	const first, second, slack = 70.0, 30.0, 60.0 // ms ; slack : ce qu'une machine chargée peut ajouter
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := free.Addr().String()
	free.Close()
	var hits atomic.Int32 // les requêtes de la mesure : la recherche d'icône, lancée à l'ajout, n'envoie pas les en-têtes de l'URL
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Essai") != "" {
			hits.Add(1)
		}
		if r.URL.Path == "/arrivee" {
			time.Sleep(second * time.Millisecond)
			return
		}
		to := "/arrivee"
		if r.URL.Path == "/perdue" {
			to = "http://" + closed + "/"
		}
		time.Sleep(first * time.Millisecond)
		http.Redirect(w, r, to, http.StatusFound)
	}))
	defer site.Close()

	for _, tc := range []struct {
		name, path, settings string
		scope                string
		status, redirects    int
		total                float64 // durée retenue : au moins celle-ci
		phase                string  // phase en échec, à la seconde étape
	}{
		{"parcours complet", "/", `"follow_redirects":true`, "path", 200, 1, first + second, ""},
		{"requête finale", "/?finale", `"follow_redirects":true,"measure_scope":"final"`, "final", 200, 1, second, ""},
		{"sans suivi", "/?sans", `"follow_redirects":false`, "first_response", 302, 0, first, ""},
		{"panne à la seconde étape", "/perdue", `"follow_redirects":true`, "path", 0, 1, first, "connect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x.t = t
			var m struct {
				ID model.ID `json:"id"`
			}
			x.call("POST", "/api/monitors", `{"url":"`+site.URL+tc.path+`","headers":{"X-Essai":"1"},`+tc.settings+`}`, &m)
			base := "/api/monitors/" + m.ID.String()
			var now model.Check
			x.call("POST", base+"/poll", "", &now)
			want := int32(tc.redirects + 1)
			if tc.phase != "" {
				want = 1 // la seconde n'a jamais atteint un serveur
			}
			if n := hits.Swap(0); n != want {
				t.Errorf("%d requêtes reçues par le serveur, attendu %d", n, want)
			}
			var list []model.Check
			x.call("GET", base+"/checks", "", &list)
			var exported []model.Check
			x.call("GET", base+"/export?range=1h&format=json", "", &exported)
			var view struct {
				Last model.Check `json:"last_check"`
			}
			x.call("GET", base, "", &view)
			_, text := x.raw("GET", base+"/export?range=1h", "")
			rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
			if err != nil || len(rows) != 2 || len(list) != 1 || len(exported) != 1 {
				t.Fatalf("une mesure attendue partout : %d, %d, %v\n%s", len(list), len(exported), err, text)
			}
			for where, c := range map[string]model.Check{"contrôle immédiat": now, "liste": list[0], "export JSON": exported[0], "fiche": view.Last} {
				if c.MeasureScope != tc.scope || c.StatusCode != tc.status || c.Redirects == nil || *c.Redirects != tc.redirects {
					t.Errorf("%s : %+v", where, c)
				}
				if c.TotalMs < tc.total || c.TotalMs > tc.total+slack {
					t.Errorf("%s : durée retenue %.1f ms, attendu %.0f à %.0f", where, c.TotalMs, tc.total, tc.total+slack)
				}
				if tc.redirects == 0 {
					if c.RedirectMs != nil || c.PathMs != nil || c.FinalMs != nil {
						t.Errorf("%s : des durées de parcours sans redirection : %+v", where, c)
					}
				} else if c.RedirectMs == nil || c.PathMs == nil || c.FinalMs == nil || *c.RedirectMs < first || *c.RedirectMs > first+slack ||
					math.Abs(*c.RedirectMs+*c.FinalMs-*c.PathMs) > 0.002 {
					t.Errorf("%s : redirections %v, dernière requête %v, parcours %v", where, num(c.RedirectMs), num(c.FinalMs), num(c.PathMs))
				}
				step := 0
				if tc.phase != "" {
					step = 2
				}
				if c.FailedPhase != tc.phase || c.FailedStep != step || tc.phase != "" && c.PhaseStates[tc.phase] != model.StateFailed {
					t.Errorf("%s : arrêt %q à l'étape %d, états %v", where, c.FailedPhase, c.FailedStep, c.PhaseStates)
				}
				if where != "contrôle immédiat" && c.TotalMs != now.TotalMs {
					t.Errorf("%s : %v ms, mesuré %v ms", where, c.TotalMs, now.TotalMs)
				}
			}
			cell := func(name string) string {
				for i, h := range rows[0] {
					if h == name {
						return rows[1][i]
					}
				}
				t.Fatalf("colonne %s absente : %v", name, rows[0])
				return ""
			}
			c := list[0]
			path, final := c.TotalMs, c.TotalMs // sans redirection, les deux sont la durée retenue
			if c.PathMs != nil {
				path, final = *c.PathMs, *c.FinalMs
			}
			for name, want := range map[string]string{"total_ms": num(&c.TotalMs), "redirections": strconv.Itoa(tc.redirects), "redirections_ms": num(c.RedirectMs),
				"parcours_ms": num(&path), "requete_finale_ms": num(&final), "perimetre": tc.scope, "phase_echec": tc.phase} {
				if got := cell(name); got != want {
					t.Errorf("CSV, %s : %q, attendu %q", name, got, want)
				}
			}
			states := cell("etats_phases")
			if !strings.Contains(states, "tls=skipped") || strings.Contains(states, "measured") || strings.Contains(states, "proxy") {
				t.Errorf("CSV, états : %q", states)
			}
			if tc.phase != "" && (!strings.Contains(states, "connect=failed") || cell("etape_echec") != "2") {
				t.Errorf("CSV, échec : %q, étape %q", states, cell("etape_echec"))
			}
			if tc.phase == "" {
				var st model.Stats
				x.call("GET", base+"/stats?range=1h", "", &st)
				if st.MeasureScope != tc.scope || st.LatencyChecks != 1 || st.ExcludedChecks != 0 || st.RedirectedChecks != tc.redirects ||
					math.Abs(*st.AvgTotalMs-c.TotalMs) > 0.001 || st.AvgTLSMs != nil {
					t.Errorf("statistiques : %+v", st)
				}
			}
		})
	}
}

// La même phase en échec partout où un échec se lit : la fiche, la liste des mesures, le tableau de bord (incidents et signaux à
// surveiller) et les exports. Un échec dans chaque phase, à la deuxième étape, avec et sans proxy, dans les trois affichages.
func TestFailedPhaseReadsTheSameEverywhere(t *testing.T) {
	x := newScopeAPI(t)
	t.Cleanup(func() { x.store.DB.Exec(`DELETE FROM app_settings WHERE key = 'proxy'`); forgetProxyMode() })
	type fail struct {
		stop     model.Phase
		viaProxy bool
	}
	cases := []fail{{model.PhaseDNS, false}, {model.PhaseConnect, false}, {model.PhaseTLS, false}, {model.PhaseTTFB, false}, {model.PhaseDownload, false},
		{model.PhaseSend, false}, {model.PhaseConnect, true}, {model.PhaseProxy, true}, {model.PhaseTLS, true}}
	ids := map[model.ID]fail{}
	for i, f := range cases {
		// Le seuil décide de l'endroit : un incident ouvert, ou un signal à surveiller.
		for _, threshold := range []int{1, 3} {
			m := &model.Monitor{Name: fmt.Sprintf("%d-%d", i, threshold), URL: fmt.Sprintf("https://perimetre-api-%d-%d.example/", i, threshold), Enabled: true,
				FollowRedirects: true, AlertEnabled: true, FailureThreshold: threshold}
			if err := x.store.CreateMonitor(t.Context(), m); err != nil {
				t.Fatal(err)
			}
			// Étape 1 : toutes ses phases ont eu lieu. Étape 2 : arrêt dans la phase essayée.
			one, redirect := 1, 60.0
			r := model.PhaseReport{Executed: [6]bool{true, true, f.viaProxy, true, true, true}, Stop: f.stop}
			set, ok := r.Encode()
			if !ok {
				t.Fatalf("%+v ne s'encode pas", r)
			}
			c := model.Check{MonitorID: m.ID, CheckedAt: time.Now().Add(-time.Minute), Error: "essai", DNSMs: 5, ConnectMs: 5, TLSMs: 20, TTFBMs: 40, DownloadMs: 5, TotalMs: 75,
				ViaProxy: f.viaProxy, Scope: model.ScopePath, Redirects: &one, RedirectMs: &redirect, PhaseSet: &set}
			if err := x.store.InsertCheck(t.Context(), &c); err != nil {
				t.Fatal(err)
			}
			if threshold == 1 {
				if err := x.store.StartIncident(t.Context(), m.ID, "down", "essai", time.Now().Add(-time.Minute)); err != nil {
					t.Fatal(err)
				}
			}
			ids[m.ID] = f
		}
	}
	for _, mode := range []string{db.ProxyDetailed, db.ProxyOne, db.ProxyNone} {
		if err := x.store.SetSetting(t.Context(), "proxy", `{"display":"`+mode+`"}`); err != nil {
			t.Fatal(err)
		}
		forgetProxyMode()
		var d model.Dashboard
		x.call("GET", "/api/admin/dashboard?only=incidents", "", &d)
		board := map[model.ID]string{}
		for _, i := range d.Incidents.Items {
			board[i.TargetID] = fmt.Sprintf("%s, étape %d", i.FailedPhase, i.FailedStep)
			if f, mine := ids[i.TargetID]; mine && i.ViaProxy != f.viaProxy {
				t.Errorf("%s, %s : via_proxy %v", mode, i.Name, i.ViaProxy)
			}
		}
		for _, w := range d.Incidents.Watch {
			board[w.MonitorID] = fmt.Sprintf("%s, étape %d", w.FailedPhase, w.FailedStep)
		}
		for id, f := range ids {
			phase := f.stop
			if f.viaProxy && (phase == model.PhaseConnect || phase == model.PhaseProxy) { // les deux phases que l'affichage réunit
				switch mode {
				case db.ProxyOne:
					phase = model.PhaseProxy
				case db.ProxyNone:
					phase = model.PhaseConnect
				}
			}
			want := phase.String() + ", étape 2"
			base := "/api/monitors/" + id.String()
			var view struct {
				Last model.Check `json:"last_check"`
			}
			x.call("GET", base, "", &view)
			var list []model.Check
			x.call("GET", base+"/checks", "", &list)
			_, text := x.raw("GET", base+"/export?range=1h", "")
			rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
			if err != nil || len(rows) != 2 || len(list) != 1 {
				t.Fatalf("une mesure attendue : %d, %v\n%s", len(list), err, text)
			}
			line := rows[1]
			for where, got := range map[string]string{
				"fiche": fmt.Sprintf("%s, étape %d", view.Last.FailedPhase, view.Last.FailedStep), "liste": fmt.Sprintf("%s, étape %d", list[0].FailedPhase, list[0].FailedStep),
				"CSV": line[len(line)-2] + ", étape " + line[len(line)-1], "tableau de bord": board[id],
			} {
				if got != want {
					t.Errorf("affichage %s, arrêt %s (proxy : %v), %s : %q, attendu %q", mode, f.stop, f.viaProxy, where, got, want)
				}
			}
		}
	}
}

func num(v *float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

// Une mesure d'avant le périmètre : l'API et l'export ne lui en donnent aucun.
func TestOldCheckHasNoScope(t *testing.T) {
	x := newScopeAPI(t)
	m := &model.Monitor{Name: "ancienne", URL: "https://perimetre-api-ancienne.example/", Enabled: true, FollowRedirects: true}
	if err := x.store.CreateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	// Un 302 : il ne dit pas si l'URL suivait les redirections.
	if err := x.store.InsertCheck(t.Context(), &model.Check{MonitorID: m.ID, CheckedAt: time.Now().Add(-time.Minute), Success: true, StatusCode: 302, TTFBMs: 90, TotalMs: 100}); err != nil {
		t.Fatal(err)
	}
	code, text := x.raw("GET", "/api/monitors/"+m.ID.String()+"/checks", "")
	for _, field := range []string{"measure_scope", "redirects", "redirect_ms", "path_ms", "final_ms", "phase_states", "failed_phase", "failed_step"} {
		if code != 200 || strings.Contains(text, `"`+field+`"`) {
			t.Errorf("%s ne se devine pas : %d %s", field, code, text)
		}
	}
	_, text = x.raw("GET", "/api/monitors/"+m.ID.String()+"/export?range=1h", "")
	if line := strings.Split(strings.TrimSpace(text), "\n"); len(line) != 2 || !strings.HasSuffix(line[1], ",false,,,,,,,,") {
		t.Errorf("CSV : %s", text)
	}
	var st model.Stats
	x.call("GET", "/api/monitors/"+m.ID.String()+"/stats?range=1h", "", &st)
	if st.MeasureScope != "" || st.LatencyChecks != 1 || st.UnscopedChecks != 1 || st.ExcludedChecks != 0 {
		t.Errorf("statistiques : %+v", st)
	}
}

// Les statistiques derrière un proxy, dans chaque affichage : ce que donnent les mesures mises en forme une par une. Les mesures faites
// avant l'enregistrement des états gardent leur convention : chaque phase y compte, même à 0 ms.
func TestShapeStatsMatchesShapedChecks(t *testing.T) {
	x := newScopeAPI(t)
	t.Cleanup(func() { x.store.DB.Exec(`DELETE FROM app_settings WHERE key = 'proxy'`); forgetProxyMode() })
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-48 * time.Hour)
	for n, tc := range []struct {
		name string
		old  func(i int) bool // la mesure est antérieure à l'enregistrement des états
	}{
		{"mesures actuelles", func(int) bool { return false }}, {"mesures antérieures", func(int) bool { return true }}, {"les deux", func(i int) bool { return i < 40 }},
	} {
		m := &model.Monitor{Name: tc.name, URL: fmt.Sprintf("https://perimetre-api-proxy%d.example/", n), Enabled: true, FollowRedirects: true}
		if err := x.store.CreateMonitor(t.Context(), m); err != nil {
			t.Fatal(err)
		}
		from := day.Add(time.Duration(n) * 4 * time.Hour)
		var list []model.Check
		for i := range 90 {
			zero, r := 0, model.PhaseReport{Executed: [6]bool{true, true, false, true, true, true}}
			c := model.Check{MonitorID: m.ID, CheckedAt: from.Add(time.Duration(i) * time.Minute), Success: true, StatusCode: 200, DNSMs: 1, ConnectMs: float64(2 + i%5), TLSMs: 4, TTFBMs: 30}
			switch i % 6 {
			case 1, 2: // cible en https derrière un proxy : connexion au proxy, puis CONNECT
				c.ViaProxy, c.ProxyMs, r.Executed[model.PhaseProxy-1] = true, float64(40+i%7), true
			case 3: // cible en http : le proxy relaie, sans CONNECT ni TLS
				c.ViaProxy, c.TLSMs, r.Executed[model.PhaseTLS-1] = true, 0, false
			case 4: // une connexion au proxy trop courte pour être vue après arrondi : elle a eu lieu
				c.ViaProxy, c.ConnectMs, c.ProxyMs, r.Executed[model.PhaseProxy-1] = true, 0, 12, true
			case 5: // adresse directe, déjà connue
				c.DNSMs, r.Executed[model.PhaseDNS-1] = 0, false
			}
			if !tc.old(i) {
				set, ok := r.Encode()
				if !ok {
					t.Fatalf("mesure %d : %+v ne s'encode pas", i, r)
				}
				c.PhaseSet, c.Scope, c.Redirects = &set, model.ScopePath, &zero
			}
			c.TotalMs = c.DNSMs + c.ConnectMs + c.ProxyMs + c.TLSMs + c.TTFBMs
			if err := x.store.InsertCheck(t.Context(), &c); err != nil {
				t.Fatal(err)
			}
			list = append(list, c)
		}
		check := func(what string) {
			t.Helper()
			for _, mode := range []string{db.ProxyDetailed, db.ProxyOne, db.ProxyNone} {
				if err := x.store.SetSetting(t.Context(), "proxy", `{"display":"`+mode+`"}`); err != nil {
					t.Fatal(err)
				}
				forgetProxyMode()
				var st model.Stats
				x.call("GET", "/api/monitors/"+m.ID.String()+"/stats?range=4d", "", &st)
				var sum [6]float64
				var n [6]int
				for _, c := range list {
					shapeCheck(&c, mode)
					r, recorded := c.Phases()
					for i, p := range model.TimedPhases {
						if !recorded || r.Ran(p) {
							sum[i], n[i] = sum[i]+c.PhaseMs(p), n[i]+1
						}
					}
				}
				if mode == db.ProxyNone { // la réponse du proxy est dans la connexion : elle n'a plus de moyenne à elle
					n[model.PhaseProxy-1] = 0
				}
				if st.LatencyChecks != len(list) {
					t.Errorf("%s, %s : %d mesures retenues", tc.name, what, st.LatencyChecks)
				}
				for i, got := range []*float64{st.AvgDNSMs, st.AvgConnectMs, st.AvgProxyMs, st.AvgTLSMs, st.AvgTTFBMs, st.AvgDownload} {
					name := model.TimedPhases[i].String()
					if (got == nil) != (n[i] == 0) || got != nil && math.Abs(*got-sum[i]/float64(n[i])) > 1e-9 {
						t.Errorf("%s, %s, affichage %s, %s : %s, attendu %v / %d", tc.name, what, mode, name, num(got), sum[i], n[i])
					}
					if k, partial := st.PhaseChecks[name]; partial != (n[i] > 0 && n[i] < len(list)) || partial && k != n[i] {
						t.Errorf("%s, %s, affichage %s, %s : portée sur %d mesures (%v), attendu %d", tc.name, what, mode, name, k, partial, n[i])
					}
				}
			}
		}
		check("mesures brutes")
		if err := x.store.RollupChecks(t.Context(), model.DefaultRetention()); err != nil {
			t.Fatal(err)
		}
		if _, err := x.store.DB.Exec(`DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
			t.Fatal(err)
		}
		check("agrégats")
		if !tc.old(len(list) - 1) {
			continue
		}
		// Un agrégat calculé par la version précédente ne connaît pas ces colonnes.
		for _, table := range []string{"checks_hourly", "checks_daily"} {
			if _, err := x.store.DB.Exec(`UPDATE `+table+` SET classes = NULL, ran = NULL, ok_runs = NULL, parts = NULL WHERE monitor_id = $1`, m.ID); err != nil {
				t.Fatal(err)
			}
		}
		check("agrégats de la version précédente")
	}
}

// Un résumé d'une heure dit le périmètre de ses durées, et combien de mesures il en écarte.
func TestExportSummariesNameTheirScope(t *testing.T) {
	x := newScopeAPI(t)
	m := &model.Monitor{Name: "resumes", URL: "https://perimetre-api-resumes.example/", Enabled: true, FollowRedirects: true}
	if err := x.store.CreateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	hour := time.Now().UTC().Truncate(time.Hour).Add(-5 * time.Hour)
	add := func(at time.Duration, scope model.Scope, total float64) {
		t.Helper()
		one, redirect := 1, 80.0
		c := model.Check{MonitorID: m.ID, CheckedAt: hour.Add(at), Success: true, StatusCode: 200, TotalMs: total}
		if scope != model.ScopeUnknown {
			c.Scope, c.Redirects, c.RedirectMs = scope, &one, &redirect
		}
		if err := x.store.InsertCheck(t.Context(), &c); err != nil {
			t.Fatal(err)
		}
	}
	add(time.Minute, model.ScopeUnknown, 100) // avant l'enregistrement du périmètre
	add(time.Hour+time.Minute, model.ScopeUnknown, 100)
	add(time.Hour+2*time.Minute, model.ScopePath, 100)
	add(2*time.Hour+time.Minute, model.ScopePath, 100)
	add(3*time.Hour+time.Minute, model.ScopePath, 100)
	m.MeasureScope = model.MeasureFinal
	if err := x.store.UpdateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	add(3*time.Hour+2*time.Minute, model.ScopeFinal, 20)
	want := []string{"100,0,", "100,0,", "100,0,path", "20,1,final"} // durée, écartées, périmètre
	for _, stage := range []string{"mesures brutes", "agrégats"} {
		_, text := x.raw("GET", "/api/monitors/"+m.ID.String()+"/export?range=24h&precision=hour", "")
		rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
		if err != nil || len(rows) != 5 {
			t.Fatalf("%s : %v\n%s", stage, err, text)
		}
		if n := len(rows[0]); rows[0][n-2] != "exclues" || rows[0][n-1] != "perimetre" || rows[0][n-3] != "proxy_ms" {
			t.Errorf("en-têtes : %v", rows[0])
		}
		var list []struct {
			Excluded int    `json:"excluded"`
			Scope    string `json:"measure_scope"`
		}
		x.call("GET", "/api/monitors/"+m.ID.String()+"/export?range=24h&precision=hour&format=json", "", &list)
		for i, r := range rows[1:] {
			if got := r[9] + "," + r[len(r)-2] + "," + r[len(r)-1]; got != want[i] {
				t.Errorf("%s, heure %d : %s, attendu %s", stage, i, got, want[i])
			}
			if got := fmt.Sprintf(",%d,%s", list[i].Excluded, list[i].Scope); !strings.HasSuffix(want[i], got) {
				t.Errorf("%s, JSON, heure %d : %s, attendu %s", stage, i, got, want[i])
			}
		}
		if err := x.store.RollupChecks(t.Context(), model.DefaultRetention()); err != nil {
			t.Fatal(err)
		}
		if _, err := x.store.DB.Exec(`DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
			t.Fatal(err)
		}
	}
}
