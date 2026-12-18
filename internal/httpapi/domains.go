package httpapi

import (
	"net/http"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/telemetry"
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

// checkerStale : sans battement depuis ce temps, le checker est considéré arrêté (le même seuil que le watchdog de l'API).
const checkerStale = telemetry.BeatStopped

func (s *Server) listDomains(w http.ResponseWriter, r *http.Request) {
	ds, _, err := s.domainSummaries(r.Context(), 0)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

// getDomain retourne le domaine et la liste de ses URL (monitors), les plus graves d'abord.
// domainTLS : GET /api/domains/{id}/tls. L'inspection TLS de chaque hôte https du domaine (www et l'apex, un autre port, une
// IP imposée…), avec les URL qui le partagent : ce que montre la fenêtre du cadenas.
func (s *Server) domainTLS(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ds, err := s.store.DomainNames(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if len(ds) == 0 {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	ms, err := s.store.ListMonitors(r.Context(), id, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	type hostTLS struct {
		Host     string         `json:"host"`
		Port     string         `json:"port"`
		TargetIP string         `json:"target_ip,omitempty"`
		Monitors []model.URLRef `json:"monitors"`
		db.MonitorTLS
	}
	out := []hostTLS{}
	pos := map[model.TLSKey]int{}
	for _, m := range ms {
		k, ok := model.TLSKeyOf(m)
		if !ok {
			continue
		}
		i, seen := pos[k]
		if !seen {
			t, err := s.store.MonitorTLS(r.Context(), m)
			if err != nil {
				dbErr(w, err)
				return
			}
			pos[k], i = len(out), len(out)
			out = append(out, hostTLS{Host: k.Host, Port: k.Port, TargetIP: k.TargetIP, MonitorTLS: t})
		}
		out[i].Monitors = append(out[i].Monitors, model.URLRef{ID: m.ID, Name: m.Name, URL: m.URL})
	}
	writeJSON(w, http.StatusOK, out)
}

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
