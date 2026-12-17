package db

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"monitoring/internal/model"
)

func openRetentionStore(t *testing.T) (*Store, context.Context) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() }) // enregistré le premier : exécuté le dernier, après le ménage des données
	return NewStore(conn), context.Background()
}

// Les cumuls prennent le relais des mesures brutes purgées : une série, des statistiques et une période qui remontent
// plus loin que les mesures brutes se lisent dans les cumuls, sans trou, avec des chiffres exacts.
func TestRollupsTakeOverFromPurgedChecks(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-cumuls", URL: "https://test-cumuls.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-cumuls.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})

	today := time.Now().UTC().Truncate(24 * time.Hour)
	add := func(at time.Time, ok bool, code int, total float64) {
		c := &model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: code, TotalMs: total, TTFBMs: total / 2}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	d3 := today.AddDate(0, 0, -3).Add(10 * time.Hour) // il y a 3 jours, à 10 h UTC
	d2 := today.AddDate(0, 0, -2).Add(10 * time.Hour)
	add(d3, true, 200, 100)
	add(d3.Add(10*time.Minute), true, 200, 200)
	add(d3.Add(20*time.Minute), true, 200, 300)
	add(d3.Add(time.Hour), true, 200, 1000)
	add(d2, true, 200, 50)
	add(d2.Add(time.Minute), false, 0, 0) // échec sans durée : compté, mais pas dans les moyennes

	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	var checks, ok, measured int
	var avg, p95, minMs, maxMs float64
	err := s.DB.QueryRowContext(ctx, `SELECT checks, successes, measured, avg_total_ms, p95_total_ms, min_total_ms, max_total_ms
		FROM checks_hourly WHERE monitor_id = $1 AND t = $2`, m.ID, d3).Scan(&checks, &ok, &measured, &avg, &p95, &minMs, &maxMs)
	if err != nil {
		t.Fatalf("cumul d'une heure absent : %v", err)
	}
	if checks != 3 || ok != 3 || measured != 3 || avg != 200 || minMs != 100 || maxMs != 300 || math.Abs(p95-290) > 0.01 {
		t.Fatalf("cumul d'une heure : %d/%d/%d moyenne %v min %v max %v p95 %v", checks, ok, measured, avg, minMs, maxMs, p95)
	}
	err = s.DB.QueryRowContext(ctx, `SELECT checks, avg_total_ms FROM checks_daily WHERE monitor_id = $1 AND t = $2`,
		m.ID, today.AddDate(0, 0, -3)).Scan(&checks, &avg)
	if err != nil || checks != 4 || avg != 400 {
		t.Fatalf("cumul d'un jour : %d requêtes, moyenne %v, %v", checks, avg, err)
	}
	// Un second passage ne change rien (la tranche déjà cumulée n'est remplacée que par un cumul plus gros).
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}

	// La purge des anciennes mesures brutes, puis une mesure récente.
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	add(now.Add(-10*time.Minute), true, 200, 70)

	from := today.AddDate(0, 0, -4)
	// Tranches d'une heure : l'heure de 10 h vient du cumul d'une heure.
	hourly, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from, now, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	pos := int(d3.Sub(from) / time.Hour)
	if b := hourly[0].Buckets[pos]; b.Checks != 3 || b.AvgTotalMs == nil || *b.AvgTotalMs != 200 || *b.MaxTotalMs != 300 {
		t.Fatalf("heure cumulée : %+v", b)
	}
	if b := hourly[0].Buckets[pos+1]; b.Checks != 1 || *b.AvgTotalMs != 1000 {
		t.Fatalf("heure suivante : %+v", b)
	}
	// Tranches d'un jour : le premier jour vient du cumul d'un jour, le suivant des heures.
	daily, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from, now, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if b := daily[0].Buckets[1]; b.Checks != 4 || b.Successes != 4 || *b.AvgTotalMs != 400 || *b.MinTotalMs != 100 || *b.MaxTotalMs != 1000 {
		t.Fatalf("jour cumulé : %+v", b)
	}
	if b := daily[0].Buckets[2]; b.Checks != 2 || b.Successes != 1 || *b.AvgTotalMs != 50 {
		t.Fatalf("jour lu dans les heures : %+v", b)
	}
	// Un filtre par code ne se lit que dans les mesures brutes : les cumuls n'ont pas le détail des codes.
	filtered, err := s.SeriesWhere(ctx, ByMonitor, []model.ID{m.ID}, from, now, time.Hour, StatusFilter{Classes: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	if b := filtered[0].Buckets[pos]; b.Checks != 0 {
		t.Fatalf("filtre : l'heure cumulée ne devrait pas apparaître : %+v", b)
	}

	// Statistiques : disponibilité, minimum et maximum exacts ; moyennes pondérées ; pas de médiane.
	st, err := s.MonitorStats(ctx, m.ID, from, now)
	if err != nil {
		t.Fatal(err)
	}
	if st.Checks != 7 || st.Successes != 6 || st.UptimePct == nil || math.Abs(*st.UptimePct-600.0/7) > 0.001 {
		t.Fatalf("statistiques : %d requêtes, %d réussies, disponibilité %v", st.Checks, st.Successes, st.UptimePct)
	}
	if st.MinTotalMs == nil || *st.MinTotalMs != 50 || *st.MaxTotalMs != 1000 {
		t.Fatalf("minimum et maximum : %v %v", st.MinTotalMs, st.MaxTotalMs)
	}
	if st.AvgTotalMs == nil || math.Abs(*st.AvgTotalMs-1720.0/6) > 0.01 {
		t.Fatalf("moyenne : %v, attendu 286,67", st.AvgTotalMs)
	}
	if st.P50TotalMs != nil || st.P99TotalMs != nil {
		t.Fatalf("médiane et p99 : sans mesures brutes il n'y en a pas (%v, %v)", st.P50TotalMs, st.P99TotalMs)
	}
	// Une période qui tient dans les mesures brutes se lit comme avant, médiane comprise.
	recent, err := s.MonitorStats(ctx, m.ID, now.Add(-time.Hour), now.Add(time.Minute))
	if err != nil || recent.Checks != 1 || recent.P50TotalMs == nil {
		t.Fatalf("période récente : %+v %v", recent, err)
	}

	// Purge des cumuls : plus d'heures du tout à 0, jours gardés à 0 (sans limite).
	if _, err := s.PurgeRollups(ctx, model.Retention{RawDays: 40, HourlyDays: 0, DailyDays: 0}); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB.QueryRow(`SELECT count(*) FROM checks_hourly WHERE monitor_id = $1`, m.ID).Scan(&n)
	if n != 0 {
		t.Fatalf("cumuls d'une heure restants : %d", n)
	}
	s.DB.QueryRow(`SELECT count(*) FROM checks_daily WHERE monitor_id = $1`, m.ID).Scan(&n)
	if n == 0 {
		t.Fatal("les cumuls d'un jour sans limite ont été supprimés")
	}
}

func TestRetentionSettings(t *testing.T) {
	s, ctx := openRetentionStore(t)
	old, had, _ := s.Setting(ctx, settingRetention)
	t.Cleanup(func() {
		if had {
			s.SetSetting(ctx, settingRetention, old)
		} else {
			s.ResetRetention(ctx)
		}
	})
	s.ResetRetention(ctx)
	got, err := s.Retention(ctx)
	if err != nil || got != (model.Retention{RawDays: 40, HourlyDays: 183, DailyDays: 0}) {
		t.Fatalf("valeurs d'origine : %+v %v", got, err)
	}
	for _, bad := range []model.Retention{
		{RawDays: 1, HourlyDays: 100}, {RawDays: 40, HourlyDays: 30}, {RawDays: 40, HourlyDays: 100, DailyDays: 90},
		{RawDays: 5000}, {RawDays: 40, HourlyDays: 0, DailyDays: 20},
	} {
		if err := s.SetRetention(ctx, bad); err == nil {
			t.Errorf("%+v aurait dû être refusé", bad)
		}
	}
	if err := s.SetRetention(ctx, model.Retention{RawDays: 60, HourlyDays: 0, DailyDays: 730}); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.Retention(ctx); got != (model.Retention{RawDays: 60, HourlyDays: 0, DailyDays: 730}) {
		t.Fatalf("après enregistrement : %+v", got)
	}
	// Un réglage illisible est signalé : le planificateur ne purge rien (les valeurs d'origine servent seulement à l'affichage).
	for _, bad := range []string{`{"raw_days":1}`, `invalid`} {
		s.SetSetting(ctx, settingRetention, bad)
		if got, err = s.Retention(ctx); !errors.Is(err, ErrRetentionUnreadable) || got != model.DefaultRetention() {
			t.Fatalf("réglage invalide %s : %+v %v", bad, got, err)
		}
	}
	s.ResetRetention(ctx)
}

// Le temps de réponse du proxy est cumulé comme les autres phases : une heure terminée se lit dans les cumuls avec sa moyenne.
func TestRollupKeepsProxyTime(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-cumul-proxy", URL: "https://test-cumul-proxy.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-cumul-proxy.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	at := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -2).Add(10 * time.Hour)
	for i, p := range []float64{30, 50} {
		c := &model.Check{MonitorID: m.ID, CheckedAt: at.Add(time.Duration(i) * time.Minute), Success: true, StatusCode: 200,
			ConnectMs: 4, ProxyMs: p, TotalMs: 100, ViaProxy: true}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	// La mesure relue garde ses deux temps et son indicateur.
	got, err := s.ListChecks(ctx, m.ID, nil, nil, nil, 0, 10)
	if err != nil || len(got) != 2 || !got[0].ViaProxy || got[0].ProxyMs == 0 {
		t.Fatalf("mesures relues : %+v %v", got, err)
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	var avg float64
	if err := s.DB.QueryRow(`SELECT avg_proxy_ms FROM checks_hourly WHERE monitor_id = $1`, m.ID).Scan(&avg); err != nil || math.Abs(avg-40) > 0.01 {
		t.Fatalf("moyenne du proxy dans le cumul : %v %v", avg, err)
	}
	// Les statistiques et les séries en tiennent compte.
	st, err := s.MonitorStats(ctx, m.ID, at.Add(-time.Hour), time.Now())
	if err != nil || st.AvgProxyMs == nil || math.Abs(*st.AvgProxyMs-40) > 0.01 {
		t.Fatalf("statistiques : %+v %v", st.AvgProxyMs, err)
	}
	series, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, at.Add(-time.Hour), at.Add(2*time.Hour), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	for _, b := range series[0].Buckets {
		if b.AvgProxyMs != nil {
			sum = *b.AvgProxyMs
		}
	}
	if math.Abs(sum-40) > 0.01 {
		t.Fatalf("série : %v", sum)
	}
}

// Chaque mesure compte une fois, quelle que soit la précision lue : une URL récente (rien de purgé) se lit dans ses mesures
// brutes, une purge au milieu d'un jour ne fait pas relire la fin de ce jour, et sans cumuls d'une heure les mesures
// brutes reprennent au jour suivant.
func TestTiersCountEachCheckOnce(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-tranches", URL: "https://test-tranches.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-tranches.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	now := time.Now().UTC()
	start := now.Truncate(24*time.Hour).AddDate(0, 0, -3).Add(21 * time.Hour) // il y a trois jours, à 21 h UTC
	inserted := 0
	for at := start; at.Before(now.Add(-time.Minute)); at = at.Add(30 * time.Minute) {
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 100}); err != nil {
			t.Fatal(err)
		}
		inserted++
	}
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	from := now.Add(-7 * 24 * time.Hour)
	count := func(label string, wantMedian bool, steps ...time.Duration) {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, from, now)
		if err != nil {
			t.Fatal(err)
		}
		if st.Checks != inserted {
			t.Errorf("%s : statistiques sur %d requêtes, %d enregistrées", label, st.Checks, inserted)
		}
		if wantMedian != (st.P50TotalMs != nil) {
			t.Errorf("%s : médiane %v", label, st.P50TotalMs)
		}
		for _, step := range steps {
			series, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from, now, step)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for _, b := range series[0].Buckets {
				n += b.Checks
			}
			if n != inserted {
				t.Errorf("%s : série par %v sur %d requêtes, %d enregistrées", label, step, n, inserted)
			}
		}
	}
	count("URL récente", true, time.Hour, 24*time.Hour)

	// Purge des mesures brutes avant avant-hier 06 h 10 : le reste du jour vient des mesures brutes ou des heures.
	cut := now.Truncate(24*time.Hour).AddDate(0, 0, -2).Add(6*time.Hour + 10*time.Minute)
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1 AND checked_at < $2`, m.ID, cut); err != nil {
		t.Fatal(err)
	}
	count("après la purge", false, time.Hour, 24*time.Hour)

	// Sans cumuls d'une heure : le jour de la purge se lit dans son cumul d'un jour (une série par heure n'a plus le début).
	s.DB.Exec(`DELETE FROM checks_hourly WHERE monitor_id = $1`, m.ID)
	count("sans cumuls d'une heure", false, 24*time.Hour)
}

// Les statistiques d'une URL ne portent que sur les requêtes réussies, que la période se lise dans les mesures brutes ou
// dans les cumuls : un échec chronométré (une 503 en 1 s) ne change pas la moyenne quand ses mesures brutes sont purgées.
func TestRollupStatsKeepSuccessOnlyDurations(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-reussies", URL: "https://test-reussies.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-reussies.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	at := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3).Add(10 * time.Hour)
	for i, c := range []struct {
		ok    bool
		total float64
	}{{true, 100}, {true, 100}, {false, 1000}} {
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at.Add(time.Duration(i) * time.Minute), Success: c.ok,
			StatusCode: map[bool]int{true: 200, false: 503}[c.ok], TotalMs: c.total}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := at.Add(-24*time.Hour), time.Now()
	avg := func(label string) {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if st.Checks != 3 || st.AvgTotalMs == nil || math.Abs(*st.AvgTotalMs-100) > 0.01 || *st.MaxTotalMs != 100 {
			t.Fatalf("%s : %d requêtes, moyenne %v, maximum %v (attendu 3, 100, 100)", label, st.Checks, st.AvgTotalMs, st.MaxTotalMs)
		}
	}
	avg("mesures brutes")
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	// Une heure en ancien format (v = 1, sans moyennes des réussies) est recalculée une fois, tant que ses mesures brutes existent.
	s.DB.Exec(`UPDATE checks_hourly SET v = 1, ok_avg_total_ms = NULL WHERE monitor_id = $1`, m.ID)
	s.DB.Exec(`DELETE FROM app_settings WHERE key = 'rollup_version'`)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	avg("cumuls")
	// Le graphique, lui, montre aussi l'échec chronométré.
	series, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from.Truncate(time.Hour), to, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range series[0].Buckets {
		if b.Checks > 0 && (b.AvgTotalMs == nil || math.Abs(*b.AvgTotalMs-400) > 0.01) {
			t.Fatalf("série : moyenne %v, attendu 400 (réussies et échec chronométré)", b.AvgTotalMs)
		}
	}
}

// Audit métrologique (M09, M11, M12) : une journée de 1 440 mesures (1 260 réussies, dont une en maintenance) garde le même
// effectif, la même disponibilité et la même maintenance quel que soit ce qui reste en base : mesures brutes seules, heures
// et fin de journée brute, jour et fin de journée brute sans les heures, jour seul. Le p95 tiré des cumuls est signalé estimé.
func TestTiersKeepPopulationAtEveryStage(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-stades", URL: "https://test-stades.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-stades.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	d := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -4)
	for i := 0; i < 1440; i++ {
		c := &model.Check{MonitorID: m.ID, CheckedAt: d.Add(time.Duration(i) * time.Minute), Success: i < 1260, TotalMs: 100,
			Maintenance: i == 600, StatusCode: 200}
		if err := s.InsertCheck(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	stage := func(label string, estimated bool) {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, d, d.Add(24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if st.Checks != 1440 || st.Successes != 1260 || st.Maintenance != 1 || st.MaintenanceUnknown {
			t.Errorf("%s : %d requêtes, %d réussies, %d en maintenance (inconnue : %v) ; attendu 1440, 1260, 1", label,
				st.Checks, st.Successes, st.Maintenance, st.MaintenanceUnknown)
		}
		if st.MaintenancePct == nil || math.Abs(*st.MaintenancePct-100.0/1440) > 1e-9 {
			t.Errorf("%s : part en maintenance %v", label, st.MaintenancePct)
		}
		if st.Estimated != estimated || (st.P50TotalMs != nil) == estimated {
			t.Errorf("%s : estimé %v (attendu %v), médiane %v", label, st.Estimated, estimated, st.P50TotalMs)
		}
	}
	stage("mesures brutes", false)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	stage("mesures brutes et cumuls", false) // rien n'est purgé : les mesures brutes disent tout
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1 AND checked_at < $2`, m.ID, d.Add(21*time.Hour)); err != nil {
		t.Fatal(err)
	}
	stage("heures et fin de journée", true)
	s.DB.Exec(`DELETE FROM checks_hourly WHERE monitor_id = $1`, m.ID)
	stage("jour et fin de journée, sans les heures", true)
	s.DB.Exec(`DELETE FROM checks WHERE monitor_id = $1`, m.ID)
	stage("jour seul", true)

	// Un cumul d'avant la version 3 ne connaît pas la maintenance : elle est signalée inconnue, pas mise à zéro.
	s.DB.Exec(`UPDATE checks_daily SET v = 2, maintenance = NULL WHERE monitor_id = $1`, m.ID)
	st, err := s.MonitorStats(ctx, m.ID, d, d.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !st.MaintenanceUnknown || st.MaintenancePct != nil || st.Checks != 1440 {
		t.Errorf("cumul ancien : maintenance inconnue %v, part %v, %d requêtes", st.MaintenanceUnknown, st.MaintenancePct, st.Checks)
	}
}

