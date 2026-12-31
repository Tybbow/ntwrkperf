package db

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"monitoring/internal/model"
)

// OpenIncident retourne l'incident en cours d'un monitor, ou nil.
func (s *Store) OpenIncident(ctx context.Context, monitorID model.ID) (*model.Incident, error) {
	var i model.Incident
	err := s.DB.QueryRowContext(ctx, `SELECT id, monitor_id, started_at, last_error, kind
		FROM incidents WHERE monitor_id=$1 AND resolved_at IS NULL`, monitorID).
		Scan(&i.ID, &i.MonitorID, &i.StartedAt, safeError{&i.LastError}, &i.Kind)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &i, err
}

// StartIncident ouvre un incident (un seul à la fois par monitor : l'index unique ignore le doublon).
func (s *Store) StartIncident(ctx context.Context, monitorID model.ID, kind, msg string, startedAt time.Time) error {
	_, err := s.StartIncidentID(ctx, monitorID, kind, msg, startedAt)
	return err
}

// StartIncidentID : StartIncident, qui dit l'identifiant ouvert (0 : un incident était déjà ouvert).
func (s *Store) StartIncidentID(ctx context.Context, monitorID model.ID, kind, msg string, startedAt time.Time) (model.ID, error) {
	var id model.ID
	// Une mesure partie avant la suspension de son espace peut finir après : elle n'ouvre pas d'incident.
	err := s.DB.QueryRowContext(ctx, `INSERT INTO incidents (monitor_id, started_at, last_error, kind)
		SELECT $1::bigint, $2::timestamptz, $3::text, $4::text
		WHERE NOT EXISTS (SELECT 1 FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.id = $1 AND `+suspendedDomain+`)
		ON CONFLICT DO NOTHING RETURNING id`, monitorID, startedAt, msg, kind).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (s *Store) UpdateIncidentError(ctx context.Context, id model.ID, msg string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE incidents SET last_error=$2 WHERE id=$1`, id, msg)
	return err
}

// ResolveIncident clôt un incident : un retour à la normale a été constaté.
func (s *Store) ResolveIncident(ctx context.Context, id model.ID, at time.Time) error {
	return s.EndIncident(ctx, id, at, "")
}

// EndIncident clôt un incident. reason : pourquoi, si aucun retour à la normale n'a été constaté (voir model.Incident.ClosedReason).
func (s *Store) EndIncident(ctx context.Context, id model.ID, at time.Time, reason string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE incidents SET resolved_at=$2, closed_reason=$3 WHERE id=$1`, id, at, reason)
	return err
}
