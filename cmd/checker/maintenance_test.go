package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/mail/mailtest"
	"monitoring/internal/maintenance"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

func maintenanceStore(t *testing.T) (*db.Store, func(string) model.Monitor, func(model.Monitor, time.Time, int, string) model.MaintenanceSeries) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL non défini (PostgreSQL requis)")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store := db.NewStore(conn)
	store.Secrets, _ = secrets.New("cle-de-test-pour-les-maintenances")
	clean := func() {
		conn.Exec(`DELETE FROM domain_groups WHERE name LIKE 'test-mnt-%'`)
		conn.Exec(`DELETE FROM domains WHERE name LIKE 'mnt-%.example'`)
		conn.Exec(`DELETE FROM subscribers WHERE email LIKE '%@mnt.example'`)
		conn.Exec(`DELETE FROM channels WHERE name LIKE 'test-mnt-%'`)
	}
	clean()
	t.Cleanup(func() { clean(); conn.Close() })
	mk := func(name string) model.Monitor {
		m := model.Monitor{Name: name, URL: "https://mnt-" + name + ".example/", Enabled: true, FailureThreshold: 3, AlertEnabled: true, IntervalSeconds: 60}
		if err := store.CreateMonitor(context.Background(), &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	// window : une plage ponctuelle, même passée (le test remonte le temps).
	window := func(m model.Monitor, start time.Time, minutes int, mode string) model.MaintenanceSeries {
		u := start.UTC()
		x := model.MaintenanceSeries{MonitorID: m.ID, Name: "Intervention", Mode: mode, Timezone: "UTC",
			Rule: maintenance.Rule{Kind: maintenance.Once, Date: u.Format("2006-01-02"), Time: u.Format("15:04"), Minutes: minutes}}
		if _, err := store.CreateSeries(context.Background(), &x, time.Time{}); err != nil {
			t.Fatal(err)
		}
		return x
	}
	return store, mk, window
}

func addCheck(t *testing.T, store *db.Store, m model.Monitor, at time.Time, ok bool, planned model.ID) model.Check {
	t.Helper()
	c := model.Check{MonitorID: m.ID, CheckedAt: at, Success: ok, StatusCode: 200, TotalMs: 50, PlannedID: planned}
	if !ok {
		c.StatusCode, c.Error = 503, "statut 503"
	}
	if err := store.InsertCheck(context.Background(), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func openIncident(t *testing.T, store *db.Store, m model.Monitor) *model.Incident {
	t.Helper()
	i, err := store.OpenIncident(context.Background(), m.ID)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// Le cas de référence : une mesure par minute sur une heure, une plage de la 15e à la 30e minute.
func TestMaintenanceReferenceCoverage(t *testing.T) {
	store, mk, window := maintenanceStore(t)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	suspend, observe := mk("suspend"), mk("observe")
	window(suspend, start.Add(15*time.Minute), 15, model.ModeSuspend)
	window(observe, start.Add(15*time.Minute), 15, model.ModeObserve)

	s := NewScheduler(store, time.Second)
	s.tel = newCollector()
	set := plannedSet{}
	for _, m := range []model.Monitor{suspend, observe} {
		list, err := store.SeriesOccurrences(ctx, m.ID, start)
		if err != nil || len(list) != 1 {
			t.Fatalf("occurrences : %d %v", len(list), err)
		}
		set[m.ID] = list
	}
	s.windows.Store(&set)

	// Suspension : 45 contrôles attendus, 15 créneaux ni attendus ni manqués.
	for i := range 60 {
		at := start.Add(time.Duration(i) * time.Minute)
		if !s.suspended(ctx, suspend, at, 0) {
			s.tel.begin(0, 0)
		}
	}
	got := s.tel.snapshot(store, newNetGuard()).Slots
	if got.Eligible != 45 || got.Suspended != 15 || got.Missed != 0 {
		t.Errorf("suspension : %d attendus, %d suspendus, %d manqués", got.Eligible, got.Suspended, got.Missed)
	}

	// Suivi : 60 contrôles, les 15 échecs 503 de la plage restent enregistrés comme tels et n’ouvrent rien.
	for i := range 60 {
		at := start.Add(time.Duration(i) * time.Minute)
		if s.suspended(ctx, observe, at, 0) {
			t.Fatal("le mode « continuer » ne suspend rien")
		}
		var planned model.ID
		if p := s.plannedAt(observe.ID, at); p != nil {
			planned = p.OccurrenceID
		}
		c := addCheck(t, store, observe, at, planned == 0, planned)
		if planned != 0 {
			s.trackIncident(ctx, observe, c)
		}
	}
	if i := openIncident(t, store, observe); i != nil {
		t.Errorf("incident ouvert par des échecs de la plage : %+v", i)
	}
	series, err := store.SeriesWhere(ctx, db.ByMonitor, []model.ID{observe.ID}, start, start.Add(time.Hour), time.Hour, db.StatusFilter{})
	if err != nil {
		t.Fatal(err)
	}
	checks, successes, plannedN, failed := 0, 0, 0, 0
	for _, b := range series[0].Buckets {
		checks, successes, plannedN, failed = checks+b.Checks, successes+b.Successes, plannedN+b.Planned, failed+b.PlannedFail
	}
	if checks != 60 || successes != 45 || plannedN != 15 || failed != 15 {
		t.Errorf("suivi : %d contrôles, %d succès, %d planifiés dont %d en échec ; attendu 60, 45, 15, 15", checks, successes, plannedN, failed)
	}
}

// Autour d'une plage : les seuils repartent des mesures faites depuis sa fin, et un incident ouvert ne se ferme pas tout seul.
func TestMaintenanceIncidents(t *testing.T) {
	store, mk, window := maintenanceStore(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Minute)
	s := NewScheduler(store, time.Second)
	s.tel = newCollector()

	quiet, before := mk("quiet"), mk("before")
	occurrence := map[model.ID]model.ID{}
	for _, m := range []model.Monitor{quiet, before} {
		window(m, now.Add(-20*time.Minute), 10, model.ModeObserve) // de -20 à -10 minutes
		list, _ := store.SeriesOccurrences(ctx, m.ID, now.Add(-time.Hour))
		occurrence[m.ID] = list[0].ID
	}
	run := func(m model.Monitor, ago int, ok bool, planned model.ID) {
		c := addCheck(t, store, m, now.Add(-time.Duration(ago)*time.Minute), ok, planned)
		s.trackIncident(ctx, m, c)
	}
	// Deux échecs avant, un pendant : après la plage, il en faut trois nouveaux.
	run(quiet, 23, false, 0)
	run(quiet, 22, false, 0)
	run(quiet, 15, false, occurrence[quiet.ID])
	run(quiet, 9, false, 0)
	run(quiet, 8, false, 0)
	if i := openIncident(t, store, quiet); i != nil {
		t.Fatalf("incident ouvert avec deux mesures depuis la fin de la plage : %+v", i)
	}
	run(quiet, 7, false, 0)
	if openIncident(t, store, quiet) == nil {
		t.Error("trois échecs depuis la fin : l'incident devait s'ouvrir")
	}

	// Incident ouvert avant la plage : un succès pendant ne le ferme pas, un échec après ne le double pas.
	if err := store.StartIncident(ctx, before.ID, "down", "statut 503", now.Add(-30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	first := openIncident(t, store, before)
	run(before, 15, true, occurrence[before.ID])
	run(before, 9, false, 0)
	if i := openIncident(t, store, before); i == nil || i.ID != first.ID {
		t.Fatalf("incident antérieur : %+v, attendu le même encore ouvert", i)
	}
	run(before, 8, true, 0)
	if openIncident(t, store, before) != nil {
		t.Error("un succès mesuré après la plage ferme l'incident")
	}
}

// Une alerte en attente au moment de la plage ne part ni pendant, ni après.
func TestMaintenanceMutesAlerts(t *testing.T) {
	store, mk, window := maintenanceStore(t)
	ctx := context.Background()
	m := mk("muted")
	srv := mailtest.Start(t)
	cfg := mail.Config{Host: srv.Host, Port: srv.Port, From: "n@mnt.example", FromName: "Monitoring", Location: time.UTC}
	res, err := store.Subscribe(ctx, "ana@mnt.example", 0, true, mail.Token())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmSubscriber(ctx, res.Subscriber.Token); err != nil {
		t.Fatal(err)
	}
	f := &fakeSend{got: map[string][]channel.Message{}, fail: map[string]bool{}}
	const hook = "https://canal-mnt.example/h"
	if _, err := store.CreateChannel(ctx, db.ChannelInput{Name: "test-mnt-canal", Kind: "webhook", Enabled: true, DomainIDs: []model.ID{m.DomainID}, Config: channel.Config{URL: hook}}); err != nil {
		t.Fatal(err)
	}
	x := window(m, time.Now().Add(-5*time.Minute), 60, model.ModeObserve)
	if err := store.StartIncident(ctx, m.ID, "down", "statut 503", time.Now()); err != nil {
		t.Fatal(err)
	}
	send := func() {
		if err := notifyOnce(ctx, store, cfg); err != nil {
			t.Fatal(err)
		}
		channelsOnce(ctx, store, cfg, f.send, map[model.ID]*retry{})
	}
	send()
	if _, err := store.StopSeries(ctx, x.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	send() // la plage est finie : rien n'est rejoué
	if err := store.ResolveIncident(ctx, openIncident(t, store, m).ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	send() // ni le rétablissement d'un incident tu
	for _, msg := range srv.Messages() {
		if msg.To[0] == "ana@mnt.example" {
			t.Errorf("mail parti : %s", msg.Body())
		}
	}
	if len(f.got[hook]) != 0 {
		t.Errorf("canal : %+v", f.got[hook])
	}
}

// Une URL en maintenance ne déclenche pas l'alerte de son groupe et ne masque pas une panne d'une autre.
func TestMaintenanceGroups(t *testing.T) {
	store, mk, window := maintenanceStore(t)
	ctx := context.Background()
	now := time.Now().UTC()
	a, b := mk("grp-a"), mk("grp-b")
	g, err := store.CreateGroup(ctx, "test-mnt-groupe", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGroupDomains(ctx, g.ID, []model.ID{a.DomainID, b.DomainID}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGroupAlerts(ctx, g.ID, model.GroupAlerts{Down: true, DownDomain: "any", DownGroup: "any", SlowDomain: "any", SlowGroup: "any"}); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		addCheck(t, store, a, now.Add(time.Duration(i-10)*time.Minute), true, 0)
		addCheck(t, store, b, now.Add(time.Duration(i-10)*time.Minute), true, 0)
	}
	s := NewScheduler(store, time.Second)
	open := func() bool {
		s.evalGroups(ctx)
		list, err := store.OpenGroupIncidents(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, ok := list[g.ID]
		return ok
	}
	x := window(a, now.Add(-6*time.Minute), 60, model.ModeObserve)
	list, _ := store.SeriesOccurrences(ctx, a.ID, now)
	for i := range 3 {
		addCheck(t, store, a, now.Add(time.Duration(i-5)*time.Minute), false, list[0].ID)
	}
	if open() {
		t.Fatal("des échecs d'une plage ne déclenchent pas le groupe")
	}
	for i := range 3 {
		addCheck(t, store, b, now.Add(time.Duration(i-4)*time.Minute), false, 0)
	}
	if !open() {
		t.Fatal("la panne de l'autre URL doit ouvrir l'incident du groupe")
	}
	// Une seconde plage, sur l'URL en panne : le calendrier ne ferme pas l'incident.
	y := window(b, now.Add(-time.Minute), 60, model.ModeSuspend)
	if !open() {
		t.Error("l'incident de groupe ouvert ne se ferme pas parce qu'une plage commence")
	}
	for _, id := range []model.ID{x.ID, y.ID} {
		if _, err := store.StopSeries(ctx, id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if !open() {
		t.Error("ni parce qu'elle finit, sans mesure nouvelle")
	}
}

// Un collecteur relancé au milieu d'une plage la retrouve en base, et les débuts et fins ne se rejouent pas.
func TestMaintenanceRestart(t *testing.T) {
	store, mk, window := maintenanceStore(t)
	ctx := context.Background()
	m := mk("restart")
	window(m, time.Now().Add(-5*time.Minute), 30, model.ModeSuspend)

	for run := range 2 {
		s := NewScheduler(store, time.Second)
		s.tel = newCollector()
		s.syncMaintenance(ctx)
		if p := s.plannedAt(m.ID, time.Now()); p == nil || p.Mode != model.ModeSuspend {
			t.Fatalf("démarrage %d : plage en cours non retrouvée (%v)", run+1, p)
		}
	}
	left, err := store.Transitions(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range left {
		if x.MonitorID == m.ID {
			t.Errorf("début ou fin rejoué : %+v", x)
		}
	}
}

// Une mesure garde le contexte de son départ, même si la plage finit ou commence pendant la requête.
func TestMaintenanceInFlight(t *testing.T) {
	store, mk, _ := maintenanceStore(t)
	ctx := context.Background()
	s := NewScheduler(store, time.Second)
	s.tel = newCollector()

	var during plannedSet // ce que la synchronisation écrit pendant que la requête est en vol
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.windows.Store(&during)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	now := time.Now()
	for _, x := range []struct {
		name          string
		before, after bool // une plage au départ, à l'arrivée
	}{{"ends", true, false}, {"starts", false, true}} {
		m := mk(x.name)
		window := []model.Occurrence{{ID: 7, MonitorID: m.ID, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), Mode: model.ModeObserve, Status: model.OccurrencePlanned}}
		set := plannedSet{}
		during = plannedSet{}
		if x.before {
			set[m.ID] = window
		}
		if x.after {
			during[m.ID] = window
		}
		s.windows.Store(&set)
		m.URL = srv.URL
		s.check(ctx, m)
		recent, err := store.RecentChecks(ctx, []model.ID{m.ID}, 1)
		checks := recent[m.ID]
		if err != nil || len(checks) != 1 {
			t.Fatalf("%s : mesure non enregistrée (%d, %v)", x.name, len(checks), err)
		}
		if got := checks[0].PlannedID != 0; got != x.before {
			t.Errorf("%s : mesure rattachée à une plage = %v, attendu %v", x.name, got, x.before)
		}
	}
}
