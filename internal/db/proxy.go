package db

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"monitoring/internal/proxy"
	"monitoring/internal/secrets"
)

// Proxy de sortie : réglages choisis dans l'administration, rangés dans app_settings (clé « proxy »). Le mot de passe est
// chiffré avec SECRETS_KEY, comme les identifiants et les connecteurs. Tant que rien n'est enregistré, ou que le proxy n'est
// pas activé, les variables HTTP_PROXY, HTTPS_PROXY et NO_PROXY s'appliquent.

const settingProxy = "proxy"

// Affichage des mesures faites par le proxy : ce que montrent les graphiques et les tableaux.
const (
	ProxyDetailed = "detailed" // la connexion au proxy et sa réponse (CONNECT) séparément
	ProxyOne      = "proxy"    // une seule phase « Proxy » : la connexion et la réponse du proxy ensemble
	ProxyNone     = "none"     // rien de propre au proxy : ses temps sont dans la phase Connexion
)

// ProxyInput : les réglages saisis dans l'administration.
type ProxyInput struct {
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"` // jamais renvoyé
	NoProxy  string `json:"no_proxy"`
	Display  string `json:"display"` // detailed, proxy ou none
}

// proxyRecord : ce qui est écrit en base (mot de passe chiffré, en base64).
type proxyRecord struct {
	ProxyInput
	Sealed string `json:"password_sealed,omitempty"`
}

func validProxyDisplay(d string) bool { return d == ProxyDetailed || d == ProxyOne || d == ProxyNone }

// LoadProxy lit les réglages enregistrés (mot de passe déchiffré). found est faux tant que rien n'est enregistré.
func (s *Store) LoadProxy(ctx context.Context) (in ProxyInput, found bool, err error) {
	in = ProxyInput{Display: ProxyOne}
	raw, found, err := s.Setting(ctx, settingProxy)
	if err != nil || !found {
		return in, false, err
	}
	var rec proxyRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return in, true, err
	}
	in = rec.ProxyInput
	if !validProxyDisplay(in.Display) {
		in.Display = ProxyOne
	}
	if rec.Sealed != "" {
		sealed, err := base64.StdEncoding.DecodeString(rec.Sealed)
		if err != nil {
			return in, true, err
		}
		plain, err := s.Secrets.Open(sealed)
		if err != nil {
			return in, true, err
		}
		in.Password = string(plain)
	}
	return in, true, nil
}

// ProxyDisplay : ce que montrent les mesures faites par le proxy (jamais d'erreur : en cas de doute, une seule phase).
func (s *Store) ProxyDisplay(ctx context.Context) string {
	raw, found, err := s.Setting(ctx, settingProxy)
	if err != nil || !found {
		return ProxyOne
	}
	var rec proxyRecord
	if json.Unmarshal([]byte(raw), &rec) != nil || !validProxyDisplay(rec.Display) {
		return ProxyOne
	}
	return rec.Display
}

// ProxyConfig : les réglages prêts pour le paquet proxy, ou nil quand le proxy de l'administration n'est pas activé.
func ProxyConfig(in ProxyInput) (*proxy.Config, error) {
	if !in.Enabled {
		return nil, nil
	}
	u, err := proxy.Parse(in.URL)
	if err != nil {
		return nil, err
	}
	return &proxy.Config{Enabled: true, URL: u, User: strings.TrimSpace(in.User), Password: in.Password, NoProxy: in.NoProxy}, nil
}

// KeepProxyPassword complète des réglages saisis sans mot de passe avec celui qui est enregistré, seulement s'ils désignent le même
// compte (proxy.SameAccount). Sinon les réglages sont refusés : un mot de passe n'est jamais présenté à un autre proxy que le sien. Une
// adresse vide ne désigne aucun proxy : rien n'est repris.
func (s *Store) KeepProxyPassword(ctx context.Context, in *ProxyInput) error {
	if in.Password != "" || strings.TrimSpace(in.User) == "" || strings.TrimSpace(in.URL) == "" {
		return nil
	}
	u, err := proxy.Parse(in.URL)
	if err != nil {
		return invalid(err.Error())
	}
	cur, found, err := s.LoadProxy(ctx)
	switch {
	case err != nil && found:
		return invalid("Le mot de passe enregistré est illisible. Saisissez-le de nouveau.")
	case err != nil:
		return err
	}
	saved, _ := proxy.Parse(cur.URL)
	same := (proxy.Config{URL: u, User: strings.TrimSpace(in.User)}).SameAccount(proxy.Config{URL: saved, User: cur.User})
	kept, ok := secrets.Keep(in.Password, cur.Password, same)
	if !ok {
		return invalid("Le mot de passe enregistré appartient à un autre proxy ou à un autre identifiant. Saisissez celui de cette configuration.")
	}
	in.Password = kept
	return nil
}

// SyncProxy applique les réglages enregistrés au paquet proxy. Sur une erreur de lecture, les réglages en vigueur ne
// changent pas : un proxy obligatoire ne doit pas être abandonné parce que la base a eu un hoquet.
func (s *Store) SyncProxy(ctx context.Context) error {
	in, found, err := s.LoadProxy(ctx)
	if err != nil {
		return err
	}
	if !found {
		proxy.Set(nil)
		return nil
	}
	cfg, err := ProxyConfig(in)
	if err != nil {
		return err
	}
	proxy.Set(cfg)
	return nil
}

// SaveProxy enregistre les réglages. Le mot de passe est donné en clair ici et chiffré avant l'écriture.
func (s *Store) SaveProxy(ctx context.Context, in ProxyInput) error {
	in.URL, in.User = strings.TrimSpace(in.URL), strings.TrimSpace(in.User)
	in.NoProxy = strings.TrimSpace(in.NoProxy)
	switch {
	case !validProxyDisplay(in.Display):
		return invalid("affichage inconnu (detailed, proxy ou none)")
	case in.Enabled && in.URL == "":
		return invalid("l'adresse du proxy est obligatoire pour l'activer")
	case utf8.RuneCountInString(in.NoProxy) > 2000:
		return invalid("liste d'exclusions trop longue (2000 caractères au plus)")
	case len(in.User) > 200 || len(in.Password) > 200:
		return invalid("identifiant ou mot de passe trop long (200 caractères au plus)")
	}
	if in.URL != "" {
		if _, err := proxy.Parse(in.URL); err != nil {
			return invalid(err.Error())
		}
	}
	if in.User == "" { // sans identifiant, pas d'authentification : un mot de passe n'aurait aucun sens
		in.Password = ""
	}
	rec := proxyRecord{ProxyInput: in}
	rec.Password = ""
	if in.Password != "" {
		b, err := s.Secrets.Seal([]byte(in.Password))
		if err != nil {
			return invalid(err.Error())
		}
		rec.Sealed = base64.StdEncoding.EncodeToString(b)
	}
	raw, _ := json.Marshal(rec)
	return s.SetSetting(ctx, settingProxy, string(raw))
}

// ResetProxy retire les réglages : les variables d'environnement s'appliquent de nouveau.
func (s *Store) ResetProxy(ctx context.Context) error { return s.DeleteSetting(ctx, settingProxy) }
