package db

// Mesures écrites en retard, pendant ou après la publication d'un cumul (contre-expertise de la 2.5.0) : un cumul ne doit
// jamais servir un résultat qui diffère de ses mesures brutes. Le calcul des cumuls est mis en pause au moment voulu par un
// déclencheur de laboratoire qui attend un verrou consultatif : il impose l'ordre des événements sans rien modifier.

import (
	"context"
	"testing"
	"time"

	"monitoring/internal/model"
)

const latePauseLock = 99321

// lateSetup : une URL de test, des cumuls vides, et le ménage (déclencheur compris) à la fin.
func lateSetup(t *testing.T) (*Store, context.Context, model.Monitor, time.Time) {
	t.Helper()
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DROP TRIGGER IF EXISTS late_pause ON checks_hourly`)
		s.DB.Exec(`DROP TRIGGER IF EXISTS late_pause ON checks_daily`)
		s.DB.Exec(`DROP FUNCTION IF EXISTS late_pause()`)
		s.DB.Exec(`DELETE FROM domains WHERE name = 'retard.example'`)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
	}
	clean()
	t.Cleanup(clean)
	if err := s.SetSetting(ctx, settingRollupVersion, rollupVersion); err != nil { // pas de recalcul de version
		t.Fatal(err)
	}
	m := model.Monitor{URL: "https://retard.example/", Enabled: true, IntervalSeconds: 60, TimeoutSeconds: 10}
	if err := s.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	return s, ctx, m, time.Now().UTC().Truncate(24 * time.Hour).Add(-48 * time.Hour) // H : avant-hier à minuit
}

func lateAdd(t *testing.T, s *Store, ctx context.Context, m model.Monitor, at time.Time, ok bool) {
	t.Helper()
	if err := s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: 200, TotalMs: 100}); err != nil {
		t.Fatal(err)
	}
}

// pausedRollup lance RollupChecks, le met en pause à la première ligne écrite dans table (après la lecture des mesures, avant la
// publication du cumul), appelle during, puis le laisse finir.
func pausedRollup(t *testing.T, s *Store, ctx context.Context, table string, during func()) {
	t.Helper()
	if _, err := s.DB.Exec(`CREATE OR REPLACE FUNCTION late_pause() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_xact_lock(99321); RETURN NEW; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER late_pause BEFORE INSERT ON ` + table + ` FOR EACH ROW EXECUTE FUNCTION late_pause()`); err != nil {
		t.Fatal(err)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock($1)`, latePauseLock); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.RollupChecks(ctx, model.DefaultRetention()) }()
	for i := 0; ; i++ {
		var waiting bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT FROM pg_locks WHERE locktype = 'advisory' AND objid = $1 AND NOT granted)`, latePauseLock).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if i > 500 {
			t.Fatal("le calcul des cumuls n'a pas atteint la pause")
		}
		time.Sleep(10 * time.Millisecond)
	}
	during()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`DROP TRIGGER late_pause ON ` + table); err != nil {
		t.Fatal(err)
	}
}

// lateExpect vérifie, sur trois passages du calcul des cumuls, les mesures brutes de l'heure et du jour, leurs cumuls et la
// série lue (comptes au pas d'une heure et d'un jour, comme les listes).
func lateExpect(t *testing.T, s *Store, ctx context.Context, m model.Monitor, h time.Time, hourChecks, hourOK, dayChecks int) {
	t.Helper()
	for pass := 0; pass < 3; pass++ {
		var hour, day int
		s.DB.QueryRow(`SELECT COALESCE((SELECT checks FROM checks_hourly WHERE monitor_id = $1 AND t = $2), 0)`, m.ID, h).Scan(&hour)
		s.DB.QueryRow(`SELECT COALESCE((SELECT checks FROM checks_daily WHERE monitor_id = $1 AND t = $2), 0)`, m.ID, h.Truncate(24*time.Hour)).Scan(&day)
		hs, err := s.SeriesCounts(ctx, ByMonitor, []model.ID{m.ID}, h, h.Add(time.Hour), time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		ds, err := s.SeriesCounts(ctx, ByMonitor, []model.ID{m.ID}, h, h.Add(24*time.Hour), 24*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		b := hs[0].Buckets[0]
		if hour != hourChecks || day != dayChecks || b.Checks != hourChecks || b.Successes != hourOK || ds[0].Buckets[0].Checks != dayChecks {
			t.Errorf("passage %d : cumul de l'heure %d, du jour %d, série de l'heure %d (%d réussies), du jour %d ; attendu %d (%d), %d",
				pass, hour, day, b.Checks, b.Successes, ds[0].Buckets[0].Checks, hourChecks, hourOK, dayChecks)
		}
		if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
			t.Fatal(err)
		}
	}
	var marks int
	s.DB.QueryRow(`SELECT count(*) FROM rollup_dirty WHERE monitor_id = $1`, m.ID).Scan(&marks)
	if marks != 0 {
		t.Errorf("%d marque(s) de recalcul restante(s)", marks)
	}
}

// Une mesure en échec datée de H écrite pendant la première publication du cumul de H (qui ne la voit pas) : dès la fin du
// calcul, H compte ses deux mesures, H+2 garde la sienne, le jour en compte trois.
func TestLateCheckDuringFirstHourlyRollup(t *testing.T) {
	s, ctx, m, h := lateSetup(t)
	lateAdd(t, s, ctx, m, h.Add(time.Minute), true)
	lateAdd(t, s, ctx, m, h.Add(121*time.Minute), true)
	pausedRollup(t, s, ctx, hourlyTable, func() { lateAdd(t, s, ctx, m, h.Add(2*time.Minute), false) })
	lateExpect(t, s, ctx, m, h, 2, 1, 3)
	var h2 int
	s.DB.QueryRow(`SELECT checks FROM checks_hourly WHERE monitor_id = $1 AND t = $2`, m.ID, h.Add(2*time.Hour)).Scan(&h2)
	if h2 != 1 {
		t.Errorf("cumul de H+2 : %d, attendu 1", h2)
	}
}

// Même course pendant la publication du cumul du jour.
func TestLateCheckDuringDailyRollup(t *testing.T) {
	s, ctx, m, h := lateSetup(t)
	lateAdd(t, s, ctx, m, h.Add(time.Minute), true)
	lateAdd(t, s, ctx, m, h.Add(121*time.Minute), true)
	pausedRollup(t, s, ctx, dailyTable, func() { lateAdd(t, s, ctx, m, h.Add(2*time.Minute), false) })
	lateExpect(t, s, ctx, m, h, 2, 1, 3)
}

// Une heure sans aucune mesure au moment du calcul, qui en reçoit une en retard pendant la publication.
func TestLateCheckIntoEmptyHour(t *testing.T) {
	s, ctx, m, h := lateSetup(t)
	lateAdd(t, s, ctx, m, h.Add(time.Minute), true)
	lateAdd(t, s, ctx, m, h.Add(121*time.Minute), true)
	pausedRollup(t, s, ctx, hourlyTable, func() { lateAdd(t, s, ctx, m, h.Add(65*time.Minute), false) })
	lateExpect(t, s, ctx, m, h.Add(time.Hour), 1, 0, 3)
}

// Témoins : la mesure en retard arrive après la publication, seule ou avec une autre en même temps.
func TestLateCheckAfterRollup(t *testing.T) {
	s, ctx, m, h := lateSetup(t)
	lateAdd(t, s, ctx, m, h.Add(time.Minute), true)
	lateAdd(t, s, ctx, m, h.Add(121*time.Minute), true)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	lateAdd(t, s, ctx, m, h.Add(2*time.Minute), false)
	lateExpect(t, s, ctx, m, h, 2, 1, 3)
	errs := make(chan error, 2)
	for i, ok := range []bool{false, true} {
		go func() {
			errs <- s.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: h.Add(time.Duration(3+i) * time.Minute), Success: ok, StatusCode: 200, TotalMs: 100})
		}()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	lateExpect(t, s, ctx, m, h, 4, 2, 5)
}

// Le recalcul d'une tranche marquée échoue : la marque reste, et les séries lisent les mesures brutes en attendant.
func TestLateMarkSurvivesFailedRefresh(t *testing.T) {
	s, ctx, m, h := lateSetup(t)
	lateAdd(t, s, ctx, m, h.Add(time.Minute), true)
	lateAdd(t, s, ctx, m, h.Add(121*time.Minute), true)
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	// Une mesure en retard dont le cumul n'a pas pu être refait (comme si le recalcul immédiat avait échoué).
	if _, err := s.DB.Exec(`INSERT INTO checks (monitor_id, checked_at, success, status_code, total_ms) VALUES ($1, $2, false, 503, 100)`,
		m.ID, h.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`INSERT INTO rollup_dirty (monitor_id, daily, t) VALUES ($1, false, $2), ($1, true, $3)`, m.ID, h, h.Truncate(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.RollupChecks(stopped, model.DefaultRetention()); err == nil {
		t.Fatal("le calcul aurait dû échouer")
	}
	var marks int
	s.DB.QueryRow(`SELECT count(*) FROM rollup_dirty WHERE monitor_id = $1`, m.ID).Scan(&marks)
	hs, err := s.SeriesCounts(ctx, ByMonitor, []model.ID{m.ID}, h, h.Add(time.Hour), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if marks != 2 || hs[0].Buckets[0].Checks != 2 {
		t.Fatalf("après l'échec : %d marque(s), série de l'heure %d ; attendu 2 et 2 (mesures brutes)", marks, hs[0].Buckets[0].Checks)
	}
	// Le passage suivant réussit : il refait les tranches et retire les marques.
	if err := s.RollupChecks(ctx, model.DefaultRetention()); err != nil {
		t.Fatal(err)
	}
	lateExpect(t, s, ctx, m, h, 2, 1, 3)
}
