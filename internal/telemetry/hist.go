// Package telemetry : les mesures internes de ntwrkperf (autosurveillance), tenues en mémoire par chaque processus et
// publiées périodiquement. Rien ici ne touche au réseau ni à la base : le chemin d'une mesure n'y fait que des
// opérations atomiques ou un verrou court.
//
// Conventions : les durées se mesurent avec l'horloge monotone (time.Since), les événements se datent en UTC. Les
// compteurs repartent de zéro à chaque démarrage : un échantillon porte la génération du processus (Gen), et un écart
// entre deux échantillons de générations différentes n'est jamais calculé (ni taux négatif, ni double comptage).
package telemetry

import (
	"math"
	"sync"
	"time"
)

// Bornes des tranches d'un histogramme de durées, en millisecondes. Fixes : la taille d'un histogramme ne dépend pas de la
// charge, et deux histogrammes s'additionnent tranche à tranche.
var bounds = []float64{1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000, 30000, 60000}

// Hist : histogramme de durées (ms). Le zéro est utilisable.
type Hist struct {
	mu     sync.Mutex
	counts [16]uint64 // len(bounds) + 1 : la dernière tranche reçoit tout ce qui dépasse 60 s
	n      uint64
	sum    float64
	max    float64
}

// Observe ajoute une durée.
func (h *Hist) Observe(d time.Duration) { h.ObserveMs(float64(d) / float64(time.Millisecond)) }

// ObserveMs ajoute une durée en millisecondes (négative : comptée 0).
func (h *Hist) ObserveMs(ms float64) {
	if ms < 0 || math.IsNaN(ms) {
		ms = 0
	}
	i := len(bounds)
	for j, b := range bounds {
		if ms <= b {
			i = j
			break
		}
	}
	h.mu.Lock()
	h.counts[i]++
	h.n++
	h.sum += ms
	if ms > h.max {
		h.max = ms
	}
	h.mu.Unlock()
}

// HistSnap : l'état d'un histogramme. Counts suit les bornes de Bounds (la dernière case : au-delà de la dernière borne).
// Les quantiles sont estimés par interpolation dans leur tranche : une approximation, au pire de la largeur de la tranche.
type HistSnap struct {
	Count  uint64   `json:"count"`
	SumMs  float64  `json:"sum_ms"`
	MaxMs  float64  `json:"max_ms"`
	Counts []uint64 `json:"counts"`
}

// Bounds : les bornes (ms) des tranches des histogrammes publiés.
func Bounds() []float64 { return append([]float64(nil), bounds...) }

// Snap lit l'histogramme (cumulé depuis le démarrage du processus).
func (h *Hist) Snap() HistSnap {
	h.mu.Lock()
	defer h.mu.Unlock()
	return HistSnap{Count: h.n, SumMs: h.sum, MaxMs: h.max, Counts: append([]uint64(nil), h.counts[:]...)}
}

// Sub : ce qui s'est ajouté depuis prev (même génération). Le maximum n'est pas soustrayable : celui du cumul est gardé.
func (s HistSnap) Sub(prev HistSnap) HistSnap {
	out := HistSnap{MaxMs: s.MaxMs, Counts: make([]uint64, len(s.Counts))}
	if s.Count >= prev.Count {
		out.Count = s.Count - prev.Count
	}
	out.SumMs = math.Max(0, s.SumMs-prev.SumMs)
	for i := range s.Counts {
		if i < len(prev.Counts) && s.Counts[i] >= prev.Counts[i] {
			out.Counts[i] = s.Counts[i] - prev.Counts[i]
		} else if i >= len(prev.Counts) {
			out.Counts[i] = s.Counts[i]
		}
	}
	return out
}

// Add additionne deux histogrammes (fenêtres successives).
func (s HistSnap) Add(o HistSnap) HistSnap {
	n := max(len(s.Counts), len(o.Counts))
	out := HistSnap{Count: s.Count + o.Count, SumMs: s.SumMs + o.SumMs, MaxMs: math.Max(s.MaxMs, o.MaxMs), Counts: make([]uint64, n)}
	for i := 0; i < n; i++ {
		if i < len(s.Counts) {
			out.Counts[i] += s.Counts[i]
		}
		if i < len(o.Counts) {
			out.Counts[i] += o.Counts[i]
		}
	}
	return out
}

// Quantile estime le quantile q (0 à 1), en ms ; nil sans observation (une valeur absente n'est pas un temps nul).
func (s HistSnap) Quantile(q float64) *float64 {
	if s.Count == 0 {
		return nil
	}
	rank := q * float64(s.Count)
	var seen float64
	for i, c := range s.Counts {
		if c == 0 {
			continue
		}
		if seen+float64(c) >= rank {
			lo := 0.0
			if i > 0 {
				lo = bounds[i-1]
			}
			hi := s.MaxMs
			if i < len(bounds) {
				hi = math.Min(bounds[i], s.MaxMs)
			}
			if hi < lo {
				hi = lo
			}
			v := lo + (hi-lo)*(rank-seen)/float64(c)
			return &v
		}
		seen += float64(c)
	}
	v := s.MaxMs
	return &v
}

// Mean : la moyenne, nil sans observation.
func (s HistSnap) Mean() *float64 {
	if s.Count == 0 {
		return nil
	}
	v := s.SumMs / float64(s.Count)
	return &v
}
