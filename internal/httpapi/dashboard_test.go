package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/telemetry"
)

func at(h time.Time) *time.Time { return &h }

// L'état de la collecte se juge sur le signal du service de collecte et l'âge de la dernière mesure, jamais sur le fait que
// l'API répond. Les états qui ne décrivent plus le présent ne sont pas « frais » : le tableau de bord ne doit pas rassurer.
func TestCollectionOf(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	fastest := 60
	ago := func(d time.Duration) *time.Time { return at(now.Add(-d)) }
	snap := func(started time.Duration, netDown bool) *telemetry.CheckerSnapshot {
		return &telemetry.CheckerSnapshot{Process: telemetry.Process{Started: now.Add(-started)}, Network: telemetry.NetState{Down: netDown}}
	}
	cases := []struct {
		name   string
		in     telemetry.HealthInput
		last   *time.Time
		active int
		want   string
		fresh  bool
	}{
		{"tout va bien", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(time.Hour, false)}, ago(8 * time.Second), 3, model.CollectionOK, true},
		{"service arrêté", telemetry.HealthInput{DBReachable: true, BeatAt: ago(10 * time.Minute), Checker: snap(time.Hour, false)}, ago(10 * time.Minute), 3, model.CollectionStopped, false},
		{"signal en retard", telemetry.HealthInput{DBReachable: true, BeatAt: ago(80 * time.Second), Checker: snap(time.Hour, false)}, ago(80 * time.Second), 3, model.CollectionStale, false},
		{"base illisible", telemetry.HealthInput{}, nil, 3, model.CollectionUnknown, false},
		{"jamais démarré", telemetry.HealthInput{DBReachable: true}, nil, 3, model.CollectionUnknown, false},
		{"dernière mesure trop ancienne", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(time.Hour, false)}, ago(20 * time.Minute), 3, model.CollectionLate, false},
		{"aucune mesure, service ancien", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(time.Hour, false)}, nil, 3, model.CollectionLate, false},
		{"démarrage : en attente des premières mesures", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(30*time.Second, false)}, nil, 3, model.CollectionWaiting, true},
		{"réseau du service interrompu", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(time.Hour, true)}, ago(8 * time.Second), 3, model.CollectionDegraded, false},
		{"aucune URL active", telemetry.HealthInput{DBReachable: true, BeatAt: ago(5 * time.Second), Checker: snap(time.Hour, false)}, nil, 0, model.CollectionIdle, true},
	}
	for _, c := range cases {
		c.in.Now = now
		got := CollectionOf(c.in, telemetry.Evaluate(c.in), c.last, 100, c.active, &fastest, now)
		if got.State != c.want || got.Fresh != c.fresh {
			t.Errorf("%s : état %q (frais %v), attendu %q (%v)", c.name, got.State, got.Fresh, c.want, c.fresh)
		}
	}
}

// Les incidents se rangent par gravité (panne avant lenteur), puis du plus ancien au plus récent, puis dans un ordre stable.
func TestSortDashIncidents(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	list := []model.DashIncident{
		{Kind: "group", ID: 2, State: "slow", StartedAt: t0},
		{Kind: "url", ID: 9, State: "down", StartedAt: t0.Add(time.Hour)},
		{Kind: "group", ID: 1, State: "down", StartedAt: t0},
		{Kind: "url", ID: 3, State: "down", StartedAt: t0},
		{Kind: "url", ID: 1, State: "slow", StartedAt: t0.Add(-time.Hour)},
	}
	SortDashIncidents(list)
	var got []string
	for _, i := range list {
		got = append(got, i.Kind+"/"+i.ID.String())
	}
	want := func() []string {
		ids := func(kind string, id model.ID) string { return kind + "/" + id.String() }
		return []string{ids("url", 3), ids("group", 1), ids("url", 9), ids("url", 1), ids("group", 2)}
	}()
	if !slices.Equal(got, want) {
		t.Fatalf("ordre : %v, attendu %v", got, want)
	}
	// Deux tris du même contenu dans un autre ordre donnent le même résultat.
	slices.Reverse(list)
	SortDashIncidents(list)
	var again []string
	for _, i := range list {
		again = append(again, i.Kind+"/"+i.ID.String())
	}
	if !slices.Equal(again, want) {
		t.Fatalf("ordre instable : %v", again)
	}
}

