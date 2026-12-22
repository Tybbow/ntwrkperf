package httpapi

import (
	"net/http"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// domainsStats : GET /api/domains/stats?range=7d[&fields=counts]. La disponibilité et le p95 de tous les domaines du périmètre
// sur la période choisie, en une réponse : la liste, la grille, la ruche, les favicons et les groupes y lisent les mêmes
// chiffres. fields=counts laisse le p95 de côté : les comptes se lisent dans les cumuls, le p95 demande toutes les mesures.
func (s *Server) domainsStats(w http.ResponseWriter, r *http.Request) {
	from, to := period(r)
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
	ids := make([]model.ID, len(ms))
	byDomain := map[model.ID][]model.Monitor{}
	for i, m := range ms {
		ids[i] = m.ID
		byDomain[m.DomainID] = append(byDomain[m.DomainID], m)
	}
	counts, cover, err := s.store.PeriodCounts(r.Context(), ids, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	var p95 map[model.ID]*float64
	if r.URL.Query().Get("fields") != "counts" && cover.RawOnly() {
		if p95, err = s.store.PeriodP95(r.Context(), db.ByDomain, ids, from, to); err != nil {
			dbErr(w, err)
			return
		}
	}
	out := model.PeriodStats{Since: from.UTC(), Until: to.UTC(), Coverage: cover, Domains: make([]model.PeriodDomain, len(ds))}
	rates := make([]*float64, len(ds))
	for i, x := range ds {
		d := model.NewPeriodDomain(x.ID, byDomain[x.ID], counts)
		d.P95TotalMs = p95[x.ID]
		out.Domains[i], rates[i] = d, d.UptimePct
	}
	out.UptimePct = model.Mean(rates)
	writeJSON(w, http.StatusOK, out)
}

// domainStats : GET /api/domains/{id}/stats?range=7d. Un domaine sur la période, avec le détail de ses URL.
func (s *Server) domainStats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	from, to := period(r)
	ds, err := s.store.DomainNames(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if len(ds) == 0 { // absent, ou hors du périmètre
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	ms, err := s.store.ListMonitors(r.Context(), id, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	ids := make([]model.ID, len(ms))
	for i, m := range ms {
		ids[i] = m.ID
	}
	counts, cover, err := s.store.PeriodCounts(r.Context(), ids, from, to)
	if err != nil {
		dbErr(w, err)
		return
	}
	var perURL, perDomain map[model.ID]*float64
	if cover.RawOnly() {
		if perURL, err = s.store.PeriodP95(r.Context(), db.ByMonitor, ids, from, to); err != nil {
			dbErr(w, err)
			return
		}
		if perDomain, err = s.store.PeriodP95(r.Context(), db.ByDomain, ids, from, to); err != nil {
			dbErr(w, err)
			return
		}
	}
	out := model.DomainPeriodStats{Since: from.UTC(), Until: to.UTC(), Coverage: cover,
		PeriodDomain: model.NewPeriodDomain(id, ms, counts), URLs: make([]model.PeriodURL, len(ms))}
	out.P95TotalMs = perDomain[id]
	for i, m := range ms {
		c := counts[m.ID]
		out.URLs[i] = model.PeriodURL{ID: m.ID, Checks: c.Checks, Successes: c.Successes, UptimePct: c.Rate(), P95TotalMs: perURL[m.ID]}
	}
	writeJSON(w, http.StatusOK, out)
}
