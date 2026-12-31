package db

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"

	"monitoring/internal/mail"
	"monitoring/internal/secrets"
)

// Envoi des mails : réglages choisis dans l'administration, rangés dans app_settings (clé « mail »). Le mot de passe est
// chiffré avec SECRETS_KEY, comme les identifiants et les connecteurs. Tant que rien n'est enregistré, aucun mail ne
// part. Une adresse publique laissée vide reprend PUBLIC_URL.

const (
	settingMail = "mail"
	// settingMailImported : l'import unique des anciennes variables SMTP_* a eu lieu (ou n'avait rien à faire). Sans
	// cette marque, « Effacer les réglages » serait annulé au redémarrage suivant par un .env encore rempli.
	settingMailImported = "mail_env_imported"
)

// MailInput : les réglages d'envoi saisis dans l'administration.
type MailInput struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user"`
	Password  string `json:"password,omitempty"` // jamais renvoyé
	From      string `json:"from"`
	PublicURL string `json:"public_url"`
	Timezone  string `json:"timezone"`
}

// mailRecord : ce qui est écrit en base (mot de passe chiffré, en base64).
type mailRecord struct {
	MailInput
	Sealed string `json:"password_sealed,omitempty"`
}

// MailConfig renvoie les réglages d'envoi en vigueur : ceux de l'administration s'ils existent, sinon env (adresse
// publique seule, aucun serveur). fromDB dit d'où ils viennent. Une erreur (base illisible, mot de passe chiffré avec
// une autre clé) est renvoyée telle quelle.
func (s *Store) MailConfig(ctx context.Context, env mail.Config) (cfg mail.Config, fromDB bool, err error) {
	cfg, fromDB, err = s.mailConfig(ctx, env)
	if lang, lerr := s.Language(ctx); lerr == nil {
		cfg.Lang = lang // la langue des textes que le serveur écrit (alertes, mails de test)
	}
	return cfg, fromDB, err
}

func (s *Store) mailConfig(ctx context.Context, env mail.Config) (cfg mail.Config, fromDB bool, err error) {
	raw, found, err := s.Setting(ctx, settingMail)
	if err != nil || !found {
		return env, false, err
	}
	var rec mailRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return env, true, err
	}
	in := rec.MailInput
	if rec.Sealed != "" {
		sealed, err := base64.StdEncoding.DecodeString(rec.Sealed)
		if err != nil {
			return env, true, err
		}
		plain, err := s.Secrets.Open(sealed)
		if err != nil {
			return env, true, err
		}
		in.Password = string(plain)
	}
	if in.PublicURL == "" {
		in.PublicURL = env.PublicURL
	}
	cfg, err = mail.New(mail.Input(in))
	return cfg, true, err
}

// KeepMailPassword complète des réglages saisis sans mot de passe avec celui qui est en vigueur, seulement s'ils désignent le même
// compte d'envoi (mail.SameAccount). Sinon les réglages sont refusés : un mot de passe n'est jamais présenté à un autre serveur que le
// sien. Sans serveur, rien n'est repris.
func (s *Store) KeepMailPassword(ctx context.Context, env mail.Config, in *MailInput) error {
	if in.Password != "" || strings.TrimSpace(in.User) == "" || strings.TrimSpace(in.Host) == "" {
		return nil
	}
	cfg, err := mail.New(mail.Input(*in))
	if err != nil {
		return invalid(err.Error())
	}
	cur, found, err := s.MailConfig(ctx, env)
	switch {
	case err != nil && found:
		return invalid("Le mot de passe enregistré est illisible. Saisissez-le de nouveau.")
	case err != nil:
		return err
	}
	kept, ok := secrets.Keep(in.Password, cur.Password, cfg.SameAccount(cur))
	if !ok {
		return invalid("Le mot de passe enregistré appartient à un autre serveur, un autre port ou un autre identifiant. Saisissez celui de cette configuration.")
	}
	in.Password = kept
	return nil
}

// ImportLegacyMail copie une seule fois les anciennes variables SMTP_* (legacy, ok) dans les réglages de
// l'administration, si rien n'y est encore enregistré. imported dit si une copie a eu lieu. La marque posée ensuite
// empêche toute nouvelle copie, même si les réglages sont effacés plus tard.
func (s *Store) ImportLegacyMail(ctx context.Context, legacy mail.Input, ok bool) (imported bool, err error) {
	_, done, err := s.Setting(ctx, settingMailImported)
	if err != nil || done {
		return false, err
	}
	if ok {
		_, saved, err := s.Setting(ctx, settingMail)
		if err != nil {
			return false, err
		}
		if !saved {
			if err := s.SaveMail(ctx, MailInput(legacy)); err != nil {
				return false, err // sans marque : un .env corrigé sera de nouveau proposé au démarrage suivant
			}
			imported = true
		}
	}
	return imported, s.SetSetting(ctx, settingMailImported, "1")
}

// SaveMail enregistre les réglages d'envoi. Le mot de passe est donné en clair ici et chiffré avant l'écriture.
func (s *Store) SaveMail(ctx context.Context, in MailInput) error {
	in.Host, in.User = strings.TrimSpace(in.Host), strings.TrimSpace(in.User)
	in.From, in.PublicURL = strings.TrimSpace(in.From), strings.TrimSpace(in.PublicURL)
	in.Timezone = strings.TrimSpace(in.Timezone)
	if strings.ContainsAny(in.Host, " /:") {
		return invalid("serveur SMTP : le nom seul, sans « : », sans « / » (le port se règle à part)")
	}
	if in.Timezone != "" {
		if _, err := time.LoadLocation(in.Timezone); err != nil {
			return invalid("fuseau horaire inconnu (exemple : Europe/Paris)")
		}
	}
	if in.User == "" { // sans identifiant, pas d'authentification : un mot de passe n'aurait aucun sens
		in.Password = ""
	}
	cfg, err := mail.New(mail.Input(in))
	if err != nil {
		return invalid(err.Error())
	}
	if in.Host != "" && cfg.From == "" {
		return invalid("expéditeur requis (ou un identifiant qui est une adresse)")
	}
	rec := mailRecord{MailInput: in}
	rec.Password = ""
	if in.Password != "" {
		b, err := s.Secrets.Seal([]byte(in.Password))
		if err != nil {
			return invalid(err.Error())
		}
		rec.Sealed = base64.StdEncoding.EncodeToString(b)
	}
	raw, _ := json.Marshal(rec)
	return s.SetSetting(ctx, settingMail, string(raw))
}

// ResetMail retire les réglages de l'administration : aucun mail ne part ensuite.
func (s *Store) ResetMail(ctx context.Context) error { return s.DeleteSetting(ctx, settingMail) }
