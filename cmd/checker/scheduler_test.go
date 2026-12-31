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
	w, now := newTLSWatch(), time.Now()
	see := func(m model.Monitor, sha string, at time.Time) bool {
		return w.seen(m, []model.DestCert{{Step: 1, Host: "a.example", Port: "443", SHA256: sha}}, at)
	}
	w.load(map[model.TLSKey]string{got[0].key: "AAA"})
	if see(ms[1], "AAA", now) || w.isDue(got[0].key) {
		t.Error("même empreinte : rien à refaire")
	}
	if !see(ms[0], "BBB", now) || !w.isDue(got[0].key) {
		t.Error("autre empreinte vue par la mesure : inspection à refaire")
	}
	if len(w.wake) != 1 {
		t.Error("la boucle des inspections devait être réveillée")
	}
	// La lecture de la base au début du passage n'efface pas la demande.
	w.load(map[model.TLSKey]string{got[0].key: "AAA"})
	if !w.isDue(got[0].key) {
		t.Error("demande perdue avant l'inspection")
	}
	// L'IP imposée désigne un autre serveur : son inspection est la sienne.
	if w.isDue(got[2].key) {
		t.Error("l'hôte joint par une IP imposée n'est pas en cause")
	}

	// Deux serveurs présentent tour à tour AAA et BBB : chaque empreinte demande une inspection, pas une par mesure.
	w.inspected(got[0].key, "BBB")
	n := 0
	for i := range 60 {
		at := now.Add(time.Duration(i) * time.Minute)
		if see(ms[0], []string{"AAA", "BBB"}[i%2], at) {
			n++
			w.inspected(got[0].key, []string{"AAA", "BBB"}[i/2%2])
		}
	}
	if n > 1 {
		t.Errorf("%d inspections demandées en une heure par deux certificats alternés", n)
	}
	// Le lendemain, une empreinte qui diffère toujours de la dernière inspection la redemande.
	w.inspected(got[0].key, "AAA")
	if !see(ms[0], "BBB", now.Add(25*time.Hour)) {
		t.Error("certificat différent depuis plus d'un jour : inspection à refaire")
	}
	// Un hôte que plus aucune URL ne surveille n'attend rien.
	w.load(map[model.TLSKey]string{})
	if w.isDue(got[0].key) || see(ms[0], "CCC", now.Add(26*time.Hour)) {
		t.Error("hôte qui n'est plus surveillé")
	}
}

// Le certificat d'un hôte atteint par redirection relance l'inspection de cet hôte s'il est surveillé, jamais celle de l'hôte de départ.
func TestTLSWatchReadsEveryDestination(t *testing.T) {
	m := model.Monitor{ID: 1, URL: "https://a.example/", TargetIP: "10.0.0.1"}
	a := model.TLSKey{Host: "a.example", Port: "443", TargetIP: "10.0.0.1"}
	b := model.TLSKey{Host: "b.example", Port: "443"}
	w := newTLSWatch()
	w.load(map[model.TLSKey]string{a: "A1", b: "B1"})
	path := func(a, b string) []model.DestCert {
		return []model.DestCert{{Step: 1, Host: "a.example", Port: "443", SHA256: a}, {Step: 2, Host: "b.example", Port: "443", SHA256: b},
			{Step: 3, Host: "c.example", Port: "443", SHA256: "C1"}}
	}
	if w.seen(m, path("A1", "B1"), time.Now()) {
		t.Error("aucun certificat n'a changé")
	}
	if !w.seen(m, path("A1", "B2"), time.Now()) || w.isDue(a) || !w.isDue(b) {
		t.Errorf("seul b.example a changé : %+v", w.due)
	}
	if !w.seen(m, path("A2", "B2"), time.Now()) || !w.isDue(a) {
		t.Errorf("a.example a changé aussi : %+v", w.due)
	}
}
