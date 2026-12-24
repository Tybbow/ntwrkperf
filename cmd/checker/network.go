package main

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/proxy"
	"monitoring/internal/telemetry"
)

// Garde-fou « panne de mon réseau » : quand une mesure échoue, le checker vérifie qu'il atteint encore Internet. Si ce
// n'est plus le cas (sa propre connexion est tombée), l'échec n'est pas celui du site : la mesure est ignorée, sans
// incident ni alerte, au lieu de déclarer tous les sites en panne.
//
// Le test est une connexion TCP vers quelques adresses IP connues (pas de DNS). Il ne s'applique que si le checker a
// déjà atteint ces adresses une fois : une installation sans accès à Internet (un réseau d'entreprise fermé) ne verrait
// sinon jamais ses pannes. Il se fait au démarrage puis seulement quand une mesure échoue (au plus toutes les 30 s).

var defaultNetworkTargets = []string{"1.1.1.1:443", "8.8.8.8:443", "9.9.9.9:443"}

const (
	networkCache = 30 * time.Second
	networkDial  = 3 * time.Second
)

type netGuard struct {
	probeMu sync.Mutex // un seul test à la fois : les mesures qui échouent ensemble attendent son résultat
	mu      sync.Mutex
	enabled bool
	targets []string
	known   bool // les adresses ont déjà répondu une fois
	checked time.Time
	down    bool
	since   time.Time
	// Autosurveillance : bascules (en marche ↔ interrompu) et dernier retour.
	transitions  uint64
	lastRecovery time.Time
	dial         func(ctx context.Context, addr string) error // remplacé dans les tests
}

func newNetGuard() *netGuard {
	return &netGuard{enabled: true, targets: defaultNetworkTargets, dial: func(ctx context.Context, addr string) error {
		d := net.Dialer{Timeout: networkDial}
		c, err := d.DialContext(ctx, "tcp", addr)
		if err == nil {
			c.Close()
		}
		return err
	}}
}

// configure applique les réglages (Paramètres > Notifications > Alertes) ; un changement d'adresses repart de zéro.
func (g *netGuard) configure(enabled bool, list string) {
	targets := db.NetworkTargets(list)
	if len(targets) == 0 {
		targets = defaultNetworkTargets
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = enabled
	if !equalStrings(g.targets, targets) {
		g.targets, g.known, g.checked, g.down, g.since = targets, false, time.Time{}, false, time.Time{}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// reachable : une des adresses répond. Derrière un proxy, c'est lui qu'on teste : le checker n'a peut-être aucune sortie directe
// vers Internet, et il le croirait alors toujours interrompu.
func (g *netGuard) reachable(ctx context.Context, targets []string) bool {
	if c := proxy.Current(); c != nil {
		targets = []string{c.URL.Host}
	}
	ok := make(chan bool, len(targets))
	for _, t := range targets {
		go func() { ok <- g.dial(ctx, t) == nil }()
	}
	for range targets {
		if <-ok {
			return true
		}
	}
	return false
}

// refresh refait le test si le dernier a plus de 30 s (ou si force).
func (g *netGuard) refresh(ctx context.Context, force bool) {
	g.probeMu.Lock()
	defer g.probeMu.Unlock()
	g.mu.Lock()
	if !g.enabled || (!force && time.Since(g.checked) < networkCache) {
		g.mu.Unlock()
		return
	}
	targets := g.targets
	g.checked = time.Now()
	g.mu.Unlock()

	up := g.reachable(ctx, targets)

	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case up:
		if g.down {
			g.transitions++
			g.lastRecovery = time.Now()
			tel.event("network_up", nil)
		}
		g.known, g.down, g.since = true, false, time.Time{}
	case g.known && !g.down:
		g.down, g.since = true, time.Now()
		g.transitions++
		tel.event("network_down", nil)
	}
}

// state : l'état du garde-fou, pour l'autosurveillance.
func (g *netGuard) state() telemetry.NetState {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := telemetry.NetState{Enabled: g.enabled, Known: g.known, Down: g.enabled && g.down, Transitions: g.transitions}
	if s.Down {
		t := g.since.UTC()
		s.Since = &t
	}
	if !g.lastRecovery.IsZero() {
		t := g.lastRecovery.UTC()
		s.LastRecovery = &t
	}
	return s
}

// Down : le réseau du checker est-il interrompu ? Toujours faux si le garde-fou est coupé ou jamais confirmé.
func (g *netGuard) Down(ctx context.Context) bool {
	g.refresh(ctx, false)
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.enabled && g.down
}

// Since : depuis quand le réseau est interrompu (nil s'il ne l'est pas).
func (g *netGuard) Since() *time.Time {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.enabled || !g.down {
		return nil
	}
	t := g.since
	return &t
}

const (
	beatEvery    = telemetry.BeatEvery
	samplesEvery = 20  // battements entre deux échantillons : 5 minutes
	purgeEvery   = 240 // battements entre deux ménages des échantillons : 1 heure
)

// beatLoop écrit un battement toutes les 15 s (l'API prévient s'ils s'arrêtent) et vérifie, au démarrage puis tant que le
// réseau est jugé interrompu, qu'il l'est toujours.
//
// Chaque battement porte l'état du checker (autosurveillance) ; un battement sur vingt (5 minutes) le garde aussi en
// échantillon, et le ménage des échantillons et des événements trop vieux se fait une fois par heure.
func beatLoop(ctx context.Context, store *db.Store, g *netGuard) {
	started := tel.proc.Started
	tel.event("process_start", nil)
	g.refresh(ctx, true) // au démarrage : le checker atteint-il Internet ? (sinon le garde-fou reste inactif)
	t := time.NewTicker(beatEvery)
	defer t.Stop()
	for n := 0; ; n++ {
		if g.Since() != nil {
			g.refresh(ctx, false) // le réseau est-il revenu ?
		}
		snap := tel.snapshot(store, g)
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := store.Beat(wctx, db.Heartbeat{At: snap.At, Started: started, NetworkDownSince: g.Since(), Telemetry: &snap})
		cancel()
		if err != nil && ctx.Err() == nil {
			tel.beatsFailed.Add(1)
			slog.Error("battement du checker", "event", "heartbeat.failed", "err", err)
		}
		logging.Trace(ctx, "", "heartbeat.written", "Battement du checker écrit")
		tel.publish(ctx, store, snap, n%samplesEvery == 0)
		if n%purgeEvery == purgeEvery-1 {
			pctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			if err := store.PurgePlatform(pctx, time.Now()); err != nil && ctx.Err() == nil {
				slog.Warn("télémétrie : ménage des échantillons", "event", "telemetry.purge_failed", "err", err)
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
