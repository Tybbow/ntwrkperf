package db

import (
	"context"
	"math"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Les comptes et le p95 d'une période valent ceux de MonitorStats (référence) : tout en brut, puis avec les heures lues dans
// leur cumul, puis après la purge d'une partie des mesures brutes.
func TestPeriodCountsMatchStats(t *testing.T) {
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-periode.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	}
	clean()
	t.Cleanup(clean)
	var ids []model.ID
	var domain model.ID
	for _, p := range []string{"", "a", "b"} {
		m := &model.Monitor{Name: "p" + p, URL: "https://test-periode.example/" + p, Enabled: true, IsHome: p == "", IntervalSeconds: 60}
		if err := s.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		ids, domain = append(ids, m.ID), m.DomainID
	}
	now := time.Now().UTC().Truncate(time.Second)
	for d := 0; d <= 9; d++ {
		if err := s.EnsurePartition(ctx, now.AddDate(0, 0, -d)); err != nil {
			t.Fatal(err)
		}
	}
	// Neuf jours, une mesure toutes les 7 minutes : des échecs, des pages de maintenance en 200, des durées variées.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, maintenance, total_ms)
		SELECT id, $1::timestamptz - i * interval '7 minutes' - (1 + id % 5) * interval '1 second', i % (11 + id % 3) <> 0,
			CASE WHEN i % (11 + id % 3) = 0 THEN 503 ELSE 200 END, i % 29 = 0 AND i % (11 + id % 3) <> 0, 20 + (i * 37 + id * 11) % 400
		FROM generate_series(0, 1850) i, unnest($2::bigint[]) id`, now, ids); err != nil {
		t.Fatal(err)
	}

	compare := func(step string, wantRaw bool) {
		t.Helper()
		for _, d := range []time.Duration{15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 6 * time.Hour, 12 * time.Hour,
			24 * time.Hour, 48 * time.Hour, 72 * time.Hour, 7 * 24 * time.Hour, 14 * 24 * time.Hour, 30 * 24 * time.Hour} {
			from, to := now.Add(-d), now
			counts, cover, err := s.PeriodCounts(ctx, ids, from, to)
			if err != nil {
				t.Fatal(err)
			}
			p95, err := s.PeriodP95(ctx, ByMonitor, ids, from, to)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range ids {
				st, err := s.MonitorStats(ctx, id, from, to)
				if err != nil {
					t.Fatal(err)
				}
				if c := counts[id]; c.Checks != st.Checks || c.Successes != st.Successes {
					t.Errorf("%s, %v, URL %d : %d/%d, attendu %d/%d", step, d, id, c.Successes, c.Checks, st.Successes, st.Checks)
				}
				if cover.RawOnly() != st.Coverage.RawOnly() {
					t.Errorf("%s, %v : couverture %v, attendu %v", step, d, cover.Resolutions, st.Coverage.Resolutions)
				}
				if got := p95[id]; cover.RawOnly() && (got == nil) != (st.P95TotalMs == nil) || (cover.RawOnly() && got != nil && *got != *st.P95TotalMs) {
					t.Errorf("%s, %v, URL %d : p95 %v, attendu %v", step, d, id, got, st.P95TotalMs)
				}
			}
			if d >= 7*24*time.Hour && cover.RawOnly() != wantRaw {
				t.Errorf("%s, %v : mesures brutes seules = %v, attendu %v", step, d, cover.RawOnly(), wantRaw)
			}
		}
	}
	compare("brut", true)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	compare("cumuls présents", true)

	// Le p95 et la disponibilité sur 24 h restent ceux de la liste des domaines.
	ds, err := s.ListDomains(ctx, domain)
	if err != nil || len(ds) != 1 {
		t.Fatalf("%v (%d domaines)", err, len(ds))
	}
	end := time.Now()
	counts, _, err := s.PeriodCounts(ctx, ids, end.Add(-24*time.Hour), end)
	if err != nil {
		t.Fatal(err)
	}
	if got := counts[ids[0]].Rate(); got == nil || math.Abs(*got-*ds[0].Uptime24h) > 1e-9 {
		t.Errorf("24 h : %v, liste %v", got, *ds[0].Uptime24h)
	}
	p95, err := s.PeriodP95(ctx, ByDomain, ids, end.Add(-24*time.Hour), end)
	if err != nil {
		t.Fatal(err)
	}
	if got := p95[domain]; got == nil || *got != *ds[0].P95Total24h {
		t.Errorf("p95 sur 24 h : %v, liste %v", got, *ds[0].P95Total24h)
	}

	// Purge des mesures de plus de 4 jours : les comptes viennent des cumuls, le p95 exact n'existe plus.
	if _, err := s.DB.ExecContext(context.Background(), `DELETE FROM checks WHERE monitor_id = ANY($1) AND checked_at < $2`, ids, now.AddDate(0, 0, -4)); err != nil {
		t.Fatal(err)
	}
	compare("après purge", false)
}
