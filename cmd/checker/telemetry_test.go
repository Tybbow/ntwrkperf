package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/telemetry"
)

func telemetryStore(t *testing.T) (*db.Store, func()) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db.NewStore(conn), func() { conn.Close() }
}

// Chaque sortie d'une mesure est comptée une fois : persistée (avec sa catégorie : un 503 est un contrôle réalisé), écriture
// perdue, ignorée (réseau du checker), abandonnée (modification ou arrêt). Les comptes se rapprochent, et rien de ce qui est
// publié ne contient l'adresse mesurée.
func TestCheckOutcomesCounted(t *testing.T) {
	store, closeDB := telemetryStore(t)
	defer closeDB()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer ok.Close()
	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer fail.Close()
	ctx := context.Background()
	mOK := &model.Monitor{Name: "tel-ok", URL: ok.URL + "/secret-path?token=abc", IntervalSeconds: 60, Enabled: true, TimeoutSeconds: 5}
	mFail := &model.Monitor{Name: "tel-fail", URL: fail.URL + "/", IntervalSeconds: 60, Enabled: true, TimeoutSeconds: 5}
	for _, m := range []*model.Monitor{mOK, mFail} {
		if err := store.CreateMonitor(ctx, m); err != nil {
			t.Fatal(err)
		}
		defer store.DB.Exec(`DELETE FROM domains WHERE id=$1`, m.DomainID)
	}

	tel = newCollector()
	s := NewScheduler(store, time.Second)
	run := func(s *Scheduler, ctx context.Context, m *model.Monitor) {
		s.tel.begin(0, 0)
		s.check(ctx, *m)
	}
	run(s, ctx, mOK)   // persistée, ok
	run(s, ctx, mFail) // persistée, http : la cible est en panne, la collecte non

	// Le réseau du checker interrompu : l'échec est écarté, pas écrit.
	s.guard.mu.Lock()
	s.guard.enabled, s.guard.known, s.guard.down, s.guard.since, s.guard.checked = true, true, true, time.Now(), time.Now()
	s.guard.mu.Unlock()
	run(s, ctx, mFail)
	s.guard.mu.Lock()
	s.guard.down = false
	s.guard.mu.Unlock()

	// Modification de l'URL pendant la mesure, puis arrêt du checker.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	run(s, cancelled, mOK)
	s.root = cancelled
	run(s, cancelled, mOK)
	s.root = nil

	// La base injoignable : l'écriture échoue, le résultat est perdu (compté), aucun incident n'est ouvert.
	closedConn, err := db.Open(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	closedConn.Close()
	bad := NewScheduler(db.NewStore(closedConn), time.Second)
	run(bad, ctx, mFail)

	sn := tel.snapshot(store, s.guard)
	c := sn.Slots
	if c.Started != 6 || c.Persisted != 2 || c.IgnoredNetwork != 1 || c.CancelledReconfig != 1 || c.CancelledShutdown != 1 || c.WriteFailed != 1 || c.InFlight != 0 {
		t.Fatalf("comptes : %+v", c)
	}
	if !c.Reconciled() {
		t.Fatalf("rapprochement : %+v", c)
	}
	if sn.Results["ok"] != 1 || sn.Results["http"] != 1 {
		t.Fatalf("catégories : %v", sn.Results)
	}
	if sn.Lateness.Count != 6 || sn.Write.Count != 3 || sn.LastWrite == nil {
		t.Fatalf("histogrammes : retard %d, écritures %d", sn.Lateness.Count, sn.Write.Count)
	}
	if inc, _ := store.OpenIncident(ctx, mFail.ID); inc != nil {
		t.Fatal("une écriture perdue ne doit pas ouvrir d'incident")
	}
	raw, _ := json.Marshal(sn)
	host := strings.TrimPrefix(ok.URL, "http://")
	for _, private := range []string{host, "secret-path", "token", "tel-ok", `"503"`} {
		// « 503 » entre guillemets : le code HTTP comme clé ou valeur texte. Le nombre nu peut sortir par hasard d'une durée.
		if strings.Contains(string(raw), private) {
			t.Fatalf("donnée privée publiée : %q", private)
		}
	}
	if evs := tel.drainEvents(); len(evs) != 1 || evs[0].Kind != "write_failed" {
		t.Fatalf("événements : %+v", evs)
	}
}

// Une mesure plus longue que l'intervalle : le Ticker perd des tops, l'autosurveillance compte ces créneaux manqués, et le
// battement (une autre boucle) n'en sait rien. Le planning n'est pas changé.
func TestSchedulerCountsMissedSlots(t *testing.T) {
	store, closeDB := telemetryStore(t)
	defer closeDB()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2500 * time.Millisecond)
		w.Write([]byte("ok"))
	}))
	defer slow.Close()
	ctx := context.Background()
	m := &model.Monitor{Name: "tel-lent", URL: slow.URL, IntervalSeconds: 5, Enabled: true, TimeoutSeconds: 10}
	if err := store.CreateMonitor(ctx, m); err != nil {
		t.Fatal(err)
	}
	defer store.DB.Exec(`DELETE FROM domains WHERE id=$1`, m.DomainID)
	fast := *m
	fast.IntervalSeconds = 1 // la boucle d'une URL, seule, sur un intervalle plus court que la mesure (2,5 s)

	tel = newCollector()
	s := NewScheduler(store, time.Second)
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { s.loop(rctx, fast); close(done) }()
	time.Sleep(6500 * time.Millisecond)
	cancel()
	<-done
	c := tel.snapshot(store, nil).Slots
	if c.Missed == 0 || c.Started < 2 || !c.Reconciled() {
		t.Fatalf("créneaux : %+v (attendu des créneaux manqués, et des comptes rapprochés)", c)
	}
	// La cohorte se ferme au dernier démarrage : selon la durée réelle des mesures (plus longue sous -race ou en charge),
	// 3 à 6 créneaux sont comptés en 6,5 s. Le nombre exact n'est pas l'objet du test : les créneaux manqués et le rapprochement.
	if c.Eligible < 3 {
		t.Fatalf("créneaux éligibles : %d en 6,5 s à 1 s d'intervalle", c.Eligible)
	}
}

