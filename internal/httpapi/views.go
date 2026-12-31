package httpapi

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// views complète les monitors avec leur état, dernier check et agrégats 24 h.
// detail=true calcule aussi status_since (une requête par monitor). L'icône du domaine est toujours renseignée.
func (s *Server) views(ctx context.Context, monitors []model.Monitor, detail bool) ([]model.MonitorView, error) {
	ids, recent, err := s.recentChecks(ctx, monitors)
	if err != nil {
		return nil, err
	}
	agg, err := s.store.Stats24h(ctx, ids)
	if err != nil {
		return nil, err
	}
	domains := make([]model.ID, len(monitors))
	for i, m := range monitors {
		domains[i] = m.DomainID
	}
	icons, err := s.store.IconInfos(ctx, domains)
	if err != nil {
		return nil, err
	}
	var globals model.AlertGlobals
	if detail {
		if globals, err = s.store.AlertGlobals(ctx); err != nil {
			return nil, err
		}
	}
	now := time.Now()
	mode := s.proxyDisplay(ctx)
	// Les réglages privés d'une URL ne sortent que pour l'administration (clé d'API, administrateur) : l'API ne compte pas sur
	// le serveur web pour les retirer.
	hide := false
	if a, ok := ctx.Value(actorKey{}).(*actor); ok && !a.admin() {
		hide = true
	}
	out := make([]model.MonitorView, len(monitors))
	for i, m := range monitors {
		if hide {
			m.HidePrivate()
		}
		v := model.MonitorView{Monitor: m, Violations: []string{}}
		if detail && m.AlertSlow {
			if b, err := s.store.GetBaseline(ctx, m.ID); err != nil {
				return nil, err
			} else if b != nil {
				b.SlowAfter = globals.SlowAfter(*b)
				v.Baseline = b
			}
		}
		if ic, ok := icons[m.DomainID]; ok {
			v.IconURL, v.IconManual, v.IconV = ic.URL, ic.Manual, ic.Version
		}
		rc := recent[m.ID]
		if len(rc) > 0 {
			c := rc[0]
			v.Violations = m.Violations(c) // sur les temps mesurés, avant leur mise en forme
			shapeCheck(&c, mode)
			v.LastCheck = &c
		}
		for _, c := range rc { // du plus récent au plus ancien : l'incident de panne s'ouvre quand ce nombre atteint le seuil
			if c.Success || c.PlannedID != 0 { // un échec pendant une maintenance planifiée n'en est pas un
				break
			}
			v.FailStreak++
		}
		v.Status = model.ComputeStatus(m, rc, now)
		v.Awaiting = model.Awaiting(m, rc)
		v.Uptime24h, v.P95Total24h = agg[m.ID].Uptime, agg[m.ID].P95
		if detail && v.LastCheck != nil {
			if v.StatusSince, err = s.store.StatusSince(ctx, m.ID, v.LastCheck.Success); err != nil {
				return nil, err
			}
		}
		out[i] = v
	}
	return out, nil
}

// recentChecks : les dernières requêtes de chaque URL, autant que le plus grand seuil d'incident (de quoi calculer l'état).
func (s *Server) recentChecks(ctx context.Context, monitors []model.Monitor) ([]model.ID, map[model.ID][]model.Check, error) {
	ids := make([]model.ID, len(monitors))
	n := 1
	for i, m := range monitors {
		ids[i] = m.ID
		n = max(n, m.FailureThreshold)
	}
	n = min(n, model.MaxFailureThreshold) // un seuil plus grand ne s'enregistre plus (validateAlert)
	recent, err := s.store.RecentChecks(ctx, ids, n)
	return ids, recent, err
}

// statuses : l'état de chaque URL, calculé comme dans views, sans le reste (agrégats sur 24 h, icônes) : de quoi compter
// les URL de chaque état.
func (s *Server) statuses(ctx context.Context, monitors []model.Monitor) ([]string, error) {
	_, recent, err := s.recentChecks(ctx, monitors)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]string, len(monitors))
	for i, m := range monitors {
		out[i] = model.ComputeStatus(m, recent[m.ID], now)
	}
	return out, nil
}

