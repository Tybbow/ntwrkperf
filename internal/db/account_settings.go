package db

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"monitoring/internal/model"
)

// Réglages des comptes : inscription libre, connexion par Google et Microsoft, limites des espaces. Enregistrés dans l'administration
// (Paramètres > Système > Inscription). Les secrets des fournisseurs sont chiffrés avec SECRETS_KEY et ne ressortent jamais.

const settingAccounts = "accounts"

// OIDCProvider : un fournisseur de connexion.
type OIDCProvider struct {
	Enabled  bool   `json:"enabled"`
	ClientID string `json:"client_id"`
	Sealed   string `json:"secret_sealed,omitempty"` // le secret du client, chiffré (jamais renvoyé)
}

// Configured : le fournisseur est activé et complet.
func (p OIDCProvider) Configured() bool { return p.Enabled && p.ClientID != "" && p.Sealed != "" }

// AccountSettings : ce que règle l'administrateur. Valeurs par défaut : rien d'ouvert, limites prudentes.
type AccountSettings struct {
	SignupOpen    bool         `json:"signup_open"` // n'importe qui peut créer un compte
	Local         bool         `json:"local"`       // par son adresse mail (lien de confirmation)
	Google        OIDCProvider `json:"google"`
	Microsoft     OIDCProvider `json:"microsoft"`
	MaxURLs       int          `json:"max_urls"`        // URL par espace
	MinInterval   int          `json:"min_interval"`    // secondes entre deux mesures d'une URL d'espace
	InvitesPerDay int          `json:"invites_per_day"` // invitations par espace et par jour
}

// Valeurs d'origine des limites.
const (
	DefaultMaxURLs       = 10
	DefaultMinInterval   = 60
	DefaultInvitesPerDay = 20
)

func withDefaults(a AccountSettings) AccountSettings {
	if a.MaxURLs <= 0 {
		a.MaxURLs = DefaultMaxURLs
	}
	if a.MinInterval <= 0 {
		a.MinInterval = DefaultMinInterval
	}
	if a.InvitesPerDay <= 0 {
		a.InvitesPerDay = DefaultInvitesPerDay
	}
	return a
}

// AccountSettings lit les réglages (valeurs d'origine si rien n'est enregistré).
func (s *Store) AccountSettings(ctx context.Context) (AccountSettings, error) {
	raw, _, err := s.Setting(ctx, settingAccounts)
	if err != nil {
		return withDefaults(AccountSettings{Local: true}), err
	}
	return readAccounts(raw)
}

// readAccounts : les réglages tels qu'ils sont enregistrés. "" : rien ne l'est.
func readAccounts(raw string) (AccountSettings, error) {
	a := AccountSettings{Local: true}
	if raw == "" {
		return withDefaults(a), nil
	}
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return withDefaults(AccountSettings{Local: true}), err
	}
	return withDefaults(a), nil
}

// AccountSettingsInput : les réglages tels que l'administrateur les envoie. Un secret vide garde l'ancien.
type AccountSettingsInput struct {
	SignupOpen    bool   `json:"signup_open"`
	Local         bool   `json:"local"`
	Google        OIDCIn `json:"google"`
	Microsoft     OIDCIn `json:"microsoft"`
	MaxURLs       int    `json:"max_urls"`
	MinInterval   int    `json:"min_interval"`
	InvitesPerDay int    `json:"invites_per_day"`
}

// OIDCIn : un fournisseur dans une saisie.
type OIDCIn struct {
	Enabled  bool   `json:"enabled"`
	ClientID string `json:"client_id"`
	Secret   string `json:"secret"`
}

// SaveAccountSettings valide et enregistre les réglages.
func (s *Store) SaveAccountSettings(ctx context.Context, in AccountSettingsInput) error {
	if in.MaxURLs < 1 || in.MaxURLs > 1000 {
		return invalid("Le plafond d'URL va de 1 à 1000.")
	}
	if in.MinInterval < 5 || in.MinInterval > 86400 {
		return invalid("La fréquence minimale va de 5 à 86 400 secondes.")
	}
	if in.InvitesPerDay < 0 || in.InvitesPerDay > 1000 {
		return invalid("Le plafond d'invitations va de 0 à 1000 par jour.")
	}
	cur, err := s.AccountSettings(ctx)
	if err != nil {
		return err
	}
	merge := func(old OIDCProvider, in OIDCIn, name string) (OIDCProvider, error) {
		out := OIDCProvider{Enabled: in.Enabled, ClientID: strings.TrimSpace(in.ClientID), Sealed: old.Sealed}
		if len(out.ClientID) > 300 || len(in.Secret) > 600 {
			return out, invalid(name + " : identifiant ou secret trop long.")
		}
		if in.Secret != "" {
			if s.Secrets == nil {
				return out, invalid("SECRETS_KEY n'est pas définie dans le fichier .env : les secrets ne peuvent pas être enregistrés.")
			}
			sealed, err := s.Secrets.Seal([]byte(in.Secret))
			if err != nil {
				return out, err
			}
			out.Sealed = encodeSealed(sealed)
		}
		if out.Enabled && (out.ClientID == "" || out.Sealed == "") {
			return out, invalid(name + " : l'identifiant et le secret du client sont nécessaires pour l'activer.")
		}
		return out, nil
	}
	next := AccountSettings{SignupOpen: in.SignupOpen, Local: in.Local, MaxURLs: in.MaxURLs, MinInterval: in.MinInterval, InvitesPerDay: in.InvitesPerDay}
	if next.Google, err = merge(cur.Google, in.Google, "Google"); err != nil {
		return err
	}
	if next.Microsoft, err = merge(cur.Microsoft, in.Microsoft, "Microsoft"); err != nil {
		return err
	}
	b, _ := json.Marshal(next)
	return s.SetSetting(ctx, settingAccounts, string(b))
}

