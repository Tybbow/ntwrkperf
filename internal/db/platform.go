package db

import (
	"context"
	"encoding/json"
	"time"
)

// Autosurveillance : les échantillons (un toutes les 5 minutes par processus) et la chronologie des changements d'état.
// Voir internal/telemetry et cmd/checker/telemetry.go.

const (
	PlatformSamplesKeep = 14 * 24 * time.Hour
	PlatformEventsKeep  = 30 * 24 * time.Hour
)

// PlatformEvent : un changement d'état (kind, dans une liste fermée) d'un composant. Detail : des valeurs fermées (nom d'une
// tâche, nombre), jamais d'URL, d'adresse ni de message.
type PlatformEvent struct {
	ID        int64          `json:"id"`
	At        time.Time      `json:"at"`
	Component string         `json:"component"`
	Gen       string         `json:"gen,omitempty"`
	Kind      string         `json:"kind"`
	Detail    map[string]any `json:"detail,omitempty"`
}

// PlatformSample : un échantillon (data : l'état publié, JSON).
type PlatformSample struct {
	At   time.Time       `json:"at"`
	Gen  string          `json:"gen"`
	Data json.RawMessage `json:"data"`
}

// SavePlatformSample garde un échantillon (le même instant deux fois : le second remplace le premier).
func (s *Store) SavePlatformSample(ctx context.Context, component, gen string, at time.Time, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO platform_samples (component, at, gen, data) VALUES ($1, $2, $3, $4)
		ON CONFLICT (component, at) DO UPDATE SET gen = EXCLUDED.gen, data = EXCLUDED.data`, component, at.UTC(), gen, raw)
	return err
}

// PlatformSamples : les échantillons d'un composant depuis since, du plus ancien au plus récent.
func (s *Store) PlatformSamples(ctx context.Context, component string, since time.Time) ([]PlatformSample, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT at, gen, data FROM platform_samples WHERE component = $1 AND at >= $2 ORDER BY at`,
		component, since.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlatformSample{}
	for rows.Next() {
		var p PlatformSample
		var raw []byte
		if err := rows.Scan(&p.At, &p.Gen, &raw); err != nil {
			return nil, err
		}
		p.Data = raw
		out = append(out, p)
	}
	return out, rows.Err()
}

// AddPlatformEvents écrit des événements, d'un bloc.
func (s *Store) AddPlatformEvents(ctx context.Context, evs []PlatformEvent) error {
	if len(evs) == 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, e := range evs {
		var detail []byte
		if len(e.Detail) > 0 {
			if detail, err = json.Marshal(e.Detail); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO platform_events (at, component, gen, kind, detail) VALUES ($1, $2, $3, $4, $5)`,
			e.At.UTC(), e.Component, e.Gen, e.Kind, detail); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PlatformEvents : les derniers événements depuis since, du plus récent au plus ancien (limit au plus).
func (s *Store) PlatformEvents(ctx context.Context, since time.Time, limit int) ([]PlatformEvent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, at, component, gen, kind, detail FROM platform_events
		WHERE at >= $1 ORDER BY at DESC, id DESC LIMIT $2`, since.UTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlatformEvent{}
	for rows.Next() {
		var e PlatformEvent
		var detail []byte
		if err := rows.Scan(&e.ID, &e.At, &e.Component, &e.Gen, &e.Kind, &detail); err != nil {
			return nil, err
		}
		if len(detail) > 0 {
			_ = json.Unmarshal(detail, &e.Detail)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// PurgePlatform retire les échantillons de plus de 14 jours et les événements de plus de 30 jours.
func (s *Store) PurgePlatform(ctx context.Context, now time.Time) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM platform_samples WHERE at < $1`, now.Add(-PlatformSamplesKeep)); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM platform_events WHERE at < $1`, now.Add(-PlatformEventsKeep))
	return err
}

const settingPlatformAlerts = "platform_alerts"

// PlatformAlertMode : off (rien), observe (chronologie et journaux seulement, par défaut) ou notify (en plus, un message aux
// alertes du système, une fois à l'entrée d'un épisode et une fois à sa sortie).
func (s *Store) PlatformAlertMode(ctx context.Context) (string, error) {
	v, found, err := s.Setting(ctx, settingPlatformAlerts)
	if err != nil {
		return "", err
	}
	if !found || (v != "off" && v != "notify") {
		return "observe", nil
	}
	return v, nil
}

func (s *Store) SetPlatformAlertMode(ctx context.Context, mode string) error {
	return s.SetSetting(ctx, settingPlatformAlerts, mode)
}
