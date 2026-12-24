package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/mail"
)

// Réglages d'envoi des mails : choisis ici (mot de passe chiffré en base avec SECRETS_KEY). Sans eux, aucun mail ne part.
// Le mot de passe n'est jamais renvoyé.

// mailCfg : les réglages d'envoi en vigueur. Si la lecture échoue (base, mot de passe chiffré avec une autre clé),
// l'envoi est désactivé plutôt que de repartir avec d'autres réglages sans le dire.
func (s *Server) mailCfg(ctx context.Context) mail.Config {
	cfg, _, err := s.store.MailConfig(ctx, s.mailEnv)
	if err != nil {
		slog.Error("réglages d'envoi des mails", "event", "config.mail_failed", "err", err)
		return mail.Config{Location: time.UTC}
	}
	return cfg
}

// mailSettings : GET /api/settings/mail.
func (s *Server) mailSettings(w http.ResponseWriter, r *http.Request) {
	cfg, fromDB, err := s.store.MailConfig(r.Context(), s.mailEnv)
	out := map[string]any{"secrets_key": s.store.Secrets != nil}
	if err != nil {
		slog.Error("réglages d'envoi des mails", "event", "config.mail_failed", "err", err)
		out["error"] = "Les réglages enregistrés sont illisibles (le mot de passe a été chiffré avec une autre SECRETS_KEY ?). Enregistrez-les de nouveau."
		cfg, fromDB = mail.Config{Location: time.UTC}, true
	}
	source := "env"
	if fromDB {
		source = "database"
	}
	out["configured"], out["source"] = cfg.Configured(), source
	out["host"], out["port"], out["user"] = cfg.Host, cfg.Port, cfg.User
	out["password_set"] = cfg.Password != ""
	out["from"] = cfg.Sender()
	out["public_url"], out["timezone"] = cfg.PublicURL, cfg.Location.String()
	writeJSON(w, http.StatusOK, out)
}

// keepPassword : un mot de passe laissé vide reste celui des réglages enregistrés.
func (s *Server) keepPassword(ctx context.Context, in *db.MailInput) {
	if in.Password == "" && strings.TrimSpace(in.User) != "" {
		in.Password = s.mailCfg(ctx).Password
	}
}

// putMail : PUT /api/settings/mail.
func (s *Server) putMail(w http.ResponseWriter, r *http.Request) {
	var in db.MailInput
	if !decodeBody(w, r, &in) {
		return
	}
	s.keepPassword(r.Context(), &in)
	if err := s.store.SaveMail(r.Context(), in); err != nil {
		dbErr(w, err)
		return
	}
	s.mailSettings(w, r)
}

// deleteMail : DELETE /api/settings/mail : efface les réglages enregistrés (plus aucun mail ne part).
func (s *Server) deleteMail(w http.ResponseWriter, r *http.Request) {
	if err := s.store.ResetMail(r.Context()); err != nil {
		dbErr(w, err)
		return
	}
	s.mailSettings(w, r)
}

// testMail : POST /api/settings/mail/test {to, config?}. Avec config, essaie les réglages du formulaire sans les
// enregistrer.
func (s *Server) testMail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		To     string        `json:"to"`
		Config *db.MailInput `json:"config"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	cfg := s.mailCfg(r.Context())
	lang := cfg.Lang // la langue du site, même quand on essaie les réglages d'un formulaire
	if in.Config != nil {
		s.keepPassword(r.Context(), in.Config)
		var err error
		if cfg, err = mail.New(mail.Input(*in.Config)); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		cfg.Lang = lang
	}
	if !cfg.Configured() {
		writeErr(w, http.StatusBadRequest, "l'envoi des mails n'est pas configuré : renseignez le serveur et l'expéditeur")
		return
	}
	to, err := mail.NormalizeAddress(in.To)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	body := i18n.T(lang, "test.mail.body", cfg.Host, cfg.Port, cfg.From, testStamp(lang, time.Now().In(cfg.Location)))
	if err := s.send(r.Context(), cfg, mail.Message{To: to, Subject: i18n.T(lang, "test.mail.subject"), Body: body}, true); err != nil {
		status := http.StatusBadGateway
		if strings.HasPrefix(err.Error(), "un mail de test") || strings.HasPrefix(err.Error(), "trop de mails") {
			status = http.StatusBadRequest
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent", "to": to})
}

// testStamp : la date et l'heure du mail de test, dans l'ordre de la langue.
func testStamp(lang string, t time.Time) string {
	switch i18n.Normalize(lang) {
	case "en":
		return t.Format("2006-01-02 15:04:05")
	case "de":
		return t.Format("02.01.2006 15:04:05")
	}
	return t.Format("02/01/2006 15:04:05")
}
