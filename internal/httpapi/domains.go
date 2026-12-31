package httpapi

import (
	"net/http"
	"slices"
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
// domainTLS : GET /api/domains/{id}/tls. Chaque destination https des URL du domaine : ses hôtes (www et l'apex, un autre port, une IP
// imposée…), puis ceux où mènent les redirections. Avec chacune, le certificat vu par les mesures, l'inspection s'il y en a une et les
// URL qui la rencontrent : ce que montre la fenêtre du cadenas.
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
	ids := make([]model.ID, len(ms))
	for i, m := range ms {
		ids[i] = m.ID
	}
	certs, err := s.store.MonitorCerts(r.Context(), ids)
	if err != nil {
		dbErr(w, err)
		return
	}
	type hostTLS struct {
		Host        string          `json:"host"`
		Port        string          `json:"port"`
		TargetIP    string          `json:"target_ip,omitempty"`
		Redirect    bool            `json:"redirect,omitempty"`    // atteint seulement par une redirection : pas d'inspection, même si un autre domaine la fait faire
		Certificate *model.DestCert `json:"certificate,omitempty"` // vu par la mesure la plus récente
		Monitors    []model.URLRef  `json:"monitors"`
		db.MonitorTLS
	}
	out := []hostTLS{}
	pos := map[model.TLSKey]int{}
	reach := func(k model.TLSKey, m model.Monitor) (h *hostTLS, first bool) {
		i, seen := pos[k]
		if !seen {
			i = len(out)
			pos[k] = i
			out = append(out, hostTLS{Host: k.Host, Port: k.Port, TargetIP: k.TargetIP, MonitorTLS: db.MonitorTLS{Changes: []model.TLSChange{}}})
		}
		h = &out[i]
		if !slices.ContainsFunc(h.Monitors, func(u model.URLRef) bool { return u.ID == m.ID }) {
			h.Monitors = append(h.Monitors, model.URLRef{ID: m.ID, Name: m.Name, URL: m.URL})
		}
		return h, !seen
	}
	for _, m := range ms { // les hôtes des URL d'abord
		k, ok := model.TLSKeyOf(m)
		if !ok {
			continue
		}
		if h, first := reach(k, m); first {
			if h.MonitorTLS, err = s.store.MonitorTLS(r.Context(), m); err != nil {
				dbErr(w, err)
				return
			}
		}
	}
	for _, m := range ms { // puis ceux où mènent leurs redirections
		for _, c := range certs[m.ID] {
			h, first := reach(c.KeyFor(m), m)
			h.Redirect = h.Redirect || first
			if h.Certificate == nil || c.SeenAt.After(h.Certificate.SeenAt) {
				h.Certificate = &c
			}
		}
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
