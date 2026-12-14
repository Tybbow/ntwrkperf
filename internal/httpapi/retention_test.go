package httpapi

import (
	"context"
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

func TestRetentionSettingsAPI(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier
	store := db.NewStore(conn)
	ctx := context.Background()
	old, had, _ := store.Setting(ctx, "retention")
	t.Cleanup(func() {
		if had {
			store.SetSetting(ctx, "retention", old)
		} else {
			store.ResetRetention(ctx)
		}
	})
	store.ResetRetention(ctx)
	s := New(store, "k", "", mail.Config{})
	call := func(method, path, body string) (int, map[string]any) {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}

	code, out := call("GET", "/api/settings/retention", "")
	if code != 200 || out["raw_days"] != 40.0 || out["hourly_days"] != 183.0 || out["daily_days"] != 0.0 || out["stored"] != false {
		t.Fatalf("GET : %d %v", code, out)
	}
	u, _ := out["usage"].(map[string]any)
	for _, tier := range []string{"raw", "hourly", "daily"} {
		v, _ := u[tier].(map[string]any)
		if v == nil || v["bytes"].(float64) <= 0 {
			t.Fatalf("usage de %s : %v (une table vide occupe tout de même de la place)", tier, u[tier])
		}
	}
	if code, _ = call("PUT", "/api/settings/retention", `{"raw_days":10,"hourly_days":5}`); code != 400 {
		t.Fatalf("des heures gardées moins longtemps que les mesures brutes doivent être refusées : %d", code)
	}
	code, out = call("PUT", "/api/settings/retention", `{"raw_days":60,"hourly_days":365,"daily_days":0}`)
	if code != 200 || out["raw_days"] != 60.0 || out["hourly_days"] != 365.0 || out["stored"] != true {
		t.Fatalf("PUT : %d %v", code, out)
	}
	// La tranche minimale suit la conservation : au-delà de 60 jours, des heures ; au-delà de 365, des jours.
	if got := s.minStep(ctx, time.Now().AddDate(0, 0, -30)); got != 0 {
		t.Errorf("30 jours : %v", got)
	}
	if got := s.minStep(ctx, time.Now().AddDate(0, 0, -90)); got != time.Hour {
		t.Errorf("90 jours : %v", got)
	}
	if got := s.minStep(ctx, time.Now().AddDate(0, 0, -400)); got != 24*time.Hour {
		t.Errorf("400 jours : %v", got)
	}
	req := httptest.NewRequest("GET", "/api/admin/tables", nil)
	req.Header.Set("X-API-Key", "k")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	var tables []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &tables); err != nil || rec.Code != 200 || len(tables) < 5 {
		t.Fatalf("tables : %d %v %s", rec.Code, err, rec.Body.String())
	}
	found := false
	for _, tb := range tables {
		if tb["name"] == "checks" {
			found = tb["partitions"].(float64) >= 1
		}
		if strings.HasPrefix(tb["name"].(string), "checks_2") {
			t.Errorf("une partition apparaît comme une table : %v", tb["name"])
		}
	}
	if !found {
		t.Errorf("la table checks et ses partitions ne sont pas comptées : %v", tables)
	}
	code, out = call("DELETE", "/api/settings/retention", "")
	if code != 200 || out["raw_days"] != 40.0 || out["stored"] != false {
		t.Fatalf("DELETE : %d %v", code, out)
	}
}

func TestPeriodLastMonth(t *testing.T) {
	r := httptest.NewRequest("GET", "/x?range=last_month&tz=Europe/Paris", nil)
	from, to := period(r)
	loc, _ := time.LoadLocation("Europe/Paris")
	now := time.Now().In(loc)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)
	if !to.Equal(first) || !from.Equal(first.AddDate(0, -1, 0)) {
		t.Fatalf("last_month : %v → %v, attendu %v → %v", from, to, first.AddDate(0, -1, 0), first)
	}
	// 365 jours sont acceptés, au-delà on revient à 24 h.
	if d := rangeDuration("365d"); d != 365*24*time.Hour {
		t.Errorf("365d : %v", d)
	}
	if d := rangeDuration("400d"); d != 24*time.Hour {
		t.Errorf("400d : %v", d)
	}
}

