package db

import (
	"encoding/json"
	"math"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"monitoring/internal/model"
)

func utc(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.UTC)
}

// Transparence des bornes : ce que le plan de lecture couvre, en UTC et en [de, à[. Chaque cas décrit la période demandée,
// le plan (frontières entre les trois résolutions, comme les calcule planTiers) et ce que les statistiques ont réellement lu.
func TestPlanCoverage(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("fuseau Europe/Paris indisponible")
	}
	type seg struct {
		res      string
		from, to time.Time
	}
	cases := []struct {
		name     string
		from, to time.Time
		plan     tierPlan
		segs     []seg
		adjusted bool
	}{
		{"1 brut seul, période quelconque", utc(2026, 1, 1, 0, 37), utc(2026, 1, 1, 9, 12), tierPlan{utc(2026, 1, 1, 0, 37), utc(2026, 1, 1, 0, 37)},
			[]seg{{"raw", utc(2026, 1, 1, 0, 37), utc(2026, 1, 1, 9, 12)}}, false},
		{"2 heures seules, période non alignée (le cas de l'énoncé)", utc(2026, 1, 1, 0, 30), utc(2026, 1, 1, 1, 30), tierPlan{utc(2026, 1, 1, 0, 30), utc(2026, 1, 1, 1, 30)},
			[]seg{{"hourly", utc(2026, 1, 1, 1, 0), utc(2026, 1, 1, 2, 0)}}, true},
		{"2 bis heures seules, période alignée", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 2, 0), tierPlan{utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 2, 0)},
			[]seg{{"hourly", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 2, 0)}}, false},
		{"3 jours seuls, alignés", utc(2026, 1, 1, 0, 0), utc(2026, 1, 4, 0, 0), tierPlan{utc(2026, 1, 4, 0, 0), utc(2026, 1, 4, 0, 0)},
			[]seg{{"daily", utc(2026, 1, 1, 0, 0), utc(2026, 1, 4, 0, 0)}}, false},
		{"3 bis jours seuls, début en cours de journée", utc(2026, 1, 1, 12, 0), utc(2026, 1, 4, 0, 0), tierPlan{utc(2026, 1, 4, 0, 0), utc(2026, 1, 4, 0, 0)},
			[]seg{{"daily", utc(2026, 1, 2, 0, 0), utc(2026, 1, 4, 0, 0)}}, true},
		{"4 brut et heures, alignés", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 6, 20), tierPlan{utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 4, 0)},
			[]seg{{"hourly", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 4, 0)}, {"raw", utc(2026, 1, 1, 4, 0), utc(2026, 1, 1, 6, 20)}}, false},
		{"4 bis brut et heures, début non aligné", utc(2026, 1, 1, 0, 30), utc(2026, 1, 1, 6, 20), tierPlan{utc(2026, 1, 1, 0, 30), utc(2026, 1, 1, 4, 0)},
			[]seg{{"hourly", utc(2026, 1, 1, 1, 0), utc(2026, 1, 1, 4, 0)}, {"raw", utc(2026, 1, 1, 4, 0), utc(2026, 1, 1, 6, 20)}}, true},
		{"5 jours et heures", utc(2026, 1, 1, 0, 0), utc(2026, 1, 3, 12, 0), tierPlan{utc(2026, 1, 2, 0, 0), utc(2026, 1, 3, 12, 0)},
			[]seg{{"daily", utc(2026, 1, 1, 0, 0), utc(2026, 1, 2, 0, 0)}, {"hourly", utc(2026, 1, 2, 0, 0), utc(2026, 1, 3, 12, 0)}}, false},
		{"6 jours, heures et brut, début non aligné", utc(2026, 1, 1, 6, 15), utc(2026, 1, 4, 9, 42), tierPlan{utc(2026, 1, 3, 0, 0), utc(2026, 1, 4, 8, 0)},
			[]seg{{"daily", utc(2026, 1, 2, 0, 0), utc(2026, 1, 3, 0, 0)}, {"hourly", utc(2026, 1, 3, 0, 0), utc(2026, 1, 4, 8, 0)}, {"raw", utc(2026, 1, 4, 8, 0), utc(2026, 1, 4, 9, 42)}}, true},
		{"6 bis jours, heures et brut, alignés au début", utc(2026, 1, 1, 0, 0), utc(2026, 1, 4, 9, 42), tierPlan{utc(2026, 1, 3, 0, 0), utc(2026, 1, 4, 8, 0)},
			[]seg{{"daily", utc(2026, 1, 1, 0, 0), utc(2026, 1, 3, 0, 0)}, {"hourly", utc(2026, 1, 3, 0, 0), utc(2026, 1, 4, 8, 0)}, {"raw", utc(2026, 1, 4, 8, 0), utc(2026, 1, 4, 9, 42)}}, false},
		// Un recouvrement (ou un trou) entre deux résolutions ne passe pas pour une période lue exactement.
		{"recouvrement entre les jours et les heures", utc(2026, 1, 1, 0, 0), utc(2026, 1, 3, 0, 0), tierPlan{utc(2026, 1, 2, 12, 0), utc(2026, 1, 3, 0, 0)},
			[]seg{{"daily", utc(2026, 1, 1, 0, 0), utc(2026, 1, 3, 0, 0)}, {"hourly", utc(2026, 1, 2, 12, 0), utc(2026, 1, 3, 0, 0)}}, true},
		// 12 : la fin est exclue, un « à » aligné ne lit pas la tranche suivante.
		{"12 fin alignée exclue", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 3, 0), tierPlan{utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 3, 0)},
			[]seg{{"hourly", utc(2026, 1, 1, 0, 0), utc(2026, 1, 1, 3, 0)}}, false},
		// 11 : le passage à l'heure d'hiver (Paris, 25 octobre 2026, 03:00 → 02:00). Les cumuls sont en UTC : la période de
		// Paris (minuit à minuit, 25 h) se lit en jours UTC, et le début (22:00 UTC la veille) glisse au minuit UTC suivant.
		{"11 changement d'heure", time.Date(2026, 10, 25, 0, 0, 0, 0, paris), time.Date(2026, 10, 26, 0, 0, 0, 0, paris),
			tierPlan{time.Date(2026, 10, 26, 0, 0, 0, 0, paris), time.Date(2026, 10, 26, 0, 0, 0, 0, paris)},
			[]seg{{"daily", utc(2026, 10, 25, 0, 0), utc(2026, 10, 26, 0, 0)}}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.plan.coverage(c.from, c.to)
			if len(got.Segments) != len(c.segs) {
				t.Fatalf("segments : %+v, attendu %d", got.Segments, len(c.segs))
			}
			var res []string
			for i, w := range c.segs {
				g := got.Segments[i]
				if g.Resolution != w.res || !g.From.Equal(w.from) || !g.To.Equal(w.to) || g.From.Location() != time.UTC {
					t.Fatalf("segment %d : %+v, attendu %s %s → %s (UTC)", i, g, w.res, w.from, w.to)
				}
				res = append(res, w.res)
			}
			if !reflect.DeepEqual(got.Resolutions, res) {
				t.Fatalf("résolutions %v, attendu %v", got.Resolutions, res)
			}
			if !got.EffectiveFrom.Equal(c.segs[0].from) || !got.EffectiveTo.Equal(c.segs[len(c.segs)-1].to) {
				t.Fatalf("bornes effectives %s → %s", got.EffectiveFrom, got.EffectiveTo)
			}
			if got.BoundsAdjusted != c.adjusted {
				t.Fatalf("bounds_adjusted = %v, attendu %v", got.BoundsAdjusted, c.adjusted)
			}
		})
	}
	// Sans segment (période vide) : les bornes demandées, aucune résolution, rien d'ajusté.
	e := tierPlan{utc(2026, 1, 1, 5, 0), utc(2026, 1, 1, 5, 0)}.coverage(utc(2026, 1, 1, 5, 0), utc(2026, 1, 1, 5, 0))
	if len(e.Segments) != 0 || e.BoundsAdjusted || !e.EffectiveFrom.Equal(utc(2026, 1, 1, 5, 0)) || e.Resolutions == nil || e.Segments == nil {
		t.Fatalf("période vide : %+v (attendu des listes vides, non nulles)", e)
	}
}

