package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Alertes par mail : abonnement à un domaine (ou à tous), confirmé par un lien envoyé par mail ; désabonnement par
// le lien présent dans chaque mail. L'application n'a pas de comptes : le jeton des liens tient lieu d'identité.

const (
	reinviteAfter = 10 * time.Minute // pas plus d'un mail de confirmation par adresse dans ce délai
	mailsPerHour  = 30               // mails envoyés par l'API (confirmations, tests) : plafond contre les abus
	testEvery     = 20 * time.Second // mail de test : un à la fois
)

var tokenRe = regexp.MustCompile(`^[0-9a-f]{48}$`)

// mailBudget limite le nombre de mails que l'API envoie à la demande d'un visiteur : sans authentification,
// n'importe qui peut remplir le formulaire.
type mailBudget struct {
	mu       sync.Mutex
	sent     []time.Time
	lastTest time.Time
}

func (b *mailBudget) take(test bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	if test && now.Sub(b.lastTest) < testEvery {
		return errors.New("un mail de test vient de partir : patientez quelques secondes")
	}
	keep := b.sent[:0]
	for _, t := range b.sent {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	b.sent = keep
	if len(b.sent) >= mailsPerHour {
		return errors.New("trop de mails envoyés cette heure-ci : réessayez plus tard")
	}
	b.sent = append(b.sent, now)
	if test {
		b.lastTest = now
	}
	return nil
}

// mailReady : les abonnements ont besoin de l'envoi des mails et de l'adresse publique (liens des mails).
func (s *Server) mailReady(w http.ResponseWriter, r *http.Request) (mail.Config, bool) {
	cfg := s.mailCfg(r.Context())
	if !cfg.Configured() || cfg.PublicURL == "" {
		writeErr(w, http.StatusBadRequest, "les alertes par mail ne sont pas configurées sur ce serveur (réglages d'envoi et adresse de l'interface, dans l'administration)")
		return cfg, false
	}
	return cfg, true
}

func (s *Server) send(ctx context.Context, cfg mail.Config, m mail.Message, test bool) error {
	if err := s.budget.take(test); err != nil {
		return err
	}
	delivery := logging.NewID()
	logging.Trace(ctx, "", "mail.send_started", "Envoi d'un mail", "delivery_id", delivery, "test", test)
	if err := cfg.Send(ctx, m); err != nil {
		logging.Error(ctx, "", "mail.send_failed", "envoi d'un mail", "delivery_id", delivery, "test", test, "err", err)
		if test { // l'administrateur règle l'envoi : il lui faut la vraie raison (identifiants refusés, port fermé…)
			return err
		}
		return errors.New("le mail n'a pas pu partir, réessayez plus tard")
	}
	// Accepté par le serveur d'envoi : la suite (remise, filtre anti-spam du destinataire) ne dépend plus de nous.
	logging.Info(ctx, "", "mail.accepted", "mail accepté par le serveur d'envoi", "delivery_id", delivery, "port", cfg.Port, "test", test)
	return nil
}

// maySubscribe : l'auteur de la demande peut-il abonner cette adresse à cette cible ? Une alerte donne des noms, des adresses et des
// causes de panne : il faut voir la cible, et une cible qui n'est pas publique ne se suit qu'avec l'adresse de son propre compte. Un
// administrateur abonne qui il veut (voir db.GrantSubscription). Écrit la réponse d'erreur sinon.
func (s *Server) maySubscribe(w http.ResponseWriter, r *http.Request, email string, t db.SubscriptionTarget) bool {
	ctx, a := r.Context(), actorOf(r)
	if a.admin() {
		// Il abonne qui il veut à ce qu'il voit. Le nom d'un domaine privé d'un espace partirait sinon dans le mail.
		if t.DomainID != 0 && !a.perimeter.Read[t.DomainID] {
			writeErr(w, http.StatusNotFound, "introuvable")
			return false
		}
		return true
	}
	refuse := func(status int, msg string) bool {
		attrs := []any{"http_status", status, "reason", "not_authorized"}
		switch {
		case t.GroupID != 0:
			attrs = append(attrs, "group_id", t.GroupID)
		case t.DomainID != 0:
			attrs = append(attrs, "domain_id", t.DomainID)
		}
		if a.user != nil {
			logging.Info(ctx, "", "subscription.refused", "abonnement refusé", append(attrs, "account_id", a.user.ID)...)
		} else { // sans compte, n'importe qui répète la demande : elle ne remplit pas le journal
			logging.Debug(ctx, "", "subscription.refused", "abonnement refusé", attrs...)
		}
		writeErr(w, status, msg)
		return false
	}
	open := !s.privateMode(ctx)
	switch {
	case t.All && !open:
		return refuse(http.StatusForbidden, "en mode Privé, seul un administrateur abonne une adresse à tous les domaines")
	case t.All:
		return true
	case t.GroupID > 0:
		if !a.perimeter.GroupsAll && !a.perimeter.Groups[t.GroupID] {
			return refuse(http.StatusNotFound, "introuvable")
		}
	default:
		if !a.perimeter.Read[t.DomainID] {
			return refuse(http.StatusNotFound, "introuvable") // on ne dit pas qu'il existe
		}
		if open {
			var err error
			if open, err = s.store.DomainOpen(ctx, t.DomainID); err != nil {
				dbErr(w, err)
				return false
			}
		}
	}
	if !open && (a.user == nil || a.user.Email != email) {
		return refuse(http.StatusForbidden, "ces alertes ne sont pas publiques : vous ne pouvez y abonner que l'adresse de votre compte")
	}
	return true
}

// subscribe : POST /api/subscriptions {email, domain_id}, {email, group_id} ou {email, all: true}.
func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string   `json:"email"`
		DomainID model.ID `json:"domain_id"`
		GroupID  model.ID `json:"group_id"`
		All      bool     `json:"all"`
		Language string   `json:"language"` // la langue de la page où l'on s'abonne : celle des mails
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cfg, ok := s.mailReady(w, r)
	if !ok {
		return
	}
	email, err := mail.NormalizeAddress(in.Email)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !in.All && in.DomainID <= 0 && in.GroupID <= 0 {
		writeErr(w, http.StatusBadRequest, "domain_id, group_id ou all requis")
		return
	}
	target := db.SubscriptionTarget{All: in.All}
	switch {
	case in.All:
	case in.GroupID > 0:
		target.GroupID = in.GroupID
	default:
		target.DomainID = in.DomainID
	}
	if !s.maySubscribe(w, r, email, target) {
		return
	}
	if target.DomainID != 0 { // après les droits : un domaine invisible reste « introuvable »
		space, err := s.store.DomainSpace(r.Context(), target.DomainID)
		if err != nil {
			dbErr(w, err)
			return
		}
		if space != 0 {
			writeErr(w, http.StatusConflict, db.ErrSpaceAlerts.Error())
			return
		}
	}
	var res db.Subscription
	if target.GroupID > 0 {
		res, err = s.store.SubscribeGroup(r.Context(), email, target.GroupID, mail.Token())
	} else {
		res, err = s.store.Subscribe(r.Context(), email, target.DomainID, target.All, mail.Token())
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	if actorOf(r).admin() {
		resumed, err := s.store.GrantSubscription(r.Context(), res.Subscriber, target)
		if err != nil {
			dbErr(w, err)
			return
		}
		res.Added = res.Added || resumed
	}
	if lang := i18n.Normalize(in.Language); lang != "" {
		_ = s.store.DefaultSubscriberLanguage(r.Context(), res.Subscriber.ID, lang)
	}
	// La langue des mails : celle de l'abonné (choisie quand il s'est abonné), sinon celle de la page, sinon celle du site.
	lang := i18n.Pick(res.Subscriber.Language, i18n.Pick(in.Language, cfg.Lang))
	// what : de quoi l'on parle (« example.com », « le groupe « Production » »), of : le même, précédé de « de ».
	sub, what, of := res.Subscriber, res.Domain, i18n.T(lang, "subs.of.domain", res.Domain)
	switch {
	case in.All:
		what, of = i18n.T(lang, "subs.what.all"), i18n.T(lang, "subs.of.all")
	case in.GroupID > 0:
		what, of = i18n.T(lang, "subs.what.group", res.Domain), i18n.T(lang, "subs.of.group", res.Domain)
	}
	link := cfg.Link("/abonnement?jeton=" + sub.Token)

	switch {
	case !sub.Confirmed:
		// Adresse pas encore confirmée : un mail de confirmation, pas plus d'un toutes les 10 minutes.
		if !res.Created && time.Since(res.InvitedAt) < reinviteAfter {
			writeJSON(w, http.StatusOK, map[string]string{"status": "pending_recent", "email": email})
			return
		}
		body := i18n.T(lang, "subs.confirm.body", of, link)
		if err := s.send(r.Context(), cfg, mail.Message{To: email, Subject: i18n.T(lang, "subs.confirm.subject", what), Body: body}, false); err != nil {
			writeErr(w, http.StatusBadGateway, err.Error())
			return
		}
		_ = s.store.MarkInvited(r.Context(), sub.ID)
		writeJSON(w, http.StatusOK, map[string]string{"status": "pending", "email": email})
	case !res.Added:
		writeJSON(w, http.StatusOK, map[string]string{"status": "already", "email": email})
	default:
		// Adresse déjà confirmée : l'abonnement est actif tout de suite ; un mail le signale (avec de quoi l'annuler).
		body := i18n.T(lang, "subs.on.body", when(lang, in.GroupID > 0 && !in.All, in.All, what), link)
		_ = s.send(r.Context(), cfg, mail.Message{To: email, Subject: i18n.T(lang, "subs.on.subject", what), Body: body, Unsubscribe: link}, false)
		writeJSON(w, http.StatusOK, map[string]string{"status": "subscribed", "email": email})
	}
}

// when : la phrase qui annonce ce qui déclenche un mail.
func when(lang string, group, all bool, what string) string {
	switch {
	case group:
		return i18n.T(lang, "subs.when.group", what)
	case all:
		return i18n.T(lang, "subs.when.all")
	}
	return i18n.T(lang, "subs.when.domain", what)
}

// tokenOK vérifie la forme d'un jeton ; 404 sinon (même réponse qu'un jeton inconnu).
func tokenOK(w http.ResponseWriter, token string) bool {
	if !tokenRe.MatchString(token) {
		writeErr(w, http.StatusNotFound, "introuvable")
		return false
	}
	return true
}

// getSubscription : GET /api/subscription?token=… : l'adresse et ses domaines, pour la page des liens des mails.
func (s *Server) getSubscription(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if !tokenOK(w, token) {
		return
	}
	sub, err := s.store.SubscriberByToken(r.Context(), token)
	if err != nil {
		dbErr(w, err)
		return
	}
	s.writeOwnSubscription(w, r, sub)
}

// writeOwnSubscription : l'abonné tel qu'il se voit lui-même par le lien de ses mails, sans le nom de ce qu'il n'a plus le droit de
// suivre.
func (s *Server) writeOwnSubscription(w http.ResponseWriter, r *http.Request, sub model.Subscriber) {
	rights, err := s.store.SubscriberRights(r.Context(), sub.Email)
	if err != nil {
		dbErr(w, err)
		return
	}
	own := rights.Visible(sub)
	own.Authorized = false // la décision d'un administrateur ne regarde que l'administration
	writeJSON(w, http.StatusOK, own)
}

// confirmSubscription : POST /api/subscription/confirm {token}.
func (s *Server) confirmSubscription(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decodeBody(w, r, &in) || !tokenOK(w, in.Token) {
		return
	}
	if err := s.store.ConfirmSubscriber(r.Context(), in.Token); err != nil {
		dbErr(w, err)
		return
	}
	s.getSubscriptionByToken(w, r, in.Token)
}

// setSubscriptionLanguage : POST /api/subscription/language {token, language} : l'abonné choisit la langue de ses mails.
func (s *Server) setSubscriptionLanguage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Language string `json:"language"`
	}
	if !decodeBody(w, r, &in) || !tokenOK(w, in.Token) {
		return
	}
	if !i18n.Valid(in.Language) {
		writeErr(w, http.StatusBadRequest, "language : l'une de "+strings.Join(i18n.Langs(), ", "))
		return
	}
	if err := s.store.SetSubscriberLanguage(r.Context(), in.Token, in.Language); err != nil {
		dbErr(w, err)
		return
	}
	s.getSubscriptionByToken(w, r, in.Token)
}

