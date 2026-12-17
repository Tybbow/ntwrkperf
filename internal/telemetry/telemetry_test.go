package telemetry

import (
	"encoding/json"
	"math"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)

// Les créneaux suivent le Ticker : une mesure plus longue que l'intervalle fait perdre des tops, et ces créneaux sont manqués.
func TestSlotsMissedWhenProbeOverruns(t *testing.T) {
	s := NewSlots(t0, time.Minute)
	steps := []struct {
		at           time.Duration
		late, missed time.Duration
		m            int64
	}{
		{0, 0, 0, 0},                                // première mesure, à l'heure
		{60 * time.Second, 0, 0, 0},                 // top suivant, à l'heure
		{150 * time.Second, 30 * time.Second, 0, 0}, // la précédente a duré 90 s : le top de 120 s attendait, 30 s de retard
		{180 * time.Second, 0, 0, 0},
		{330 * time.Second, 30 * time.Second, 0, 1}, // mesure de 150 s : deux tops (240 s, 300 s), un seul démarrage : un créneau perdu
		{360 * time.Second, 0, 0, 0},
	}
	for i, st := range steps {
		late, missed := s.Begin(t0.Add(st.at))
		if late != st.late || missed != st.m {
			t.Fatalf("étape %d (%s) : retard %s, manqués %d (attendu %s, %d)", i, st.at, late, missed, st.late, st.m)
		}
	}
}

// Le rapprochement de l'énoncé, sur une cohorte fermée de 100 créneaux : 3 manqués, 97 démarrés dont 2 ignorés (réseau
// du checker), 1 écriture perdue et 94 persistés, parmi lesquels 5 échecs HTTP. La couverture de collecte est de 94 % : les
// échecs des cibles ne la diminuent pas.
func TestReconcileHundredSlots(t *testing.T) {
	var c SlotCounts
	results := map[string]uint64{}
	s := NewSlots(t0, time.Minute)
	at := t0
	missedLeft := int64(3)
	for c.Eligible < 100 {
		// Trois mesures débordent chacune d'un créneau : le créneau suivant est perdu.
		step := time.Minute
		if missedLeft > 0 && c.Started%30 == 10 {
			step, missedLeft = 2*time.Minute, missedLeft-1
		}
		_, missed := s.Begin(at)
		c.Missed += uint64(missed)
		c.Eligible += uint64(missed) + 1
		c.Started++
		switch n := c.Started; {
		case n == 20 || n == 40:
			c.IgnoredNetwork++
		case n == 60:
			c.WriteFailed++
		default:
			c.Persisted++
			if n%17 == 0 && results["http"] < 5 {
				results["http"]++
			} else {
				results["ok"]++
			}
		}
		at = at.Add(step)
	}
	if c.Eligible != 100 || c.Missed != 3 || c.Started != 97 || c.Persisted != 94 || c.IgnoredNetwork != 2 || c.WriteFailed != 1 {
		t.Fatalf("cohorte : %+v", c)
	}
	if !c.Reconciled() {
		t.Fatalf("les comptes ne se rapprochent pas : %+v", c)
	}
	if results["http"] != 5 || results["ok"] != 89 {
		t.Fatalf("résultats : %v", results)
	}
	w := CheckerWindow{Slots: c}
	if cov := w.Coverage(); cov == nil || math.Abs(*cov-0.94) > 1e-9 {
		t.Fatalf("couverture %v, attendu 94 %%", cov)
	}
	// Une mesure encore en cours n'est ni perdue ni comptée : elle sort du calcul de la couverture.
	c.Eligible, c.Started, c.InFlight = c.Eligible+1, c.Started+1, 1
	if !c.Reconciled() || math.Abs(*CheckerWindow{Slots: c}.Coverage()-0.94) > 1e-9 {
		t.Fatalf("avec une mesure en cours : %+v", c)
	}
	// Un écart se voit.
	c.Persisted++
	if c.Reconciled() {
		t.Fatal("un résultat compté deux fois doit casser le rapprochement")
	}
}

func TestHistQuantilesAndWindows(t *testing.T) {
	var h Hist
	if q := h.Snap().Quantile(0.95); q != nil {
		t.Fatal("sans observation, un quantile est absent (nil), pas zéro")
	}
	for i := 0; i < 95; i++ {
		h.ObserveMs(3)
	}
	for i := 0; i < 5; i++ {
		h.ObserveMs(800)
	}
	s := h.Snap()
	p50, p95, p99 := s.Quantile(0.5), s.Quantile(0.95), s.Quantile(0.99)
	if *p50 < 2 || *p50 > 5 || *p95 < 2 || *p95 > 5 || *p99 < 500 || *p99 > 800 {
		t.Fatalf("p50 %v, p95 %v, p99 %v", *p50, *p95, *p99)
	}
	h.ObserveMs(0) // un temps nul est une valeur, pas une absence
	d := h.Snap().Sub(s)
	if d.Count != 1 || *d.Quantile(0.5) > 1 { // dans la première tranche (0 à 1 ms) : une estimation, à la largeur de la tranche près
		t.Fatalf("fenêtre : %+v", d)
	}
}

func snap(gen string, at time.Time, c SlotCounts) *CheckerSnapshot {
	return &CheckerSnapshot{Process: Process{Gen: gen, Started: t0}, At: at, Monitors: 10, Fastest: 60, Slots: c, LastWrite: &at,
		Results: map[string]uint64{}, Tasks: map[string]TaskState{}, Channels: map[string]ChannelState{}}
}

