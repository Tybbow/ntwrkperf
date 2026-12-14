package main

import (
	"context"
	"os"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Une panne qui suit une lenteur s'ouvre sur la mesure qui ferme la lenteur, et une mesure en maintenance au milieu
// d'échecs ne casse pas la série (comme pour les groupes).
func TestIncidentTransitions(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	store := db.NewStore(conn)
	ctx := context.Background()
	cleanup := func() { conn.Exec(`DELETE FROM domains WHERE name = 'transitions.example'`) }
	cleanup()
	defer cleanup()

	limit := 500.0
	m := model.Monitor{Name: "API", URL: "https://transitions.example/", Enabled: true, AlertEnabled: true, FailureThreshold: 1, MaxTotalMs: &limit}
	if err := store.CreateMonitor(ctx, &m); err != nil {
		t.Fatal(err)
	}
	s := NewScheduler(store, time.Second)
	at := time.Now().Add(-time.Hour)
	rec := func(ok bool, total float64, maintenance bool) {
		t.Helper()
		at = at.Add(time.Minute)
		c := model.Check{MonitorID: m.ID, Success: ok, TotalMs: total, Maintenance: maintenance, CheckedAt: at}
		if !ok {
			c.Error = "délai dépassé"
		}
		if err := store.InsertCheck(ctx, &c); err != nil {
			t.Fatal(err)
		}
		s.trackIncident(ctx, m, c)
	}
	kind := func() string {
		t.Helper()
		inc, err := store.OpenIncident(ctx, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if inc == nil {
			return ""
		}
		return inc.Kind
	}

	rec(true, 900, false) // lent, seuil 1 : lenteur
	if got := kind(); got != "slow" {
		t.Fatalf("lenteur attendue, %q", got)
	}
	rec(false, 0, false) // la lenteur se ferme, la panne s'ouvre sur la même mesure
	if got := kind(); got != "down" {
		t.Fatalf("panne attendue après la lenteur, %q", got)
	}
	rec(true, 900, false) // la panne se ferme, la lenteur s'ouvre
	if got := kind(); got != "slow" {
		t.Fatalf("lenteur attendue après la panne, %q", got)
	}
	rec(true, 100, false)
	if got := kind(); got != "" {
		t.Fatalf("aucun incident attendu, %q", got)
	}

	// Seuil 2 : échec, maintenance, échec : deux échecs de suite hors maintenance.
	m.FailureThreshold = 2
	rec(false, 0, false)
	rec(true, 100, true)
	rec(false, 0, false)
	if got := kind(); got != "down" {
		t.Fatalf("panne attendue malgré la maintenance intercalée, %q", got)
	}
}