// ProviderSecret : le secret en clair d'un fournisseur (« google » ou « microsoft »), pour l'échange du code.
func (s *Store) ProviderSecret(ctx context.Context, p OIDCProvider) (string, error) {
	if s.Secrets == nil {
		return "", invalid("SECRETS_KEY n'est pas définie.")
	}
	sealed, err := decodeSealed(p.Sealed)
	if err != nil {
		return "", err
	}
	plain, err := s.Secrets.Open(sealed)
	return string(plain), err
}

// ---- comptes créés ou liés par un fournisseur ----

// ErrSSO : une connexion par fournisseur refusée, avec une raison que l'on peut montrer (closed, exists, unverified).
type ErrSSO string

func (e ErrSSO) Error() string { return string(e) }

// SSOLogin retrouve le compte d'une identité de fournisseur, le lie à un compte de même adresse (seulement si le fournisseur garantit
// l'adresse : trusted), ou en crée un (seulement si l'inscription est ouverte : signup). Rend l'identifiant du compte.
func (s *Store) SSOLogin(ctx context.Context, provider, subject, email string, trusted, signup bool) (uid model.ID, created bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT user_id FROM user_identities WHERE provider = $1 AND subject = $2`, provider, subject).Scan(&uid)
	if err == nil {
		return uid, false, nil
	}
	if !isNoRows(err) {
		return 0, false, err
	}
	email = NormEmail(email)
	if email == "" || !trusted {
		return 0, false, ErrSSO("unverified")
	}
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&uid)
	switch {
	case err == nil: // un compte existe pour cette adresse : le fournisseur la garantit, on le lie
	case isNoRows(err):
		if !signup {
			return 0, false, ErrSSO("closed")
		}
		if err = s.DB.QueryRowContext(ctx, `INSERT INTO users(email) VALUES ($1) RETURNING id`, email).Scan(&uid); err != nil {
			return 0, false, err
		}
		created = true
	default:
		return 0, false, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO user_identities(provider, subject, user_id, email) VALUES ($1, $2, $3, $4)
		ON CONFLICT (provider, subject) DO NOTHING`, provider, subject, uid, email)
	return uid, created, err
}

// Identities : les fournisseurs liés à un compte.
func (s *Store) Identities(ctx context.Context, uid model.ID) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT provider FROM user_identities WHERE user_id = $1 ORDER BY provider`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// HasPassword : le compte a-t-il un mot de passe (un compte créé par un fournisseur peut n'en avoir aucun) ?
func (s *Store) HasPassword(ctx context.Context, uid model.ID) (bool, error) {
	var has bool
	err := s.DB.QueryRowContext(ctx, `SELECT password_hash IS NOT NULL FROM users WHERE id = $1`, uid).Scan(&has)
	return has, err
}

// UserHash : l'empreinte du mot de passe d'un compte ("" s'il n'en a pas).
func (s *Store) UserHash(ctx context.Context, uid model.ID) (string, error) {
	var h *string
	err := s.DB.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE id = $1`, uid).Scan(&h)
	if h == nil {
		return "", err
	}
	return *h, err
}

// SetPassword remplace le mot de passe (empreinte déjà calculée) et ferme toutes les sessions du compte sauf `keep`, d'un bloc :
// un nouveau mot de passe ne laisse jamais les anciennes sessions ouvertes.
func (s *Store) SetPassword(ctx context.Context, uid model.ID, hash, keepDigest string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, uid, hash); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = $1 AND token_digest <> $2`, uid, keepDigest); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteAccount supprime le compte, son espace (URL, mesures) et ses abonnements aux alertes, d'un bloc. Le dernier
// administrateur reste.
func (s *Store) DeleteAccount(ctx context.Context, uid model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var email string
	if err := tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1`, uid).Scan(&email); err != nil {
		return err
	}
	if err := deleteUserTx(ctx, tx, uid); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM subscribers WHERE email = $1`, email); err != nil {
		return err
	}
	return tx.Commit()
}

// ReinviteOrCreate prépare l'inscription par adresse mail : crée un compte en attente, ou renouvelle l'invitation d'un compte qui n'a
// jamais été activé. send est faux pour un compte déjà actif (on ne lui envoie rien : l'inscription ne révèle pas qui a un compte).
func (s *Store) ReinviteOrCreate(ctx context.Context, email, digest string) (norm string, send bool, err error) {
	norm = NormEmail(email)
	if norm == "" {
		return "", false, invalid("L'adresse mail n'est pas valide.")
	}
	var id model.ID
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, norm).Scan(&id)
	switch {
	case err == nil:
		u, err := s.GetUser(ctx, id)
		if err != nil || !u.Pending {
			return norm, false, err
		}
		_, err = s.NewInvite(ctx, id, digest)
		return norm, err == nil, err
	case isNoRows(err):
		_, err = s.CreateUser(ctx, norm, nil, digest)
		return norm, err == nil, err
	}
	return norm, false, err
}

func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }

func encodeSealed(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func decodeSealed(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }
