package db

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"monitoring/internal/model"
)

// Espaces personnels : le groupe d'utilisateurs d'un propriétaire (user_groups.owner_id). Ses membres lisent (user) ou gèrent
// (admin) les domaines de l'espace. Le propriétaire est toujours admin et ne peut ni quitter ni être rétrogradé.

// Space : un espace vu par un de ses membres.
type Space struct {
	ID      model.ID `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`  // user ou admin
	Owner   bool     `json:"owner"` // le compte est le propriétaire
	URLs    int      `json:"urls"`
	Members int      `json:"members"`
	// SuspendedAt : l'espace est suspendu par l'administration depuis cette date.
	SuspendedAt *time.Time `json:"suspended_at,omitempty"`
}

// SpaceMember : un membre d'un espace.
type SpaceMember struct {
	UserID  model.ID `json:"user_id"`
	Email   string   `json:"email"`
	Role    string   `json:"role"`
	Owner   bool     `json:"owner"`
	Pending bool     `json:"pending"` // invité, n'a pas encore choisi son mot de passe
}

// EnsureSpace rend l'espace personnel d'un compte, en le créant au premier besoin.
func (s *Store) EnsureSpace(ctx context.Context, uid model.ID) (model.ID, error) {
	var id model.ID
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM user_groups WHERE owner_id = $1`, uid).Scan(&id)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	var email string
	if err := s.DB.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1`, uid).Scan(&email); err != nil {
		return 0, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Le nom d'un groupe est unique : celui d'un espace porte l'identifiant du compte, il ne gêne aucun autre groupe.
	if err := tx.QueryRowContext(ctx, `INSERT INTO user_groups(name, description, owner_id) VALUES ($1, $2, $3)
		ON CONFLICT (owner_id) WHERE owner_id IS NOT NULL DO UPDATE SET owner_id = EXCLUDED.owner_id RETURNING id`,
		"espace-"+strconv.FormatInt(int64(uid), 10), email, uid).Scan(&id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_group_members(user_id, user_group_id, role) VALUES ($1, $2, 'admin')
		ON CONFLICT (user_id, user_group_id) DO UPDATE SET role = 'admin'`, uid, id); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// SpacesOf : les espaces dont le compte est membre, le sien d'abord.
func (s *Store) SpacesOf(ctx context.Context, uid model.ID) ([]Space, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, CASE WHEN g.owner_id = $1 THEN u.email ELSE ou.email END, m.role, g.owner_id = $1,
		(SELECT COUNT(*) FROM monitors mo JOIN domains d ON d.id = mo.domain_id WHERE d.space_id = g.id),
		(SELECT COUNT(*) FROM user_group_members x WHERE x.user_group_id = g.id), g.suspended_at
		FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id AND g.owner_id IS NOT NULL
		JOIN users u ON u.id = $1 JOIN users ou ON ou.id = g.owner_id
		WHERE m.user_id = $1 ORDER BY (g.owner_id = $1) DESC, g.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Space{}
	for rows.Next() {
		var sp Space
		if err := rows.Scan(&sp.ID, &sp.Name, &sp.Role, &sp.Owner, &sp.URLs, &sp.Members, &sp.SuspendedAt); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// SpaceMonitors : le nombre d'URL d'un espace (pour le plafond).
func (s *Store) SpaceMonitors(ctx context.Context, space model.ID) (n int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitors mo JOIN domains d ON d.id = mo.domain_id WHERE d.space_id = $1`, space).Scan(&n)
	return
}

// SpaceRole : le rôle d'un compte dans un espace ("" s'il n'en est pas membre).
func (s *Store) SpaceRole(ctx context.Context, space, uid model.ID) (string, error) {
	var role string
	err := s.DB.QueryRowContext(ctx, `SELECT m.role FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id AND g.owner_id IS NOT NULL
		WHERE m.user_group_id = $1 AND m.user_id = $2`, space, uid).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// SpaceMembers : les membres d'un espace, le propriétaire d'abord.
func (s *Store) SpaceMembers(ctx context.Context, space model.ID) ([]SpaceMember, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.email, m.role, g.owner_id = u.id, u.password_hash IS NULL
		FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id AND g.owner_id IS NOT NULL JOIN users u ON u.id = m.user_id
		WHERE m.user_group_id = $1 ORDER BY (g.owner_id = u.id) DESC, u.email`, space)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SpaceMember{}
	for rows.Next() {
		var m SpaceMember
		if err := rows.Scan(&m.UserID, &m.Email, &m.Role, &m.Owner, &m.Pending); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// AddSpaceMember ajoute une adresse à un espace avec ce rôle. Un compte qui existe est ajouté tel quel ; sinon un compte en attente
// est créé avec l'invitation (digest). created dit s'il a fallu créer le compte. Le rôle d'un membre déjà présent est mis à jour.
func (s *Store) AddSpaceMember(ctx context.Context, space model.ID, email, role, digest string) (u model.User, created bool, err error) {
	if role != "user" && role != "admin" {
		return u, false, invalid("Le rôle est « user » ou « admin ».")
	}
	email = NormEmail(email)
	if email == "" {
		return u, false, invalid("L'adresse mail n'est pas valide.")
	}
	var id model.ID
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&id)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		if u, err = s.CreateUser(ctx, email, nil, digest); err != nil {
			return u, false, err
		}
		id, created = u.ID, true
	default:
		return u, false, err
	}
	// Le propriétaire reste administrateur de son espace, par ce chemin comme par SetSpaceRole.
	var owner bool
	if err = s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_groups WHERE id = $1 AND owner_id = $2)`, space, id).Scan(&owner); err != nil {
		return u, created, err
	}
	if owner {
		return u, false, invalid("Le propriétaire de l'espace en est déjà administrateur.")
	}
	if _, err = s.DB.ExecContext(ctx, `INSERT INTO user_group_members(user_id, user_group_id, role) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, user_group_id) DO UPDATE SET role = EXCLUDED.role`, id, space, role); err != nil {
		return u, created, err
	}
	u, err = s.GetUser(ctx, id)
	return u, created, err
}

// SetSpaceRole change le rôle d'un membre. Le propriétaire reste admin. sql.ErrNoRows si ce n'est pas un membre.
func (s *Store) SetSpaceRole(ctx context.Context, space, uid model.ID, role string) error {
	if role != "user" && role != "admin" {
		return invalid("Le rôle est « user » ou « admin ».")
	}
	var owner model.ID
	if err := s.DB.QueryRowContext(ctx, `SELECT owner_id FROM user_groups WHERE id = $1 AND owner_id IS NOT NULL`, space).Scan(&owner); err != nil {
		return err
	}
	if owner == uid {
		return invalid("Le propriétaire de l'espace reste administrateur.")
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE user_group_members SET role = $3 WHERE user_group_id = $1 AND user_id = $2`, space, uid, role)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// RemoveSpaceMember retire un membre. Le propriétaire ne se retire pas. sql.ErrNoRows si ce n'est pas un membre.
func (s *Store) RemoveSpaceMember(ctx context.Context, space, uid model.ID) error {
	var owner model.ID
	if err := s.DB.QueryRowContext(ctx, `SELECT owner_id FROM user_groups WHERE id = $1 AND owner_id IS NOT NULL`, space).Scan(&owner); err != nil {
		return err
	}
	if owner == uid {
		return invalid("Le propriétaire ne peut pas quitter son espace.")
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM user_group_members WHERE user_group_id = $1 AND user_id = $2`, space, uid)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}