// tallyStatuses : l'état de chaque URL pour les règles des groupes : une URL en maintenance, ou en attente après elle,
// garde celui de ses dernières mesures hors maintenance (model.TallyStatus). sts : ses états affichés.
func (s *Server) tallyStatuses(ctx context.Context, monitors []model.Monitor, sts []string) ([]string, error) {
	var ids []model.ID
	n := 1
	for i, m := range monitors {
		if sts[i] == model.StatusMaintenance || sts[i] == model.StatusNoData && m.PlannedEndedAt != nil {
			ids = append(ids, m.ID)
			n = max(n, min(m.FailureThreshold, model.MaxFailureThreshold))
		}
	}
	if len(ids) == 0 {
		return sts, nil
	}
	real, err := s.store.RecentStateChecks(ctx, ids, n)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(sts)
	for i, m := range monitors {
		if slices.Contains(ids, m.ID) {
			out[i] = model.TallyStatus(m, real[m.ID])
		}
	}
	return out, nil
}

// sortViews : les plus graves d'abord, puis par domaine et nom.
func sortViews(v []model.MonitorView) {
	sort.SliceStable(v, func(i, j int) bool {
		si, sj := model.Severity(v[i].Status), model.Severity(v[j].Status)
		if si != sj {
			return si < sj
		}
		if v[i].Domain != v[j].Domain {
			return v[i].Domain < v[j].Domain
		}
		return v[i].Name < v[j].Name
	})
}

// worst retourne l'état le plus grave ; "paused" seulement si tout est en pause.
func worst(counts model.Counts) string {
	switch {
	case counts.Down > 0:
		return model.StatusDown
	case counts.Degraded > 0:
		return model.StatusDegraded
	case counts.NoData > 0:
		return model.StatusNoData
	case counts.Up > 0:
		return model.StatusUp
	case counts.Maintenance > 0: // toutes les URL actives sont en maintenance : une seule ne colore pas l'ensemble
		return model.StatusMaintenance
	case counts.Paused > 0:
		return model.StatusPaused
	}
	return model.StatusNoData
}

