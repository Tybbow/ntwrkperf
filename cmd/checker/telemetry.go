package main

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/probe"
	"monitoring/internal/telemetry"
)

// Autosurveillance du checker : ce qu'il fait de chaque créneau, ses tâches de fond, ses envois et ses ressources. Tout
// est tenu en mémoire (compteurs atomiques, histogrammes à tranches fixes) et publié par le battement (15 s, voir beatLoop)
// et par un échantillon toutes les 5 minutes : aucune écriture ni aucun appel réseau par mesure pour la seule télémétrie.
// Les dimensions sont des catégories fermées : jamais d'URL, d'adresse, de nom de canal ni de message d'erreur.

// tel : la télémétrie du processus. Une variable du paquet : les boucles d'envoi et de fond y écrivent sans qu'on la leur
// passe ; un test qui en lit les compteurs la remplace par une neuve.
var tel = newCollector()

type outcome int

const (
	outPersisted outcome = iota
	outIgnoredNetwork
	outWriteFailed
	outCancelledReconfig
	outCancelledShutdown
)

type collector struct {
	proc telemetry.Process

	eligible, missed, started, suspended                            atomic.Uint64
	persisted, ignored, writeFailed, cancelledReconf, cancelledStop atomic.Uint64
	inFlight                                                        atomic.Int64
	results                                                         map[string]*atomic.Uint64 // clés fixes : lu sans verrou

	lateness, probe, write telemetry.Hist
	lastWrite, lastSync    atomic.Int64 // UnixNano, 0 : jamais
	syncFails              atomic.Uint64
	writeFailing, syncFail atomic.Bool // pour ne noter qu'un événement par épisode
	monitors, fastest      atomic.Int64

	mu       sync.Mutex
	tasks    map[string]*telemetry.TaskState
	channels map[string]*telemetry.ChannelState

	beatsFailed, samplesSaved, samplesFailed, eventsDropped atomic.Uint64
	events                                                  chan db.PlatformEvent // file bornée, vidée par le battement
}

func newCollector() *collector {
	c := &collector{proc: telemetry.NewProcess(), results: map[string]*atomic.Uint64{}, tasks: map[string]*telemetry.TaskState{},
		channels: map[string]*telemetry.ChannelState{}, events: make(chan db.PlatformEvent, 64)}
	for _, k := range telemetry.ResultCategories {
		c.results[k] = new(atomic.Uint64)
	}
	return c
}

// begin : une mesure démarre (late : son retard sur l'échéance, missed : créneaux sautés depuis la précédente).
func (c *collector) begin(late time.Duration, missed int64) {
	if c == nil {
		return
	}
	c.missed.Add(uint64(missed))
	c.eligible.Add(uint64(missed) + 1)
	c.started.Add(1)
	c.inFlight.Add(1)
	c.lateness.Observe(late)
}

// suspend : un créneau tombé dans une maintenance planifiée qui suspend les contrôles. Il n'est pas attendu : ni éligible,
// ni manqué. missed : les créneaux débordés par la mesure précédente, eux, restent manqués.
func (c *collector) suspend(missed int64) {
	if c == nil {
		return
	}
	c.missed.Add(uint64(missed))
	c.eligible.Add(uint64(missed))
	c.suspended.Add(1)
}

// end : la mesure est finie, avec ce qu'il est advenu de son résultat.
func (c *collector) end(o outcome, chk *model.Check, probeTook, writeTook time.Duration) {
	if c == nil {
		return
	}
	c.inFlight.Add(-1)
	if probeTook > 0 {
		c.probe.Observe(probeTook)
	}
	switch o {
	case outPersisted:
		c.persisted.Add(1)
		c.write.Observe(writeTook)
		c.lastWrite.Store(time.Now().UnixNano())
		if chk != nil {
			c.results[resultCategory(chk)].Add(1)
		}
		if c.writeFailing.CompareAndSwap(true, false) {
			c.event("write_recovered", nil)
		}
	case outWriteFailed:
		c.writeFailed.Add(1)
		c.write.Observe(writeTook)
		if c.writeFailing.CompareAndSwap(false, true) {
			c.event("write_failed", nil)
		}
	case outIgnoredNetwork:
		c.ignored.Add(1)
	case outCancelledReconfig:
		c.cancelledReconf.Add(1)
	case outCancelledShutdown:
		c.cancelledStop.Add(1)
	}
}

