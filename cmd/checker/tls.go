package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/probe"
)

// Inspections TLS (voir probe.InspectTLS) : toutes les 5 minutes, quelques hôtes https sont inspectés. Un hôte l'est une fois
// par jour, une heure après un échec, et aussitôt que la mesure voit un certificat d'une autre empreinte (tlsWatch). Les URL
// qui partagent un hôte, un port et une IP imposée partagent leur inspection.
//
// Un certificat qui change d'autorité (Let's Encrypt → une autre) donne une alerte de certificat (level changed), si les
// alertes de certificat sont activées et que l'URL alerte. Un simple renouvellement par la même autorité est seulement noté.
const (
	tlsEvery   = 5 * time.Minute
	tlsMaxAge  = 24 * time.Hour
	tlsRetry   = time.Hour
	tlsBatch   = 10 // hôtes par passage : 2 880 par jour au plus, une dizaine de négociations chacun
	tlsStartup = 2 * time.Minute
)

// tlsWatch : les empreintes connues, et les hôtes dont la mesure a vu un autre certificat (à inspecter tout de suite).
type tlsWatch struct {
	mu    sync.Mutex
	known map[model.TLSKey]string
	due   map[model.TLSKey]bool
}

func newTLSWatch() *tlsWatch {
	return &tlsWatch{known: map[model.TLSKey]string{}, due: map[model.TLSKey]bool{}}
}

// seen : appelée après chaque mesure réussie d'une URL https.
func (w *tlsWatch) seen(m model.Monitor, sha string) {
	k, ok := model.TLSKeyOf(m)
	if !ok || sha == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if old, known := w.known[k]; known && old != sha {
		w.due[k] = true
	}
}

func (w *tlsWatch) set(k model.TLSKey, sha string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if sha != "" {
		w.known[k] = sha
	}
	delete(w.due, k)
}

func (w *tlsWatch) isDue(k model.TLSKey) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.due[k]
}

func tlsLoop(ctx context.Context, store *db.Store, w *tlsWatch) {
	select {
	case <-time.After(tlsStartup): // un peu après le démarrage : pas de concurrence avec le lancement des mesures
	case <-ctx.Done():
		return
	}
	t := time.NewTicker(tlsEvery)
	defer t.Stop()
	for {
		done := tel.pass("tls", tlsEvery)
		tlsOnce(ctx, store, w, time.Now())
		done()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// tlsTarget : un hôte à inspecter, l'URL qui sert à le joindre et celle qui porte l'alerte.
type tlsTarget struct {
	key     model.TLSKey
	inspect model.Monitor  // une URL du site de préférence (proxy permis), sinon la première
	alert   *model.Monitor // la première URL qui alerte
}

// tlsTargets : les hôtes des URL https actives.
func tlsTargets(monitors []model.Monitor) []tlsTarget {
	pos := map[model.TLSKey]int{}
	var out []tlsTarget
	for _, m := range monitors {
		k, ok := model.TLSKeyOf(m)
		if !ok {
			continue
		}
		i, seen := pos[k]
		if !seen {
			pos[k] = len(out)
			out = append(out, tlsTarget{key: k, inspect: m})
			i = len(out) - 1
		} else if out[i].inspect.SpaceID != 0 && m.SpaceID == 0 {
			out[i].inspect = m
		}
		if out[i].alert == nil && m.AlertEnabled {
			mm := m
			out[i].alert = &mm
		}
	}
	return out
}

func tlsOnce(ctx context.Context, store *db.Store, w *tlsWatch, now time.Time) {
	monitors, err := store.ListEnabledMonitors(ctx)
	if err != nil {
		slog.Error("inspections TLS : lecture des URL", "err", err)
		return
	}
	states, err := store.TLSStates(ctx)
	if err != nil {
		slog.Error("inspections TLS : lecture des inspections", "err", err)
		return
	}
	g, err := store.AlertGlobals(ctx)
	if err != nil {
		slog.Error("inspections TLS : réglages d'alerte", "err", err)
		return
	}
	var due []tlsTarget
	for _, t := range tlsTargets(monitors) {
		st, known := states[t.key]
		if known {
			w.set(t.key, st.LeafSHA) // les empreintes connues, pour que la mesure repère un changement
			if !w.isDue(t.key) {
				age := now.Sub(st.CheckedAt)
				if age < tlsMaxAge && !(st.Failed && age >= tlsRetry) {
					continue
				}
			}
		}
		due = append(due, t)
	}
	if len(due) > tlsBatch {
		due = due[:tlsBatch]
	}
	for _, t := range due {
		if ctx.Err() != nil {
			return
		}
		r := probe.InspectTLS(ctx, t.inspect)
		change, err := store.SaveTLSReport(ctx, t.key, r)
		if err != nil {
			slog.Error("inspection TLS : enregistrement", "hôte", t.key.Host, "err", err)
			continue
		}
		sha := ""
		if len(r.Chain) > 0 {
			sha = r.Chain[0].SHA256
		}
		w.set(t.key, sha)
		if r.Error != "" {
			slog.Info("inspection TLS impossible", "hôte", t.key.Host, "port", t.key.Port, "err", r.Error)
			continue
		}
		if change == nil {
			continue
		}
		slog.Info("certificat changé", "hôte", t.key.Host, "autorité", change.NewIssuer, "avant", change.OldIssuer)
		if change.OldIssuer != "" && change.OldIssuer != change.NewIssuer && g.CertAlerts && t.alert != nil {
			if err := store.AddCertChangeAlert(ctx, t.alert.ID, *change.NewNotAfter, change.OldIssuer+" → "+change.NewIssuer); err != nil {
				slog.Error("alerte de changement de certificat", "hôte", t.key.Host, "err", err)
			}
		}
	}
}
