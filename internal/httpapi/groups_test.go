package httpapi

import (
	"encoding/json"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

func TestGroupsAPI(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-api-groupe%'`)
		conn.Exec(`DELETE FROM domains WHERE name = 'test-api-groupe.example'`)
	}
	clean()
	t.Cleanup(clean)
	m := &model.Monitor{Name: "g", URL: "https://test-api-groupe.example/", Enabled: true}
	if err := store.CreateMonitor(t.Context(), m); err != nil {
		t.Fatal(err)
	}
	dom := m.DomainID.String()

	s := New(store, "k", "", mail.Config{})
	call := func(method, path, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}

	code, raw := call("POST", "/api/groups", `{"name":"test-api-groupe A"}`)
	var g struct {
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		DomainIDs []string `json:"domain_ids"`
	}
	if json.Unmarshal(raw, &g); code != 201 || g.ID == "" || g.DomainIDs == nil || len(g.DomainIDs) != 0 {
		t.Fatalf("création : %d %s (domain_ids doit être une liste vide, pas null)", code, raw)
	}
	if code, raw = call("POST", "/api/groups", `{"name":"TEST-API-GROUPE a"}`); code != 400 || !strings.Contains(string(raw), "déjà") {
		t.Fatalf("nom en double : %d %s", code, raw)
	}
	if code, _ = call("POST", "/api/groups", `{"name":""}`); code != 400 {
		t.Fatalf("nom vide : %d", code)
	}
	if code, _ = call("POST", "/api/groups", `{"name":"x","autre":1}`); code != 400 {
		t.Fatalf("champ inconnu : %d", code)
	}

	if code, raw = call("PATCH", "/api/groups/"+g.ID, `{"name":"test-api-groupe B"}`); code != 200 || !strings.Contains(string(raw), "test-api-groupe B") {
		t.Fatalf("renommage : %d %s", code, raw)
	}
	if code, _ = call("PATCH", "/api/groups/"+g.ID, `{"name":""}`); code != 400 {
		t.Fatalf("renommage en nom vide : %d", code)
	}
	if code, _ = call("PATCH", "/api/groups/AAAAAAAAAA", `{"name":"x"}`); code != 404 {
		t.Fatalf("renommage d'un groupe inconnu : %d", code)
	}
	if code, raw = call("PUT", "/api/groups/"+g.ID+"/domains", `{"domain_ids":["`+dom+`"]}`); code != 200 || !strings.Contains(string(raw), dom) {
		t.Fatalf("ajout du domaine : %d %s", code, raw)
	}
	if code, _ = call("PUT", "/api/groups/"+g.ID+"/domains", `{"domain_ids":["AAAAAAAAAA"]}`); code != 400 {
		t.Fatalf("domaine inconnu : %d", code)
	}
	if code, _ = call("PUT", "/api/groups/AAAAAAAAAA/domains", `{"domain_ids":[]}`); code != 404 {
		t.Fatalf("groupe inconnu : %d", code)
	}
	if code, _ = call("PUT", "/api/groups/12/domains", `{"domain_ids":[]}`); code != 404 {
		t.Fatalf("identifiant qui est un nombre : %d, attendu 404", code)
	}

	code, raw = call("GET", "/api/groups", "")
	var list []struct {
		ID        string   `json:"id"`
		DomainIDs []string `json:"domain_ids"`
	}
	json.Unmarshal(raw, &list)
	found := false
	for _, x := range list {
		if x.ID == g.ID {
			found = len(x.DomainIDs) == 1 && x.DomainIDs[0] == dom
		}
	}
	if code != 200 || !found {
		t.Fatalf("liste : %d %s", code, raw)
	}

	if code, _ = call("DELETE", "/api/groups/"+g.ID, ""); code != 204 {
		t.Fatalf("suppression : %d", code)
	}
	if code, _ = call("DELETE", "/api/groups/"+g.ID, ""); code != 404 {
		t.Fatalf("seconde suppression : %d", code)
	}
	if code, _ = call("GET", "/api/domains/"+dom, ""); code != 200 {
		t.Fatalf("le domaine a disparu avec le groupe : %d", code)
	}
}

