package db

import (
	"context"
	"database/sql"

	"monitoring/internal/model"
)

// Le périmètre d'un compte ou d'un visiteur dans le contexte d'une requête : les lectures de la base (domaines, URL, groupes,
// incidents) ne rendent que ce qu'il voit. Sans périmètre dans le contexte (le checker, un script, un administrateur), rien n'est
// filtré.

// Perimeter : ce qu'un compte voit. All : tout (administrateur).
// Sinon Read liste les domaines visibles et Manage ceux qu'il gère ; Groups et GroupsAll disent quels groupes de domaines il voit
// (GroupsAll : tous, hors mode privé).
type Perimeter struct {
	All       bool
	Read      map[model.ID]bool
	Manage    map[model.ID]bool
	Groups    map[model.ID]bool
	GroupsAll bool
	Spaces    map[model.ID]string // les espaces dont il est membre, avec son rôle (user ou admin)
}

type perimKey struct{}

// WithPerimeter limite les lectures de ce contexte au périmètre p. Un périmètre « tout » ne limite rien.
func WithPerimeter(ctx context.Context, p Perimeter) context.Context {
	if p.All {
		return ctx
	}
	return context.WithValue(ctx, perimKey{}, p)
}

func perimeterOf(ctx context.Context) (Perimeter, bool) {
	p, ok := ctx.Value(perimKey{}).(Perimeter)
	return p, ok
}

func newPerimeter() Perimeter {
	return Perimeter{Read: map[model.ID]bool{}, Manage: map[model.ID]bool{}, Groups: map[model.ID]bool{}, Spaces: map[model.ID]string{}}
}

// openDomains ajoute à p les domaines que tout le monde voit hors mode privé : ceux du site, et ceux d'un espace rendus publics.
func (s *Store) openDomains(ctx context.Context, p *Perimeter) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM domains WHERE space_id IS NULL OR is_public`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var d model.ID
		if err := rows.Scan(&d); err != nil {
			return err
		}
		p.Read[d] = true
	}
	p.GroupsAll = true
	return rows.Err()
}

// VisitorPerimeter : ce que voit un visiteur sans compte hors mode privé.
func (s *Store) VisitorPerimeter(ctx context.Context) (Perimeter, error) {
	p := newPerimeter()
	return p, s.openDomains(ctx, &p)
}

// UserPerimeter calcule le périmètre d'un compte. private : mode privé, où seuls comptent ses groupes et ses espaces. Hors mode
// privé s'y ajoute tout ce que voit un visiteur. Un domaine du site sans groupe n'est visible que des administrateurs en mode privé.
//
// u est le compte déjà lu avec la session (SessionUser) : il n'est pas relu.
func (s *Store) UserPerimeter(ctx context.Context, u model.User, private bool) (Perimeter, error) {
	uid := u.ID
	if u.Admin {
		return Perimeter{All: true}, nil
	}
	p := newPerimeter()
	if !private {
		if err := s.openDomains(ctx, &p); err != nil {
			return p, err
		}
	}
	// Les groupes de domaines ouverts à ses groupes d'utilisateurs, avec leur niveau. Un groupe ouvert ouvre aussi ses
	// sous-groupes et leurs domaines.
	rows, err := s.DB.QueryContext(ctx, `SELECT t.group_id, a.level, COALESCE(dgm.domain_id, 0)
		FROM user_group_access a JOIN user_group_members m ON m.user_group_id = a.user_group_id
		JOIN domain_group_tree t ON t.ancestor_id = a.group_id
		LEFT JOIN domain_group_members dgm ON dgm.group_id = t.group_id
		WHERE m.user_id = $1`, uid)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var g, d model.ID
		var level string
		if err := rows.Scan(&g, &level, &d); err != nil {
			return p, err
		}
		p.Groups[g] = true
		if d != 0 {
			p.Read[d] = true
			if level == "manage" {
				p.Manage[d] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	// Ses espaces : il lit les domaines de chacun, et gère ceux où il est admin.
	sp, err := s.DB.QueryContext(ctx, `SELECT m.user_group_id, m.role, COALESCE(d.id, 0)
		FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id AND g.owner_id IS NOT NULL
		LEFT JOIN domains d ON d.space_id = g.id WHERE m.user_id = $1`, uid)
	if err != nil {
		return p, err
	}
	defer sp.Close()
	for sp.Next() {
		var space, d model.ID
		var role string
		if err := sp.Scan(&space, &role, &d); err != nil {
			return p, err
		}
		p.Spaces[space] = role
		if d != 0 {
			p.Read[d] = true
			if role == "admin" {
				p.Manage[d] = true
			}
		}
	}
	return p, sp.Err()
}

// DomainIDs : les domaines du périmètre, pour filtrer une requête (nil : tous).
func (p Perimeter) DomainIDs() []model.ID {
	if p.All {
		return nil
	}
	ids := make([]model.ID, 0, len(p.Read))
	for d := range p.Read {
		ids = append(ids, d)
	}
	return ids
}

// MonitorDomain : le domaine d'une URL (sql.ErrNoRows si elle n'existe pas).
func (s *Store) MonitorDomain(ctx context.Context, id model.ID) (model.ID, error) {
	var d model.ID
	err := s.DB.QueryRowContext(ctx, `SELECT domain_id FROM monitors WHERE id = $1`, id).Scan(&d)
	return d, err
}

// DomainSpace : l'espace d'un domaine (0 : domaine du site) ; sql.ErrNoRows s'il n'existe pas.
func (s *Store) DomainSpace(ctx context.Context, id model.ID) (model.ID, error) {
	var sp model.ID
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(space_id, 0) FROM domains WHERE id = $1`, id).Scan(&sp)
	return sp, err
}

// SetDomainPublic rend un domaine d'espace public ou privé. Un domaine du site n'a pas de visibilité : sql.ErrNoRows.
func (s *Store) SetDomainPublic(ctx context.Context, id model.ID, public bool) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE domains SET is_public = $2 WHERE id = $1 AND space_id IS NOT NULL`, id, public)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
