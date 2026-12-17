package main

import (
	"testing"
	"time"

	"monitoring/internal/telemetry"
)

// Épisode de la plateforme : rien avant la durée minimale, un message à l'ouverture (mode « notify »), aucun pendant
// l'épisode même si les symptômes changent, un au retour après deux évaluations normales. En « observe » (par défaut),
// aucun message : la chronologie seulement.
func TestWatchPlatformEpisode(t *testing.T) {
	store, ctx, env := watchFixture(t)
	prevMode, hadMode, _ := store.Setting(ctx, "platform_alerts")
	t.Cleanup(func() {
		if hadMode {
			store.SetSetting(ctx, "platform_alerts", prevMode)
		} else {
			store.DeleteSetting(ctx, "platform_alerts")
		}
		store.DB.Exec(`DELETE FROM platform_events WHERE component = 'platform' AND at >= $1`, time.Now().Add(-time.Hour))
	})
	now := time.Now().UTC()
	degraded := func(at time.Time, write uint64) telemetry.HealthInput {
		s := &telemetry.CheckerSnapshot{Process: telemetry.Process{Gen: "g", Started: at.Add(-time.Hour)}, At: at, Monitors: 3, Fastest: 60,
			Slots: telemetry.SlotCounts{Eligible: 100, Started: 100, Persisted: 100 - write, WriteFailed: write}, LastWrite: &at}
		b := at
		return telemetry.HealthInput{Now: at, DBReachable: true, BeatAt: &b, Checker: s}
	}

	for _, mode := range []string{"observe", "notify"} {
		var out sent
		if err := store.SetPlatformAlertMode(ctx, mode); err != nil {
			t.Fatal(err)
		}
		store.SetSetting(ctx, "checker_watch", "{}")
		at := now
		step := func(in telemetry.HealthInput) {
			t.Helper()
			if err := watchPlatform(ctx, store, env, out.outbox(), in, in.Now); err != nil {
				t.Fatal(err)
			}
		}
		step(degraded(at, 3)) // premier symptôme : rien
		at = at.Add(2 * time.Minute)
		step(degraded(at, 3))
		if len(out.mails)+len(out.channels) != 0 {
			t.Fatalf("%s : message avant la durée minimale", mode)
		}
		at = at.Add(4 * time.Minute) // 6 min : l'épisode s'ouvre
		step(degraded(at, 3))
		w, _ := store.Watch(ctx)
		if !w.PlatformOpen || len(w.PlatformReasons) != 1 || w.PlatformReasons[0] != "collection:write_failed" {
			t.Fatalf("%s : épisode %+v", mode, w)
		}
		opened := len(out.mails) + len(out.channels)
		if mode == "observe" && opened != 0 || mode == "notify" && opened == 0 {
			t.Fatalf("%s : %d envois à l'ouverture", mode, opened)
		}
		at = at.Add(time.Minute) // d'autres symptômes : même épisode, pas de message
		in := degraded(at, 3)
		slow := 900.0
		in.PingMs = &slow
		step(in)
		if n := len(out.mails) + len(out.channels); n != opened {
			t.Fatalf("%s : nouveau message pendant l'épisode", mode)
		}
		at = at.Add(30 * time.Second) // une évaluation normale : pas encore fermé (hystérésis)
		step(degraded(at, 0))
		if w, _ := store.Watch(ctx); !w.PlatformOpen {
			t.Fatalf("%s : fermé après une seule évaluation normale", mode)
		}
		at = at.Add(30 * time.Second)
		step(degraded(at, 0))
		w, _ = store.Watch(ctx)
		if w.PlatformOpen || !w.PlatformSince.IsZero() {
			t.Fatalf("%s : épisode pas fermé : %+v", mode, w)
		}
		closed := len(out.mails) + len(out.channels)
		if mode == "observe" && closed != 0 || mode == "notify" && closed != 2*opened {
			t.Fatalf("%s : %d envois en tout (attendu %d)", mode, closed, 2*opened)
		}
		evs, _ := store.PlatformEvents(ctx, now.Add(-time.Minute), 50)
		var kinds []string
		for _, e := range evs {
			if e.Component == "platform" {
				kinds = append(kinds, e.Kind)
			}
		}
		if len(kinds) == 0 || kinds[0] != "platform_recovered" {
			t.Fatalf("%s : chronologie %v", mode, kinds)
		}
		store.DB.Exec(`DELETE FROM platform_events WHERE component = 'platform' AND at >= $1`, now.Add(-time.Hour))
	}

	// Le checker arrêté a son propre message (watchdog.go) ; un état inconnu (base injoignable) ne déclenche rien.
	store.SetPlatformAlertMode(ctx, "notify")
	store.SetSetting(ctx, "checker_watch", "{}")
	var out sent
	at := now
	for i := 0; i < 20; i++ {
		in := telemetry.HealthInput{Now: at, DBReachable: true}
		old := at.Add(-10 * time.Minute)
		in.BeatAt = &old
		if err := watchPlatform(ctx, store, env, out.outbox(), in, at); err != nil {
			t.Fatal(err)
		}
		at = at.Add(time.Minute)
	}
	if len(out.mails)+len(out.channels) != 0 {
		t.Fatal("checker arrêté : la santé de la plateforme ne doit pas doubler le message du watchdog")
	}
}
