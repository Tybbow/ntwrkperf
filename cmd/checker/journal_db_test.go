package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// lines : les lignes qui portent cet événement.
func (j *journal) lines(event string) []string {
	var out []string
	for _, l := range strings.Split(j.files(), "\n") {
		if strings.Contains(l+" ", " event="+event+" ") {
			out = append(out, l)
		}
	}
	return out
}

func (j *journal) want(event string, fragments ...string) {
	j.t.Helper()
	lines := j.lines(event)
next:
	for _, l := range lines {
		for _, f := range fragments {
			if !strings.Contains(l+" ", " "+f+" ") {
				continue next
			}
		}
		return
	}
	j.t.Errorf("aucune ligne « %s » avec %q :\n%s", event, fragments, strings.Join(lines, "\n"))
}

// Partition absente, écriture refusée, cumul en retard en échec après une écriture confirmée, interblocage pendant le cumul
// horaire : chacun se lit dans les journaux, sans qu'une écriture confirmée passe pour un échec.
func TestJournalDatabase(t *testing.T) {
	store, exec := journalStore(t)
	m := model.Monitor{Name: "base", URL: "https://journaux-base.example/", Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true}
	if err := store.CreateMonitor(t.Context(), &m); err != nil {
		t.Fatal(err)
	}
	exec(`CREATE OR REPLACE FUNCTION journal_refuse() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'valeur privée zzsecret' USING ERRCODE = TG_ARGV[0]; END $$`)
	far := time.Now().UTC().AddDate(2, 0, 0).Truncate(24 * time.Hour).Add(12 * time.Hour)
	partition := "checks_" + far.Format("20060102")
	drop := func() {
		for trigger, table := range map[string]string{"journal_raw": "checks", "journal_hourly": "checks_hourly"} {
			exec(fmt.Sprintf(`DROP TRIGGER IF EXISTS %s ON %s`, trigger, table))
		}
	}
	drop()
	t.Cleanup(func() {
		drop()
		exec(`DROP TABLE IF EXISTS ` + partition)
		exec(`DELETE FROM domains WHERE id=$1`, m.DomainID)
		exec(`DROP FUNCTION journal_refuse()`)
	})

	j := captureJournal(t, "trace")
	check := func(at time.Time) model.Check {
		return model.Check{MonitorID: m.ID, CheckedAt: at, Success: true, StatusCode: 200, TotalMs: 12}
	}
	insert := func(at time.Time) (string, error) {
		op := logging.NewOp("run_id", "monitor_id", m.ID)
		c := check(at)
		return op.ID(), store.InsertCheck(logging.WithOp(context.Background(), op), &c)
	}

	// Partition absente : créée, puis la mesure écrite à la seconde tentative.
	exec(`DROP TABLE IF EXISTS ` + partition)
	id, err := insert(far)
	if err != nil {
		t.Fatal(err)
	}
	j.want("db.partition.missing", "run_id="+id, "attempt=1", "sqlstate=23514")
	j.want("db.check.completed", "run_id="+id, "attempt=2", "raw_write=confirmed")

	// Une mesure d'il y a deux jours, cumulée : la suivante de la même heure arrivera en retard.
	old := time.Now().UTC().Add(-48 * time.Hour).Truncate(time.Hour).Add(10 * time.Minute)
	if _, err := insert(old); err != nil {
		t.Fatal(err)
	}
	ret := model.DefaultRetention()
	job := func() context.Context {
		return logging.WithOp(context.Background(), logging.NewOp("job_id", "task", "maintenance"))
	}
	if err := store.RollupChecks(job(), ret); err != nil {
		t.Fatal(err)
	}
	j.want("rollup.started", "resolution=hour")
	j.want("rollup.completed", "resolution=day")

	// Cumul en retard en échec : la mesure est enregistrée, et le journal le dit.
	exec(`CREATE TRIGGER journal_hourly BEFORE INSERT ON checks_hourly FOR EACH STATEMENT EXECUTE FUNCTION journal_refuse('40P01')`)
	id, err = insert(old.Add(time.Minute))
	if err != nil {
		t.Fatalf("la mesure est écrite : %v", err)
	}
	j.want("db.check.completed", "run_id="+id, "raw_write=confirmed")
	j.want("db.rollup_late.failed", "run_id="+id, "raw_write=confirmed", "rollup=failed", "resolution=hour", "sqlstate=40P01", "level=WARN")

	// La maintenance bute sur le même interblocage : le cumul échoue, la purge est suspendue.
	NewScheduler(store, time.Second).purgeChecks(job(), ret)
	j.want("rollup.failed", "sqlstate=40P01", "attempt=1", "level=ERROR", "resolution=hour")
	j.want("task.failed", "task=maintenance", "sqlstate=40P01")
	j.want("purge.skipped", "reason=rollup_failed", "level=WARN")

	// Écriture refusée par PostgreSQL : « failed ». Sans réponse de la base : « unknown ».
	exec(fmt.Sprintf(`CREATE TRIGGER journal_raw BEFORE INSERT ON checks FOR EACH ROW WHEN (NEW.monitor_id = %d) EXECUTE FUNCTION journal_refuse('23502')`, int64(m.ID)))
	id, err = insert(time.Now())
	if err == nil {
		t.Fatal("écriture attendue en échec")
	}
	j.want("db.check.failed", "run_id="+id, "raw_write=failed", "sqlstate=23502", "level=ERROR")
	if got := db.WriteOutcome(context.DeadlineExceeded); got != "unknown" {
		t.Errorf("sans réponse : %s", got)
	}
	if all := j.files() + j.stderr(); strings.Contains(all, "zzsecret") || strings.Contains(all, "journaux-base.example") {
		t.Errorf("le texte d'une erreur PostgreSQL est sorti :\n%s", all)
	}
}