// resultCategory range un résultat persisté dans une catégorie fermée, d'après le code et le début du message d'erreur
// (écrit par le checker lui-même : voir internal/probe). Le message n'est jamais gardé.
func resultCategory(chk *model.Check) string {
	e := strings.ToLower(chk.Error)
	switch {
	case chk.Maintenance:
		return "maintenance"
	case chk.Success:
		return "ok"
	case strings.HasPrefix(e, "proxy"):
		return "proxy"
	case e == "timeout" || strings.Contains(e, "deadline exceeded") || strings.Contains(e, "timeout"):
		return "timeout"
	case chk.StatusCode > 0:
		return "http" // une réponse est arrivée, mais pas celle attendue (code, texte, en-tête…)
	case strings.Contains(e, "lookup ") || strings.Contains(e, "no such host") || strings.Contains(e, "dns"):
		return "dns"
	case strings.Contains(e, "tls") || strings.Contains(e, "x509") || strings.Contains(e, "certificate"):
		return "tls"
	case strings.Contains(e, "dial") || strings.Contains(e, "connect") || strings.Contains(e, "refused") ||
		strings.Contains(e, "unreachable") || strings.Contains(e, "no route") || strings.Contains(e, "reset"):
		return "connect"
	}
	return "other"
}

// synced : la relecture des URL a réussi (ou non).
func (c *collector) synced(ok bool, monitors int, fastest time.Duration) {
	if c == nil {
		return
	}
	if !ok {
		c.syncFails.Add(1)
		if c.syncFail.CompareAndSwap(false, true) {
			c.event("sync_failed", nil)
		}
		return
	}
	c.lastSync.Store(time.Now().UnixNano())
	c.monitors.Store(int64(monitors))
	c.fastest.Store(int64(fastest / time.Second))
	if c.syncFail.CompareAndSwap(true, false) {
		c.event("sync_recovered", nil)
	}
}

// task : une tâche de fond démarre ; la fonction retournée la termine. errorsKnown : la tâche dit-elle ses erreurs ? (sinon
// seuls ses passages sont comptés, et Failures reste vide plutôt que faussement à zéro.)
func (c *collector) task(name string, every time.Duration) func(err error) {
	return c.taskRun(name, every, true)
}

// pass : une tâche qui ne dit pas ses erreurs (seuls ses passages sont comptés).
func (c *collector) pass(name string, every time.Duration) func() {
	done := c.taskRun(name, every, false)
	return func() { done(nil) }
}

func (c *collector) taskRun(name string, every time.Duration, tracked bool) func(err error) {
	if c == nil {
		return func(error) {}
	}
	start, startUTC := time.Now(), time.Now().UTC()
	c.mu.Lock()
	t := c.tasks[name]
	if t == nil {
		t = &telemetry.TaskState{Every: every.Seconds(), ErrorsTracked: tracked}
		c.tasks[name] = t
	}
	t.Running, t.LastStart = true, &startUTC
	c.mu.Unlock()
	return func(err error) {
		took := float64(time.Since(start)) / float64(time.Millisecond)
		end := time.Now().UTC()
		c.mu.Lock()
		failedBefore := t.LastFailure != nil && (t.LastSuccess == nil || t.LastFailure.After(*t.LastSuccess))
		t.Running, t.LastEnd, t.LastDuration = false, &end, &took
		t.Runs++
		switch {
		case !tracked:
		case err != nil:
			t.Failures++
			t.LastFailure = &end
		default:
			t.LastSuccess = &end
		}
		c.mu.Unlock()
		switch {
		case err != nil && !failedBefore:
			c.event("task_failed", map[string]any{"task": name})
		case err == nil && failedBefore:
			c.event("task_recovered", map[string]any{"task": name})
		}
	}
}

// channelPass : un passage d'envoi vers un canal de ce type (mail, slack, webhook…), réussi ou non.
func (c *collector) channelPass(kind string, err error) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.channels[kind]
	if s == nil {
		s = &telemetry.ChannelState{}
		c.channels[kind] = s
	}
	if err != nil {
		s.Failed++
	} else {
		s.Sent++
	}
}

// channelWaiting : les canaux de chaque type en attente d'un nouvel essai, et depuis quand le plus ancien échoue.
func (c *collector) channelWaiting(kind string, n int, oldest time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.channels[kind]
	if s == nil {
		s = &telemetry.ChannelState{}
		c.channels[kind] = s
	}
	s.Waiting, s.OldestWaiting = n, nil
	if n > 0 && !oldest.IsZero() {
		o := oldest.UTC()
		s.OldestWaiting = &o
	}
}

