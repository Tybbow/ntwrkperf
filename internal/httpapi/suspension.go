package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"monitoring/internal/i18n"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

const spaceSuspendedError = "Cet espace est suspendu par l’administration : ses URL ne sont pas mesurées."

// spaceSuspension : PUT /api/admin/spaces/{id}/suspension {"suspended": true|false}. Réservé à l'administration (voir actor.go).
// Les membres de l'espace sont prévenus par e-mail quand l'envoi est réglé.
func (s *Server) spaceSuspension(w http.ResponseWriter, r *http.Request) {
	space, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Suspended *bool `json:"suspended"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Suspended == nil {
		writeErr(w, http.StatusBadRequest, "suspended est obligatoire")
		return
	}
	by, account := "", model.ID(0)
	if a := actorOf(r); a.user != nil {
		by, account = a.user.Email, a.user.ID
	}
	at, changed, err := s.store.SetSpaceSuspension(r.Context(), space, *in.Suspended, by)
	if err != nil {
		dbErr(w, err)
		return
	}
	out := struct {
		SuspendedAt *time.Time `json:"suspended_at"`
		Notified    int        `json:"notified"`
		Failed      int        `json:"failed"`
	}{SuspendedAt: at}
	if changed {
		event, msg := "space.resumed", "espace réactivé par l'administration"
		if *in.Suspended {
			event, msg = "space.suspended", "espace suspendu par l'administration"
		}
		// account_id 0 : la clé de l'installation (espace d'administration ou script), sans identité connue.
		slog.Info(msg, "event", event, "space_id", space, "account_id", account)
		out.Notified, out.Failed = s.mailSuspension(context.WithoutCancel(r.Context()), space, *in.Suspended)
	}
	writeJSON(w, http.StatusOK, out)
}

// mailSuspension prévient les membres actifs d'un espace de sa suspension ou de sa réactivation, chacun dans sa langue.
func (s *Server) mailSuspension(ctx context.Context, space model.ID, suspended bool) (sent, failed int) {
	cfg := s.mailCfg(ctx)
	if !cfg.Configured() {
		return 0, 0
	}
	owner, err := s.store.SpaceOwner(ctx, space)
	if err != nil {
		slog.Error("mail de suspension", "event", "mail.suspension_failed", "space_id", space, "err", err)
		return 0, 0
	}
	to, err := s.store.SpaceRecipients(ctx, space)
	if err != nil {
		slog.Error("mail de suspension", "event", "mail.suspension_failed", "space_id", space, "err", err)
		return 0, 0
	}
	key := "space.resumed."
	if suspended {
		key = "space.suspended."
	}
	base := strings.TrimRight(cfg.PublicURL, "/")
	for _, m := range to {
		lang := i18n.Pick(m.Language, cfg.Lang)
		body := i18n.T(lang, key+"body", owner)
		if base != "" {
			body += "\n" + base + "/" + lang + "/mes-urls\n"
		}
		if err := s.send(ctx, cfg, mail.Message{To: m.Email, Subject: i18n.T(lang, key+"subject"), Body: body}, false); err != nil {
			slog.Error("mail de suspension", "event", "mail.suspension_failed", "space_id", space, "err", err)
			failed++
			continue
		}
		sent++
	}
	return sent, failed
}