// domainSummaries retourne les domaines (id 0 = tous) complétés de leurs états,
// et les vues de leurs monitors indexées par domaine.
func (s *Server) domainSummaries(ctx context.Context, id model.ID) ([]model.DomainSummary, map[model.ID][]model.MonitorView, error) {
	ds, err := s.store.ListDomains(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	ms, err := s.store.ListMonitors(ctx, id, nil)
	if err != nil {
		return nil, nil, err
	}
	vs, err := s.views(ctx, ms, false)
	if err != nil {
		return nil, nil, err
	}
	byDomain := map[model.ID][]model.MonitorView{}
	for _, v := range vs {
		byDomain[v.DomainID] = append(byDomain[v.DomainID], v)
	}
	ids := make([]model.ID, len(ms))
	for i, m := range ms {
		ids[i] = m.ID
	}
	certs := s.certSummaries(ctx, ids)
	for i := range ds {
		d := &ds[i]
		seen := map[model.TLSKey]bool{}
		for _, v := range byDomain[d.ID] {
			d.Counts.Add(v.Status)
			if !v.Enabled {
				continue
			}
			var end *time.Time
			if v.LastCheck != nil {
				end = v.LastCheck.TLSExpiry
			}
			if sum := certs.of(v.Monitor); sum != nil {
				if k, ok := model.TLSKeyOf(v.Monitor); ok && seen[k] { // les constats d'un hôte ne comptent qu'une fois
					sum.Findings, sum.Hosts = 0, 0
				} else {
					seen[k] = true
				}
				if d.TLS == nil {
					d.TLS = &model.TLSSummary{}
				}
				*d.TLS = d.TLS.Merge(*sum)
				if sum.NotAfter != nil {
					end = sum.NotAfter
				}
			}
			if end != nil && (d.TLSExpiry == nil || end.Before(*d.TLSExpiry)) {
				d.TLSExpiry = end
			}
		}
		d.Status = worst(d.Counts)
		sortViews(byDomain[d.ID])
	}
	sort.SliceStable(ds, func(i, j int) bool {
		si, sj := model.Severity(ds[i].Status), model.Severity(ds[j].Status)
		if si != sj {
			return si < sj
		}
		return ds[i].Name < ds[j].Name
	})
	return ds, byDomain, nil
}

// ---------- séries temporelles ----------

var niceSteps = []time.Duration{
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// chooseStep : tranche « ronde » donnant au plus `points` points, jamais plus fine que `min`
// (inutile de découper plus finement que l'intervalle des checks).
func chooseStep(d time.Duration, points int, min time.Duration) time.Duration {
	target := d / time.Duration(points)
	if target < min {
		target = min
	}
	for _, s := range niceSteps {
		if s >= target {
			return s
		}
	}
	return niceSteps[len(niceSteps)-1]
}

// seriesParams lit la période (voir period) et points (défaut 120, max 500).
func seriesParams(w http.ResponseWriter, r *http.Request) (from, to time.Time, points int, ok bool) {
	from, to = period(r)
	return from, to, queryInt(r, "points", 120, 500), true
}

// minInterval : fréquence de requêtes la plus rapide parmi les URL actives (les URL en pause n'envoient rien).
func minInterval(ms []model.Monitor) time.Duration {
	min, minAll := time.Duration(0), time.Duration(0)
	for _, m := range ms {
		if minAll == 0 || m.Interval() < minAll {
			minAll = m.Interval()
		}
		if m.Enabled && (min == 0 || m.Interval() < min) {
			min = m.Interval()
		}
	}
	if min == 0 {
		return minAll
	}
	return min
}

// seriesPerStep calcule une série par id, chacune avec le pas qui convient à sa propre fréquence de requêtes.
// Un pas plus court que l'intervalle des checks laisserait des tranches sans aucune requête, que l'interface
// lirait comme « sans données » alors que l'URL est simplement interrogée moins souvent.
//
// counts : seuls les comptes de chaque tranche sont calculés (voir db.SeriesCounts).
func (s *Server) seriesPerStep(ctx context.Context, by db.GroupBy, ids []model.ID, interval map[model.ID]time.Duration,
	from, to time.Time, points int, counts bool) ([]model.Series, error) {
	groups := map[time.Duration][]model.ID{}
	floor := s.minStep(ctx, from)
	for _, id := range ids {
		step := chooseStep(to.Sub(from), points, max(interval[id], floor))
		groups[step] = append(groups[step], id)
	}
	byID := map[model.ID]model.Series{}
	for step, g := range groups {
		var list []model.Series
		var err error
		if counts {
			list, err = s.store.SeriesCounts(ctx, by, g, from, to, step)
		} else {
			list, err = s.store.Series(ctx, by, g, from, to, step)
		}
		if err != nil {
			return nil, err
		}
		for _, x := range list {
			byID[x.ID] = x
		}
	}
	out := make([]model.Series, len(ids))
	for i, id := range ids {
		out[i] = byID[id]
	}
	return out, nil
}

// parseStatusFilter lit « 2xx,404,0xx » : des classes (2xx) et des codes. Vide : aucun filtre.
func parseStatusFilter(v string) (db.StatusFilter, error) {
	var f db.StatusFilter
	if v == "" {
		return f, nil
	}
	tokens := strings.Split(v, ",")
	if len(tokens) > 30 {
		return f, errors.New("status : trop de valeurs")
	}
	for _, t := range tokens {
		if len(t) == 3 && t[1:] == "xx" && t[0] >= '0' && t[0] <= '9' {
			f.Classes = append(f.Classes, int(t[0]-'0'))
		} else if n, err := strconv.Atoi(t); err == nil && n >= 0 && n <= 999 && len(t) <= 3 {
			f.Codes = append(f.Codes, n)
		} else {
			return f, errors.New("status : attendu des codes (404) ou des classes (2xx), séparés par des virgules")
		}
	}
	return f, nil
}

// GET /api/monitors/{id}/series?range=24h&points=120&status=2xx,404
func (s *Server) monitorSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to, points, ok := seriesParams(w, r)
	if !ok {
		return
	}
	filter, err := parseStatusFilter(r.URL.Query().Get("status"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	series, err := s.store.SeriesWhere(r.Context(), db.ByMonitor, []model.ID{id}, from, to,
		chooseStep(to.Sub(from), points, max(m.Interval(), s.minStep(r.Context(), from))), filter)
	if err != nil {
		dbErr(w, err)
		return
	}
	shapeSeries(series, s.proxyDisplay(r.Context()))
	planned, err := s.store.PlannedIntervals(r.Context(), []model.ID{id}, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	series[0].Planned = planned[id]
	writeJSON(w, http.StatusOK, series[0])
}

// GET /api/domains/{id}/series : une série par URL du domaine.
func (s *Server) domainSeries(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to, points, ok := seriesParams(w, r)
	if !ok {
		return
	}
	if ds, err := s.store.DomainNames(r.Context(), id); err != nil || len(ds) == 0 { // absent, ou hors du périmètre
		dbErr(w, cmp.Or(err, sql.ErrNoRows))
		return
	}
	ms, err := s.store.ListMonitors(r.Context(), id, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	ids := make([]model.ID, len(ms))
	interval := map[model.ID]time.Duration{}
	for i, m := range ms {
		ids[i] = m.ID
		interval[m.ID] = m.Interval()
	}
	series, err := s.seriesPerStep(r.Context(), db.ByMonitor, ids, interval, from, to, points, false)
	if err != nil {
		dbErr(w, err)
		return
	}
	shapeSeries(series, s.proxyDisplay(r.Context()))
	writeJSON(w, http.StatusOK, series)
}

// GET /api/domains/series : une série agrégée par domaine (toutes ses URL).
func (s *Server) allDomainsSeries(w http.ResponseWriter, r *http.Request) {
	from, to, points, ok := seriesParams(w, r)
	if !ok {
		return
	}
	ds, err := s.store.DomainNames(r.Context(), 0)
	if err != nil {
		dbErr(w, err)
		return
	}
	ms, err := s.store.ListMonitors(r.Context(), 0, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	ids := make([]model.ID, len(ds))
	byDomain := map[model.ID][]model.Monitor{}
	for _, m := range ms {
		byDomain[m.DomainID] = append(byDomain[m.DomainID], m)
	}
	interval := map[model.ID]time.Duration{}
	for i, x := range ds {
		ids[i] = x.ID
		interval[x.ID] = minInterval(byDomain[x.ID])
	}
	// fields=counts : seulement les comptes de chaque tranche (requêtes, réussies, au-delà d'un seuil), de quoi tracer les
	// barres d'historique. La réponse est bien plus légère et se calcule sans trier les mesures.
	counts := r.URL.Query().Get("fields") == "counts"
	series, err := s.seriesPerStep(r.Context(), db.ByDomain, ids, interval, from, to, points, counts)
	if err != nil {
		dbErr(w, err)
		return
	}
	if counts {
		light := make([]model.CountSeries, len(series))
		for i, x := range series {
			light[i] = x.Counts()
		}
		writeJSON(w, http.StatusOK, light)
		return
	}
	shapeSeries(series, s.proxyDisplay(r.Context()))
	writeJSON(w, http.StatusOK, series)
}

// GET /api/monitors/{id}/errors?range=24h
func (s *Server) monitorErrors(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to := period(r)
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	groups, err := s.store.ErrorGroups(r.Context(), id, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

// GET /api/monitors/{id}/codes?range=24h : les codes HTTP reçus sur la période, avec leur nombre.
func (s *Server) monitorCodes(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to := period(r)
	if _, err := s.store.GetMonitor(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	codes, err := s.store.StatusCodes(r.Context(), id, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, codes)
}
