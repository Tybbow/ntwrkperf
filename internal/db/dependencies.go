package db

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"monitoring/internal/model"
)

// Dépendances fonctionnelles entre groupes (table group_dependencies, voir model.GroupDependency).

// settingDependencies : « off » coupe la couche des dépendances sur la carte (Paramètres > Site public > Affichages).
const settingDependencies = "map_dependencies"

// dependencyLock : les ajouts de dépendances passent un par un, pour que deux ajouts simultanés ne forment pas une boucle.
const dependencyLock = 727278

// Dependencies : la couche des dépendances est-elle proposée sur la carte ? Oui tant qu'elle n'a pas été coupée.
func (s *Store) Dependencies(ctx context.Context) (bool, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, settingDependencies).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return v != "off", err
}

// SetDependencies propose ou coupe la couche des dépendances. Les dépendances déclarées sont gardées.
func (s *Store) SetDependencies(ctx context.Context, on bool) error {
	v := "on"
	if !on {
		v = "off"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, settingDependencies, v)
	return err
}

// ListDependencies : les dépendances dont les deux groupes sont dans le périmètre du lecteur (toutes sans périmètre). Une
// dépendance vers un groupe qu'il ne voit pas n'existe pas pour lui.
func (s *Store) ListDependencies(ctx context.Context) ([]model.GroupDependency, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, group_id, depends_on, label, required, created_at FROM group_dependencies ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p, scoped := perimeterOf(ctx)
	out := []model.GroupDependency{}
	for rows.Next() {
		var d model.GroupDependency
		if err := rows.Scan(&d.ID, &d.GroupID, &d.DependsOn, &d.Label, &d.Required, &d.CreatedAt); err != nil {
			return nil, err
		}
		if scoped && !p.GroupsAll && (!p.Groups[d.GroupID] || !p.Groups[d.DependsOn]) {
			continue
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func cleanDependencyLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if utf8.RuneCountInString(label) > model.MaxDependencyLabel {
		return "", invalid("libellé trop long (120 caractères au plus)")
	}
	if strings.ContainsAny(label, "\r\n") {
		return "", invalid("le libellé tient sur une ligne")
	}
	return label, nil
}

// CycleError : la dépendance demandée fermerait une boucle. Path : le chemin existant qui revient au groupe de départ, du
// groupe dont on dépendrait jusqu'au groupe lui-même.
type CycleError struct{ Path []model.ID }

func (e *CycleError) Error() string { return "cette dépendance formerait une boucle" }

// CreateDependency : groupID dépend désormais de dependsOn. Refusé : un groupe qui dépendrait de lui-même, un groupe
// inconnu, une dépendance déjà déclarée, et une boucle (CycleError, avec le chemin).
func (s *Store) CreateDependency(ctx context.Context, groupID, dependsOn model.ID, label string, required bool) (model.GroupDependency, error) {
	label, err := cleanDependencyLabel(label)
	if err != nil {
		return model.GroupDependency{}, err
	}
	if groupID == dependsOn {
		return model.GroupDependency{}, invalid("un groupe ne peut pas dépendre de lui-même")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.GroupDependency{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, dependencyLock); err != nil {
		return model.GroupDependency{}, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM domain_groups WHERE id IN ($1, $2)`, groupID, dependsOn).Scan(&n); err != nil {
		return model.GroupDependency{}, err
	}
	if n != 2 {
		return model.GroupDependency{}, invalid("groupe introuvable")
	}
	rows, err := tx.QueryContext(ctx, `SELECT group_id, depends_on FROM group_dependencies`)
	if err != nil {
		return model.GroupDependency{}, err
	}
	var edges []model.GroupDependency
	for rows.Next() {
		var e model.GroupDependency
		if err := rows.Scan(&e.GroupID, &e.DependsOn); err != nil {
			rows.Close()
			return model.GroupDependency{}, err
		}
		if e.GroupID == groupID && e.DependsOn == dependsOn {
			rows.Close()
			return model.GroupDependency{}, invalid("cette dépendance est déjà déclarée")
		}
		edges = append(edges, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return model.GroupDependency{}, err
	}
	// groupID → dependsOn ferme une boucle si dependsOn atteint déjà groupID.
	if path := model.DependencyPath(edges, dependsOn, groupID); path != nil {
		return model.GroupDependency{}, &CycleError{Path: path}
	}
	d := model.GroupDependency{GroupID: groupID, DependsOn: dependsOn, Label: label, Required: required}
	if err := tx.QueryRowContext(ctx, `INSERT INTO group_dependencies (group_id, depends_on, label, required) VALUES ($1, $2, $3, $4)
		RETURNING id, created_at`, groupID, dependsOn, label, required).Scan(&d.ID, &d.CreatedAt); err != nil {
		return model.GroupDependency{}, err
	}
	return d, tx.Commit()
}

// UpdateDependency change le libellé (label non nil) ou le caractère indispensable (required non nil) d'une dépendance.
func (s *Store) UpdateDependency(ctx context.Context, id model.ID, label *string, required *bool) (model.GroupDependency, error) {
	var l any
	if label != nil {
		clean, err := cleanDependencyLabel(*label)
		if err != nil {
			return model.GroupDependency{}, err
		}
		l = clean
	}
	var r any
	if required != nil {
		r = *required
	}
	var d model.GroupDependency
	err := s.DB.QueryRowContext(ctx, `UPDATE group_dependencies SET label = COALESCE($2, label), required = COALESCE($3, required)
		WHERE id = $1 RETURNING id, group_id, depends_on, label, required, created_at`, id, l, r).
		Scan(&d.ID, &d.GroupID, &d.DependsOn, &d.Label, &d.Required, &d.CreatedAt)
	return d, err // sql.ErrNoRows : introuvable
}

// DeleteDependency supprime une dépendance.
func (s *Store) DeleteDependency(ctx context.Context, id model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM group_dependencies WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
