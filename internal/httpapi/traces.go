package httpapi

import (
	"net/http"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/probe"
)

// Pages gardées (voir la table check_traces) : la page reçue lors d'une requête, et la durée pendant laquelle celles des
// requêtes réussies sont gardées. Tout visiteur peut lire une page, en mode public comme en mode interne (démonstration) :
// l'administrateur choisit, URL par URL, celles dont il garde la page des requêtes réussies.

// getTrace : GET /api/monitors/{id}/checks/{check}/trace : la page reçue par cette requête.
func (s *Server) getTrace(w http.ResponseWriter, r *http.Request) {
	monitorID, ok := pathID(w, r)
	if !ok {
		return
	}
	checkID, ok := model.ParseID(r.PathValue("check"))
	if !ok {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	data, truncated, err := s.store.GetTrace(r.Context(), monitorID, checkID)
	if err != nil {
		dbErr(w, err)
		return
	}
	view, err := probe.DecodeTrace(data, truncated)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "page conservée illisible")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, view)
}

type traceSettings struct {
	KeepHours    int   `json:"keep_hours"`    // durée de conservation des pages des requêtes réussies
	DefaultHours int   `json:"default_hours"` // valeur d'origine
	MaxHours     int   `json:"max_hours"`
	Bytes        int64 `json:"bytes"` // place prise par les pages gardées
	Count        int64 `json:"count"` // leur nombre (estimation)
}

// getTraceSettings : GET /api/settings/traces.
func (s *Server) getTraceSettings(w http.ResponseWriter, r *http.Request) {
	hours, err := s.store.TraceKeepHours(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	bytes, count, err := s.store.TraceStats(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, traceSettings{KeepHours: hours, DefaultHours: db.DefaultTraceKeepHours, MaxHours: db.MaxTraceKeepHours,
		Bytes: bytes, Count: count})
}

// putTraceSettings : PUT /api/settings/traces {keep_hours}.
func (s *Server) putTraceSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		KeepHours *int `json:"keep_hours"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.KeepHours == nil || *in.KeepHours < 1 || *in.KeepHours > db.MaxTraceKeepHours {
		writeErr(w, http.StatusBadRequest, "keep_hours doit être entre 1 et 720 (30 jours)")
		return
	}
	if err := s.store.SetTraceKeepHours(r.Context(), *in.KeepHours); err != nil {
		dbErr(w, err)
		return
	}
	s.getTraceSettings(w, r)
}