// Une requête en maintenance reste réussie (disponibilité) mais ne compte dans aucune durée : sa page répond vite et fausserait
// le p95 et les moyennes. Même résultat dans les mesures brutes, dans les cumuls (recalculés depuis une version plus ancienne
// tant que les mesures brutes existent) et dans le graphique.
func TestMaintenanceStaysOutOfDurations(t *testing.T) {
	s, ctx := openRetentionStore(t)
	m := &model.Monitor{Name: "test-maintenance", URL: "https://test-maintenance.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`DELETE FROM checks_hourly`)
	s.DB.Exec(`DELETE FROM checks_daily`)
	t.Cleanup(func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = 'test-maintenance.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	})
	at := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -3).Add(10 * time.Hour)
	for i, c := range []struct {
		maint bool
		total float64
	}{{false, 100}, {false, 100}, {false, 100}, {true, 5}, {true, 5}, {true, 5}, {true, 5}} {
		if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at.Add(time.Duration(i) * time.Minute), Success: true,
			StatusCode: 200, TotalMs: c.total, Maintenance: c.maint}); err != nil {
			t.Fatal(err)
		}
	}
	from, to := at.Add(-24*time.Hour), time.Now()
	check := func(label string) {
		t.Helper()
		st, err := s.MonitorStats(ctx, m.ID, from, to)
		if err != nil {
			t.Fatal(err)
		}
		if st.Checks != 7 || st.Successes != 7 || st.UptimePct == nil || *st.UptimePct != 100 {
			t.Fatalf("%s : %d requêtes, %d réussies, disponibilité %v (attendu 7, 7, 100 : la maintenance reste réussie)", label, st.Checks, st.Successes, st.UptimePct)
		}
		if st.P95TotalMs == nil || math.Abs(*st.P95TotalMs-100) > 0.01 || st.AvgTotalMs == nil || math.Abs(*st.AvgTotalMs-100) > 0.01 || *st.MinTotalMs != 100 {
			t.Fatalf("%s : p95 %v, moyenne %v, minimum %v (attendu 100 : la maintenance n'a pas de durée)", label, st.P95TotalMs, st.AvgTotalMs, st.MinTotalMs)
		}
	}
	check("mesures brutes")
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	// Un cumul de la version 3 garde la maintenance dans ses durées : il est recalculé une fois, depuis les mesures brutes.
	s.DB.Exec(`UPDATE checks_hourly SET v = 3, ok_avg_total_ms = 55, ok_p95_total_ms = 55, avg_total_ms = 55, p95_total_ms = 55 WHERE monitor_id = $1`, m.ID)
	s.DB.Exec(`DELETE FROM app_settings WHERE key = 'rollup_version'`)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE monitor_id = $1`, m.ID); err != nil {
		t.Fatal(err)
	}
	check("cumuls")
	series, err := s.Series(ctx, ByMonitor, []model.ID{m.ID}, from.Truncate(time.Hour), to, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range series[0].Buckets {
		if b.Checks > 0 && (b.AvgTotalMs == nil || math.Abs(*b.AvgTotalMs-100) > 0.01 || b.Successes != 7) {
			t.Fatalf("série : moyenne %v, %d réussies (attendu 100 et 7)", b.AvgTotalMs, b.Successes)
		}
	}
}
