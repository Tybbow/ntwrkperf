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
	d.MeasureScope = model.MeasurePath // des valeurs enregistrées avant ce réglage ne le portent pas
	return d, true, json.Unmarshal([]byte(raw), &d)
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
