package httpapi

import (
	"net/http"
	"strings"

	"monitoring/internal/i18n"
)

// Réglages du site et statistiques de l'espace d'administration. L'authentification de l'administrateur (mot de
// passe, session) est faite par le serveur web ; ici, comme partout, seule la clé d'API ouvre ces routes.

// siteInfo : GET /api/site : le mode du site et les compteurs de la page de présentation.
func (s *Server) siteInfo(w http.ResponseWriter, r *http.Request) {
	in, err := s.store.SiteInfo(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	in.Alerts = s.mailCfg(r.Context()).Configured() && s.mailCfg(r.Context()).PublicURL != ""
	g, err := s.store.AlertGlobals(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	in.CertWarnDays, in.CertCritDays = g.CertWarnDays, g.CertCritDays
	in.ProxyDisplay = s.proxyDisplay(r.Context())
	writeJSON(w, http.StatusOK, in)
}

// putSite : PUT /api/settings/site {presentation, language} : active ou désactive la page de présentation, et règle la
// langue par défaut du site. Chaque champ est facultatif, mais il en faut au moins un.
func (s *Server) putSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Presentation *bool   `json:"presentation"`
		Language     *string `json:"language"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Presentation == nil && in.Language == nil {
		writeErr(w, http.StatusBadRequest, "presentation (true ou false) ou language requis")
		return
	}
	if in.Language != nil && !i18n.Valid(*in.Language) {
		writeErr(w, http.StatusBadRequest, "language : l'une de "+strings.Join(i18n.Langs(), ", "))
		return
	}
	if in.Presentation != nil {
		if err := s.store.SetPresentation(r.Context(), *in.Presentation); err != nil {
			dbErr(w, err)
			return
		}
	}
	if in.Language != nil {
		if err := s.store.SetLanguage(r.Context(), *in.Language); err != nil {
			dbErr(w, err)
			return
		}
	}
	s.siteInfo(w, r)
}

// adminStats : GET /api/admin/stats : le tableau de bord de l'administration.
func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.AdminStats(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