// Une heure sans mesure est inconnue : ni zéro mesure, ni « zéro incident ».
func TestBuildHours(t *testing.T) {
	start := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	a := BuildHours(start, map[time.Time]int64{start: 540, start.Add(2 * time.Hour): 12}, map[time.Time]int{start.Add(2 * time.Hour): 3}, map[time.Time]int{start: 1})
	if len(a.Hours) != 24 || a.Hours[23].At != start.Add(23*time.Hour) {
		t.Fatalf("24 heures attendues : %d", len(a.Hours))
	}
	if h := a.Hours[0]; !h.Known || h.Group != 1 {
		t.Errorf("heure 0 : %+v", h)
	}
	if h := a.Hours[1]; h.Known || h.URL != 0 || h.Checks != 0 {
		t.Errorf("heure 1 sans mesure : inconnue, %+v", h)
	}
	if h := a.Hours[2]; !h.Known || h.URL != 3 {
		t.Errorf("heure 2 : %+v", h)
	}
}

// Le tableau de bord de bout en bout : états des URL (une URL par état, domaines distincts), incident ouvert depuis plus de 24 h
// (présent dans la liste), signal à surveiller à part des incidents, maintenance détectée puis retirée au retour normal, URL en
// pause jamais en maintenance, groupes (racine, sous-groupe, domaine partagé) et rétablissements.
func TestAdminDashboardAPI(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-dash %'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-dash-%.example'`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	now := time.Now()
	mk := func(name string, enabled bool, word string, threshold int) *model.Monitor {
		m := &model.Monitor{Name: name, URL: "https://test-dash-" + name + ".example/", Enabled: enabled, FailureThreshold: threshold, AlertEnabled: true, MaintenanceWord: word}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	check := func(m *model.Monitor, ok bool, maint bool, age time.Duration) {
		c := model.Check{MonitorID: m.ID, CheckedAt: now.Add(-age), Success: ok, StatusCode: 200, TotalMs: 40, Maintenance: maint}
		if !ok {
			c.StatusCode, c.Error = 503, "statut 503"
		}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	down := mk("down", true, "", 3) // trois échecs de suite : incident ouvert
	pend := mk("pend", true, "", 3) // deux échecs sur trois : signal à surveiller
	maint := mk("maint", true, "travaux", 3)
	paused := mk("paused", false, "travaux", 3)
	ok := mk("ok", true, "", 3)
	for i := 3; i >= 1; i-- {
		check(down, false, false, time.Duration(i)*time.Minute)
	}
	check(pend, true, false, 3*time.Minute)
	check(pend, false, false, 2*time.Minute)
	check(pend, false, false, time.Minute)
	check(maint, true, false, 3*time.Minute)
	check(maint, true, true, 2*time.Minute) // le site répond 200 avec la page de maintenance
	check(maint, true, true, time.Minute)
	check(paused, true, true, time.Minute) // sa dernière mesure parle de maintenance, mais l'URL est en pause
	check(ok, true, false, time.Minute)
	if err := store.StartIncident(ctx, down.ID, "down", "statut 503", now.Add(-30*time.Hour)); err != nil { // ouvert depuis plus de 24 h
		t.Fatal(err)
	}
	oldInc, _ := store.OpenIncident(ctx, down.ID)

	// Groupes : « test-dash A » (racine) contient down et ok ; « test-dash A2 » (sous-groupe) contient down (domaine partagé).
	ga, _ := store.CreateGroup(ctx, "test-dash A", nil)
	gs, _ := store.CreateGroup(ctx, "test-dash A2", &ga.ID)
	store.SetGroupDomains(ctx, ga.ID, []model.ID{down.DomainID, ok.DomainID})
	store.SetGroupDomains(ctx, gs.ID, []model.ID{down.DomainID})
	store.StartGroupIncident(ctx, ga.ID, "down", "1 domaine sur 2", now.Add(-10*time.Minute))
	// Un rétablissement récent.
	store.StartIncident(ctx, ok.ID, "slow", "", now.Add(-50*time.Minute))
	if inc, _ := store.OpenIncident(ctx, ok.ID); inc != nil {
		store.ResolveIncident(ctx, inc.ID, now.Add(-5*time.Minute))
	}

	s := New(store, "k", "", mail.Config{})
	get := func(path string) (int, []byte) {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	read := func(path string) model.Dashboard {
		code, raw := get(path)
		var d model.Dashboard
		if code != 200 || json.Unmarshal(raw, &d) != nil {
			t.Fatalf("%s : %d %s", path, code, raw)
		}
		return d
	}
	d := read("/api/admin/dashboard")
	if len(d.Unavailable) != 0 || d.Site == nil || d.Collection == nil || d.URLs == nil || d.Groups == nil || d.Incidents == nil || d.Maintenance == nil || d.Activity == nil || d.Ops == nil {
		t.Fatalf("sections : %+v", d)
	}

	// Les URL : une URL dans un seul état, la somme redonne le total, les domaines sont comptés à part.
	u := d.URLs
	sum := u.ByStatus.Up + u.ByStatus.Degraded + u.ByStatus.Down + u.ByStatus.NoData + u.ByStatus.Paused + u.ByStatus.Maintenance
	if sum != u.Total || u.Total != u.Active+u.Paused || u.Domains < 5 {
		t.Errorf("URL : somme %d, total %d, actives %d, en pause %d, domaines %d", sum, u.Total, u.Active, u.Paused, u.Domains)
	}

	// Incident ouvert depuis plus de 24 h : dans la liste, avec son dernier constat.
	var found *model.DashIncident
	for i := range d.Incidents.Items {
		if d.Incidents.Items[i].Kind == "url" && d.Incidents.Items[i].TargetID == down.ID {
			found = &d.Incidents.Items[i]
		}
	}
	if found == nil || oldInc == nil || found.ID != oldInc.ID || found.State != "down" || found.StatusCode != 503 || !found.StartedAt.Before(now.Add(-29*time.Hour)) {
		t.Fatalf("incident ancien : %+v", found)
	}
	if got := d.Incidents.OpenURLDown + d.Incidents.OpenURLSlow + d.Incidents.OpenGroupDown + d.Incidents.OpenGroupSlow; got < 2 || (len(d.Incidents.Items) < dashMaxIncidents && got != len(d.Incidents.Items)) {
		t.Errorf("le stock d'incidents ouverts (%d) doit être celui de la liste (%d)", got, len(d.Incidents.Items))
	}
	// Le signal à surveiller n'est pas un incident, et n'est pas compté avec eux.
	var w *model.DashWatch
	for i := range d.Incidents.Watch {
		if d.Incidents.Watch[i].MonitorID == pend.ID {
			w = &d.Incidents.Watch[i]
		}
		if d.Incidents.Watch[i].MonitorID == down.ID {
			t.Errorf("une URL dont l'incident est ouvert n'est pas un signal à surveiller")
		}
	}
	if w == nil || w.Reason != "pending" || w.Streak != 2 || w.Required != 3 || w.Since == nil {
		t.Fatalf("signal : %+v", w)
	}
	for _, i := range d.Incidents.Items {
		if i.Kind == "url" && i.TargetID == pend.ID {
			t.Errorf("le signal à surveiller ne figure pas dans les incidents")
		}
	}

	// Groupe en panne : racine et sous-groupe (domaine partagé), chemin hiérarchique, incident d'URL rapproché.
	byName := map[string]model.DashGroup{}
	for _, g := range d.Groups.Items {
		byName[g.Name] = g
	}
	a, a2 := byName["test-dash A"], byName["test-dash A2"]
	if a.ID != ga.ID || !a.Root || a.Status != "down" || a.OpenIncident != "down" || a.URLIncidents < 1 || !slices.Equal(a.Path, []string{"test-dash A"}) {
		t.Errorf("groupe racine : %+v", a)
	}
	if a2.ID != gs.ID || a2.Root || !slices.Equal(a2.Path, []string{"test-dash A", "test-dash A2"}) || d.Groups.Subgroups < 1 || d.Groups.SubgroupsHit < 1 {
		t.Errorf("sous-groupe : %+v (%+v)", a2, d.Groups)
	}
	if d.Groups.RootsHit+d.Groups.SubgroupsHit != d.Groups.Down+d.Groups.Slow {
		t.Errorf("groupes affectés incohérents : %+v", d.Groups)
	}
	// Le même domaine dans deux groupes reste une seule URL dans le bilan des URL.
	if u.ByStatus.Down < 2 { // down et pend
		t.Errorf("URL en échec : %d", u.ByStatus.Down)
	}

	// Maintenance détectée : maint seulement (pas l'URL en pause).
	got := map[model.ID]model.DashMaintenanceURL{}
	for _, m := range d.Maintenance.Items {
		got[m.MonitorID] = m
	}
	if _, in := got[paused.ID]; in {
		t.Errorf("une URL en pause n'est pas en maintenance")
	}
	m1, in := got[maint.ID]
	if !in || m1.Since == nil || m1.SinceBefore || m1.Since.After(now.Add(-100*time.Second)) {
		t.Fatalf("maintenance : %+v", m1)
	}
	if u.Maintenance < 1 || u.Maintenance != d.Maintenance.Total || d.Maintenance.Detected != d.Maintenance.Total {
		t.Errorf("« dont en maintenance » : %d, détectées %d", u.Maintenance, d.Maintenance.Detected)
	}
	// Retour à une réponse normale : l'URL sort des maintenances.
	check(maint, true, false, 0)
	d = read("/api/admin/dashboard?only=maintenance,urls")
	for _, m := range d.Maintenance.Items {
		if m.MonitorID == maint.ID {
			t.Errorf("après retour normal, l'URL sort des maintenances")
		}
	}

	// Rétablissements et activité sur 24 h.
	var rec bool
	d = read("/api/admin/dashboard?only=incidents,activity")
	for _, r := range d.Incidents.Recent {
		rec = rec || r.TargetID == ok.ID
	}
	if !rec || len(d.Activity.Hours) != 24 {
		t.Errorf("rétablissement récent absent ou activité mal formée : %v, %d heures", rec, len(d.Activity.Hours))
	}
	last := d.Activity.Hours[23]
	if !last.Known || last.Checks < 8 {
		t.Errorf("l'heure en cours a des mesures : %+v", last)
	}

	// « only » : seules les sections demandées sont calculées ; une inconnue est refusée.
	d = read("/api/admin/dashboard?only=ops")
	if d.Ops == nil || d.URLs != nil || d.Incidents != nil || d.Collection != nil {
		t.Errorf("only=ops : %+v", d)
	}
	if code, raw := get("/api/admin/dashboard?only=secret"); code != 400 || !strings.Contains(string(raw), "only") {
		t.Errorf("section inconnue : %d %s", code, raw)
	}
	// Aucune donnée secrète : ni mot de maintenance, ni mot de passe d'envoi.
	_, raw := get("/api/admin/dashboard")
	if strings.Contains(string(raw), "travaux") || strings.Contains(strings.ToLower(string(raw)), "password") {
		t.Errorf("la synthèse laisse passer une donnée privée")
	}
	// Réservé à l'administration : un visiteur sans clé n'y accède pas.
	req := httptest.NewRequest("GET", "/api/admin/dashboard", nil)
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, req)
	if rr.Code == 200 {
		t.Errorf("sans clé d'API : %d", rr.Code)
	}
}

// Le cas de la capture de référence : 107 domaines, 153 URL dont 150 en ligne, 2 en échec et 1 en pause. La ventilation annonce
// 153 URL (une URL dans un seul état), et les 107 domaines restent un nombre à part. Mesuré par différence : la base de test
// est partagée avec d'autres tests.
func TestAdminDashboardURLCounts(t *testing.T) {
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
	clean := func() { conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-dash-n%.example'`) }
	clean()
	t.Cleanup(clean)
	s := New(store, "k", "", mail.Config{})
	read := func() model.DashURLs {
		req := httptest.NewRequest("GET", "/api/admin/dashboard?only=urls", nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var d model.Dashboard
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.URLs == nil {
			t.Fatalf("lecture : %d %s", w.Code, w.Body.String())
		}
		return *d.URLs
	}
	before := read()
	ctx := t.Context()
	now := time.Now()
	n := 0
	for dom := 0; dom < 107; dom++ {
		urls := 1
		if dom < 46 { // 46 domaines ont deux URL : 107 + 46 = 153
			urls = 2
		}
		for u := 0; u < urls; u++ {
			n++
			m := &model.Monitor{Name: "u", URL: "https://test-dash-n" + model.ID(dom+1).String() + ".example/" + model.ID(u+1).String(), Enabled: n != 153, FailureThreshold: 3, AlertEnabled: true}
			if err := store.CreateMonitor(ctx, m); err != nil {
				t.Fatal(err)
			}
			checks := 1
			ok := true
			if n == 1 || n == 2 { // deux URL en échec : trois échecs de suite
				checks, ok = 3, false
			}
			for k := 0; k < checks; k++ {
				c := model.Check{MonitorID: m.ID, CheckedAt: now.Add(-time.Duration(k+1) * time.Minute), Success: ok, StatusCode: 200, TotalMs: 30}
				if !ok {
					c.StatusCode, c.Error = 503, "statut 503"
				}
				if err := store.InsertCheck(ctx, &c); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	after := read()
	diff := model.DashURLs{Total: after.Total - before.Total, Domains: after.Domains - before.Domains, Paused: after.Paused - before.Paused}
	diff.ByStatus = model.Counts{Up: after.ByStatus.Up - before.ByStatus.Up, Down: after.ByStatus.Down - before.ByStatus.Down, Paused: after.ByStatus.Paused - before.ByStatus.Paused,
		Degraded: after.ByStatus.Degraded - before.ByStatus.Degraded, NoData: after.ByStatus.NoData - before.ByStatus.NoData}
	if diff.Total != 153 || diff.Domains != 107 || diff.Paused != 1 || diff.ByStatus != (model.Counts{Up: 150, Down: 2, Paused: 1}) {
		t.Fatalf("153 URL pour 107 domaines (150 en ligne, 2 en échec, 1 en pause) : %+v", diff)
	}
}

// « Dépendance affectée » : un groupe en ligne dont une dépendance déclarée est en échec est signalé à part, avec le lien déclaré,
// sans compter parmi les groupes affectés. Un groupe déjà affecté lui-même n'y figure pas ; la couche coupée ne rend rien.
func TestAdminDashboardLinkedGroups(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-dash L%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-dash-l%.example'`)
		conn.Exec(`DELETE FROM app_settings WHERE key = 'map_dependencies'`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	groups := map[string]model.ID{}
	for name, ok := range map[string]bool{"auth": false, "api": true, "boutique": true} {
		m := &model.Monitor{Name: name, URL: "https://test-dash-l" + name + ".example/", Enabled: true, FailureThreshold: 1, AlertEnabled: true}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		c := model.Check{MonitorID: m.ID, CheckedAt: time.Now().Add(-time.Minute), Success: ok, StatusCode: 200, TotalMs: 30}
		if !ok {
			c.StatusCode, c.Error = 503, "statut 503"
		}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
		g, err := store.CreateGroup(ctx, "test-dash L"+name, nil)
		if err != nil {
			t.Fatal(err)
		}
		store.SetGroupDomains(ctx, g.ID, []model.ID{m.DomainID})
		groups[name] = g.ID
	}
	if _, err := store.CreateDependency(ctx, groups["api"], groups["auth"], "jetons", true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateDependency(ctx, groups["boutique"], groups["api"], "", true); err != nil {
		t.Fatal(err)
	}
	s := New(store, "k", "", mail.Config{})
	read := func() *model.DashGroups {
		req := httptest.NewRequest("GET", "/api/admin/dashboard?only=groups", nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var d model.Dashboard
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || d.Groups == nil {
			t.Fatalf("lecture : %d %s", w.Code, w.Body.String())
		}
		return d.Groups
	}
	g := read()
	linked := map[string]model.DashLinked{}
	for _, l := range g.Linked {
		linked[l.Name] = l
	}
	api, bou := linked["test-dash Lapi"], linked["test-dash Lboutique"]
	if api.ID != groups["api"] || !api.Direct || api.TargetName != "test-dash Lauth" || api.TargetStatus != "down" || api.Label != "jetons" || !api.Required {
		t.Errorf("API : dépendance directe de l'authentification en échec : %+v", api)
	}
	if bou.ID != groups["boutique"] || bou.Direct || !slices.Equal(bou.Via, []string{"test-dash Lboutique", "test-dash Lapi", "test-dash Lauth"}) {
		t.Errorf("Boutique : dépendance indirecte, chemin Boutique → API → Authentification : %+v", bou)
	}
	if _, in := linked["test-dash Lauth"]; in {
		t.Errorf("le groupe en échec n'est pas « dépendance affectée » : il est affecté lui-même")
	}
	for _, it := range g.Items {
		if it.Name == "test-dash Lapi" || it.Name == "test-dash Lboutique" {
			t.Errorf("une dépendance affectée ne compte pas parmi les groupes affectés : %+v", it)
		}
	}
	// Couche coupée : rien n'est rendu, les dépendances restent déclarées.
	if err := store.SetDependencies(ctx, false); err != nil {
		t.Fatal(err)
	}
	if g := read(); len(g.Linked) != 0 || g.LinkedTotal != 0 {
		t.Errorf("couche coupée : %+v", g.Linked)
	}
}