// event : un changement d'état, gardé dans la chronologie de l'administration. File bornée : pleine (base injoignable
// longtemps), l'événement est compté perdu, jamais bloquant.
func (c *collector) event(kind string, detail map[string]any) {
	if c == nil {
		return
	}
	select {
	case c.events <- db.PlatformEvent{At: time.Now().UTC(), Component: "checker", Gen: c.proc.Gen, Kind: kind, Detail: detail}:
	default:
		c.eventsDropped.Add(1)
	}
}

// drainEvents : les événements en attente, à écrire.
func (c *collector) drainEvents() []db.PlatformEvent {
	var out []db.PlatformEvent
	for {
		select {
		case e := <-c.events:
			out = append(out, e)
		default:
			return out
		}
	}
}

// requeue remet des événements non écrits (base injoignable) dans la file, tant qu'il y a de la place.
func (c *collector) requeue(list []db.PlatformEvent) {
	for _, e := range list {
		select {
		case c.events <- e:
		default:
			c.eventsDropped.Add(1)
		}
	}
}

func unixTime(n int64) *time.Time {
	if n == 0 {
		return nil
	}
	t := time.Unix(0, n).UTC()
	return &t
}

// snapshot : l'état à publier.
func (c *collector) snapshot(store *db.Store, g *netGuard) telemetry.CheckerSnapshot {
	s := telemetry.CheckerSnapshot{
		Process: c.proc, At: time.Now().UTC(), Monitors: int(c.monitors.Load()), Fastest: int(c.fastest.Load()),
		Slots: telemetry.SlotCounts{
			Eligible: c.eligible.Load(), Missed: c.missed.Load(), Suspended: c.suspended.Load(), Started: c.started.Load(), InFlight: c.inFlight.Load(),
			Persisted: c.persisted.Load(), IgnoredNetwork: c.ignored.Load(), WriteFailed: c.writeFailed.Load(),
			CancelledReconfig: c.cancelledReconf.Load(), CancelledShutdown: c.cancelledStop.Load(),
		},
		Results: map[string]uint64{}, Lateness: c.lateness.Snap(), Probe: c.probe.Snap(), Write: c.write.Snap(),
		LastWrite: unixTime(c.lastWrite.Load()), LastSync: unixTime(c.lastSync.Load()), SyncFails: c.syncFails.Load(),
		Tasks: map[string]telemetry.TaskState{}, Channels: map[string]telemetry.ChannelState{},
		Resources: telemetry.ReadResources(c.proc),
		Self: telemetry.SelfCounts{BeatsFailed: c.beatsFailed.Load(), SamplesSaved: c.samplesSaved.Load(),
			SamplesFailed: c.samplesFailed.Load(), EventsDropped: c.eventsDropped.Load()},
	}
	for k, v := range c.results {
		s.Results[k] = v.Load()
	}
	if store != nil {
		s.DB = telemetry.PoolOf(store.DB)
	}
	if g != nil {
		s.Network = g.state()
	}
	s.Network.DNSFallbacks = probe.DNSFallbacks()
	c.mu.Lock()
	for k, v := range c.tasks {
		s.Tasks[k] = *v
	}
	for k, v := range c.channels {
		s.Channels[k] = *v
	}
	c.mu.Unlock()
	return s
}

// publish : avec chaque battement, les événements en attente ; toutes les 5 minutes, un échantillon. Une base injoignable ne
// bloque rien : l'échec est compté, et les événements restent dans la file (bornée).
func (c *collector) publish(ctx context.Context, store *db.Store, snap telemetry.CheckerSnapshot, sample bool) {
	if evs := c.drainEvents(); len(evs) > 0 {
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := store.AddPlatformEvents(wctx, evs)
		cancel()
		if err != nil {
			c.requeue(evs)
		}
	}
	if !sample {
		return
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := store.SavePlatformSample(wctx, "checker", snap.Gen, snap.At, snap); err != nil {
		c.samplesFailed.Add(1)
		if ctx.Err() == nil {
			slog.Warn("télémétrie : échantillon non enregistré", "event", "telemetry.sample_failed", "err", err)
		}
		return
	}
	c.samplesSaved.Add(1)
}
