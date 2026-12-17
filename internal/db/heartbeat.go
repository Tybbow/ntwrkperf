package db

import (
	"context"
	"encoding/json"
	"time"

	"monitoring/internal/telemetry"
)

// Battement du checker : il écrit toutes les 15 s qu'il tourne. L'API, qui est un autre processus, s'en sert pour prévenir
// quand il s'arrête (un checker arrêté ne peut pas dire qu'il l'est), et l'administration pour montrer son état.

const (
	settingHeartbeat = "checker_heartbeat"
	settingWatch     = "checker_watch"
)

// Heartbeat : ce que le checker écrit à chaque battement.
type Heartbeat struct {
	At               time.Time  `json:"at"`
	Started          time.Time  `json:"started"`                      // démarrage du checker
	NetworkDownSince *time.Time `json:"network_down_since,omitempty"` // le réseau du checker est interrompu depuis cette date
	// Telemetry : l'état du checker à ce battement (autosurveillance, version 2.4.1) ; absent d'un checker plus ancien.
	Telemetry *telemetry.CheckerSnapshot `json:"telemetry,omitempty"`
}

// Beat enregistre un battement.
func (s *Store) Beat(ctx context.Context, h Heartbeat) error {
	raw, _ := json.Marshal(h)
	return s.SetSetting(ctx, settingHeartbeat, string(raw))
}

// LastHeartbeat : le dernier battement, nil si le checker n'a jamais démarré.
func (s *Store) LastHeartbeat(ctx context.Context) (*Heartbeat, error) {
	raw, found, err := s.Setting(ctx, settingHeartbeat)
	if err != nil || !found {
		return nil, err
	}
	var h Heartbeat
	if err := json.Unmarshal([]byte(raw), &h); err != nil || h.At.IsZero() {
		return nil, nil
	}
	return &h, nil
}

// Watch : l'état de la surveillance du checker par l'API, gardé en base pour ne pas prévenir deux fois après un
// redémarrage de l'API.
type Watch struct {
	DownSince    time.Time `json:"down_since"`     // zéro : le checker est considéré en marche
	NetDownSince time.Time `json:"net_down_since"` // zéro : le réseau du checker est considéré en marche
	NetNotified  bool      `json:"net_notified"`   // l'interruption du réseau a été annoncée

	// Santé de la plateforme (version 2.4.1, voir cmd/api/platform.go) : un épisode dégradé, ouvert après une durée minimale et
	// fermé après deux évaluations normales de suite.
	PlatformSince    time.Time `json:"platform_since"`    // zéro : rien de dégradé
	PlatformOpen     bool      `json:"platform_open"`     // l'épisode a duré assez pour être noté
	PlatformNotified bool      `json:"platform_notified"` // un message a été tenté pour cet épisode
	PlatformOK       int       `json:"platform_ok"`       // évaluations normales de suite pendant un épisode ouvert
	PlatformReasons  []string  `json:"platform_reasons,omitempty"`
}

func (s *Store) Watch(ctx context.Context) (Watch, error) {
	var w Watch
	raw, found, err := s.Setting(ctx, settingWatch)
	if err != nil || !found {
		return w, err
	}
	_ = json.Unmarshal([]byte(raw), &w)
	return w, nil
}

func (s *Store) SetWatch(ctx context.Context, w Watch) error {
	raw, _ := json.Marshal(w)
	return s.SetSetting(ctx, settingWatch, string(raw))
}