// Le cas de l'énoncé : première heure en échec (60), deuxième en réussite (60), période demandée 00:30 - 01:30.
// Avant la purge des mesures brutes : 50 %, bornes demandées. Après, avec les seuls cumuls d'une heure : 100 % sur 01:00 - 02:00.
// Les valeurs statistiques sont celles du comportement existant : seules les bornes sont nouvelles.
func TestCoverageHourlyAfterPurge(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-bornes", URL: "https://test-bornes.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-bornes.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3)
	for i := 0; i < 120; i++ {
		ok := i >= 60
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: day.Add(time.Duration(i) * time.Minute), Success: ok,
			StatusCode: map[bool]int{true: 200, false: 503}[ok], TotalMs: 100}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := day.Add(30*time.Minute), day.Add(90*time.Minute)

	st, err := s.MonitorStats(ctx, m.ID, from, to)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Coverage
	if st.Checks != 60 || st.UptimePct == nil || *st.UptimePct != 50 {
		t.Fatalf("avant la purge : %d requêtes, disponibilité %v (attendu 60, 50 %%)", st.Checks, st.UptimePct)
	}
	if !c.EffectiveFrom.Equal(from) || !c.EffectiveTo.Equal(to) || c.BoundsAdjusted || !reflect.DeepEqual(c.Resolutions, []string{"raw"}) {
		t.Fatalf("avant la purge : %+v (attendu les bornes demandées, brut, non ajusté)", c)
	}

	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	st, err = s.MonitorStats(ctx, m.ID, from, to)
	if err != nil {
		t.Fatal(err)
	}
	c = st.Coverage
	if st.Checks != 60 || st.UptimePct == nil || *st.UptimePct != 100 {
		t.Fatalf("après la purge : %d requêtes, disponibilité %v (attendu 60, 100 %% : la tranche 01:00 - 02:00 entière)", st.Checks, st.UptimePct)
	}
	if !c.EffectiveFrom.Equal(day.Add(time.Hour)) || !c.EffectiveTo.Equal(day.Add(2*time.Hour)) || !c.BoundsAdjusted ||
		!reflect.DeepEqual(c.Resolutions, []string{"hourly"}) || len(c.Segments) != 1 {
		t.Fatalf("après la purge : %+v (attendu 01:00 - 02:00, heures, ajusté)", c)
	}
	// Les bornes demandées restent celles de since et until.
	if !st.Since.Equal(from) || !st.Until.Equal(to) {
		t.Fatalf("since %s, until %s : ce sont les bornes demandées", st.Since, st.Until)
	}
}

