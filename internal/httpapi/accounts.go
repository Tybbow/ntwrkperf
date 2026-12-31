package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"monitoring/internal/auth"
	"monitoring/internal/db"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Inscription libre, connexion par Google et Microsoft, et le compte de chacun (mot de passe, suppression).

// ---------- réglages de l'administration ----------

type providerView struct {
	Enabled   bool   `json:"enabled"`
	ClientID  string `json:"client_id"`
	SecretSet bool   `json:"secret_set"` // le secret est enregistré (jamais sa valeur)
}

type accountSettingsView struct {
	SignupOpen    bool         `json:"signup_open"`
	Local         bool         `json:"local"`
	Google        providerView `json:"google"`
	Microsoft     providerView `json:"microsoft"`
	MaxURLs       int          `json:"max_urls"`
	MinInterval   int          `json:"min_interval"`
	InvitesPerDay int          `json:"invites_per_day"`
	Defaults      struct {
		MaxURLs       int `json:"max_urls"`
		MinInterval   int `json:"min_interval"`
		InvitesPerDay int `json:"invites_per_day"`
	} `json:"defaults"`
	MailConfigured bool `json:"mail_configured"` // l'inscription par adresse mail demande l'envoi de mails
}

func (s *Server) accountSettingsView(ctx context.Context) (accountSettingsView, error) {
	a, err := s.store.AccountSettings(ctx)
	v := accountSettingsView{SignupOpen: a.SignupOpen, Local: a.Local, MaxURLs: a.MaxURLs, MinInterval: a.MinInterval, InvitesPerDay: a.InvitesPerDay,
		Google:    providerView{Enabled: a.Google.Enabled, ClientID: a.Google.ClientID, SecretSet: a.Google.Sealed != ""},
		Microsoft: providerView{Enabled: a.Microsoft.Enabled, ClientID: a.Microsoft.ClientID, SecretSet: a.Microsoft.Sealed != ""}}
	v.Defaults.MaxURLs, v.Defaults.MinInterval, v.Defaults.InvitesPerDay = db.DefaultMaxURLs, db.DefaultMinInterval, db.DefaultInvitesPerDay
	v.MailConfigured = s.mailCfg(ctx).Configured() && s.mailCfg(ctx).PublicURL != ""
	return v, err
}