func find(list []Component, id string) Component {
	for _, c := range list {
		if c.ID == id {
			return c
		}
	}
	return Component{}
}

func TestEvaluate(t *testing.T) {
	now := t0.Add(time.Hour)
	beat := now.Add(-10 * time.Second)
	ok := SlotCounts{Eligible: 1000, Started: 1000, Persisted: 1000}
	prevOK := SlotCounts{Eligible: 500, Started: 500, Persisted: 500}
	base := func() HealthInput {
		return HealthInput{Now: now, DBReachable: true, BeatAt: &beat, Checker: snap("g1", beat, ok), CheckerPrev: snap("g1", now.Add(-5*time.Minute), prevOK)}
	}

	t.Run("tout va bien", func(t *testing.T) {
		in := base()
		if w := Worst(Evaluate(in)); w != StateNormal {
			t.Fatalf("état %s : %+v", w, Evaluate(in))
		}
	})
	t.Run("base injoignable : checker inconnu, pas arrêté", func(t *testing.T) {
		in := base()
		in.DBReachable, in.BeatAt, in.Checker = false, nil, nil
		l := Evaluate(in)
		if find(l, "checker").State != StateUnknown || find(l, "database").State != StateStopped || find(l, "collection").State != StateUnknown {
			t.Fatalf("%+v", l)
		}
	})
	t.Run("battement en retard puis arrêté", func(t *testing.T) {
		in := base()
		late := now.Add(-time.Minute)
		in.BeatAt = &late
		if c := find(Evaluate(in), "checker"); c.State != StateStale || c.Reason != "late_heartbeat" {
			t.Fatalf("%+v", c)
		}
		old := now.Add(-4 * time.Minute)
		in.BeatAt = &old
		if c := find(Evaluate(in), "checker"); c.State != StateStopped {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("battement présent, planificateur bloqué", func(t *testing.T) {
		in := base()
		in.Checker = snap("g1", beat, prevOK) // rien de neuf depuis 5 minutes
		lw := now.Add(-5 * time.Minute)
		in.Checker.LastWrite = &lw
		c := find(Evaluate(in), "collection")
		if c.State != StateDegraded || c.Reason != "no_slots" || find(Evaluate(in), "checker").State != StateNormal {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("écritures en échec", func(t *testing.T) {
		in := base()
		in.Checker.Slots = SlotCounts{Eligible: 1000, Started: 1000, Persisted: 990, WriteFailed: 10}
		if c := find(Evaluate(in), "collection"); c.State != StateDegraded || c.Reason != "write_failed" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("échecs des cibles : la collecte reste normale", func(t *testing.T) {
		in := base()
		in.Checker.Results = map[string]uint64{"ok": 400, "http": 300, "timeout": 300}
		if c := find(Evaluate(in), "collection"); c.State != StateNormal {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("créneaux manqués", func(t *testing.T) {
		in := base()
		in.Checker.Slots = SlotCounts{Eligible: 1000, Missed: 100, Started: 900, Persisted: 900}
		if c := find(Evaluate(in), "collection"); c.State != StateDegraded || c.Reason != "coverage_low" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("redémarrage : pas de fenêtre entre deux générations", func(t *testing.T) {
		in := base()
		in.Checker = snap("g2", beat, SlotCounts{Eligible: 20, Started: 20, Persisted: 20})
		w := WindowOf(*in.Checker, in.CheckerPrev)
		if !w.SinceBoot || w.Slots.Eligible != 20 {
			t.Fatalf("%+v", w)
		}
		if c := find(Evaluate(in), "collection"); c.State != StateNormal {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("aucune mesure attendue", func(t *testing.T) {
		in := base()
		in.Checker.Monitors = 0
		if c := find(Evaluate(in), "collection"); c.State != StateNormal || c.Reason != "nothing_expected" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("cumul en retard, file d'envoi bloquée", func(t *testing.T) {
		in := base()
		last := now.Add(-3 * time.Hour)
		in.Checker.Tasks = map[string]TaskState{"rollup": {Every: 3600, ErrorsTracked: true, LastSuccess: &last}}
		if c := find(Evaluate(in), "tasks"); c.State != StateDegraded || c.Reason != "task_late" {
			t.Fatalf("%+v", c)
		}
		since := now.Add(-20 * time.Minute)
		in.Checker.Channels = map[string]ChannelState{"slack": {Failed: 9, Waiting: 1, OldestWaiting: &since}}
		if c := find(Evaluate(in), "notifications"); c.State != StateDegraded || c.Params["kind"] != "slack" {
			t.Fatalf("%+v", c)
		}
	})
	t.Run("base lente, partition du jour absente", func(t *testing.T) {
		in := base()
		slow := 900.0
		in.PingMs = &slow
		if c := find(Evaluate(in), "database"); c.State != StateDegraded || c.Reason != "slow_ping" {
			t.Fatalf("%+v", c)
		}
		in.PingMs = nil
		yesterday := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
		in.LastDay = &yesterday
		if c := find(Evaluate(in), "database"); c.Reason != "no_partition_today" {
			t.Fatalf("%+v", c)
		}
	})
}

// Aucune donnée privée dans ce qui est publié : des catégories et des nombres seulement.
func TestSnapshotHasNoFreeText(t *testing.T) {
	s := snap("g1", t0, SlotCounts{})
	s.Results = map[string]uint64{"ok": 1}
	raw, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	for _, k := range []string{"url", "ip", "error", "name", "host"} {
		if _, ok := m[k]; ok {
			t.Fatalf("champ %q publié", k)
		}
	}
}
