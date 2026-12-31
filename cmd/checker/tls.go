package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/model"
	"monitoring/internal/probe"
)

// Inspections TLS (voir probe.InspectTLS) : toutes les 5 minutes, quelques hôtes https sont inspectés. Un hôte l'est une fois
// par jour, une heure après un échec, et aussitôt que la mesure voit un certificat d'une autre empreinte (tlsWatch). Les URL
// qui partagent un hôte, un port et une IP imposée partagent leur inspection. Les hôtes où mènent les redirections ne sont pas
// inspectés : les mesures relèvent leur certificat au passage (certificates.go).
//
// Un certificat qui change d'autorité (Let's Encrypt → une autre) donne une alerte de certificat (level changed), si les
// alertes de certificat sont activées et que l'URL alerte. Un simple renouvellement par la même autorité est seulement noté.
const (
	tlsEvery   = 5 * time.Minute
	tlsMaxAge  = 24 * time.Hour
	tlsRetry   = time.Hour
	tlsBatch   = 10 // hôtes par passage : 2 880 par jour au plus, une dizaine de négociations chacun ; un certificat changé passe avant, sans limite
	tlsStartup = 2 * time.Minute
)

// tlsWatch : les hôtes dont une mesure a vu un autre certificat que celui de leur dernière inspection.
type tlsWatch struct {
	mu    sync.Mutex
	known map[model.TLSKey]string               // l'empreinte de la dernière inspection réussie
	asked map[model.TLSKey]map[string]time.Time // les empreintes qui ont demandé une inspection, et quand
	due   map[model.TLSKey]bool                 // les hôtes à inspecter tout de suite
	wake  chan struct{}                         // réveille tlsLoop, sans attendre son prochain passage
}

func newTLSWatch() *tlsWatch {
	return &tlsWatch{known: map[model.TLSKey]string{}, asked: map[model.TLSKey]map[string]time.Time{}, due: map[model.TLSKey]bool{},
		wake: make(chan struct{}, 1)}
}

// seen : appelée après chaque mesure, avec les certificats qu'elle a rencontrés. Vrai si l'un d'eux est nouveau pour un hôte inspecté,
// celui de l'URL ou celui d'une redirection qu'une autre URL surveille. Une même empreinte ne demande qu'une inspection par jour : des
// serveurs qui présentent tour à tour deux certificats ne la font pas refaire à chaque mesure.
func (w *tlsWatch) seen(m model.Monitor, certs []model.DestCert, now time.Time) (changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range certs {
		k := c.KeyFor(m)
		old, known := w.known[k]
		if at, asked := w.asked[k][c.SHA256]; !known || old == c.SHA256 || asked && now.Sub(at) < tlsMaxAge {
			continue
		}
		recent := map[string]time.Time{c.SHA256: now}
		for sha, at := range w.asked[k] {
			if sha != c.SHA256 && now.Sub(at) < tlsMaxAge {
				recent[sha] = at
			}
		}
		w.asked[k], w.due[k], changed = recent, true, true
	}
	if changed {
		select {
		case w.wake <- struct{}{}:
		default: // déjà réveillée
		}
	}
	return changed
}

// load : les empreintes des hôtes surveillés, lues dans la base au début d'un passage. Une demande en attente le reste, sauf si
// plus aucune URL ne surveille cet hôte.
func (w *tlsWatch) load(known map[model.TLSKey]string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.known = known
	for k := range w.due {
		if _, ok := known[k]; !ok {
			delete(w.due, k)
		}
	}
}

// inspected : l'hôte vient de l'être. sha : l'empreinte vue, vide si l'inspection a échoué (elle sera refaite dans une heure).
func (w *tlsWatch) inspected(k model.TLSKey, sha string) {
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
		case <-w.wake:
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
		slog.Error("inspections TLS : lecture des URL", "event", "tls.read_failed", "err", err)
		return
	}
	states, err := store.TLSStates(ctx)
	if err != nil {
		slog.Error("inspections TLS : lecture des inspections", "event", "tls.read_failed", "err", err)
		return
	}
	g, err := store.AlertGlobals(ctx)
	if err != nil {
		slog.Error("inspections TLS : réglages d'alerte", "event", "tls.read_failed", "err", err)
		return
	}
	var changed, daily []tlsTarget
	known := map[model.TLSKey]string{} // pour que la mesure repère un changement
	for _, t := range tlsTargets(monitors) {
		st, inspected := states[t.key]
		if st.LeafSHA != "" {
			known[t.key] = st.LeafSHA
		}
		age := now.Sub(st.CheckedAt)
		switch {
		case w.isDue(t.key):
			changed = append(changed, t)
		case !inspected || age >= tlsMaxAge || st.Failed && age >= tlsRetry:
			daily = append(daily, t)
		}
	}
	w.load(known)
	if len(daily) > tlsBatch {
		daily = daily[:tlsBatch]
	}
	for _, t := range append(changed, daily...) {
		if ctx.Err() != nil {
			return
		}
		jctx := logging.WithOp(ctx, logging.NewOp("job_id", "task", "tls_inspection", "monitor_id", t.inspect.ID))
		logging.Trace(jctx, "", "tls.inspection_started", "Inspection du certificat lancée")
		start := time.Now()
		r := probe.InspectTLS(jctx, t.inspect)
		logging.Trace(jctx, "", "tls.inspection_completed", "Inspection du certificat terminée", "duration_ms", time.Since(start), "err", r.Error)
		change, err := store.SaveTLSReport(jctx, t.key, r)
		if err != nil {
			logging.Error(jctx, "", "tls.save_failed", "inspection TLS : enregistrement", "err", err)
			continue
		}
		sha := ""
		if len(r.Chain) > 0 {
			sha = r.Chain[0].SHA256
		}
		w.inspected(t.key, sha)
		if r.Error != "" {
			logging.Info(jctx, "", "tls.inspection_failed", "inspection TLS impossible", "err", r.Error)
			continue
		}
		if change == nil {
			continue
		}
		logging.Info(jctx, "", "tls.certificate_changed", "certificat changé")
		if change.OldIssuer != "" && change.OldIssuer != change.NewIssuer && g.CertAlerts && t.alert != nil {
			if err := store.AddCertChangeAlert(jctx, t.alert.ID, model.HostName(t.key.Host, t.key.Port), *change.NewNotAfter,
				change.OldIssuer+" → "+change.NewIssuer); err != nil {
				logging.Error(jctx, "", "cert.alert_failed", "alerte de changement de certificat", "err", err)
			}
		}
	}
}
