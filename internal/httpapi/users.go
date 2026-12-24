package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Comptes utilisateurs : connexion, invitation par mail, gestion par les administrateurs.
// Le serveur web garde le jeton de session dans un cookie et le renvoie dans X-User-Token (voir actor.go).

// dummyHash sert à ne pas révéler qu'une adresse n'existe pas : on vérifie quand même un mot de passe, au même coût.
var (
	dummyHash     string
	dummyHashOnce sync.Once
)

func (s *Server) accountsReady(w http.ResponseWriter) bool {
	if s.hasher == nil {
		writeErr(w, http.StatusServiceUnavailable, "les comptes utilisateurs ne sont pas activés : définissez PASSWORD_PEPPER dans le fichier .env (16 caractères au moins)")
		return false
	}
	return true
}

// adminOnly : les gestions de comptes et de groupes d'utilisateurs sont réservées aux administrateurs (la règle userRoutes les
// refuse déjà aux autres comptes ; ici une deuxième garde).
func adminOnly(w http.ResponseWriter, r *http.Request) bool {
	if !actorOf(r).admin() {
		writeErr(w, http.StatusForbidden, "droits insuffisants")
		return false
	}
	return true
}

type sessionOut struct {
	Token string     `json:"token"`
	User  model.User `json:"user"`
}

// login : POST /api/auth/login {email, password} : ouvre une session. Même réponse pour une adresse inconnue et un mauvais mot de passe.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.accountsReady(w) {
		return
	}
	var in struct{ Email, Password string }
	if !decodeBody(w, r, &in) {
		return
	}
	ctx := r.Context()
	id, hash, err := s.store.PasswordHash(ctx, in.Email)
	if err != nil {
		dummyHashOnce.Do(func() { dummyHash, _ = s.hasher.Hash("mot de passe qui ne sert à rien") })
		s.hasher.Verify(in.Password, dummyHash)
		if errors.Is(err, db.ErrBadLogin) {
			writeErr(w, http.StatusUnauthorized, db.ErrBadLogin.Error())
			return
		}
		dbErr(w, err)
		return
	}
	if !s.hasher.Verify(in.Password, hash) {
		writeErr(w, http.StatusUnauthorized, db.ErrBadLogin.Error())
		return
	}
	s.openSession(w, r, id)
}

func (s *Server) openSession(w http.ResponseWriter, r *http.Request, id model.ID) {
	tok, dig, err := auth.Token()
	if err == nil {
		err = s.store.OpenSession(r.Context(), id, dig)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	u, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sessionOut{Token: tok, User: u})
}

