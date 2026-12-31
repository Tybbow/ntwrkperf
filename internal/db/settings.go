package db

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"monitoring/internal/model"
)

// Réglages modifiables dans la page Paramètres de l'administration, rangés dans app_settings (clé, valeur texte).

const (
	settingDNS      = "dns_server"
	settingDefaults = "monitor_defaults"
	settingIDKey    = "id_key"
)

// Setting lit un réglage ; found est faux s'il n'a jamais été enregistré.
func (s *Store) Setting(ctx context.Context, key string) (value string, found bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return value, err == nil, err
}

// settings lit plusieurs réglages en une seule requête. Un réglage jamais enregistré manque dans la réponse.
func (s *Store) settings(ctx context.Context, keys ...string) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT key, value FROM app_settings WHERE key = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, rows.Err()
}

// SetSetting enregistre un réglage.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, value)
	return err
}

// DeleteSetting retire un réglage : la valeur par défaut (ou celle du .env) s'applique de nouveau.
func (s *Store) DeleteSetting(ctx context.Context, key string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM app_settings WHERE key = $1`, key)
	return err
}

// DNSSetting : le serveur DNS choisi dans Paramètres ("" = non choisi : DNS_SERVER du .env).
func (s *Store) DNSSetting(ctx context.Context) (string, error) {
	v, _, err := s.Setting(ctx, settingDNS)
	return v, err
}

func (s *Store) SetDNSSetting(ctx context.Context, v string) error {
	if v == "" {
		return s.DeleteSetting(ctx, settingDNS)
	}
	return s.SetSetting(ctx, settingDNS, v)
}

// MonitorDefaults : les valeurs proposées à l'ajout d'une URL ; found est faux tant que rien n'a été enregistré.
func (s *Store) MonitorDefaults(ctx context.Context) (d model.MonitorDefaults, found bool, err error) {
	raw, found, err := s.Setting(ctx, settingDefaults)
	if err != nil || !found {
		return d, false, err
	}
	d, err = readDefaults(raw)
	return d, true, err
}

// readDefaults : des valeurs enregistrées par une version précédente n'ont pas tous les champs. Ceux qui manquent gardent ce que cette
// version faisait. "" : rien n'est enregistré.
func readDefaults(raw string) (model.MonitorDefaults, error) {
	d := model.MonitorDefaults{MeasureScope: model.MeasurePath, MaxRedirects: model.DefaultMaxRedirects}
	if raw == "" {
		return d, nil
	}
	err := json.Unmarshal([]byte(raw), &d)
	return d, err
}

// ProbeSettings : les réglages communs à tous les contrôles, que les services relisent sans redémarrer, en une seule requête : le
// serveur DNS choisi (voir DNSSetting) et le nombre maximal de redirections.
func (s *Store) ProbeSettings(ctx context.Context) (dns string, maxRedirects int, err error) {
	v, err := s.settings(ctx, settingDNS, settingDefaults)
	if err != nil {
		return "", 0, err
	}
	d, err := readDefaults(v[settingDefaults])
	if err != nil {
		return "", 0, err
	}
	return v[settingDNS], d.MaxRedirects, nil
}

// SpaceSettings : ce qui s'applique à une nouvelle URL d'espace, en une seule requête : les limites réglées par l'administrateur, et les
// valeurs par défaut de la plateforme (found : voir MonitorDefaults).
func (s *Store) SpaceSettings(ctx context.Context) (a AccountSettings, d model.MonitorDefaults, found bool, err error) {
	v, err := s.settings(ctx, settingAccounts, settingDefaults)
	if err != nil {
		return a, d, false, err
	}
	if a, err = readAccounts(v[settingAccounts]); err != nil {
		return a, d, false, err
	}
	raw, found := v[settingDefaults]
	d, err = readDefaults(raw)
	return a, d, found, err
}

func (s *Store) SetMonitorDefaults(ctx context.Context, d model.MonitorDefaults) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, settingDefaults, string(raw))
}

func (s *Store) ResetMonitorDefaults(ctx context.Context) error {
	return s.DeleteSetting(ctx, settingDefaults)
}

// UseIDKey charge la clé qui brouille les identifiants affichés (voir model.ID) ; la première fois, elle est tirée au
// hasard et rangée dans app_settings, donc elle suit les sauvegardes de la base. Le checker et l'API lisent la même.
func (s *Store) UseIDKey(ctx context.Context) error {
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return err
	}
	// Deux services qui démarrent ensemble : le premier écrit, l'autre lit la même valeur.
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`,
		settingIDKey, hex.EncodeToString(fresh)); err != nil {
		return err
	}
	v, _, err := s.Setting(ctx, settingIDKey)
	if err != nil {
		return err
	}
	key, err := hex.DecodeString(v)
	if err != nil {
		return err
	}
	return model.UseIDKey(key)
}