// Alertes d'un groupe, incidents, état global et historique.
func TestGroupAlertsAPI(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-api-alertes%'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('test-api-al-a.example', 'test-api-al-b.example', 'test-api-al-c.example')`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	var mons []*model.Monitor
	for _, n := range []string{"a", "b"} {
		m := &model.Monitor{Name: n, URL: "https://test-api-al-" + n + ".example/", Enabled: true, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		mons = append(mons, m)
	}
	add := func(m *model.Monitor, ok bool) {
		c := model.Check{MonitorID: m.ID, CheckedAt: time.Now(), Success: ok, StatusCode: 200, TotalMs: 40}
		if !ok {
			c.StatusCode, c.Error = 503, "statut 503"
		}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	add(mons[0], false) // A : en panne
	add(mons[1], true)  // B : en ligne

	s := New(store, "k", "", mail.Config{})
	call := func(method, path, body string, key bool) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if key { // l'API exige toujours la clé : c'est le relais web qui décide ce qu'un visiteur peut appeler
			req.Header.Set("X-API-Key", "k")
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	code, raw := call("POST", "/api/groups", `{"name":"test-api-alertes A"}`, true)
	var g model.Group
	if json.Unmarshal(raw, &g); code != 201 || g.Alerts.DownDomain != "any" || g.Alerts.Down {
		t.Fatalf("création : %d %s", code, raw)
	}
	id := g.ID.String()
	doms := `{"domain_ids":["` + mons[0].DomainID.String() + `","` + mons[1].DomainID.String() + `"]}`
	if code, raw = call("PUT", "/api/groups/"+id+"/domains", doms, true); code != 200 {
		t.Fatalf("domaines : %d %s", code, raw)
	}

	// Règles : les champs absents gardent leur valeur, une règle inconnue est refusée, la clé est obligatoire.
	if code, _ = call("PUT", "/api/groups/"+id+"/alerts", `{"down":true}`, false); code != 401 {
		t.Fatalf("sans clé : %d, attendu 401", code)
	}
	if code, raw = call("PUT", "/api/groups/"+id+"/alerts", `{"down":true,"down_group":"all"}`, true); code != 200 {
		t.Fatalf("règles : %d %s", code, raw)
	}
	json.Unmarshal(raw, &g)
	if !g.Alerts.Down || g.Alerts.DownGroup != "all" || g.Alerts.DownDomain != "any" || g.Alerts.Slow {
		t.Fatalf("règles relues : %+v", g.Alerts)
	}
	if code, _ = call("PUT", "/api/groups/"+id+"/alerts", `{"down_group":"peut-etre"}`, true); code != 400 {
		t.Fatalf("règle inconnue : %d, attendu 400", code)
	}
	if code, _ = call("PUT", "/api/groups/"+id+"/alerts", `{"autre":1}`, true); code != 400 {
		t.Fatalf("champ inconnu : %d, attendu 400", code)
	}
	if code, _ = call("PUT", "/api/groups/"+model.ID(999999999).String()+"/alerts", `{}`, true); code != 404 {
		t.Fatalf("groupe inconnu : %d, attendu 404", code)
	}

	// État global : en ET, un seul domaine en panne ne suffit pas, le décompte le dit quand même.
	type overview struct {
		ID              string `json:"id"`
		Domains         int    `json:"domains"`
		Monitors        int    `json:"monitors"`
		Status          string `json:"status"`
		DomainsDown     int    `json:"domains_down"`
		DomainsDegraded int    `json:"domains_degraded"`
		OpenIncident    string `json:"open_incident"`
		Counts          struct{ Up, Down int }
		Why             struct {
			Members, Counted int
			Down, Slow       []struct {
				ID    string `json:"id"`
				Group bool   `json:"group"`
			}
		} `json:"why"`
	}
	find := func() overview {
		code, raw := call("GET", "/api/groups/overview", "", true)
		var list []overview
		if code != 200 || json.Unmarshal(raw, &list) != nil {
			t.Fatalf("overview : %d %s", code, raw)
		}
		for _, o := range list {
			if o.ID == id {
				return o
			}
		}
		t.Fatalf("groupe absent : %s", raw)
		return overview{}
	}
	// Une URL en panne compte aussi comme « lente ou pire » : avec la règle de lenteur par défaut (OU), le groupe est ambre.
	if o := find(); o.Domains != 2 || o.Monitors != 2 || o.Status != "degraded" || o.DomainsDown != 1 || o.OpenIncident != "" {
		t.Fatalf("ET sur la panne : %+v", o)
	}
	call("PUT", "/api/groups/"+id+"/alerts", `{"slow_group":"all"}`, true) // ET aussi sur la lenteur : rien à signaler
	// Le groupe reste en ligne, et la carte peut dire pourquoi : un membre en panne sur deux comptés, la règle les demande tous.
	if o := find(); o.Status != "up" || o.DomainsDown != 1 || o.Why.Members != 2 || o.Why.Counted != 2 || len(o.Why.Down) != 1 || o.Why.Down[0].Group {
		t.Fatalf("ET partout : %+v", o)
	}
	call("PUT", "/api/groups/"+id+"/alerts", `{"down_group":"any","slow_group":"any"}`, true) // OU : un domaine suffit
	if o := find(); o.Status != "down" || o.DomainsDown != 1 {
		t.Fatalf("OU : %+v", o)
	}

	// Un domaine qui n'est dans aucun groupe apparaît sous « Sans groupe » (identifiant 0, jamais un vrai groupe).
	loose := &model.Monitor{Name: "c", URL: "https://test-api-al-c.example/", Enabled: true, FailureThreshold: 3}
	if err := store.CreateMonitor(ctx, loose); err != nil {
		t.Fatal(err)
	}
	code, raw = call("GET", "/api/groups/overview", "", true)
	var all []struct {
		Name      string `json:"name"`
		Ungrouped bool   `json:"ungrouped"`
		Domains   int    `json:"domains"`
	}
	json.Unmarshal(raw, &all)
	var sawLoose bool
	for _, o := range all {
		if o.Ungrouped {
			sawLoose = o.Name == "Sans groupe" && o.Domains >= 1
		}
	}
	if code != 200 || !sawLoose {
		t.Fatalf("entrée « Sans groupe » absente : %d %s", code, raw)
	}
	if code, raw = call("GET", "/api/groups/series?range=24h&points=24", "", true); code != 200 || !strings.Contains(string(raw), `"id"`) {
		t.Fatalf("séries avec « Sans groupe » : %d %s", code, raw)
	}

	// Incidents de groupe : lecture libre, filtrable par groupe et par état.
	if err := store.StartGroupIncident(ctx, g.ID, "down", "1 domaine sur 2 : test-api-al-a.example", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if o := find(); o.OpenIncident != "down" {
		t.Fatalf("incident ouvert absent de l'état : %+v", o)
	}
	code, raw = call("GET", "/api/groups/incidents?status=open&group_id="+id, "", true)
	var inc []model.GroupIncident
	if json.Unmarshal(raw, &inc); code != 200 || len(inc) != 1 || inc[0].Kind != "down" || inc[0].GroupName != "test-api-alertes A" || inc[0].ResolvedAt != nil {
		t.Fatalf("incidents : %d %s", code, raw)
	}
	if code, raw = call("GET", "/api/groups/incidents?status=resolved&group_id="+id, "", true); code != 200 || strings.TrimSpace(string(raw)) != "[]" {
		t.Fatalf("incidents résolus : %d %s", code, raw)
	}

	// Historique : une série par groupe, somme des comptes de ses domaines.
	code, raw = call("GET", "/api/groups/series?range=24h&points=24", "", true)
	// L'identifiant de « Sans groupe » (0) n'est pas celui d'un vrai groupe : on lit les identifiants comme du texte.
	var series []struct {
		ID      string `json:"id"`
		Buckets []struct {
			Checks    int `json:"checks"`
			Successes int `json:"successes"`
		} `json:"buckets"`
	}
	if json.Unmarshal(raw, &series) != nil || code != 200 || len(series) < 2 { // la base de test peut contenir d'autres groupes
		t.Fatalf("séries : %d %.200s (un groupe et « Sans groupe » attendus)", code, raw)
	}
	var checks, ok int
	for _, x := range series {
		if x.ID != id {
			continue
		}
		for _, b := range x.Buckets {
			checks += b.Checks
			ok += b.Successes
		}
	}
	if checks != 2 || ok != 1 {
		t.Fatalf("historique du groupe : %d requêtes dont %d réussies, attendu 2 dont 1", checks, ok)
	}
}

// S'abonner aux incidents d'un groupe : inscription, mail de confirmation, page des liens, désinscription.
func TestSubscribeToGroupAPI(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-api-abo%'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@abo-groupe.example'`)
	}
	clean()
	t.Cleanup(clean)
	g, err := store.CreateGroup(t.Context(), "test-api-abo Production", nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := mailtest.Start(t)
	s := New(store, "k", "", mail.Config{Host: srv.Host, Port: srv.Port, From: "n@abo-groupe.example", PublicURL: "https://suivi.example", Location: time.UTC})
	call := func(method, path, body string) (int, []byte) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.Bytes()
	}
	code, raw := call("POST", "/api/subscriptions", `{"email":"ana@abo-groupe.example","group_id":"`+g.ID.String()+`"}`)
	if code != 200 || !strings.Contains(string(raw), `"pending"`) {
		t.Fatalf("inscription : %d %s", code, raw)
	}
	msgs := srv.Messages()
	if len(msgs) != 1 || !strings.Contains(msgs[0].Body(), "à chaque panne du groupe « test-api-abo Production »") {
		t.Fatalf("mail de confirmation : %d message(s) %v", len(msgs), msgs)
	}
	// Le sujet est codé (RFC 2047) : on le décode avant de le lire.
	if subj, err := new(mime.WordDecoder).DecodeHeader(msgs[0].Header("Subject")); err != nil || subj != "Confirmez vos alertes pour le groupe « test-api-abo Production »" {
		t.Fatalf("sujet : %q %v", subj, err)
	}
	if code, _ = call("POST", "/api/subscriptions", `{"email":"ana@abo-groupe.example","group_id":"`+model.ID(999999999).String()+`"}`); code != 404 {
		t.Fatalf("groupe inconnu : %d, attendu 404", code)
	}
	subs, _ := store.ListSubscribers(t.Context())
	var token string
	for _, sub := range subs {
		if sub.Email == "ana@abo-groupe.example" {
			if len(sub.Groups) != 1 || sub.Groups[0].ID != g.ID {
				t.Fatalf("abonné : %+v", sub)
			}
			token = sub.Token
		}
	}
	if code, raw = call("POST", "/api/subscription/confirm", `{"token":"`+token+`"}`); code != 200 || !strings.Contains(string(raw), "test-api-abo Production") {
		t.Fatalf("confirmation : %d %s", code, raw)
	}
	code, raw = call("POST", "/api/subscription/unsubscribe", `{"token":"`+token+`","group_id":"`+g.ID.String()+`"}`)
	if code != 200 || !strings.Contains(string(raw), `"gone":true`) {
		t.Fatalf("désinscription du seul groupe suivi : %d %s (l'abonné ne suit plus rien)", code, raw)
	}
}

// La vue d'ensemble des alertes : règles, cases des URL, connecteurs et abonnés de chaque groupe.
func TestGroupAlertsOverviewAPI(t *testing.T) {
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
	box, _ := secrets.New("cle-de-test-pour-la-vue-alertes")
	store.Secrets = box
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-vue-alertes%'`)
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-vue-alertes%'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@vue-alertes.example'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('test-vue-a.example', 'test-vue-b.example')`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	mk := func(url string, down, slow bool) *model.Monitor {
		m := &model.Monitor{Name: "m", URL: url, Enabled: true, AlertEnabled: down, AlertSlow: slow, FailureThreshold: 3}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a, b := mk("https://test-vue-a.example/", true, false), mk("https://test-vue-b.example/", true, true)
	g, _ := store.CreateGroup(ctx, "test-vue-alertes Production", nil)
	store.SetGroupDomains(ctx, g.ID, []model.ID{a.DomainID})
	store.SetGroupAlerts(ctx, g.ID, model.GroupAlerts{Down: true, DownDomain: "all", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"})
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-vue-alertes Équipe", Kind: "slack", Enabled: true, GroupIDs: []model.ID{g.ID}, Config: channel.Config{URL: "https://hooks.example/a"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-vue-alertes Tous", Kind: "webhook", Enabled: true, AllDomains: true, Config: channel.Config{URL: "https://hooks.example/b"}}); err != nil {
		t.Fatal(err)
	}
	r1, _ := store.SubscribeGroup(ctx, "ana@vue-alertes.example", g.ID, "tok-vue-1")
	store.ConfirmSubscriber(ctx, r1.Subscriber.Token)
	store.SubscribeGroup(ctx, "bob@vue-alertes.example", g.ID, "tok-vue-2") // pas confirmé
	r3, _ := store.Subscribe(ctx, "tous@vue-alertes.example", 0, true, "tok-vue-3")
	store.ConfirmSubscriber(ctx, r3.Subscriber.Token)
	store.StartGroupIncident(ctx, g.ID, "down", "1 domaine sur 1", time.Now())

	s := New(store, "k", "", mail.Config{})
	req := httptest.NewRequest("GET", "/api/groups/alerts", nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("sans clé : %d, attendu 401", w.Code)
	}
	req = httptest.NewRequest("GET", "/api/groups/alerts", nil)
	req.Header.Set("X-API-Key", "k")
	w = httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var out db.GroupAlertsOverview
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var got *db.GroupAlertView
	for i := range out.Groups {
		if out.Groups[i].ID == g.ID {
			got = &out.Groups[i]
		}
	}
	if got == nil {
		t.Fatalf("groupe absent : %s", w.Body)
	}
	if !got.Alerts.Down || got.Alerts.DownDomain != "all" || got.URLs.Domains != 1 || got.URLs.URLs != 1 || got.URLs.AlertDown != 1 || got.URLs.AlertSlow != 0 ||
		got.OpenIncident != "down" || got.Subscribers != 1 || got.Pending != 1 || len(got.Channels) != 1 || got.Channels[0].Name != "test-vue-alertes Équipe" {
		t.Errorf("groupe : %+v", *got)
	}
	// Ce qui reçoit tout : le connecteur « tous les domaines » et l'abonné « tous les domaines », jamais comptés dans un groupe.
	var every bool
	for _, c := range out.Everyone.Channels {
		every = every || c.Name == "test-vue-alertes Tous"
	}
	if !every || out.Everyone.Subscribers < 1 {
		t.Errorf("tous : %+v", out.Everyone)
	}
	// Les domaines sans groupe : leurs URL et leurs cases.
	if out.Ungrouped.URLs < 1 || out.Ungrouped.AlertSlow < 1 {
		t.Errorf("sans groupe : %+v (b : %v)", out.Ungrouped, b.ID)
	}
}

// Ajouter une URL dans des groupes : le domaine de l'URL rejoint les groupes demandés, un groupe inconnu refuse tout.
func TestCreateMonitorInGroups(t *testing.T) {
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
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-ajout-groupe%'`)
		conn.Exec(`DELETE FROM domains WHERE name IN ('test-ajout-groupe.example', 'test-ajout-groupe-b.example')`)
	}
	clean()
	t.Cleanup(clean)
	ctx := t.Context()
	g1, _ := store.CreateGroup(ctx, "test-ajout-groupe A", nil)
	g2, _ := store.CreateGroup(ctx, "test-ajout-groupe B", nil)
	s := New(store, "k", "", mail.Config{})
	call := func(body string) (int, string) {
		req := httptest.NewRequest("POST", "/api/monitors", strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	members := func(id model.ID) []model.ID {
		g, err := store.GetGroup(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return g.DomainIDs
	}

	// Un groupe inconnu : refusé, et l'URL n'est pas créée.
	code, raw := call(`{"url":"https://test-ajout-groupe.example/","group_ids":["` + g1.ID.String() + `","` + model.ID(999999999).String() + `"]}`)
	if code != 400 || !strings.Contains(raw, "groupes n'existe pas") {
		t.Fatalf("groupe inconnu : %d %s", code, raw)
	}
	var n int
	conn.QueryRow(`SELECT count(*) FROM domains WHERE name = 'test-ajout-groupe.example'`).Scan(&n)
	if n != 0 {
		t.Fatal("rien ne doit être créé quand un groupe n'existe pas")
	}
	// Deux groupes : le domaine y est versé.
	code, raw = call(`{"url":"https://test-ajout-groupe.example/","group_ids":["` + g1.ID.String() + `","` + g2.ID.String() + `"]}`)
	if code != 201 {
		t.Fatalf("ajout : %d %s", code, raw)
	}
	var created model.MonitorView
	json.Unmarshal([]byte(raw), &created)
	for _, id := range []model.ID{g1.ID, g2.ID} {
		if got := members(id); len(got) != 1 || got[0] != created.DomainID {
			t.Fatalf("membres du groupe %v : %v", id, got)
		}
	}
	// Une seconde URL du même domaine, dans un seul groupe : le domaine garde ses autres groupes.
	if code, raw = call(`{"url":"https://test-ajout-groupe.example/api","group_ids":["` + g1.ID.String() + `"]}`); code != 201 {
		t.Fatalf("seconde URL : %d %s", code, raw)
	}
	if len(members(g1.ID)) != 1 || len(members(g2.ID)) != 1 {
		t.Fatalf("après la seconde URL : %v %v", members(g1.ID), members(g2.ID))
	}
	// Sans group_ids : comme avant, aucun groupe.
	code, raw = call(`{"url":"https://test-ajout-groupe-b.example/"}`)
	var other model.MonitorView
	json.Unmarshal([]byte(raw), &other)
	if code != 201 {
		t.Fatalf("sans groupe : %d %s", code, raw)
	}
	for _, id := range []model.ID{g1.ID, g2.ID} {
		for _, d := range members(id) {
			if d == other.DomainID {
				t.Fatal("une URL ajoutée sans groupe ne doit entrer dans aucun groupe")
			}
		}
	}
}

// « Tester sans enregistrer » reçoit le même corps que l'ajout, group_ids compris : il l'accepte et l'ignore.
func TestProbeAcceptsGroupIDs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	s := New(db.NewStore(conn), "k", "", mail.Config{})
	req := httptest.NewRequest("POST", "/api/probe", strings.NewReader(`{"url":"`+srv.URL+`/","name":"essai","group_ids":["`+model.ID(5).String()+`"]}`))
	req.Header.Set("X-API-Key", "k")
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"success":true`) {
		t.Fatalf("test avec group_ids : %d %s", w.Code, w.Body)
	}
}