// L'export lit aussi les résumés par heure et par jour (precision=hour ou day) : de quoi relever un mois dont les mesures
// brutes ont été purgées.
func TestExportSummaries(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier
	store := db.NewStore(conn)
	ctx := context.Background()
	if err := store.UseIDKey(ctx); err != nil {
		t.Fatal(err)
	}
	m := &model.Monitor{Name: "export-resumes", URL: "https://export-resumes.example/", Enabled: true}
	if err := store.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`DELETE FROM checks_hourly`)
	conn.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		conn.Exec(`DELETE FROM domains WHERE name = 'export-resumes.example'`)
		conn.Exec(`DELETE FROM checks_hourly`)
		conn.Exec(`DELETE FROM checks_daily`)
	})
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3).Add(10 * time.Hour)
	for i, total := range []float64{100, 200, 300} {
		c := &model.Check{MonitorID: m.ID, CheckedAt: day.Add(time.Duration(i) * 10 * time.Minute), Success: true, StatusCode: 200, TotalMs: total}
		if err := store.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	s := New(store, "k", "", mail.Config{})
	get := func(query string) (int, string) {
		req := httptest.NewRequest("GET", "/api/monitors/"+m.ID.String()+"/export?"+query, nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}

	code, body := get("range=7d&precision=hour")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if code != 200 || len(lines) != 2 || !strings.HasPrefix(lines[0], "heure_utc,requetes,reussies") {
		t.Fatalf("heures : %d %q", code, body)
	}
	cells := strings.Split(lines[1], ",")
	if cells[0] != day.Format(time.RFC3339) || cells[1] != "3" || cells[2] != "3" || cells[9] != "200" || cells[12] != "100" || cells[13] != "300" {
		t.Fatalf("ligne d'une heure : %q", lines[1])
	}
	code, body = get("range=7d&precision=day")
	if lines = strings.Split(strings.TrimSpace(body), "\n"); code != 200 || len(lines) != 2 || !strings.HasPrefix(lines[1], day.Truncate(24*time.Hour).Format(time.RFC3339)+",3,3") {
		t.Fatalf("jours : %d %q", code, body)
	}
	code, body = get("range=7d&precision=day&format=json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(body), &rows); err != nil || code != 200 || len(rows) != 1 || rows[0]["checks"] != 3.0 || rows[0]["max_total_ms"] != 300.0 {
		t.Fatalf("JSON : %d %v %q", code, err, body)
	}
	// Sans cumuls d'une heure (conservation à 0), les heures se calculent depuis les mesures brutes.
	conn.Exec(`DELETE FROM checks_hourly`)
	if code, body = get("range=7d&precision=hour"); code != 200 || len(strings.Split(strings.TrimSpace(body), "\n")) != 2 ||
		!strings.Contains(body, day.Format(time.RFC3339)+",3,3") {
		t.Fatalf("heures sans cumuls : %d %q", code, body)
	}
	// Les mesures brutes restent le défaut.
	if code, body = get("range=7d"); code != 200 || !strings.HasPrefix(body, "heure_utc,succes,code") {
		t.Fatalf("brut par défaut : %d %q", code, body)
	}
	if code, _ = get("range=7d&precision=minute"); code != 400 {
		t.Fatalf("précision inconnue : %d", code)
	}
}

// /api/overview dit si le service de mesure tourne : le bandeau du site s'en sert, pour tous les visiteurs.
func TestOverviewCheckerState(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier
	store := db.NewStore(conn)
	ctx := context.Background()
	old, had, _ := store.Setting(ctx, "checker_heartbeat")
	t.Cleanup(func() {
		if had {
			store.SetSetting(ctx, "checker_heartbeat", old)
		} else {
			store.DeleteSetting(ctx, "checker_heartbeat")
		}
	})
	s := New(store, "k", "", mail.Config{})
	state := func() string {
		req := httptest.NewRequest("GET", "/api/overview", nil)
		req.Header.Set("X-API-Key", "k")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		var o struct {
			Checker string `json:"checker"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil || w.Code != 200 {
			t.Fatalf("overview : %d %v %s", w.Code, err, w.Body.String())
		}
		return o.Checker
	}
	now := time.Now().UTC()
	store.DeleteSetting(ctx, "checker_heartbeat")
	if got := state(); got != "" {
		t.Errorf("jamais de battement : %q (un checker qui n'a jamais démarré n'est pas « arrêté »)", got)
	}
	store.Beat(ctx, db.Heartbeat{At: now.Add(-10 * time.Second), Started: now.Add(-time.Hour)})
	if got := state(); got != "" {
		t.Errorf("battement récent : %q", got)
	}
	down := now.Add(-5 * time.Minute)
	store.Beat(ctx, db.Heartbeat{At: now.Add(-10 * time.Second), Started: now.Add(-time.Hour), NetworkDownSince: &down})
	if got := state(); got != "network" {
		t.Errorf("réseau interrompu : %q", got)
	}
	store.Beat(ctx, db.Heartbeat{At: now.Add(-10 * time.Minute), Started: now.Add(-time.Hour), NetworkDownSince: &down})
	if got := state(); got != "stopped" {
		t.Errorf("battement périmé : %q", got)
	}
}
