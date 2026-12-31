package db

import (
	"context"
	"database/sql"
	"time"

	"monitoring/internal/model"
)

// Suspension d'un espace par l'administration. Ses URL gardent leur réglage, pause comprise : elles ne sont simplement plus
// mesurées, et leurs incidents ouverts se ferment sans être annoncés comme des retours à la normale.

// suspendedDomain : le domaine d (alias d) est celui d'un espace suspendu.
const suspendedDomain = `EXISTS (SELECT 1 FROM user_groups sg WHERE sg.id = d.space_id AND sg.suspended_at IS NOT NULL)`

// SetSpaceSuspension suspend ou réactive un espace. by : l'adresse du compte qui le fait, vide avec la clé de l'installation.
// changed : faux si l'espace était déjà dans cet état. sql.ErrNoRows si ce n'est pas un espace.
func (s *Store) SetSpaceSuspension(ctx context.Context, space model.ID, suspend bool, by string) (at *time.Time, changed bool, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	var since sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT suspended_at FROM user_groups WHERE id = $1 AND owner_id IS NOT NULL FOR UPDATE`,
		space).Scan(&since); err != nil {
		return nil, false, err
	}
	if since.Valid == suspend {
		if since.Valid {
			at = &since.Time
		}
		return at, false, nil
	}
	if !suspend {
		if _, err := tx.ExecContext(ctx, `UPDATE user_groups SET suspended_at = NULL, suspended_by = '', resumed_at = now() WHERE id = $1`,
			space); err != nil {
			return nil, false, err
		}
		return nil, true, tx.Commit()
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `UPDATE user_groups SET suspended_at = now(), suspended_by = $2 WHERE id = $1 RETURNING suspended_at`,
		space, by).Scan(&now); err != nil {
		return nil, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE incidents SET resolved_at = $2, closed_reason = $3 WHERE resolved_at IS NULL
		AND monitor_id IN (SELECT m.id FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE d.space_id = $1)`,
		space, now, model.ClosedSuspended); err != nil {
		return nil, false, err
	}
	return &now, true, tx.Commit()
}

// SpaceSuspendedSince : depuis quand l'espace est suspendu, nil s'il ne l'est pas.
func (s *Store) SpaceSuspendedSince(ctx context.Context, space model.ID) (*time.Time, error) {
	var at sql.NullTime
	if err := s.DB.QueryRowContext(ctx, `SELECT max(suspended_at) FROM user_groups WHERE id = $1`, space).Scan(&at); err != nil || !at.Valid {
		return nil, err
	}
	return &at.Time, nil
}

// SpaceOwner : l'adresse du propriétaire de l'espace, qui le nomme pour ses membres.
func (s *Store) SpaceOwner(ctx context.Context, space model.ID) (email string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT u.email FROM user_groups g JOIN users u ON u.id = g.owner_id WHERE g.id = $1`, space).Scan(&email)
	return
}

// SpaceRecipient : un membre à prévenir, avec la langue de son compte.
type SpaceRecipient struct{ Email, Language string }

// SpaceRecipients : les membres d'un espace dont le compte est actif.
func (s *Store) SpaceRecipients(ctx context.Context, space model.ID) ([]SpaceRecipient, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.email, u.language FROM user_group_members um JOIN users u ON u.id = um.user_id
		WHERE um.user_group_id = $1 AND `+activeUser+` ORDER BY u.id`, space)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SpaceRecipient
	for rows.Next() {
		var r SpaceRecipient
		if err := rows.Scan(&r.Email, &r.Language); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