// logout : POST /api/auth/logout (X-User-Token) : ferme la session.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if tok := r.Header.Get(userTokenHeader); tok != "" {
		if err := s.store.CloseSession(r.Context(), auth.Digest(tok)); err != nil {
			dbErr(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// me : GET /api/auth/me : le compte de la session, ou {"user": null} sans compte (administration de secours, script).
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	a := actorOf(r)
	if a.user == nil {
		writeJSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	u := *a.user
	views, err := s.store.HiddenViews(r.Context(), u.ID)
	if err != nil {
		slog.Error("affichages masqués du compte", "event", "account.read_failed", "err", err) // tous les affichages restent proposés
	}
	u.HiddenViews = views
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// setHiddenViews : POST /api/auth/views {hidden_views} : les affichages de la liste que le compte masque pour lui.
func (s *Server) setHiddenViews(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		HiddenViews []string `json:"hidden_views"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := s.store.SetHiddenViews(r.Context(), u.ID, in.HiddenViews); err != nil {
		dbErr(w, err)
		return
	}
	views, err := s.store.HiddenViews(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hidden_views": views})
}

// getInvite : GET /api/auth/invite?token= : l'adresse d'une invitation valide (affichée sur la page de choix du mot de passe).
func (s *Server) getInvite(w http.ResponseWriter, r *http.Request) {
	email, err := s.store.InviteEmail(r.Context(), auth.Digest(r.URL.Query().Get("token")))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "invitation inconnue ou périmée")
			return
		}
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": email})
}

// acceptInvite : POST /api/auth/invite/accept {token, password} : choisit le mot de passe et ouvre la session.
func (s *Server) acceptInvite(w http.ResponseWriter, r *http.Request) {
	if !s.accountsReady(w) {
		return
	}
	var in struct {
		Token       string `json:"token"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"` // facultatif
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if msg := auth.CheckStrength(in.Password); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	name, err := db.NormalizeDisplayName(in.DisplayName) // vérifié avant d'utiliser le jeton
	if err != nil {
		dbErr(w, err)
		return
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		dbErr(w, err)
		return
	}
	id, err := s.store.AcceptInvite(r.Context(), auth.Digest(in.Token), hash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "invitation inconnue ou périmée")
			return
		}
		dbErr(w, err)
		return
	}
	if name != "" {
		if err := s.store.SetDisplayName(r.Context(), id, name); err != nil {
			slog.Error("pseudo du nouveau compte", "event", "account.save_failed", "err", err) // le compte est activé : on ne bloque pas la connexion
		}
	}
	s.openSession(w, r, id)
}

// ---------- gestion par les administrateurs ----------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	list, err := s.store.ListUsers(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// inviteMail écrit et envoie le mail d'invitation. Rend le lien (toujours) et si le mail est parti. Sans envoi de mail réglé, le
// lien est rendu à l'administrateur pour qu'il le transmette lui-même. Le mail est dans la langue du site.
func (s *Server) inviteMail(ctx context.Context, email, token string) (link string, sent bool) {
	cfg := s.mailCfg(ctx)
	lang := i18n.Pick(cfg.Lang, "")
	base := strings.TrimRight(cfg.PublicURL, "/")
	link = base + "/" + lang + "/invitation?token=" + url.QueryEscape(token)
	if !cfg.Configured() || base == "" {
		return link, false
	}
	msg := mail.Message{To: email, Subject: i18n.T(lang, "invite.subject"), Body: i18n.T(lang, "invite.body", link)}
	if err := s.send(ctx, cfg, msg, false); err != nil {
		slog.Error("mail d'invitation", "event", "mail.invite_failed", "err", err)
		return link, false
	}
	return link, true
}

// createUser : POST /api/users {email, groups: [id]} : crée un compte en attente et envoie l'invitation.
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) || !s.accountsReady(w) {
		return
	}
	var in struct {
		Email  string     `json:"email"`
		Groups []model.ID `json:"groups"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	tok, dig, err := auth.Token()
	if err != nil {
		dbErr(w, err)
		return
	}
	u, err := s.store.CreateUser(r.Context(), in.Email, in.Groups, dig)
	if err != nil {
		dbErr(w, err)
		return
	}
	link, sent := s.inviteMail(r.Context(), u.Email, tok)
	out := map[string]any{"user": u, "mail_sent": sent}
	if !sent {
		out["invite_url"] = link
	}
	writeJSON(w, http.StatusCreated, out)
}

// resendInvite : POST /api/users/{id}/invite : nouvelle invitation (l'ancienne ne marche plus) pour un compte qui n'a pas encore de mot de passe.
func (s *Server) resendInvite(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) || !s.accountsReady(w) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cur, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	if !cur.Pending {
		writeErr(w, http.StatusBadRequest, "ce compte a déjà un mot de passe")
		return
	}
	tok, dig, err := auth.Token()
	if err != nil {
		dbErr(w, err)
		return
	}
	email, err := s.store.NewInvite(r.Context(), id, dig)
	if err != nil {
		dbErr(w, err)
		return
	}
	link, sent := s.inviteMail(r.Context(), email, tok)
	out := map[string]any{"mail_sent": sent}
	if !sent {
		out["invite_url"] = link
	}
	writeJSON(w, http.StatusOK, out)
}

// patchUser : PATCH /api/users/{id} {groups: [id]} : remplace les groupes du compte.
func (s *Server) patchUser(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Groups *[]model.ID `json:"groups"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Groups != nil {
		if err := s.store.SetUserGroups(r.Context(), id, *in.Groups); err != nil {
			dbErr(w, err)
			return
		}
	}
	u, err := s.store.GetUser(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if a := actorOf(r); a.user != nil && a.user.ID == id {
		writeErr(w, http.StatusBadRequest, "vous ne pouvez pas supprimer votre propre compte")
		return
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- groupes d'utilisateurs ----------

type userGroupIn struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Access      []model.GroupAccess `json:"access"` // les groupes de domaines que le groupe voit : {group_id, level: read | manage}
}

func (s *Server) listUserGroups(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	list, err := s.store.ListUserGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createUserGroup(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	var in userGroupIn
	if !decodeBody(w, r, &in) {
		return
	}
	id, err := s.store.SaveUserGroup(r.Context(), 0, in.Name, in.Description, in.Access)
	if err != nil {
		dbErr(w, err)
		return
	}
	s.writeUserGroup(w, r, id, http.StatusCreated)
}

// patchUserGroup : les champs absents gardent leur valeur.
func (s *Server) patchUserGroup(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	all, err := s.store.ListUserGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	var cur *model.UserGroup
	for i := range all {
		if all[i].ID == id {
			cur = &all[i]
		}
	}
	if cur == nil {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	in := userGroupIn{Name: cur.Name, Description: cur.Description, Access: cur.Access}
	if !decodeBody(w, r, &in) {
		return
	}
	if _, err := s.store.SaveUserGroup(r.Context(), id, in.Name, in.Description, in.Access); err != nil {
		dbErr(w, err)
		return
	}
	s.writeUserGroup(w, r, id, http.StatusOK)
}

func (s *Server) writeUserGroup(w http.ResponseWriter, r *http.Request, id model.ID, status int) {
	all, err := s.store.ListUserGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	for _, g := range all {
		if g.ID == id {
			writeJSON(w, status, g)
			return
		}
	}
	writeErr(w, http.StatusNotFound, "introuvable")
}

func (s *Server) deleteUserGroup(w http.ResponseWriter, r *http.Request) {
	if !adminOnly(w, r) {
		return
	}
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteUserGroup(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
