package httpapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"monitoring/internal/auth"
	"monitoring/internal/model"
	"monitoring/internal/netguard"
)

// Espaces personnels : chaque compte a son espace, où il ajoute ses URL (privées ou publiques) et invite d'autres personnes, comme
// « user » (elles lisent) ou « admin » (elles gèrent les URL et invitent). Les URL d'un espace sont « restreintes » : jamais d'adresse
// interne (voir netguard), plafond d'URL, fréquence minimale, pas d'identifiants, d'en-têtes ni d'IP imposée, et aucune alerte du site.

// Les limites (URL par espace, fréquence minimale, invitations par jour) se règlent dans l'administration : db.AccountSettings.

// spaceRules : les règles d'une URL d'espace (m.SpaceID != 0). creating : s'applique aussi le plafond d'URL.
func (s *Server) spaceRules(ctx context.Context, m *model.Monitor, creating bool) error {
	if m.SpaceID == 0 {
		return nil
	}
	bad := func(format string, a ...any) error { return fmt.Errorf(format, a...) }
	lim, err := s.store.AccountSettings(ctx)
	if err != nil {
		return err
	}
	switch {
	case m.Method != "" && m.Method != "GET" && m.Method != "HEAD":
		return bad("Une URL d'espace se mesure en GET ou HEAD.")
	case m.Body != "":
		return bad("Une URL d'espace n'envoie pas de corps de requête.")
	case m.IntervalSeconds != 0 && m.IntervalSeconds < lim.MinInterval:
		return bad("Une URL d'espace se mesure toutes les %d secondes au plus souvent.", lim.MinInterval)
	case m.CredentialID != nil, m.TargetIP != "", m.InsecureTLS, len(m.Headers) > 0:
		return bad("Une URL d'espace n'a ni identifiant, ni en-tête, ni adresse IP imposée, ni certificat non vérifié.")
	case strings.TrimSpace(m.IconURL) != "":
		return bad("L'icône d'un domaine d'espace ne se saisit pas : cochez la recherche automatique.")
	}
	u, err := url.Parse(m.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return bad("L'adresse doit commencer par http:// ou https://.")
	}
	if err := netguard.CheckHost(ctx, u.Hostname()); err != nil {
		return bad("%s", err.Error())
	}
	if creating {
		if n, err := s.store.SpaceMonitors(ctx, m.SpaceID); err != nil {
			return err
		} else if n >= lim.MaxURLs {
			return bad("Cet espace a atteint son plafond de %d URL.", lim.MaxURLs)
		}
	}
	return nil
}

// spaceOf : l'espace où l'auteur ajoute une URL : celui qu'il demande (il doit y être admin), sinon son espace personnel.
// Hors mode compte (script, administrateur sans espace demandé), 0 : une URL du site. Un espace ne se nomme qu'avec un compte.
func (s *Server) spaceOf(w http.ResponseWriter, r *http.Request, asked model.ID) (model.ID, bool) {
	a := actorOf(r)
	if a.user == nil {
		if !a.admin() {
			writeErr(w, http.StatusForbidden, "droits insuffisants")
			return 0, false
		}
		if asked != 0 {
			return 0, s.requireSpaceAdmin(w, r, asked)
		}
		return 0, true
	}
	if asked == 0 {
		if a.user.Admin {
			return 0, true // un administrateur ajoute une URL du site, sauf s'il demande un espace
		}
		id, err := s.store.EnsureSpace(r.Context(), a.user.ID)
		if err != nil {
			dbErr(w, err)
			return 0, false
		}
		return id, true
	}
	return asked, s.requireSpaceAdmin(w, r, asked)
}

// requireSpaceAdmin : l'auteur administre cet espace, en tant que membre. Administrer le site ne le permet pas : on ne s'ajoute pas
// soi-même à un espace. Sinon 404 pour un étranger, 403 pour un simple membre.
func (s *Server) requireSpaceAdmin(w http.ResponseWriter, r *http.Request, space model.ID) bool {
	a := actorOf(r)
	if a.user == nil {
		if a.admin() { // la clé d'installation n'est membre d'aucun espace
			writeErr(w, http.StatusNotFound, "introuvable")
		} else {
			writeErr(w, http.StatusForbidden, "droits insuffisants")
		}
		return false
	}
	role, err := s.store.SpaceRole(r.Context(), space, a.user.ID)
	if err != nil {
		dbErr(w, err)
		return false
	}
	switch role {
	case "admin":
		return true
	case "":
		writeErr(w, http.StatusNotFound, "introuvable")
	default:
		writeErr(w, http.StatusForbidden, "droits insuffisants")
	}
	return false
}

// listSpaces : GET /api/spaces : les espaces du compte (le sien en premier, créé au premier appel), leurs limites, et les valeurs par
// défaut que « Mes URL » propose à l'ajout, les mêmes que dans l'administration.
func (s *Server) listSpaces(w http.ResponseWriter, r *http.Request) {
	a := actorOf(r)
	if a.user == nil {
		writeErr(w, http.StatusForbidden, "un compte est nécessaire")
		return
	}
	if _, err := s.store.EnsureSpace(r.Context(), a.user.ID); err != nil {
		dbErr(w, err)
		return
	}
	list, err := s.store.SpacesOf(r.Context(), a.user.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	lim, d, found, err := s.store.SpaceSettings(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"spaces": list, "limits": map[string]int{"max_urls": lim.MaxURLs, "min_interval": lim.MinInterval},
		"defaults": defaultsOf(d, found)})
}

