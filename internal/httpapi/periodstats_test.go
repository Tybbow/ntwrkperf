package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Jeu de contrôle : une page d'accueil à 24/24 sur les dernières 24 h et 108/144 sur les six jours d'avant donne 132/168 sur
// 7 jours (78,57 %), et 100 % sur 24 h. Un domaine sans page d'accueil (1/1 et 0/9) vaut 50 %, la moyenne de ses URL, et pas
// 10 %. Les champs suffixés _24h ne changent pas de sens.
func TestDomainsPeriodStats(t *testing.T) {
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
	ctx := context.Background()
	if err := model.UseIDKey([]byte("une-clé-de-test-assez-longue")); err != nil {
		t.Fatal(err)
	}
	clean := func() { conn.Exec(`DELETE FROM domains WHERE name LIKE 'test-stats-%'`) }
	clean()
	t.Cleanup(clean)
	mk := func(url string, home bool) *model.Monitor {
		m := &model.Monitor{Name: url, URL: url, Enabled: true, IsHome: home, IntervalSeconds: 3600}
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	now := time.Now().UTC()
	for d := 0; d <= 8; d++ {
		if err := store.EnsurePartition(ctx, now.AddDate(0, 0, -d)); err != nil {
			t.Fatal(err)
		}
	}
	add := func(m *model.Monitor, ago time.Duration, ok bool, ms float64) {
		c := &model.Check{MonitorID: m.ID, CheckedAt: now.Add(-ago), Success: ok, StatusCode: 200, TotalMs: ms}
		if !ok {
			c.StatusCode = 503
		}
		if err := store.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	home, page := mk("https://test-stats-a.example/", true), mk("https://test-stats-a.example/api", false)
	for i := 0; i < 168; i++ { // une mesure par heure pendant 7 jours : les 24 dernières réussissent, puis 108 sur 144
		add(home, time.Duration(i)*time.Hour+10*time.Minute, i < 24 || i%4 != 0, float64(100+i))
	}
	for i := 0; i < 50; i++ {
		add(page, time.Duration(i)*20*time.Minute+5*time.Minute, i%2 == 0, 50)
	}
	one, nine := mk("https://test-stats-b.example/un", false), mk("https://test-stats-b.example/neuf", false)
	add(one, time.Hour, true, 10)
	for i := 0; i < 9; i++ {
		add(nine, time.Duration(i+1)*time.Hour, false, 10)
	}
	empty := mk("https://test-stats-c.example/", true)

	s := New(store, "k", "", mail.Config{})
	get := func(path string, out any) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("%s : %d %s", path, w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	type row struct {
		ID            string
		Checks        int
		Successes     int
		UptimePct     *float64 `json:"uptime_pct"`
		UptimeSource  string   `json:"uptime_source"`
		UptimeURLsPct *float64 `json:"uptime_urls_pct"`
		P95TotalMs    *float64 `json:"p95_total_ms"`
		Uptime24h     *float64 `json:"uptime_24h"`
	}
	type answer struct {
		row
		Since, Until time.Time
		Domains      []row
		URLs         []row
	}
	find := func(list []row, id model.ID) row {
		t.Helper()
		for _, x := range list {
			if x.ID == id.String() {
				return x
			}
		}
		t.Fatalf("%s absent", id)
		return row{}
	}
	is := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || math.Abs(*got-want) > 0.005 {
			t.Errorf("%s : %v, attendu %v", name, got, want)
		}
	}
	read := func(rng string) answer {
		t.Helper()
		var a answer
		get("/api/domains/stats?range="+rng, &a)
		return a
	}
	is("24 h", find(read("24h").Domains, home.DomainID).UptimePct, 100)
	week := read("7d")
	a := find(week.Domains, home.DomainID)
	is("7 jours", a.UptimePct, 78.57)
	if a.UptimeSource != "home" || a.Checks != 218 || a.Successes != 132+25 {
		t.Errorf("7 jours : source %s, %d/%d", a.UptimeSource, a.Successes, a.Checks)
	}
	if a.P95TotalMs == nil {
		t.Error("7 jours : p95 absent")
	}
	is("retour à 24 h", find(read("24h").Domains, home.DomainID).UptimePct, 100)

	b := find(week.Domains, one.DomainID)
	is("sans page d'accueil", b.UptimePct, 50)
	is("sans page d'accueil, moyenne", b.UptimeURLsPct, 50)
	if b.UptimeSource != "urls" || b.Checks != 10 || b.Successes != 1 {
		t.Errorf("sans page d'accueil : source %s, %d/%d", b.UptimeSource, b.Successes, b.Checks)
	}
	if c := find(week.Domains, empty.DomainID); c.UptimePct != nil || c.P95TotalMs != nil || c.Checks != 0 {
		t.Errorf("aucune mesure : %+v", c)
	}

	// fields=counts : les mêmes taux, sans le p95.
	var light answer
	get("/api/domains/stats?range=7d&fields=counts", &light)
	l := find(light.Domains, home.DomainID)
	is("fields=counts", l.UptimePct, 78.57)
	if l.P95TotalMs != nil {
		t.Errorf("fields=counts : p95 %v", *l.P95TotalMs)
	}

	// Le détail du domaine donne les mêmes chiffres, et ceux de chaque URL. 0 sur 9 : 0 %.
	var d answer
	get("/api/domains/"+home.DomainID.String()+"/stats?range=7d", &d)
	is("détail du domaine", d.UptimePct, 78.57)
	is("détail, page d'accueil", find(d.URLs, home.ID).UptimePct, 78.57)
	is("détail, autre URL", find(d.URLs, page.ID).UptimePct, 50)
	if *d.P95TotalMs != *a.P95TotalMs {
		t.Errorf("p95 du détail %v, de la liste %v", *d.P95TotalMs, *a.P95TotalMs)
	}
	get("/api/domains/"+one.DomainID.String()+"/stats?range=7d", &d)
	is("aucune réussite", find(d.URLs, nine.ID).UptimePct, 0)

	// Les champs sur 24 h restent sur 24 h, et les 13 périodes proposées rendent leurs bornes exactes.
	var list []row
	get("/api/domains", &list)
	is("uptime_24h", find(list, home.DomainID).Uptime24h, 100)
	for rng, want := range map[string]time.Duration{"15m": 15 * time.Minute, "30m": 30 * time.Minute, "1h": time.Hour, "2h": 2 * time.Hour,
		"4h": 4 * time.Hour, "6h": 6 * time.Hour, "12h": 12 * time.Hour, "24h": 24 * time.Hour, "48h": 48 * time.Hour, "72h": 72 * time.Hour,
		"7d": 168 * time.Hour, "14d": 336 * time.Hour, "30d": 720 * time.Hour} {
		if x := read(rng); x.Until.Sub(x.Since) != want {
			t.Errorf("%s : %v, attendu %v", rng, x.Until.Sub(x.Since), want)
		}
	}
}