// Les tâches de fond : un échec puis un retour notent deux événements ; une tâche qui ne dit pas ses erreurs n'a ni échec ni
// réussite. Un canal en échec reste « en attente » avec la date de son premier échec.
func TestTasksAndChannels(t *testing.T) {
	tel = newCollector()
	tel.task("rollup", time.Hour)(errors.New("panne"))
	tel.task("rollup", time.Hour)(nil)
	tel.pass("icons", time.Hour)()
	first := time.Now().Add(-20 * time.Minute)
	reportWaiting(map[model.ID]*retry{1: {failures: 3, since: first, kind: "slack"}, 2: {failures: 1, since: time.Now(), kind: "slack"}})
	tel.channelPass("slack", errors.New("x"))
	sn := tel.snapshot(nil, nil)
	r, ic := sn.Tasks["rollup"], sn.Tasks["icons"]
	if r.Runs != 2 || r.Failures != 1 || r.LastSuccess == nil || !r.ErrorsTracked {
		t.Fatalf("rollup : %+v", r)
	}
	if ic.ErrorsTracked || ic.LastSuccess != nil || ic.Failures != 0 || ic.Runs != 1 {
		t.Fatalf("icons : %+v", ic)
	}
	sl := sn.Channels["slack"]
	if sl.Waiting != 2 || sl.OldestWaiting == nil || !sl.OldestWaiting.Equal(first.UTC()) || sl.Failed != 1 {
		t.Fatalf("slack : %+v", sl)
	}
	reportWaiting(map[model.ID]*retry{})
	if w := tel.snapshot(nil, nil).Channels["slack"].Waiting; w != 0 {
		t.Fatalf("slack rétabli : %d en attente", w)
	}
	var kinds []string
	for _, e := range tel.drainEvents() {
		kinds = append(kinds, e.Kind)
	}
	if strings.Join(kinds, ",") != "task_failed,task_recovered" {
		t.Fatalf("événements : %v", kinds)
	}
	// La file des événements est bornée : au-delà, ils sont comptés perdus, sans bloquer.
	for i := 0; i < 100; i++ {
		tel.event("sync_failed", nil)
	}
	if tel.eventsDropped.Load() != 36 {
		t.Fatalf("événements perdus : %d", tel.eventsDropped.Load())
	}
	if len(telemetry.ResultCategories) != len(tel.results) {
		t.Fatal("catégories")
	}
}

// Coût de l'autosurveillance sur le chemin d'une mesure : ce que begin et end ajoutent (go test -bench Telemetry -benchmem).
func BenchmarkTelemetryPerCheck(b *testing.B) {
	c := newCollector()
	chk := &model.Check{Success: true, StatusCode: 200}
	slots := telemetry.NewSlots(time.Now(), time.Minute)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			late, missed := time.Duration(0), int64(0)
			_ = slots // le planning d'une URL est tenu par sa seule goroutine : hors de la mesure parallèle
			c.begin(late, missed)
			c.end(outPersisted, chk, 120*time.Millisecond, 3*time.Millisecond)
		}
	})
}

// Coût d'une publication (toutes les 15 s) : l'état complet, ressources du processus comprises.
func BenchmarkTelemetrySnapshot(b *testing.B) {
	c := newCollector()
	for i := 0; i < 1000; i++ {
		c.begin(0, 0)
		c.end(outPersisted, &model.Check{Success: true}, time.Millisecond, time.Millisecond)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = c.snapshot(nil, nil)
	}
}