// unsubscribe : POST /api/subscription/unsubscribe {token, domain_id ou group_id} ; sans eux, tout est arrêté.
func (s *Server) unsubscribe(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string   `json:"token"`
		DomainID model.ID `json:"domain_id"`
		GroupID  model.ID `json:"group_id"`
	}
	if !decodeBody(w, r, &in) || !tokenOK(w, in.Token) {
		return
	}
	var err error
	if in.GroupID > 0 {
		err = s.store.UnsubscribeGroup(r.Context(), in.Token, in.GroupID)
	} else {
		err = s.store.Unsubscribe(r.Context(), in.Token, in.DomainID)
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	s.getSubscriptionByToken(w, r, in.Token)
}

// getSubscriptionByToken renvoie l'abonné, ou {"gone": true} s'il n'existe plus (plus rien de suivi).
func (s *Server) getSubscriptionByToken(w http.ResponseWriter, r *http.Request, token string) {
	sub, err := s.store.SubscriberByToken(r.Context(), token)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]bool{"gone": true})
		return
	}
	if err != nil {
		dbErr(w, err)
		return
	}
	s.writeOwnSubscription(w, r, sub)
}

// withoutHidden retire d'un abonné les domaines que l'auteur de la requête ne voit pas, et les compte.
func withoutHidden(ctx context.Context, sub model.Subscriber) model.Subscriber {
	if p, ok := db.PerimeterFrom(ctx); ok {
		sub.Domains = slices.DeleteFunc(slices.Clone(sub.Domains), func(d model.DomainRef) bool {
			if !p.Read[d.ID] {
				sub.HiddenDomains++
				return true
			}
			return false
		})
	}
	return sub
}

