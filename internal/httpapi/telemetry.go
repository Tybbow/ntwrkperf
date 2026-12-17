package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/telemetry"
)

// Autosurveillance de l'API : volume, erreurs, délais dépassés et durée des requêtes, par groupe de routes. Le groupe est le
// premier segment du chemin (/api/monitors/… → monitors), pris dans une liste fermée : ni identifiant, ni paramètre, ni
// adresse ne devient une dimension. Tenu en mémoire, remis à zéro au démarrage (voir telemetry.Process).

// routeGroups : les groupes connus ; tout autre chemin compte dans « other ».
var routeGroups = map[string]bool{
	"admin": true, "auth": true, "channels": true, "credentials": true, "domains": true, "favicon": true, "groups": true,
	"incidents": true, "logs": true, "monitors": true, "overview": true, "probe": true, "settings": true, "site": true,
	"spaces": true, "subscribers": true, "subscription": true, "subscriptions": true, "user-groups": true, "users": true,
}

func routeGroup(path string) string {
	if path == "/health" {
		return "health"
	}
	rest, ok := strings.CutPrefix(path, "/api/")
	if !ok {
		return "other"
	}
	seg, _, _ := strings.Cut(rest, "/")
	if routeGroups[seg] {
		return seg
	}
	return "other"
}

type apiTelemetry struct {
	proc    telemetry.Process
	mu      sync.Mutex
	routes  map[string]*telemetry.RouteStats
	latency telemetry.Hist
	manual  atomic.Uint64 // « Interroger maintenant »
	probes  atomic.Uint64 // « Tester »

	samplesSaved, samplesFailed, eventsDropped atomic.Uint64
}

func newAPITelemetry() *apiTelemetry {
	return &apiTelemetry{proc: telemetry.NewProcess(), routes: map[string]*telemetry.RouteStats{}}
}

// observe compte une requête finie. Délai dépassé : le contexte de la requête a expiré, ou la réponse est un 504.
func (t *apiTelemetry) observe(r *http.Request, status int, took time.Duration) {
	g := routeGroup(r.URL.Path)
	ms := float64(took) / float64(time.Millisecond)
	t.latency.ObserveMs(ms)
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.routes[g]
	if s == nil {
		s = &telemetry.RouteStats{}
		t.routes[g] = s
	}
	s.Count++
	s.SumMs += ms
	if ms > s.MaxMs {
		s.MaxMs = ms
	}
	if ms > 1000 {
		s.SlowCount++
	}
	switch {
	case status >= 500:
		s.Server++
	case status >= 400:
		s.Client++
	}
	if status == http.StatusGatewayTimeout || errors.Is(r.Context().Err(), context.DeadlineExceeded) {
		s.Timeouts++
	}
}

func (t *apiTelemetry) snapshot(store *db.Store) telemetry.APISnapshot {
	s := telemetry.APISnapshot{Process: t.proc, At: time.Now().UTC(), Routes: map[string]telemetry.RouteStats{},
		Latency: t.latency.Snap(), Manual: t.manual.Load(), Probes: t.probes.Load(), Resources: telemetry.ReadResources(t.proc),
		Self: telemetry.SelfCounts{SamplesSaved: t.samplesSaved.Load(), SamplesFailed: t.samplesFailed.Load(), EventsDropped: t.eventsDropped.Load()}}
	if store != nil {
		s.DB = telemetry.PoolOf(store.DB)
	}
	t.mu.Lock()
	for k, v := range t.routes {
		s.Routes[k] = *v
	}
	t.mu.Unlock()
	return s
}

// telemetryMW compte chaque requête (sauf les OPTIONS de CORS, sans intérêt).
func (s *Server) telemetryMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.tel.observe(r, sw.status, time.Since(start))
	})
}

// Telemetry : l'état de l'API (pour la boucle qui le garde en échantillon, voir cmd/api).
func (s *Server) Telemetry() telemetry.APISnapshot { return s.tel.snapshot(s.store) }

// Process : la génération de ce processus d'API.
func (s *Server) Process() telemetry.Process { return s.tel.proc }

// CountSample note le résultat de l'enregistrement d'un échantillon.
func (s *Server) CountSample(err error) {
	if err != nil {
		s.tel.samplesFailed.Add(1)
	} else {
		s.tel.samplesSaved.Add(1)
	}
}