// Périodes sans mesure, avec une heure manquante, et fin exclue : l'absence de mesures n'est pas un ajustement des bornes.
func TestCoverageEmptyMissingAndExclusiveEnd(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-bornes-vides", URL: "https://test-bornes-vides.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-bornes-vides.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3)
	// 9 : aucune mesure.
	st, err := s.MonitorStats(ctx, m.ID, day, day.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Checks != 0 || st.Coverage.BoundsAdjusted || !st.Coverage.EffectiveFrom.Equal(day) || !st.Coverage.EffectiveTo.Equal(day.Add(3*time.Hour)) ||
		!reflect.DeepEqual(st.Coverage.Resolutions, []string{"raw"}) {
		t.Fatalf("sans mesure : %d requêtes, %+v", st.Checks, st.Coverage)
	}
	// 10 : des mesures à 00h et 02h seulement (rien à 01h) ; une mesure pile à la fin (03:00), qui n'est pas dans [de, à[.
	for _, h := range []int{0, 2, 3} {
		for i := 0; i < 10; i++ {
			if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: day.Add(time.Duration(h)*time.Hour + time.Duration(i)*time.Minute), Success: true,
				StatusCode: 200, TotalMs: 100}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	st, err = s.MonitorStats(ctx, m.ID, day, day.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c := st.Coverage
	// 20 requêtes (00h et 02h) : l'heure 03h commence à la borne exclusive, la tranche de 01h n'a pas de cumul.
	if st.Checks != 20 || c.BoundsAdjusted || !c.EffectiveFrom.Equal(day) || !c.EffectiveTo.Equal(day.Add(3*time.Hour)) ||
		!reflect.DeepEqual(c.Resolutions, []string{"hourly"}) {
		t.Fatalf("heure manquante : %d requêtes, %+v (attendu 20, bornes demandées lues en heures, non ajusté)", st.Checks, c)
	}
}

// 13 : les métadonnées décrivent ce qui a vraiment été lu. Une période qui mêle jours, heures et mesures brutes : le nombre
// de requêtes des statistiques est celui des mesures insérées dans les segments annoncés, et seulement elles.
func TestCoverageMatchesWhatWasRead(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-bornes-mixte", URL: "https://test-bornes-mixte.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-bornes-mixte.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	today := time.Now().UTC().Truncate(24 * time.Hour)
	start := today.AddDate(0, 0, -4)
	end := today.Add(5*time.Hour + 20*time.Minute) // fin non alignée
	var times []time.Time
	for at := start; at.Before(end); at = at.Add(10 * time.Minute) {
		times = append(times, at)
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 100}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	// La purge : les heures avant avant-hier, les mesures brutes avant hier midi (ce que fait la conservation).
	s.DB.Exec(`DELETE FROM checks_hourly WHERE t < $1`, today.AddDate(0, 0, -2))
	s.DB.Exec(`DELETE FROM checks WHERE monitor_id = $1 AND checked_at < $2`, m.ID, today.AddDate(0, 0, -1).Add(12*time.Hour))

	from := start.Add(6*time.Hour + 15*time.Minute)
	st, err := s.MonitorStats(ctx, m.ID, from, end)
	if err != nil {
		t.Fatal(err)
	}
	c := st.Coverage
	if len(c.Segments) < 2 || !c.BoundsAdjusted {
		t.Fatalf("période mixte attendue (jours, heures, brut) : %+v", c)
	}
	want := 0
	for _, at := range times {
		for _, sg := range c.Segments {
			if !at.Before(sg.From) && at.Before(sg.To) {
				want++
			}
		}
	}
	if st.Checks != want {
		t.Fatalf("%d requêtes lues, %d mesures dans les segments annoncés %+v", st.Checks, want, c.Segments)
	}
	for i, sg := range c.Segments {
		if i > 0 && !c.Segments[i-1].To.Equal(sg.From) {
			t.Fatalf("segments non contigus : %+v", c.Segments)
		}
	}
	got := []string{}
	for _, sg := range c.Segments {
		got = append(got, sg.Resolution)
	}
	if !sort.SliceIsSorted(c.Segments, func(i, j int) bool { return c.Segments[i].From.Before(c.Segments[j].From) }) ||
		!reflect.DeepEqual(got, c.Resolutions) || !c.EffectiveFrom.Equal(c.Segments[0].From) || !c.EffectiveTo.Equal(c.Segments[len(c.Segments)-1].To) {
		t.Fatalf("résolutions %v, segments %+v", c.Resolutions, c.Segments)
	}
	if math.Abs(*st.UptimePct-100) > 1e-9 {
		t.Fatalf("disponibilité %v", *st.UptimePct)
	}
}

// 14 : compatibilité ascendante. Tous les champs d'avant sont toujours là, aux mêmes noms ; « coverage » s'ajoute.
func TestStatsJSONKeepsEveryOldField(t *testing.T) {
	b, err := json.Marshal(model.Stats{})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range strings.Fields(`since until checks successes uptime_pct maintenance maintenance_unknown up_pct down_pct maintenance_pct
		avg_dns_ms avg_connect_ms avg_proxy_ms avg_tls_ms avg_ttfb_ms avg_download_ms avg_total_ms min_total_ms p50_total_ms p95_total_ms
		p99_total_ms trim_mean_total_ms max_total_ms avg_size_bytes estimated`) {
		if _, ok := got[k]; !ok {
			t.Errorf("champ « %s » disparu de GET /api/monitors/{id}/stats", k)
		}
	}
	var cov map[string]json.RawMessage
	if err := json.Unmarshal(got["coverage"], &cov); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"effective_from", "effective_to", "resolutions", "bounds_adjusted", "segments"} {
		if _, ok := cov[k]; !ok {
			t.Errorf("coverage.%s absent", k)
		}
	}
}
