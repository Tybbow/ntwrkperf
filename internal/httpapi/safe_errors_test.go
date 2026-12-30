package httpapi

import (
	"context"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/secrets"
)

// Les mesures, les incidents, les inspections et les pages enregistrés avant le masquage gardent leur texte dans la base. Aucune
// lecture ne le rend : le test insère de tels textes, puis lit toutes les routes GET du serveur, telles que server.go les déclare,
// sans compte et avec la clé d'API.
func TestOldErrorsAreMaskedEverywhere(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	store.Secrets, _ = secrets.New("cle-de-test-pour-les-canaux")
	ctx := context.Background()
	now := time.Now()
	const secret = "VALEUR-SECRETE"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	cleanup := func() {
		exec(`DELETE FROM channels WHERE name = 'essai-masquage'`)
		exec(`DELETE FROM domains WHERE name = 'masquage.example'`)
		exec(`DELETE FROM tls_reports WHERE host = 'masquage.example'`)
	}
	cleanup()
	defer cleanup()

	m := model.Monitor{Name: "Masquage", URL: "https://masquage.example/", Enabled: true, AlertEnabled: true, FailureThreshold: 1, FollowRedirects: true}
	if err := store.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	const old = `Get "https://connexion.example/retour?ticket=` + secret + `": dial tcp: lookup connexion.example on 1.1.1.1:53: no such host`
	insert := func(minutes int, text string, code int) {
		t.Helper()
		exec(`INSERT INTO checks (monitor_id, checked_at, success, status_code, error, dns_ms, total_ms) VALUES ($1, $2, false, $3, $4, 5, 5)`,
			m.ID, now.Add(-time.Duration(minutes)*time.Minute), code, text)
	}
	// Trois anciens messages qui ne diffèrent que par la valeur du ticket, et deux d'une autre forme.
	insert(30, old, 0)
	insert(20, strings.Replace(old, secret, secret+"-2", 1), 0)
	insert(12, `$.cle == "`+secret+`" : condition non remplie`, 200)
	insert(11, `Get "http://masquage.example/": net/http: HTTP/1.x transport connection broken: malformed MIME header line: X-Jeton `+secret, 0)
	insert(1, strings.Replace(old, secret, secret+"-3", 1), 0)
	ch, err := store.CreateChannel(ctx, db.ChannelInput{Name: "essai-masquage", Kind: "webhook", Enabled: true, AllDomains: true,
		Config: channel.Config{URL: "https://recepteur.example/"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.StartIncident(ctx, m.ID, "down", old, now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO tls_reports (host, port, target_ip, checked_at, last_error) VALUES ('masquage.example', '443', '', now(), $1)`, old)
	page, raw, err := probe.EncodeTrace(probe.Trace{Proto: "HTTP/1.1", Status: 200, Body: []byte("page"),
		Headers: []probe.Header{{Name: "Location", Value: "/retour?ticket=" + secret}, {Name: "X-Api-Key", Value: secret}}})
	if err != nil {
		t.Fatal(err)
	}
	recent, err := store.RecentChecks(ctx, []model.ID{m.ID}, 1)
	if err != nil || len(recent[m.ID]) != 1 {
		t.Fatalf("dernière mesure : %+v, %v", recent, err)
	}
	last := recent[m.ID][0]
	if err := store.InsertTrace(ctx, last, raw, false, page); err != nil {
		t.Fatal(err)
	}

	src, err := os.ReadFile("server.go")
	if err != nil {
		t.Fatal(err)
	}
	h := New(store, "clé", "", mail.Config{}).Handler()
	masked := map[string]bool{}
	routes := regexp.MustCompile(`"GET (/api/[^"]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 50 {
		t.Fatalf("%d routes GET lues dans server.go", len(routes))
	}
	for _, r := range routes {
		route := r[1]
		path := strings.ReplaceAll(route, "{check}", last.ID.String())
		id := m.ID
		if strings.HasPrefix(route, "/api/domains/") {
			id = m.DomainID
		}
		path = strings.ReplaceAll(path, "{id}", id.String())
		for _, query := range []string{"range=24h", "range=24h&format=json"} {
			for _, key := range []string{"clé", ""} {
				if strings.HasPrefix(route, "/api/logs/") {
					continue // les journaux de la machine, vérifiés dans internal/logging
				}
				req := httptest.NewRequest("GET", path+"?"+query, nil)
				if key != "" {
					req.Header.Set("X-API-Key", key)
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				body := w.Body.String()
				if strings.Contains(body, secret) {
					at := strings.Index(body, secret)
					t.Errorf("GET %s?%s (clé d'API : %v) rend la valeur : …%s…", route, query, key != "", body[max(0, at-80):min(len(body), at+40)])
				}
				if strings.Contains(body, "[masqué]") {
					masked[route] = true
				}
			}
		}
	}
	// Les lectures qui montrent l'erreur la montrent toujours, sans la valeur : le test ne passe pas parce qu'elles seraient vides.
	for _, route := range []string{"/api/monitors", "/api/monitors/{id}", "/api/monitors/{id}/checks", "/api/monitors/{id}/errors",
		"/api/monitors/{id}/export", "/api/monitors/{id}/checks/{check}/trace", "/api/monitors/{id}/tls", "/api/domains/{id}", "/api/incidents",
		"/api/admin/dashboard"} {
		if !masked[route] {
			t.Errorf("GET %s ne montre pas l'erreur masquée", route)
		}
	}

	// Les messages qui ne différaient que par la valeur du ticket forment un seul groupe.
	groups, err := store.ErrorGroups(ctx, m.ID, now.Add(-time.Hour), now)
	if err != nil || len(groups) != 3 || groups[0].Count != 3 || !strings.Contains(groups[0].Error, "ticket=[masqué]") {
		t.Fatalf("groupes d'erreurs : %+v, %v", groups, err)
	}
	if span := groups[0].Last.Sub(groups[0].First); span < 28*time.Minute {
		t.Errorf("le groupe doit couvrir ses trois mesures : %s", span)
	}

	// Les alertes, par e-mail comme par un connecteur, lisent l'incident : même règle.
	ch.CreatedAt = now.Add(-time.Hour) // un connecteur n'annonce que les incidents nés après lui
	byChannel, err := store.ChannelNotices(ctx, ch)
	if err != nil {
		t.Fatal(err)
	}
	byMail, err := store.PendingNotices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for name, notices := range map[string][]db.Notice{"connecteur": byChannel, "e-mail": byMail} {
		i := slices.IndexFunc(notices, func(n db.Notice) bool { return n.MonitorID == m.ID })
		if i < 0 || strings.Contains(notices[i].LastError, secret) || !strings.Contains(notices[i].LastError, "ticket=[masqué]") {
			t.Errorf("alerte par %s : %+v", name, notices)
		}
	}
}
