package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/model"
	"monitoring/internal/probe"
)

// Le service de collecte relit la limite à chaque synchronisation, sans redémarrer, et l'applique aux contrôles planifiés des URL déjà
// créées. Ce que la base garde se relit comme la mesure l'a donné.
func TestScheduledChecksFollowTheLimit(t *testing.T) {
	store, exec := journalStore(t)
	forget := func() {
		store.ResetMonitorDefaults(context.Background())
		probe.SetMaxRedirects(model.DefaultMaxRedirects)
	}
	forget()
	t.Cleanup(forget)
	var got atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, fmt.Sprintf("/%d", got.Add(1)), http.StatusFound)
	}))
	defer srv.Close()
	m := model.Monitor{Name: "Sans fin", URL: srv.URL + "/", Method: "GET", IntervalSeconds: 60, TimeoutSeconds: 5, Enabled: true, FollowRedirects: true, FailureThreshold: 3}
	if err := store.CreateMonitor(t.Context(), &m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { exec(`DELETE FROM domains WHERE id = $1`, m.DomainID) })
	j := captureJournal(t, "trace")
	s := NewScheduler(store, time.Second)
	s.guard.configure(false, "") // sinon un échec fait tester Internet

	for _, x := range []struct {
		stored string // valeurs enregistrées ; vide : aucune
		limit  int
	}{
		{"", 9},
		{`{"interval_seconds":60,"max_redirects":3}`, 3},
		{`{"interval_seconds":60}`, 9}, // enregistrées par une version précédente
		{`{"interval_seconds":60,"max_redirects":10}`, 10},
		{`{"interval_seconds":60,"max_redirects":99}`, 10}, // écrites à la main : le plafond tient
		{"", 9},
	} {
		if x.stored == "" {
			store.ResetMonitorDefaults(t.Context())
		} else if err := store.SetSetting(t.Context(), "monitor_defaults", x.stored); err != nil {
			t.Fatal(err)
		}
		s.syncProbe(t.Context())
		exec(`DELETE FROM checks WHERE monitor_id = $1`, m.ID)
		got.Store(0)
		s.check(logging.WithOp(context.Background(), logging.NewOp("run_id", "monitor_id", m.ID)), m)

		last, err := store.RecentChecks(t.Context(), []model.ID{m.ID}, 1)
		if err != nil || len(last[m.ID]) != 1 {
			t.Fatalf("%s : %+v %v", x.stored, last, err)
		}
		c := last[m.ID][0]
		phase, step := c.Failed()
		if int(got.Load()) != x.limit+1 || c.Redirects == nil || *c.Redirects != x.limit || phase != model.PhaseRedirect || step != x.limit+1 ||
			!strings.Contains(c.Error, fmt.Sprintf("la limite de %d redirections", x.limit)) {
			t.Errorf("%q : %d requêtes, phase %s, étape %d, %+v ; attendu une limite de %d", x.stored, got.Load(), phase, step, c, x.limit)
		}
		// L'alerte donne la même cause et l'étape. Le mot « redirection » y est déjà.
		if cause, want := causeOf("fr", db.Notice{LastError: c.Error}, &c), fmt.Sprintf("%s, étape %d", c.Error, x.limit+1); cause != want {
			t.Errorf("cause de l'alerte : %q, attendu %q", cause, want)
		}
	}
	// Le changement est dit une fois, et la cause porte son code.
	log := j.files()
	if n := strings.Count(log, "event=config.redirects_changed"); n != 4 {
		t.Errorf("%d changements dans le journal, 4 attendus", n)
	}
	for _, want := range []string{"max_redirects=3", "err_code=too_many_redirects", "event=http.redirect_refused"} {
		if !strings.Contains(log, want) {
			t.Errorf("journal sans %q", want)
		}
	}
	if strings.Contains(log, "fields_dropped") {
		t.Error("un champ du journal n'est pas autorisé")
	}
}