// getAccountSettings : GET /api/settings/accounts (administration).
func (s *Server) getAccountSettings(w http.ResponseWriter, r *http.Request) {
	v, err := s.accountSettingsView(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// putAccountSettings : PUT /api/settings/accounts.
func (s *Server) putAccountSettings(w http.ResponseWriter, r *http.Request) {
	var in db.AccountSettingsInput
	if !decodeBody(w, r, &in) {
		return
	}
	if err := s.store.SaveAccountSettings(r.Context(), in); err != nil {
		dbErr(w, err)
		return
	}
	s.getAccountSettings(w, r)
}

// ---------- inscription par adresse mail ----------

// registerBudget : au plus 60 inscriptions par heure pour tout le site (l'adresse IP est limitée par le serveur web).
func (s *Server) registerBudget() bool {
	s.regMu.Lock()
	defer s.regMu.Unlock()
	cut := time.Now().Add(-time.Hour)
	recent := s.regs[:0]
	for _, t := range s.regs {
		if t.After(cut) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= 60 {
		s.regs = recent
		return false
	}
	s.regs = append(recent, time.Now())
	return true
}

// register : POST /api/auth/register {email} : crée un compte en attente et envoie le lien qui sert à choisir le mot de passe (et qui
// confirme l'adresse). La réponse est la même que l'adresse ait un compte ou non.
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if !s.accountsReady(w) {
		return
	}
	cfg, err := s.store.AccountSettings(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	if !cfg.SignupOpen || !cfg.Local {
		writeErr(w, http.StatusForbidden, "L'inscription par adresse mail est fermée.")
		return
	}
	if mc := s.mailCfg(r.Context()); !mc.Configured() || mc.PublicURL == "" {
		writeErr(w, http.StatusServiceUnavailable, "L'inscription par adresse mail nécessite l'envoi de mails, qui n'est pas configuré sur ce serveur.")
		return
	}
	var in struct {
		Email string `json:"email"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if !s.registerBudget() {
		writeErr(w, http.StatusTooManyRequests, "Trop d'inscriptions en ce moment : réessayez plus tard.")
		return
	}
	tok, dig, err := auth.Token()
	if err != nil {
		dbErr(w, err)
		return
	}
	email, send, err := s.store.ReinviteOrCreate(r.Context(), in.Email, dig)
	if err != nil {
		dbErr(w, err)
		return
	}
	if send {
		s.inviteMail(r.Context(), email, tok)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- le compte de chacun ----------

func (s *Server) accountUser(w http.ResponseWriter, r *http.Request) (*model.User, bool) {
	a := actorOf(r)
	if a.user == nil {
		writeErr(w, http.StatusForbidden, "un compte est nécessaire")
		return nil, false
	}
	return a.user, true
}

// getAccount : GET /api/auth/account : l'adresse, et comment le compte se connecte.
func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	has, err := s.store.HasPassword(r.Context(), u.ID)
	if err == nil {
		var ids []string
		if ids, err = s.store.Identities(r.Context(), u.ID); err == nil {
			var prefs db.AlertPrefs
			if prefs, err = s.store.GetAlertPrefs(r.Context(), u.ID); err == nil {
				writeJSON(w, http.StatusOK, map[string]any{"email": u.Email, "has_password": has, "identities": ids, "admin": u.Admin,
					"prefs": prefs, "mail_configured": s.mailCfg(r.Context()).Configured()})
				return
			}
		}
	}
	dbErr(w, err)
}

// setPreferences : POST /api/auth/preferences {enabled, urls, certs, names, groups, language} : les alertes par mail du compte (lesquelles,
// et la langue des mails). Les champs absents gardent leur valeur.
func (s *Server) setPreferences(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Enabled  *bool   `json:"enabled"`
		URLs     *bool   `json:"urls"`
		Certs    *bool   `json:"certs"`
		Names    *bool   `json:"names"`
		Groups   *bool   `json:"groups"`
		Public   *bool   `json:"public"`
		Language *string `json:"language"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	p, err := s.store.GetAlertPrefs(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	for dst, src := range map[*bool]*bool{&p.Enabled: in.Enabled, &p.URLs: in.URLs, &p.Certs: in.Certs, &p.Names: in.Names, &p.Groups: in.Groups, &p.Public: in.Public} {
		if src != nil {
			*dst = *src
		}
	}
	if in.Language != nil {
		p.Language = *in.Language
	}
	if err := s.store.SetAlertPrefs(r.Context(), u.ID, p); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// changePassword : POST /api/auth/password {current, password} : change le mot de passe (ou en choisit un pour un compte créé par un

// accountSubsView : les abonnements par mail d'un compte, parmi ce qu'il peut voir.
type accountSubsView struct {
	DomainIDs      []model.ID `json:"domain_ids"`
	GroupIDs       []model.ID `json:"group_ids"`
	All            bool       `json:"all"`             // abonné à tous les domaines (réglé par l'administrateur ou par le formulaire d'un domaine)
	MailConfigured bool       `json:"mail_configured"` // sans envoi de mails, aucun abonnement n'envoie rien
}

// visibleIDs : les domaines et les groupes que le compte voit, dans son périmètre.
func (s *Server) visibleIDs(ctx context.Context) (domains, groups []model.ID, err error) {
	ds, err := s.store.DomainNames(ctx, 0)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range ds {
		domains = append(domains, d.ID)
	}
	gs, err := s.store.ListGroups(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, g := range gs {
		groups = append(groups, g.ID)
	}
	return domains, groups, nil
}

// getAccountSubs : GET /api/auth/subscriptions : les domaines et groupes auxquels l'adresse du compte est abonnée.
func (s *Server) getAccountSubs(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	ds, gs, all, _, err := s.store.AccountSubscriptions(r.Context(), u.Email)
	if err != nil {
		dbErr(w, err)
		return
	}
	if ds == nil {
		ds = []model.ID{}
	}
	if gs == nil {
		gs = []model.ID{}
	}
	writeJSON(w, http.StatusOK, accountSubsView{DomainIDs: ds, GroupIDs: gs, All: all, MailConfigured: s.mailCfg(r.Context()).Configured()})
}

// putAccountSubs : PUT /api/auth/subscriptions {domain_ids, group_ids} : remplace les abonnements du compte parmi ce qu'il voit.
// L'adresse d'un compte est vérifiée : pas de mail de confirmation.
func (s *Server) putAccountSubs(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		DomainIDs []model.ID `json:"domain_ids"`
		GroupIDs  []model.ID `json:"group_ids"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	vd, vg, err := s.visibleIDs(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	within := func(ids, visible []model.ID) bool {
		seen := make(map[model.ID]bool, len(visible))
		for _, v := range visible {
			seen[v] = true
		}
		for _, id := range ids {
			if !seen[id] {
				return false
			}
		}
		return true
	}
	if !within(in.DomainIDs, vd) || !within(in.GroupIDs, vg) {
		writeErr(w, http.StatusNotFound, "introuvable")
		return
	}
	prefs, err := s.store.GetAlertPrefs(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	if err := s.store.SetAccountSubscriptions(r.Context(), u.Email, mail.Token(), prefs.Language, in.DomainIDs, in.GroupIDs, vd, vg); err != nil {
		if errors.Is(err, db.ErrSpaceAlerts) {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		dbErr(w, err)
		return
	}
	s.getAccountSubs(w, r)
}

// setProfile : POST /api/auth/profile {display_name} : le pseudo du compte (vide : l'efface). Renvoie le compte à jour.
func (s *Server) setProfile(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		DisplayName string `json:"display_name"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if err := s.store.SetDisplayName(r.Context(), u.ID, in.DisplayName); err != nil {
		dbErr(w, err)
		return
	}
	name, _ := db.NormalizeDisplayName(in.DisplayName)
	u.DisplayName = name
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

// fournisseur). Les autres sessions du compte se ferment.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok || !s.accountsReady(w) {
		return
	}
	var in struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cur, err := s.store.UserHash(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	if cur != "" && !s.hasher.Verify(in.Current, cur) {
		writeErr(w, http.StatusBadRequest, "Le mot de passe actuel est incorrect.")
		return
	}
	if msg := auth.CheckStrength(in.Password); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	hash, err := s.hasher.Hash(in.Password)
	if err == nil {
		err = s.store.SetPassword(r.Context(), u.ID, hash, auth.Digest(r.Header.Get(userTokenHeader)))
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deleteAccount : DELETE /api/auth/account {password | confirm} : supprime le compte, son espace et ses abonnements. Le mot de passe
// est demandé ; un compte sans mot de passe retape son adresse.
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	u, ok := s.accountUser(w, r)
	if !ok {
		return
	}
	var in struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cur, err := s.store.UserHash(r.Context(), u.ID)
	if err != nil {
		dbErr(w, err)
		return
	}
	if cur != "" {
		if s.hasher == nil || !s.hasher.Verify(in.Password, cur) {
			writeErr(w, http.StatusBadRequest, "Le mot de passe est incorrect.")
			return
		}
	} else if strings.ToLower(strings.TrimSpace(in.Confirm)) != u.Email {
		writeErr(w, http.StatusBadRequest, "Retapez votre adresse mail pour confirmer.")
		return
	}
	if err := s.store.DeleteAccount(r.Context(), u.ID); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------- connexion par Google et Microsoft ----------

// Les fournisseurs. Microsoft : comptes personnels (hotmail, outlook, live), dont l'émetteur est fixe. Google : tous les comptes Google.
var oidcIssuers = map[string]string{
	"google":    "https://accounts.google.com",
	"microsoft": "https://login.microsoftonline.com/9188040d-6c67-4c5b-b112-36a304b66dad/v2.0",
}

const microsoftConsumers = "9188040d-6c67-4c5b-b112-36a304b66dad"

type oidcState struct {
	provider, nonce, verifier, redirect, next string
	expires                                   time.Time
}

type oidcRuntime struct {
	mu        sync.Mutex
	states    map[string]oidcState
	providers map[string]*oidc.Provider
	issuers   map[string]string // surcharge des émetteurs (essais)
}

func (s *Server) issuer(name string) string {
	if v, ok := s.oidc.issuers[name]; ok {
		return v
	}
	return oidcIssuers[name]
}

func (s *Server) providerCfg(ctx context.Context, name string) (db.OIDCProvider, error) {
	a, err := s.store.AccountSettings(ctx)
	if err != nil {
		return db.OIDCProvider{}, err
	}
	switch name {
	case "google":
		return a.Google, nil
	case "microsoft":
		return a.Microsoft, nil
	}
	return db.OIDCProvider{}, errors.New("fournisseur inconnu")
}

func (s *Server) oidcProvider(ctx context.Context, name string) (*oidc.Provider, error) {
	s.oidc.mu.Lock()
	p := s.oidc.providers[name]
	s.oidc.mu.Unlock()
	if p != nil {
		return p, nil
	}
	p, err := oidc.NewProvider(ctx, s.issuer(name))
	if err != nil {
		return nil, err
	}
	s.oidc.mu.Lock()
	if s.oidc.providers == nil {
		s.oidc.providers = map[string]*oidc.Provider{}
	}
	s.oidc.providers[name] = p
	s.oidc.mu.Unlock()
	return p, nil
}

func (s *Server) oauthConfig(ctx context.Context, name, redirect string) (*oauth2.Config, *oidc.Provider, error) {
	cfg, err := s.providerCfg(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	if !cfg.Configured() {
		return nil, nil, errors.New("fournisseur non configuré")
	}
	secret, err := s.store.ProviderSecret(ctx, cfg)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.oidcProvider(ctx, name)
	if err != nil {
		return nil, nil, err
	}
	return &oauth2.Config{ClientID: cfg.ClientID, ClientSecret: secret, Endpoint: p.Endpoint(), RedirectURL: redirect,
		Scopes: []string{oidc.ScopeOpenID, "email", "profile"}}, p, nil
}

// oidcStart : POST /api/auth/oidc/start {provider, redirect_uri, next} : l'adresse où envoyer le visiteur chez le fournisseur, et l'état
// qui lie ce départ au retour (le serveur web le garde aussi dans un cookie).
func (s *Server) oidcStart(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider    string `json:"provider"`
		RedirectURI string `json:"redirect_uri"`
		Next        string `json:"next"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cfg, p, err := s.oauthConfig(r.Context(), in.Provider, in.RedirectURI)
	if err != nil || p == nil {
		writeErr(w, http.StatusBadRequest, "Ce fournisseur n'est pas disponible.")
		return
	}
	state, nonce := auth.RandomText(), auth.RandomText()
	verifier := oauth2.GenerateVerifier()
	next := in.Next
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		next = ""
	}
	s.oidc.mu.Lock()
	if s.oidc.states == nil {
		s.oidc.states = map[string]oidcState{}
	}
	now := time.Now()
	for k, v := range s.oidc.states {
		if now.After(v.expires) {
			delete(s.oidc.states, k)
		}
	}
	if len(s.oidc.states) > 2000 {
		s.oidc.mu.Unlock()
		writeErr(w, http.StatusTooManyRequests, "Trop de connexions en cours : réessayez dans un instant.")
		return
	}
	s.oidc.states[state] = oidcState{provider: in.Provider, nonce: nonce, verifier: verifier, redirect: in.RedirectURI, next: next, expires: now.Add(10 * time.Minute)}
	s.oidc.mu.Unlock()
	opts := []oauth2.AuthCodeOption{oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier)}
	if in.Provider == "google" {
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "select_account"))
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": cfg.AuthCodeURL(state, opts...), "state": state})
}

// oidcCallback : POST /api/auth/oidc/callback {state, code} : échange le code, vérifie le jeton d'identité (signature, émetteur,
// destinataire, expiration, nonce), retrouve ou crée le compte et ouvre la session.
func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State string `json:"state"`
		Code  string `json:"code"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	s.oidc.mu.Lock()
	st, found := s.oidc.states[in.State]
	delete(s.oidc.states, in.State) // un état ne sert qu'une fois
	s.oidc.mu.Unlock()
	if !found || time.Now().After(st.expires) || in.Code == "" {
		writeErr(w, http.StatusBadRequest, "connexion expirée : recommencez")
		return
	}
	ctx := r.Context()
	cfg, p, err := s.oauthConfig(ctx, st.provider, st.redirect)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "Ce fournisseur n'est pas disponible.")
		return
	}
	tok, err := cfg.Exchange(ctx, in.Code, oauth2.VerifierOption(st.verifier))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "connexion refusée par le fournisseur")
		return
	}
	raw, _ := tok.Extra("id_token").(string)
	idt, err := p.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(ctx, raw)
	if err != nil || idt.Nonce != st.nonce {
		writeErr(w, http.StatusBadRequest, "identité non vérifiée")
		return
	}
	var c struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		TenantID      string `json:"tid"`
	}
	if err := idt.Claims(&c); err != nil {
		writeErr(w, http.StatusBadRequest, "identité illisible")
		return
	}
	// L'adresse n'engage un compte existant ou nouveau que si le fournisseur la garantit : Google dit email_verified ; chez Microsoft,
	// seule l'adresse d'un compte personnel l'est (on ne se fie jamais à l'adresse d'un compte professionnel : risque connu).
	trusted := c.EmailVerified
	if st.provider == "microsoft" {
		trusted = c.TenantID == microsoftConsumers && c.Email != ""
	}
	set, err := s.store.AccountSettings(ctx)
	if err != nil {
		dbErr(w, err)
		return
	}
	uid, created, err := s.store.SSOLogin(ctx, st.provider, idt.Subject, c.Email, trusted, set.SignupOpen)
	var sso db.ErrSSO
	if errors.As(err, &sso) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": string(sso)})
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	token, dig, err := auth.Token()
	if err == nil {
		err = s.store.OpenSession(ctx, uid, dig)
	}
	var u model.User
	if err == nil {
		u, err = s.store.GetUser(ctx, uid)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "user": u, "created": created, "next": st.next})
}
