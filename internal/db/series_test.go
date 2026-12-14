package db

import (
	"context"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Une requête en échec dont une durée a été relevée (réponse 503, délai dépassé pendant le DNS…) compte dans les
// moyennes du graphique, comme dans le mode « données brutes » ; une requête sans aucune durée reste exclue.
func TestSeriesCountsMeasuredFailures(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()

	m := &model.Monitor{Name: "test-series", URL: "https://test-series.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(`DELETE FROM domains WHERE name = 'test-series.example'`)

	from := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	step := time.Hour
	add := func(at time.Time, ok bool, code int, errMsg string, ttfb, total float64) {
		c := &model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: code, Error: errMsg, TTFBMs: ttfb, TotalMs: total}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	// Tranche 1 : un succès (100 ms), un 503 (300 ms) et un délai dépassé (10 s) → moyenne 3466,67 ms ; une erreur
	// sans aucune durée (total 0) est ignorée.
	add(from.Add(1*time.Minute), true, 200, "", 80, 100)
	add(from.Add(2*time.Minute), false, 503, "statut 503", 250, 300)
	add(from.Add(3*time.Minute), false, 0, "timeout", 0, 10000)
	add(from.Add(4*time.Minute), false, 0, "dial tcp: lookup x: no such host", 0, 0)
	// Tranche 2 : uniquement des 503 → la tranche garde sa courbe.
	add(from.Add(step+time.Minute), false, 503, "statut 503", 400, 500)

	got, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from, from.Add(2*step), step)
	if err != nil {
		t.Fatal(err)
	}
	b := got[0].Buckets
	if b[0].Checks != 4 || b[0].Successes != 1 {
		t.Fatalf("comptes inattendus : %d checks, %d réussis", b[0].Checks, b[0].Successes)
	}
	if b[0].AvgTotalMs == nil || math.Abs(*b[0].AvgTotalMs-10400.0/3) > 0.01 {
		t.Fatalf("moyenne de la tranche 1 : %v, attendu 3466,67 (succès, 503 et délai dépassé ; pas l'erreur sans durée)", b[0].AvgTotalMs)
	}
	if b[0].MaxTotalMs == nil || *b[0].MaxTotalMs != 10000 {
		t.Fatalf("maximum de la tranche 1 : %v, attendu 10000", b[0].MaxTotalMs)
	}
	if b[1].AvgTotalMs == nil || *b[1].AvgTotalMs != 500 {
		t.Fatalf("tranche de 503 seuls : %v, attendu 500", b[1].AvgTotalMs)
	}
}

// Le filtre par code HTTP ne garde que les checks demandés (classe 2xx, ou codes précis), et StatusCodes les compte.
func TestSeriesStatusFilter(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()

	m := &model.Monitor{Name: "filtre", URL: "https://test-codes.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer s.DeleteMonitor(ctx, m.ID)
	from := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	for i, code := range []int{200, 200, 404, 503, 0} {
		c := model.Check{MonitorID: m.ID, CheckedAt: from.Add(time.Duration(i) * time.Minute), StatusCode: code, Success: code == 200, TotalMs: 10}
		if err := s.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	count := func(f StatusFilter) int {
		got, err := s.SeriesWhere(ctx, ByMonitor, []model.ID{m.ID}, from, from.Add(time.Hour), time.Hour, f)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, b := range got[0].Buckets {
			n += b.Checks
		}
		return n
	}
	for _, c := range []struct {
		name string
		f    StatusFilter
		want int
	}{
		{"aucun filtre", StatusFilter{}, 5},
		{"2xx", StatusFilter{Classes: []int{2}}, 2},
		{"4xx et 5xx", StatusFilter{Classes: []int{4, 5}}, 2},
		{"404 seul", StatusFilter{Codes: []int{404}}, 1},
		{"sans réponse", StatusFilter{Classes: []int{0}}, 1},
		{"2xx + 503", StatusFilter{Classes: []int{2}, Codes: []int{503}}, 3},
	} {
		if got := count(c.f); got != c.want {
			t.Errorf("%s : %d checks, attendu %d", c.name, got, c.want)
		}
	}
	codes, err := s.StatusCodes(ctx, m.ID, from, from.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	want := []model.CodeCount{{Code: 0, Count: 1}, {Code: 200, Count: 2}, {Code: 404, Count: 1}, {Code: 503, Count: 1}}
	if !slices.Equal(codes, want) {
		t.Errorf("StatusCodes = %v, attendu %v", codes, want)
	}
}

// SeriesCounts rend les mêmes comptes que Series (requêtes, réussies, au-delà d'un seuil), sans les durées.
// ListChecks accepte toutes les combinaisons de bornes, présentes ou absentes.
func TestSeriesCountsAndListChecksBounds(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()

	maxTTFB := 100.0
	m := &model.Monitor{Name: "test-counts", URL: "https://test-counts.example/", Enabled: true, MaxTTFBMs: &maxTTFB}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(`DELETE FROM domains WHERE name = 'test-counts.example'`)

	from := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	step := time.Hour
	add := func(at time.Time, ok bool, code int, ttfb float64) {
		c := &model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: code, TTFBMs: ttfb, TotalMs: ttfb + 20}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	add(from.Add(1*time.Minute), true, 200, 50)
	add(from.Add(2*time.Minute), true, 200, 150) // au-delà du seuil de TTFB
	add(from.Add(3*time.Minute), false, 503, 30)
	add(from.Add(step+time.Minute), true, 200, 60)
	add(from.Add(2*step+time.Minute), true, 200, 200) // au-delà du seuil

	to := from.Add(3 * step)
	full, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from, to, step)
	if err != nil {
		t.Fatal(err)
	}
	light, err := s.SeriesCounts(ctx, ByMonitor, []model.ID{m.ID}, from, to, step)
	if err != nil {
		t.Fatal(err)
	}
	if len(light[0].Buckets) != len(full[0].Buckets) {
		t.Fatalf("%d tranches allégées pour %d complètes", len(light[0].Buckets), len(full[0].Buckets))
	}
	for i, b := range full[0].Buckets {
		l := light[0].Buckets[i]
		if l.Checks != b.Checks || l.Successes != b.Successes || l.Violations != b.Violations || !l.T.Equal(b.T) {
			t.Fatalf("tranche %d : allégée %+v, complète %+v", i, l, b)
		}
		if l.AvgTotalMs != nil || l.P95TotalMs != nil {
			t.Fatalf("tranche %d : la série allégée ne devrait avoir aucune durée", i)
		}
	}
	if b := light[0].Buckets[0]; b.Checks != 3 || b.Successes != 2 || b.Violations != 1 {
		t.Fatalf("tranche 0 : %d requêtes, %d réussies, %d au-delà du seuil (attendu 3, 2, 1)", b.Checks, b.Successes, b.Violations)
	}

	// Les bornes de ListChecks, seules ou ensemble : from inclusif, to et before exclusifs.
	before := from.Add(step + time.Minute)
	toBound := from.Add(2 * step)
	for _, c := range []struct {
		name             string
		from, to, before *time.Time
		want             int
	}{
		{"aucune borne", nil, nil, nil, 5},
		{"from seul", &from, nil, nil, 5},
		{"from inclusif", ptr(from.Add(1 * time.Minute)), nil, nil, 5},
		{"from après la première", ptr(from.Add(2 * time.Minute)), nil, nil, 4},
		{"to exclusif", nil, &toBound, nil, 4},
		{"before exclusif", nil, nil, &before, 3},
		{"from et before", &from, nil, &before, 3},
		{"from, to et before", ptr(from.Add(2 * time.Minute)), &toBound, &before, 2},
	} {
		got, err := s.ListChecks(ctx, m.ID, c.from, c.to, c.before, 0, 1000)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		if len(got) != c.want {
			t.Fatalf("%s : %d requêtes, attendu %d", c.name, len(got), c.want)
		}
		if !slices.IsSortedFunc(got, func(a, b model.Check) int { return b.CheckedAt.Compare(a.CheckedAt) }) {
			t.Fatalf("%s : les requêtes ne vont pas de la plus récente à la plus ancienne", c.name)
		}
	}
	if got, _ := s.ListChecks(ctx, m.ID, nil, nil, nil, 0, 2); len(got) != 2 {
		t.Fatalf("limite : %d requêtes, attendu 2", len(got))
	}

	// Deux mesures à la même date, une par page : la page suivante (date et identifiant du dernier reçu) trouve l'autre.
	same := from.Add(10 * step)
	for range 2 {
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: same, Success: true}); err != nil {
			t.Fatal(err)
		}
	}
	first, err := s.ListChecks(ctx, m.ID, &same, nil, nil, 0, 1)
	if err != nil || len(first) != 1 {
		t.Fatalf("première page : %v %v", first, err)
	}
	next, err := s.ListChecks(ctx, m.ID, &same, nil, &first[0].CheckedAt, first[0].ID, 1)
	if err != nil || len(next) != 1 || next[0].ID == first[0].ID {
		t.Fatalf("page suivante à la même date : %v %v", next, err)
	}
}

func ptr[T any](v T) *T { return &v }

// Les statistiques partagent les requêtes en trois parts qui font 100 % : disponibles, indisponibles, en maintenance.
func TestStatsMaintenanceShares(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := NewStore(conn)
	ctx := context.Background()
	m := &model.Monitor{Name: "test-parts", URL: "https://test-parts.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(`DELETE FROM domains WHERE name = 'test-parts.example'`)

	now := time.Now().UTC().Add(-time.Hour)
	i := 0
	add := func(n int, ok, maint bool, code int) {
		for ; n > 0; n-- {
			i++
			c := &model.Check{MonitorID: m.ID, CheckedAt: now.Add(time.Duration(i) * time.Second), Success: ok, Maintenance: maint, StatusCode: code, TotalMs: 100}
			if err := s.InsertCheck(ctx, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	add(6, true, false, 200)  // disponibles
	add(2, false, false, 503) // indisponibles
	add(2, true, true, 503)   // en maintenance : le site a répondu avec le mot de maintenance, la sonde les note réussies

	st, err := s.MonitorStats(ctx, m.ID, now.Add(-time.Minute), time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if st.Checks != 10 || st.Successes != 8 || st.Maintenance != 2 {
		t.Fatalf("comptes : %d requêtes, %d réussies, %d en maintenance (attendu 10, 8, 2)", st.Checks, st.Successes, st.Maintenance)
	}
	if st.UpPct == nil || st.DownPct == nil || st.MaintenancePct == nil || *st.UpPct != 60 || *st.DownPct != 20 || *st.MaintenancePct != 20 {
		t.Fatalf("parts : %v %v %v (attendu 60, 20, 20)", st.UpPct, st.DownPct, st.MaintenancePct)
	}
	if st.UptimePct == nil || *st.UptimePct != 80 {
		t.Fatalf("uptime_pct : %v (inchangé : réussies sur requêtes, soit 80)", st.UptimePct)
	}

	// Sans aucune requête, pas de parts.
	empty, err := s.MonitorStats(ctx, m.ID, now.Add(-48*time.Hour), now.Add(-47*time.Hour))
	if err != nil || empty.UpPct != nil || empty.DownPct != nil || empty.MaintenancePct != nil {
		t.Fatalf("période vide : %+v %v", empty, err)
	}
}
