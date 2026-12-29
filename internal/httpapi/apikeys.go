package httpapi

import (
	"net/http"

	"monitoring/internal/auth"
	"monitoring/internal/db"
)

// Les clés d'API personnelles : créées et révoquées par le compte lui-même, depuis sa session (jamais avec une clé).

// APIKeyPrefix distingue une clé personnelle de la clé d'API du serveur, et la rend reconnaissable dans un fichier.
const APIKeyPrefix = "ntw_"

// getAPIKeys : GET /api/auth/keys.
func (s *Server) getAPIKeys(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	keys, err := s.store.APIKeys(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys, "max": db.APIKeysMax})
}

// createAPIKey : POST /api/auth/keys {name}. La réponse est la seule à contenir la clé.
func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	token, _, err := auth.Token()
	if err != nil {
		dbErr(w, err)
		return
	}
	plain := APIKeyPrefix + token
	k, err := s.store.CreateAPIKey(r.Context(), u.ID, in.Name, auth.Digest(plain))
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": k.ID, "name": k.Name, "created_at": k.CreatedAt, "key": plain})
}

// deleteAPIKey : DELETE /api/auth/keys/{id} : la clé cesse tout de suite de fonctionner.
func (s *Server) deleteAPIKey(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteAPIKey(r.Context(), u.ID, id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
