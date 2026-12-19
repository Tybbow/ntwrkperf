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
	in.Accounts = s.hasher != nil
	if as, err := s.store.AccountSettings(r.Context()); err == nil && in.Accounts {
		mc := s.mailCfg(r.Context())
		in.Signup = as.SignupOpen && as.Local && mc.Configured() && mc.PublicURL != ""
		in.Google, in.Microsoft = as.Google.Configured(), as.Microsoft.Configured()
	}
	g, err := s.store.AlertGlobals(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	in.CertWarnDays, in.CertCritDays = g.CertWarnDays, g.CertCritDays
	in.ProxyDisplay = s.proxyDisplay(r.Context())
	writeJSON(w, http.StatusOK, in)
}

// putSite : PUT /api/settings/site {presentation, private, language, views, default_view, dependencies} : le mode du site, sa
// langue par défaut, les affichages proposés (views et default_view vont ensemble) et la couche des dépendances de la carte.
// Chaque champ est facultatif, mais il en faut au moins un.
func (s *Server) putSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Presentation *bool     `json:"presentation"`
		Private      *bool     `json:"private"`
		Language     *string   `json:"language"`
		Views        *[]string `json:"views"`
		DefaultView  *string   `json:"default_view"`
		Dependencies *bool     `json:"dependencies"`
		ResetUsers   bool      `json:"reset_user_views"` // tous les comptes revoient tous les affichages proposés
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Presentation == nil && in.Private == nil && in.Language == nil && in.Views == nil && in.Dependencies == nil && !in.ResetUsers {
		writeErr(w, http.StatusBadRequest, "presentation, private (true ou false), language, views, dependencies ou reset_user_views requis")
		return
	}
	if in.ResetUsers {
		if err := s.store.ResetHiddenViews(r.Context()); err != nil {
			dbErr(w, err)
			return
		}
	}
	if in.Views != nil {
		def := ""
		if in.DefaultView != nil {
			def = *in.DefaultView
		}
		if err := s.store.SetViews(r.Context(), *in.Views, def); err != nil {
			dbErr(w, err)
			return
		}
	}
	if in.Private != nil && *in.Private && s.hasher == nil {
		writeErr(w, http.StatusBadRequest, "le mode privé nécessite les comptes : définissez PASSWORD_PEPPER dans le fichier .env")
		return
	}
	if in.Private != nil && *in.Private && in.Presentation != nil && *in.Presentation {
		writeErr(w, http.StatusBadRequest, "le mode privé n'a pas de page de présentation")
		return
	}
	if in.Language != nil && !i18n.Valid(*in.Language) {
		writeErr(w, http.StatusBadRequest, "language : l'une de "+strings.Join(i18n.Langs(), ", "))
		return
	}
	if in.Private != nil || in.Presentation != nil {
		if err := s.store.SetSiteMode(r.Context(), in.Private, in.Presentation); err != nil {
			dbErr(w, err)
			return
		}
		s.resetMode()
	}
	if in.Language != nil {
		if err := s.store.SetLanguage(r.Context(), *in.Language); err != nil {
			dbErr(w, err)
			return
		}
	}
	if in.Dependencies != nil {
		if err := s.store.SetDependencies(r.Context(), *in.Dependencies); err != nil {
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