// listSubscribers : GET /api/subscribers : toutes les adresses, avec l'état de chaque abonnement d'après les droits du moment.
// ?id= : cet abonné seul, avec les noms des domaines qui lui viennent des groupes.
func (s *Server) listSubscribers(w http.ResponseWriter, r *http.Request) {
	only, ok := queryID(w, r, "id")
	if !ok {
		return
	}
	list, err := s.store.SubscribersWithCoverage(r.Context(), only)
	if err != nil {
		dbErr(w, err)
		return
	}
	for i := range list {
		list[i] = withoutHidden(r.Context(), list[i])
	}
	writeJSON(w, http.StatusOK, list)
}

// patchSubscriber : PATCH /api/subscribers/{id} {authorized} : autorise les abonnements suspendus d'une adresse, ou retire les
// autorisations qu'elle a reçues. Aucun abonnement n'est supprimé.
func (s *Server) patchSubscriber(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Authorized *bool `json:"authorized"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Authorized == nil {
		writeErr(w, http.StatusBadRequest, "authorized requis (true ou false)")
		return
	}
	sub, n, err := s.store.AuthorizeSubscriber(r.Context(), id, *in.Authorized)
	if err != nil {
		dbErr(w, err)
		return
	}
	event, msg := "subscription.authorized", "abonnements autorisés par un administrateur"
	if !*in.Authorized {
		event, msg = "subscription.authorization_removed", "autorisation d'abonnement retirée par un administrateur"
	}
	logging.Info(r.Context(), "", event, msg, "subscriber_id", id, "count", n)
	writeJSON(w, http.StatusOK, withoutHidden(r.Context(), sub))
}

func (s *Server) deleteSubscriber(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteSubscriber(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
