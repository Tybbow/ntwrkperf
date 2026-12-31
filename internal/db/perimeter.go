package db

import (
	"context"
	"database/sql"
	"maps"

	"monitoring/internal/model"
)

// Le périmètre d'un compte ou d'un visiteur dans le contexte d'une requête : les lectures de la base (domaines, URL, groupes,
// incidents) ne rendent que ce qu'il voit. Sans périmètre dans le contexte (le checker, les tâches de fond), rien n'est filtré.
//
// L'administration a elle aussi un périmètre (AdminPerimeter) : le domaine privé d'un espace n'en fait pas partie.

// Perimeter : ce qu'un compte voit. All : tout (droits d'un abonné administrateur, jamais une requête).
// Sinon Read liste les domaines visibles et Manage ceux qu'il gère ; Groups et GroupsAll disent quels groupes de domaines il voit
// (GroupsAll : tous, hors mode privé).
type Perimeter struct {
	All       bool
	Read      map[model.ID]bool
	Manage    map[model.ID]bool
	Groups    map[model.ID]bool
	GroupsAll bool
	Spaces    map[model.ID]string // les espaces dont il est membre, avec son rôle (user ou admin)
	Admin     bool                // l'administration : ce qu'elle ne voit pas, elle en reçoit le nombre
}

type perimKey struct{}

// Unfiltered rend le contexte sans son périmètre, pour compter : ce qui est lu ainsi ne part pas tel quel vers le navigateur.
func Unfiltered(ctx context.Context) context.Context { return context.WithValue(ctx, perimKey{}, nil) }

// PerimeterFrom : le périmètre de ce contexte, s'il en a un.
func PerimeterFrom(ctx context.Context) (Perimeter, bool) { return perimeterOf(ctx) }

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

// openDomain : le domaine d (alias d) n'est pas réservé aux membres d'un espace : un domaine du site, ou d'un espace rendu public.
const openDomain = `(d.space_id IS NULL OR d.is_public)`

// openDomains ajoute à p les domaines que tout le monde voit hors mode privé.
func (s *Store) openDomains(ctx context.Context, p *Perimeter) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id FROM domains d WHERE `+openDomain)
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

// AdminPerimeter : ce que voit et gère l'administration. u est le compte de l'administrateur, nil avec la clé d'installation ou la
// session de l'espace d'administration, qui ne sont membres d'aucun espace.
//
// Il voit et gère les domaines du site. Il voit, comme tout visiteur, ceux des espaces rendus publics, hors mode privé. Le reste d'un
// espace ne lui vient que de ses propres droits : membre de l'espace, ou d'un groupe d'utilisateurs ouvert sur le domaine.
func (s *Store) AdminPerimeter(ctx context.Context, u *model.User, private bool) (Perimeter, error) {
	p := newPerimeter()
	p.Admin, p.GroupsAll = true, true
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.space_id IS NULL FROM domains d WHERE d.space_id IS NULL OR (d.is_public AND NOT $1)`, private)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var d model.ID
		var site bool
		if err := rows.Scan(&d, &site); err != nil {
			return p, err
		}
		p.Read[d] = true
		if site {
			p.Manage[d] = true
		}
	}
	if err := rows.Err(); err != nil || u == nil {
		return p, err
	}
	return p, s.accountDomains(ctx, map[model.ID]Perimeter{u.ID: p})
}

// UserPerimeter calcule le périmètre d'un compte. private : mode privé, où seuls comptent ses groupes et ses espaces. Hors mode
// privé s'y ajoute tout ce que voit un visiteur. Un domaine du site sans groupe n'est visible que des administrateurs en mode privé.
//
// u est le compte déjà lu avec la session (SessionUser) : il n'est pas relu.
func (s *Store) UserPerimeter(ctx context.Context, u model.User, private bool) (Perimeter, error) {
	if u.Admin {
		return s.AdminPerimeter(ctx, &u, private)
	}
	p := newPerimeter()
	if !private {
		if err := s.openDomains(ctx, &p); err != nil {
			return p, err
		}
	}
	return p, s.accountDomains(ctx, map[model.ID]Perimeter{u.ID: p})
}

// accountDomains ajoute à chaque périmètre ce que son compte voit par lui-même, en tous modes : les groupes de domaines ouverts à
// ses groupes d'utilisateurs, et ses espaces. C'est la seule définition de ces droits, pour un compte comme pour plusieurs.
func (s *Store) accountDomains(ctx context.Context, of map[model.ID]Perimeter) error {
	ids := make([]int64, 0, len(of))
	for id := range of {
		ids = append(ids, int64(id))
	}
	// Les groupes de domaines ouverts à ses groupes d'utilisateurs, avec leur niveau. Un groupe ouvert ouvre aussi ses
	// sous-groupes et leurs domaines, sauf le domaine privé d'un espace : seuls ses membres le voient.
	rows, err := s.DB.QueryContext(ctx, `SELECT m.user_id, t.group_id, a.level, COALESCE(d.id, 0)
		FROM user_group_access a JOIN user_group_members m ON m.user_group_id = a.user_group_id
		JOIN domain_group_tree t ON t.ancestor_id = a.group_id
		LEFT JOIN domain_group_members dgm ON dgm.group_id = t.group_id
		LEFT JOIN domains d ON d.id = dgm.domain_id AND `+openDomain+`
		WHERE m.user_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var u, g, d model.ID
		var level string
		if err := rows.Scan(&u, &g, &level, &d); err != nil {
			return err
		}
		p := of[u]
		p.Groups[g] = true
		if d != 0 {
			p.Read[d] = true
			if level == "manage" {
				p.Manage[d] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// Ses espaces : il lit les domaines de chacun, et gère ceux où il est admin.
	sp, err := s.DB.QueryContext(ctx, `SELECT m.user_id, m.user_group_id, m.role, COALESCE(d.id, 0)
		FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id AND g.owner_id IS NOT NULL
		LEFT JOIN domains d ON d.space_id = g.id WHERE m.user_id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	defer sp.Close()
	for sp.Next() {
		var u, space, d model.ID
		var role string
		if err := sp.Scan(&u, &space, &role, &d); err != nil {
			return err
		}
		p := of[u]
		p.Spaces[space] = role
		if d != 0 {
			p.Read[d] = true
			if role == "admin" {
				p.Manage[d] = true
			}
		}
	}
	return sp.Err()
}

// clone : le même périmètre, que l'on peut compléter sans toucher à l'original.
func (p Perimeter) clone() Perimeter {
	p.Read, p.Manage, p.Groups, p.Spaces = maps.Clone(p.Read), maps.Clone(p.Manage), maps.Clone(p.Groups), maps.Clone(p.Spaces)
	return p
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

// DomainOpen : tout le monde voit-il ce domaine hors mode privé ? (sql.ErrNoRows s'il n'existe pas)
func (s *Store) DomainOpen(ctx context.Context, id model.ID) (open bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT `+openDomain+` FROM domains d WHERE d.id = $1`, id).Scan(&open)
	return open, err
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
