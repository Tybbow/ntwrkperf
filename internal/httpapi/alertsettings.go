package httpapi

import (
	"net/http"

	"monitoring/internal/model"
)

// Alertes : réglages communs à toutes les URL (certificats, sensibilité des lenteurs) et modification groupée des
// alertes de plusieurs URL.

type alertSettingsView struct {
	model.AlertGlobals
	Stored bool `json:"stored"` // faux : les valeurs d'origine
}

func (s *Server) alertSettingsView(r *http.Request) (alertSettingsView, error) {
	g, err := s.store.AlertGlobals(r.Context())
	if err != nil {
		return alertSettingsView{}, err
	}
	_, found, err := s.store.Setting(r.Context(), "alerts")
	return alertSettingsView{AlertGlobals: g, Stored: found}, err
}

// getAlertSettings : GET /api/settings/alerts.
func (s *Server) getAlertSettings(w http.ResponseWriter, r *http.Request) {
	v, err := s.alertSettingsView(r)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// putAlertSettings : PUT /api/settings/alerts : un champ absent garde sa valeur d'origine.
func (s *Server) putAlertSettings(w http.ResponseWriter, r *http.Request) {
	g := model.DefaultAlertGlobals()
	if !decodeBody(w, r, &g) {
		return
	}
	if err := s.store.SetAlertGlobals(r.Context(), g); err != nil {
		dbErr(w, err)
		return
	}
	s.getAlertSettings(w, r)
}

// deleteAlertSettings : DELETE /api/settings/alerts : retour aux valeurs d'origine.
func (s *Server) deleteAlertSettings(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetAlertGlobals(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	s.getAlertSettings(w, r)
}

// bulkAlerts : POST /api/monitors/alerts {ids, alert_enabled?, alert_slow?} : règle les alertes de plusieurs URL à la
// fois (les cases de la liste des URL). Un champ absent ne change rien.
func (s *Server) bulkAlerts(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs          []model.ID `json:"ids"`
		AlertEnabled *bool      `json:"alert_enabled"`
		AlertSlow    *bool      `json:"alert_slow"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > 10000 || (in.AlertEnabled == nil && in.AlertSlow == nil) {
		writeErr(w, http.StatusBadRequest, "ids (1 à 10000 URL) et alert_enabled ou alert_slow requis")
		return
	}
	n, ignored, err := s.store.SetAlerts(r.Context(), in.IDs, in.AlertEnabled, in.AlertSlow)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"updated": n, "ignored": ignored})
}
