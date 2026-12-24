package db

import (
	"context"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Le cas qui a montré le défaut (2.6.9) : 74,6 % disponibles, 25,4 % en maintenance, aucun échec, et une barre toute verte.
// 865 contrôles, dont 220 pages de maintenance en HTTP 200 sur deux intervalles connus : chaque tranche doit dire combien
// elle en compte, depuis les mesures brutes comme depuis les cumuls, et les totaux doivent retrouver les statistiques.
func TestSeriesCarryMaintenancePerBucket(t *testing.T) {
	s, ctx := openRetentionStore(t)
	const name = "maintenance-barre.example"
	clean := func() { s.DB.Exec(`DELETE FROM domains WHERE name = $1`, name) }
	clean()
	t.Cleanup(clean)
	m := model.Monitor{URL: "https://" + name + "/", Enabled: true, IntervalSeconds: 300}
	if err := s.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	// Une réponse de maintenance lente n'est pas « au-delà du seuil » : ni panne ni lenteur.
	if _, err := s.DB.ExecContext(ctx, `UPDATE monitors SET max_total_ms = 100 WHERE id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	const total, step = 865, 5 * time.Minute
	// Contrôle i à start + i × 5 min : deux intervalles de maintenance, 100 puis 120 contrôles.
	maint := func(i int) bool { return (i >= 105 && i < 205) || (i >= 600 && i < 720) }
	start := time.Now().UTC().Truncate(time.Hour).Add(-time.Duration(total+40) * step)
	for day := start; !day.After(time.Now()); day = day.Add(24 * time.Hour) {
		if err := s.EnsurePartition(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	for i := range total {
		ms := 50.0
		if maint(i) {
			ms = 400
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, maintenance, total_ms)
			VALUES ($1, $2, true, 200, $3, $4)`, m.ID, start.Add(time.Duration(i)*step+time.Second), maint(i), ms); err != nil {
			t.Fatal(err)
		}
	}
	end := start.Add(total * step)

	stats, err := s.MonitorStats(ctx, m.ID, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Checks != total || stats.Maintenance != 220 || stats.MaintenancePct == nil || pct1(*stats.MaintenancePct) != 25.4 {
		t.Fatalf("statistiques : %d contrôles, %d en maintenance, %v %%", stats.Checks, stats.Maintenance, stats.MaintenancePct)
	}

	// check : chaque tranche compte exactement les maintenances posées dans ses bornes (les contrôles de [T, T+pas[).
	check := func(label string, from, to time.Time, bucket time.Duration, light bool) {
		t.Helper()
		read := s.Series
		if light {
			read = s.SeriesCounts
		}
		series, err := read(ctx, ByMonitor, []model.ID{m.ID}, from, to, bucket)
		if err != nil {
			t.Fatal(err)
		}
		mixed, full, sum := 0, 0, 0
		for _, b := range series[0].Buckets {
			wantChecks, wantMaint := 0, 0
			for i := range total {
				at := start.Add(time.Duration(i)*step + time.Second)
				if !at.Before(b.T) && at.Before(b.T.Add(bucket)) && at.Before(to) {
					wantChecks++
					if maint(i) {
						wantMaint++
					}
				}
			}
			if b.Checks != wantChecks || b.Maintenance != wantMaint || b.MaintenanceUnknown {
				t.Fatalf("%s, tranche %v : %d contrôles dont %d en maintenance, attendu %d et %d", label, b.T, b.Checks,
					b.Maintenance, wantChecks, wantMaint)
			}
			if b.Violations != 0 {
				t.Fatalf("%s, tranche %v : %d maintenances comptées comme lenteurs", label, b.T, b.Violations)
			}
			sum += b.Maintenance
			switch {
			case b.Maintenance == b.Checks && b.Checks > 0:
				full++
			case b.Maintenance > 0:
				mixed++
			}
		}
		if from.Equal(start) && to.Equal(end) && sum != 220 {
			t.Fatalf("%s : %d maintenances au total", label, sum)
		}
		if bucket >= time.Hour && (mixed == 0 || (full == 0 && bucket <= 4*time.Hour)) {
			t.Fatalf("%s : %d tranches mixtes, %d entières : le cas n'est pas couvert", label, mixed, full)
		}
	}
	all := func(label string) {
		t.Helper()
		for _, x := range []struct {
			name   string
			bucket time.Duration
		}{{"brut, 5 min", step}, {"24 h, 30 min", 30 * time.Minute}, {"72 h, 1 h", time.Hour}, {"7 j, 4 h", 4 * time.Hour}, {"30 j, 6 h", 6 * time.Hour}} {
			for _, light := range []bool{true, false} {
				check(label+" "+x.name, start, end, x.bucket, light)
			}
			// Après un zoom : une fenêtre plus étroite, qui coupe les deux intervalles.
			check(label+" zoom "+x.name, start.Add(150*step).Truncate(x.bucket), start.Add(660*step).Truncate(x.bucket), x.bucket, true)
		}
	}
	all("mesures brutes,")
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	all("cumuls faits,")

	// Les mesures brutes purgées : la maintenance de chaque tranche se lit dans les cumuls d'une heure.
	cut := start.Add(400 * step).Truncate(24 * time.Hour)
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1 AND checked_at < $2`, m.ID, cut); err != nil {
		t.Fatal(err)
	}
	check("cumuls seuls, 72 h", start, end, time.Hour, true)

	// Un cumul d'avant qu'on la compte (colonne vide) : la tranche dit qu'elle ne sait pas, au lieu d'annoncer zéro.
	if _, err := s.DB.ExecContext(ctx, `UPDATE checks_hourly SET maintenance = NULL, v = 2 WHERE monitor_id = $1 AND t < $2`, m.ID, cut); err != nil {
		t.Fatal(err)
	}
	series, err := s.SeriesCounts(context.Background(), ByMonitor, []model.ID{m.ID}, start, end, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	unknown := 0
	for _, b := range series[0].Buckets {
		if b.MaintenanceUnknown {
			unknown++
		}
	}
	if unknown == 0 {
		t.Fatal("un cumul sans maintenance devrait le dire")
	}
}

func pct1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// Pendant une maintenance planifiée, tout compte en maintenance, un 503 compris : ni indisponibilité ni échec, sur les
// statistiques, la disponibilité 24 h, la période, les raisons d'échec et « depuis quand ». Le résultat brut reste.
func TestPlannedFailureCountsAsMaintenance(t *testing.T) {
	s, ctx := openRetentionStore(t)
	const name = "maintenance-503.example"
	clean := func() { s.DB.Exec(`DELETE FROM domains WHERE name = $1`, name) }
	clean()
	t.Cleanup(clean)
	m := model.Monitor{URL: "https://" + name + "/", Enabled: true, IntervalSeconds: 60}
	if err := s.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	for day := start; !day.After(time.Now()); day = day.Add(24 * time.Hour) {
		if err := s.EnsurePartition(ctx, day); err != nil {
			t.Fatal(err)
		}
	}
	// 60 contrôles : les 15 du milieu répondent 503 pendant une plage.
	for i := range 60 {
		planned, status, success := any(nil), 200, true
		if i >= 15 && i < 30 {
			planned, status, success = 1, 503, false
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, planned_id, total_ms)
			VALUES ($1, $2, $3, $4, $5, 50)`, m.ID, start.Add(time.Duration(i)*time.Minute+time.Second), success, status, planned); err != nil {
			t.Fatal(err)
		}
	}
	end := start.Add(time.Hour)

	st, err := s.MonitorStats(ctx, m.ID, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if st.Checks != 60 || st.DownPct == nil || *st.DownPct != 0 || *st.MaintenancePct != 25 || *st.UpPct != 75 || *st.UptimePct != 100 {
		t.Errorf("statistiques : %d contrôles, %v %% indisponibles, %v %% en maintenance, %v %% disponibles", st.Checks, st.DownPct, st.MaintenancePct, st.UpPct)
	}
	day, err := s.Stats24h(ctx, []model.ID{m.ID})
	if err != nil || day[m.ID].Uptime == nil || *day[m.ID].Uptime != 100 {
		t.Errorf("disponibilité 24 h : %v %v", day[m.ID].Uptime, err)
	}
	period, _, err := s.PeriodCounts(ctx, []model.ID{m.ID}, start, end)
	if err != nil || period[m.ID] != (model.PeriodCount{Checks: 60, Successes: 60}) {
		t.Errorf("période : %+v %v", period[m.ID], err)
	}
	if groups, err := s.ErrorGroups(ctx, m.ID, start, end); err != nil || len(groups) != 0 {
		t.Errorf("raisons d'échec : %+v %v", groups, err)
	}
	since, err := s.StatusSince(ctx, m.ID, true)
	if err != nil || since == nil || !since.Equal(start.Add(time.Second)) {
		t.Errorf("en ligne depuis %v, attendu %v (%v)", since, start, err)
	}
	var kept int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM checks WHERE monitor_id = $1 AND NOT success AND status_code = 503`, m.ID).Scan(&kept); err != nil || kept != 15 {
		t.Errorf("résultats bruts : %d %v", kept, err)
	}
}
