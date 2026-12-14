package httpapi

import (
	"net/http"
	"time"

	"monitoring/internal/model"
)

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	ms, err := s.store.ListMonitors(r.Context(), 0, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	sts, err := s.statuses(r.Context(), ms)
	if err != nil {
		dbErr(w, err)
		return
	}
	o := model.Overview{Monitors: len(sts)}
	for _, st := range sts {
		o.Counts.Add(st)
	}
	o.Status = worst(o.Counts)
	if o.Domains, o.OpenIncidents, o.Uptime24h, err = s.store.OverviewCounts(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	if hb, err := s.store.LastHeartbeat(r.Context()); err == nil && hb != nil {
		switch {
		case time.Since(hb.At) > checkerStale:
			o.Checker = "stopped"
		case hb.NetworkDownSince != nil:
			o.Checker = "network"
		}
	}
	writeJSON(w, http.StatusOK, o)
}

// checkerStale : sans battement depuis ce temps, le checker est considéré arrêté (la même durée que la surveillance de l'API).
const checkerStale = 3 * time.Minute

func (s *Server) listDomains(w http.ResponseWriter, r *http.Request) {
	ds, _, err := s.domainSummaries(r.Context(), 0)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

// getDomain retourne le domaine et la liste de ses URL (monitors), les plus graves d'abord.
func (s *Server) getDomain(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ds, byDomain, err := s.domainSummaries(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if len(ds) == 0 {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	urls := byDomain[id]
	if urls == nil {
		urls = []model.MonitorView{}
	}
	writeJSON(w, http.StatusOK, struct {
		model.DomainSummary
		URLs []model.MonitorView `json:"urls"`
	}{ds[0], urls})
}
