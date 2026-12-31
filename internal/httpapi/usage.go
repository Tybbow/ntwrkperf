package httpapi

import (
	"net/http"
	"time"
)

// Utilisation de la plateforme, réservée à l'administration.

// adminUsage : GET /api/admin/usage : ce que consomment le site et chaque compte. Des nombres seulement.
func (s *Server) adminUsage(w http.ResponseWriter, r *http.Request) {
	u, err := s.store.Usage(r.Context(), time.Now())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// hiddenURLs : GET /api/admin/hidden-urls : combien d'URL privées d'espaces la liste de l'administration ne montre pas.
func (s *Server) hiddenURLs(w http.ResponseWriter, r *http.Request) {
	urls, spaces, err := s.store.HiddenURLs(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"urls": urls, "spaces": spaces})
}
