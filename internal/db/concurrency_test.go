package db

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"monitoring/internal/model"
)

// Deux écritures qui partent de la même lecture : la seconde est refusée (ErrMonitorChanged) au lieu de rétablir en
// silence ce que la première avait changé. Deux ajouts simultanés de la même URL : un seul passe.
func TestConcurrentMonitorWrites(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := NewStore(conn)
	ctx := context.Background()
	t.Cleanup(func() { conn.Exec(`DELETE FROM domains WHERE name = 'test-concurrence.example'`) })

	m := &model.Monitor{Name: "Accueil", URL: "https://test-concurrence.example/", Enabled: true}
	if err := s.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetMonitor(ctx, m.ID)
	b, _ := s.GetMonitor(ctx, m.ID)
	a.Enabled = false
	if err := s.UpdateMonitor(ctx, &a); err != nil {
		t.Fatal(err)
	}
	b.Name = "Renommée"
	if err := s.UpdateMonitor(ctx, &b); !errors.Is(err, ErrMonitorChanged) {
		t.Fatalf("écriture sur une version périmée : %v", err)
	}
	if got, _ := s.GetMonitor(ctx, m.ID); got.Enabled || got.Name != "Accueil" {
		t.Fatalf("la pause a été perdue : %+v", got)
	}

	// Deux ajouts de la même URL en même temps : un seul est créé, l'autre reçoit une *DuplicateError.
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.CreateMonitor(ctx, &model.Monitor{Name: "Santé", URL: "https://test-concurrence.example/sante", Enabled: true})
		}()
	}
	wg.Wait()
	created := 0
	for _, err := range errs {
		var dup *DuplicateError
		switch {
		case err == nil:
			created++
		case !errors.As(err, &dup):
			t.Fatalf("erreur inattendue : %v", err)
		}
	}
	if created != 1 {
		t.Fatalf("%d URL créées au lieu d'une", created)
	}
}

// La suppression d'un domaine emporte toutes ses URL et leurs mesures, en une fois.
func TestDeleteDomain(t *testing.T) {
	st, conn := openTestStore(t)
	ctx := context.Background()
	t.Cleanup(func() { conn.Exec(`DELETE FROM domains WHERE name = 'suppr-domaine.example'`) })
	var dom model.ID
	for _, u := range []string{"https://suppr-domaine.example/", "https://suppr-domaine.example/api"} {
		m := &model.Monitor{Name: u, URL: u, Enabled: true}
		if err := st.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		if err := st.InsertCheck(ctx, &model.Check{MonitorID: m.ID, CheckedAt: time.Now(), Success: true}); err != nil {
			t.Fatal(err)
		}
		dom = m.DomainID
	}
	if err := st.DeleteDomain(ctx, dom); err != nil {
		t.Fatal(err)
	}
	var n int
	conn.QueryRow(`SELECT count(*) FROM monitors WHERE domain_id = $1`, dom).Scan(&n)
	if n != 0 {
		t.Fatalf("%d URL restantes", n)
	}
	if err := st.DeleteDomain(ctx, dom); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("domaine déjà supprimé : %v", err)
	}
}