// spaceMembers : GET /api/spaces/{id}/members : les membres, visibles des seuls membres.
func (s *Server) spaceMembers(w http.ResponseWriter, r *http.Request) {
	space, ok := pathID(w, r)
	if !ok {
		return
	}
	role := ""
	if a := actorOf(r); a.user != nil {
		var err error
		if role, err = s.store.SpaceRole(r.Context(), space, a.user.ID); err != nil {
			dbErr(w, err)
			return
		}
	}
	if role == "" {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	list, err := s.store.SpaceMembers(r.Context(), space)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// inviteBudget : au plus maxInvitesPerDay invitations par espace et par jour (pour qu'un espace ne serve pas à envoyer des mails).
func (s *Server) inviteBudget(space model.ID, perDay int) bool {
	s.inviteMu.Lock()
	defer s.inviteMu.Unlock()
	if s.invites == nil {
		s.invites = map[model.ID][]time.Time{}
	}
	cut := time.Now().Add(-24 * time.Hour)
	recent := s.invites[space][:0]
	for _, t := range s.invites[space] {
		if t.After(cut) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= perDay {
		s.invites[space] = recent
		return false
	}
	s.invites[space] = append(recent, time.Now())
	return true
}

// addSpaceMember : POST /api/spaces/{id}/members {email, role} : invite une adresse dans l'espace. Un compte qui existe est ajouté
// tel quel ; sinon un compte en attente est créé et l'invitation part (le lien est rendu si le mail n'est pas parti).
func (s *Server) addSpaceMember(w http.ResponseWriter, r *http.Request) {
	space, ok := pathID(w, r)
	if !ok || !s.requireSpaceAdmin(w, r, space) || !s.accountsReady(w) {
		return
	}
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Role == "" {
		in.Role = "user"
	}
	lim, err := s.store.AccountSettings(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	if !s.inviteBudget(space, lim.InvitesPerDay) {
		writeErr(w, http.StatusTooManyRequests, "Trop d'invitations aujourd'hui pour cet espace : réessayez demain.")
		return
	}
	tok, dig, err := auth.Token()
	if err != nil {
		dbErr(w, err)
		return
	}
	u, created, err := s.store.AddSpaceMember(r.Context(), space, in.Email, in.Role, dig)
	if err != nil {
		dbErr(w, err)
		return
	}
	out := map[string]any{"user": u, "created": created}
	if created || u.Pending {
		if !created { // compte déjà invité mais jamais activé : nouvelle invitation
			if _, err := s.store.NewInvite(r.Context(), u.ID, dig); err != nil {
				dbErr(w, err)
				return
			}
		}
		link, sent := s.inviteMail(r.Context(), u.Email, tok)
		out["mail_sent"] = sent
		if !sent {
			out["invite_url"] = link
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

// patchSpaceMember : PATCH /api/spaces/{id}/members/{user} {role}.
func (s *Server) patchSpaceMember(w http.ResponseWriter, r *http.Request) {
	space, uid, ok := s.memberPath(w, r)
	if !ok {
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := s.store.SetSpaceRole(r.Context(), space, uid, in.Role); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteSpaceMember : DELETE /api/spaces/{id}/members/{user}.
func (s *Server) deleteSpaceMember(w http.ResponseWriter, r *http.Request) {
	space, uid, ok := s.memberPath(w, r)
	if !ok {
		return
	}
	if err := s.store.RemoveSpaceMember(r.Context(), space, uid); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) memberPath(w http.ResponseWriter, r *http.Request) (space, uid model.ID, ok bool) {
	space, ok = pathID(w, r)
	if !ok || !s.requireSpaceAdmin(w, r, space) {
		return 0, 0, false
	}
	uid, ok = model.ParseID(r.PathValue("user"))
	if !ok {
		writeErr(w, http.StatusNotFound, "introuvable")
	}
	return space, uid, ok
}

// patchDomain : PATCH /api/domains/{id} {is_public} : rend le domaine d'un espace public ou privé.
func (s *Server) patchDomain(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Public *bool `json:"is_public"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Public == nil {
		writeErr(w, http.StatusBadRequest, "is_public (true ou false) requis")
		return
	}
	switch space, err := s.store.DomainSpace(r.Context(), id); {
	case err != nil:
		dbErr(w, err)
		return
	case space == 0:
		writeErr(w, http.StatusBadRequest, "Un domaine du site n'a pas de visibilité à régler.")
		return
	}
	if err := s.store.SetDomainPublic(r.Context(), id, *in.Public); err != nil {
		if err == sql.ErrNoRows {
			writeErr(w, http.StatusNotFound, "introuvable")
			return
		}
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"is_public": *in.Public})
}
