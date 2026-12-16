package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

func TestSchedulerEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()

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

	m := &model.Monitor{Name: "test", URL: srv.URL, IntervalSeconds: 5, Enabled: true, FollowRedirects: true}
	if err := store.CreateMonitor(context.Background(), m); err != nil {
		t.Fatal(err)
	}

	defer conn.Exec(`DELETE FROM domains WHERE id=$1`, m.DomainID) // cascade monitors + checks

	// Rétention énorme : Run purge au démarrage, et TEST_DATABASE_URL peut désigner une base qui contient de vraies mesures.
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { NewScheduler(store, time.Second).Run(ctx); close(done) }()

	// Attend le premier check (le scheduler décale le démarrage de chaque monitor).
	var n, ok int
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if err := conn.QueryRow(`SELECT COUNT(*), COUNT(*) FILTER (WHERE success) FROM checks WHERE monitor_id=$1`, m.ID).Scan(&n, &ok); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			break
		}
	}
	cancel()
	<-done
	if n < 1 || ok != n {
		t.Fatalf("checks=%d succès=%d, attendu au moins 1 check réussi", n, ok)
	}
}

// Les URL d'un même hôte partagent une inspection : celle du site sert à la faire (le proxy s'y applique), la première qui
// alerte porte l'alerte. Les adresses http n'en ont pas.
func TestTLSTargets(t *testing.T) {
	ms := []model.Monitor{
		{ID: 1, URL: "https://a.example/x", SpaceID: 7},
		{ID: 2, URL: "https://A.example/y", AlertEnabled: true},
		{ID: 3, URL: "http://a.example/"},
		{ID: 4, URL: "https://a.example:8443/"},
		{ID: 5, URL: "https://a.example/", TargetIP: "10.0.0.1"},
	}
	got := tlsTargets(ms)
	if len(got) != 3 {
		t.Fatalf("hôtes : %+v", got)
	}
	if got[0].inspect.ID != 2 || got[0].alert == nil || got[0].alert.ID != 2 {
		t.Errorf("a.example:443 : inspectée par %d, alerte %v", got[0].inspect.ID, got[0].alert)
	}
	if got[1].key.Port != "8443" || got[2].key.TargetIP != "10.0.0.1" || got[1].alert != nil {
		t.Errorf("autres clés : %+v", got[1:])
	}
	w := newTLSWatch()
	w.set(got[0].key, "AAA")
	w.seen(ms[1], "AAA")
	if w.isDue(got[0].key) {
		t.Error("même empreinte : rien à refaire")
	}
	w.seen(ms[0], "BBB")
	if !w.isDue(got[0].key) {
		t.Error("autre empreinte vue par la mesure : inspection à refaire")
	}
}
