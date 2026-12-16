package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5/pgconn"

	"monitoring/internal/model"
)

// isUnique : la base a refusé un doublon (contrainte d'unicité).
func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// Comptes et groupes d'utilisateurs. Le groupe administrateur voit et gère tout. (Les droits des autres groupes sur les groupes de
// domaines viennent avec le filtrage du périmètre.)

const (
	InviteTTL  = 7 * 24 * time.Hour
	SessionTTL = 12 * time.Hour
)

// ErrBadLogin : adresse inconnue, mot de passe faux ou compte en attente (même erreur, pour ne rien révéler).
var ErrBadLogin = errors.New("adresse ou mot de passe incorrect")

// NormEmail met l'adresse en minuscules et vérifie sa forme ; "" si elle est invalide.
func NormEmail(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return ""
	}
	return s
}

// ---- groupes d'utilisateurs ----

// ListUserGroups : tous les groupes d'utilisateurs, l'administrateur d'abord, avec les groupes de domaines qu'ils voient.
func (s *Store) ListUserGroups(ctx context.Context) ([]model.UserGroup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.name, g.description, g.is_admin, g.created_at,
		(SELECT count(*) FROM user_group_members m WHERE m.user_group_id = g.id)
		FROM user_groups g WHERE g.owner_id IS NULL ORDER BY g.is_admin DESC, lower(g.name)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.UserGroup{}
	pos := map[model.ID]int{}
	for rows.Next() {
		var g model.UserGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.Admin, &g.CreatedAt, &g.Members); err != nil {
			return nil, err
		}
		g.Access = []model.GroupAccess{}
		pos[g.ID] = len(out)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	acc, err := s.DB.QueryContext(ctx, `SELECT user_group_id, group_id, level FROM user_group_access ORDER BY group_id`)
	if err != nil {
		return nil, err
	}
	defer acc.Close()
	for acc.Next() {
		var ug model.ID
		var a model.GroupAccess
		if err := acc.Scan(&ug, &a.GroupID, &a.Level); err != nil {
			return nil, err
		}
		if i, ok := pos[ug]; ok {
			out[i].Access = append(out[i].Access, a)
		}
	}
	return out, acc.Err()
}

// SaveUserGroup crée (id = 0) ou modifie un groupe d'utilisateurs et ses accès. Le groupe administrateur garde son nom et voit
// tout : seul son texte change. Un groupe de domaines inconnu, ou un niveau inconnu, est refusé.
func (s *Store) SaveUserGroup(ctx context.Context, id model.ID, name, desc string, access []model.GroupAccess) (model.ID, error) {
	name, desc = strings.TrimSpace(name), strings.TrimSpace(desc)
	if name == "" || len([]rune(name)) > 60 {
		return 0, invalid("Le nom du groupe doit faire de 1 à 60 caractères.")
	}
	if len([]rune(desc)) > 300 {
		return 0, invalid("La description est limitée à 300 caractères.")
	}
	for _, a := range access {
		if a.Level != "read" && a.Level != "manage" {
			return 0, invalid("Le niveau d'accès est « read » ou « manage ».")
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	isAdmin := false
	if id == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO user_groups(name, description) VALUES($1, $2) RETURNING id`, name, desc).Scan(&id)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT is_admin FROM user_groups WHERE id = $1`, id).Scan(&isAdmin)
		if err == nil {
			if isAdmin {
				_, err = tx.ExecContext(ctx, `UPDATE user_groups SET description = $2 WHERE id = $1`, id, desc)
			} else {
				_, err = tx.ExecContext(ctx, `UPDATE user_groups SET name = $2, description = $3 WHERE id = $1`, id, name, desc)
			}
		}
	}
	if err != nil {
		if isUnique(err) {
			return 0, invalid("Un groupe porte déjà ce nom.")
		}
		return 0, err
	}
	if !isAdmin {
		if _, err = tx.ExecContext(ctx, `DELETE FROM user_group_access WHERE user_group_id = $1`, id); err != nil {
			return 0, err
		}
		for _, a := range access {
			res, err := tx.ExecContext(ctx, `INSERT INTO user_group_access(user_group_id, group_id, level)
				SELECT $1, id, $3 FROM domain_groups WHERE id = $2
				ON CONFLICT (user_group_id, group_id) DO UPDATE SET level = EXCLUDED.level`, id, a.GroupID, a.Level)
			if err != nil {
				return 0, err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return 0, invalid("Un des groupes de domaines n'existe pas.")
			}
		}
	}
	return id, tx.Commit()
}

// DeleteUserGroup supprime un groupe d'utilisateurs (jamais le groupe administrateur). sql.ErrNoRows si inconnu.
func (s *Store) DeleteUserGroup(ctx context.Context, id model.ID) error {
	var isAdmin bool
	if err := s.DB.QueryRowContext(ctx, `SELECT is_admin FROM user_groups WHERE id = $1`, id).Scan(&isAdmin); err != nil {
		return err
	}
	if isAdmin {
		return invalid("Le groupe des administrateurs ne se supprime pas.")
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM user_groups WHERE id = $1`, id)
	return err
}

// ---- utilisateurs ----

const userCols = `u.id, u.email, u.password_hash IS NULL AND NOT EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = u.id), u.last_login_at, u.created_at,
	COALESCE(bool_or(g.is_admin), false), u.display_name`

func scanUser(sc interface{ Scan(...any) error }) (u model.User, err error) {
	var last sql.NullTime
	err = sc.Scan(&u.ID, &u.Email, &u.Pending, &last, &u.CreatedAt, &u.Admin, &u.DisplayName)
	if last.Valid {
		u.LastLoginAt = &last.Time
	}
	u.Groups = []model.UserGroup{}
	return
}

// fillGroups ajoute à chaque utilisateur ses groupes (nom et identifiant seulement).
func (s *Store) fillGroups(ctx context.Context, users []model.User) error {
	if len(users) == 0 {
		return nil
	}
	pos := map[model.ID]int{}
	for i, u := range users {
		pos[u.ID] = i
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.user_id, g.id, g.name, g.is_admin FROM user_group_members m
		JOIN user_groups g ON g.id = m.user_group_id WHERE g.owner_id IS NULL ORDER BY g.is_admin DESC, lower(g.name)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var uid model.ID
		var g model.UserGroup
		if err := rows.Scan(&uid, &g.ID, &g.Name, &g.Admin); err != nil {
			return err
		}
		if i, ok := pos[uid]; ok {
			users[i].Groups = append(users[i].Groups, g)
		}
	}
	return rows.Err()
}

// ListUsers : tous les comptes, les plus anciens d'abord.
func (s *Store) ListUsers(ctx context.Context) ([]model.User, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+userCols+` FROM users u
		LEFT JOIN user_group_members m ON m.user_id = u.id LEFT JOIN user_groups g ON g.id = m.user_group_id
		GROUP BY u.id ORDER BY u.created_at, u.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.fillGroups(ctx, out)
}

func (s *Store) getUser(ctx context.Context, where string, arg any) (model.User, error) {
	u, err := scanUser(s.DB.QueryRowContext(ctx, `SELECT `+userCols+` FROM users u
		LEFT JOIN user_group_members m ON m.user_id = u.id LEFT JOIN user_groups g ON g.id = m.user_group_id
		WHERE `+where+` GROUP BY u.id`, arg))
	if err != nil {
		return u, err
	}
	list := []model.User{u}
	if err := s.fillGroups(ctx, list); err != nil {
		return u, err
	}
	return list[0], nil
}

// GetUser : un compte (sql.ErrNoRows si inconnu).
func (s *Store) GetUser(ctx context.Context, id model.ID) (model.User, error) {
	return s.getUser(ctx, `u.id = $1`, id)
}

// CreateUser crée un compte en attente d'invitation, dans les groupes donnés, et renvoie le jeton d'invitation (digest = son
// empreinte, déjà calculée par l'appelant : la base ne voit jamais le jeton).
func (s *Store) CreateUser(ctx context.Context, email string, groups []model.ID, digest string) (model.User, error) {
	email = NormEmail(email)
	if email == "" {
		return model.User{}, invalid("L'adresse mail n'est pas valide.")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.User{}, err
	}
	defer tx.Rollback()
	var id model.ID
	if err := tx.QueryRowContext(ctx, `INSERT INTO users(email) VALUES($1) RETURNING id`, email).Scan(&id); err != nil {
		if isUnique(err) {
			return model.User{}, invalid("Un compte existe déjà pour cette adresse.")
		}
		return model.User{}, err
	}
	if err := setMembers(ctx, tx, id, groups); err != nil {
		return model.User{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO user_invites(token_digest, user_id, expires_at) VALUES($1, $2, $3)`,
		digest, id, time.Now().Add(InviteTTL)); err != nil {
		return model.User{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.User{}, err
	}
	return s.GetUser(ctx, id)
}

// setMembers remplace les groupes d'utilisateurs du site d'un compte. Ses espaces (le sien, ceux où il est membre) ne sont pas
// des groupes du site : ils ne sont ni retirés ni ajoutés ici.
func setMembers(ctx context.Context, tx *sql.Tx, uid model.ID, groups []model.ID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_group_members WHERE user_id = $1
		AND user_group_id IN (SELECT id FROM user_groups WHERE owner_id IS NULL)`, uid); err != nil {
		return err
	}
	for _, g := range groups {
		var one int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM user_groups WHERE id = $1 AND owner_id IS NULL`, g).Scan(&one); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return invalid("Un des groupes n'existe pas.")
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO user_group_members(user_id, user_group_id) VALUES($1, $2) ON CONFLICT DO NOTHING`, uid, g); err != nil {
			return err
		}
	}
	return nil
}

// Le dernier administrateur : les changements qui peuvent retirer un administrateur (groupes d'un compte, suppression d'un
// compte) passent l'un après l'autre sous ce verrou, dans leur transaction. Sans lui, deux administrateurs qui se retirent
// mutuellement au même moment verraient chacun l'autre encore là.
const adminLock = 727275

// activeUser : un compte qui peut se connecter (mot de passe choisi, ou identité Google ou Microsoft liée), comme Pending dans userCols.
const activeUser = `(u.password_hash IS NOT NULL OR EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = u.id))`

// admins : combien de comptes actifs sont administrateurs, en ignorant le compte `except`.
func admins(ctx context.Context, q querier, except model.ID) (n int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(DISTINCT u.id) FROM users u
		JOIN user_group_members m ON m.user_id = u.id JOIN user_groups g ON g.id = m.user_group_id AND g.is_admin
		WHERE `+activeUser+` AND u.id <> $1`, except).Scan(&n)
	return
}

// activeAdmin : le compte est-il un administrateur actif ? Lu dans la transaction.
func activeAdmin(ctx context.Context, q querier, id model.ID) (bool, error) {
	var yes bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users u
		JOIN user_group_members m ON m.user_id = u.id JOIN user_groups g ON g.id = m.user_group_id AND g.is_admin
		WHERE u.id = $1 AND `+activeUser+`)`, id).Scan(&yes)
	return yes, err
}

// keepAnAdmin : dans une transaction qui va retirer `id` des administrateurs (ou le supprimer), prend le verrou puis refuse si
// c'est le dernier administrateur actif.
func keepAnAdmin(ctx context.Context, tx *sql.Tx, id model.ID) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, adminLock); err != nil {
		return err
	}
	if was, err := activeAdmin(ctx, tx, id); err != nil || !was {
		return err
	}
	n, err := admins(ctx, tx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid("Il faut garder au moins un administrateur.")
	}
	return nil
}

// SetUserGroups remplace les groupes d'un compte. On ne peut pas retirer le dernier administrateur actif.
func (s *Store) SetUserGroups(ctx context.Context, id model.ID, groups []model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return sql.ErrNoRows
	}
	var keepsAdmin bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_groups WHERE is_admin AND id = ANY($1))`, groups).Scan(&keepsAdmin); err != nil {
		return err
	}
	if !keepsAdmin {
		if err := keepAnAdmin(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := setMembers(ctx, tx, id, groups); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteUser supprime un compte (et ses sessions). On ne supprime pas le dernier administrateur actif.
func (s *Store) DeleteUser(ctx context.Context, id model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteUserTx(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// deleteUserTx : DeleteUser dans une transaction déjà ouverte. sql.ErrNoRows si le compte n'existe pas.
func deleteUserTx(ctx context.Context, tx *sql.Tx, id model.ID) error {
	if err := keepAnAdmin(ctx, tx, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---- invitations ----

// NewInvite remplace les invitations d'un compte par une nouvelle (renvoi du mail). sql.ErrNoRows si le compte est inconnu.
func (s *Store) NewInvite(ctx context.Context, id model.ID, digest string) (email string, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, `SELECT email FROM users WHERE id = $1`, id).Scan(&email); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM user_invites WHERE user_id = $1`, id); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO user_invites(token_digest, user_id, expires_at) VALUES($1, $2, $3)`,
		digest, id, time.Now().Add(InviteTTL)); err != nil {
		return "", err
	}
	return email, tx.Commit()
}

// InviteEmail : l'adresse d'une invitation valide (pour l'afficher sur la page), sql.ErrNoRows sinon.
func (s *Store) InviteEmail(ctx context.Context, digest string) (email string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT u.email FROM user_invites i JOIN users u ON u.id = i.user_id
		WHERE i.token_digest = $1 AND i.expires_at > now()`, digest).Scan(&email)
	return
}

// AcceptInvite fixe le mot de passe (déjà haché) d'un compte invité, consomme l'invitation et ferme ses anciennes sessions.
// sql.ErrNoRows si l'invitation est inconnue, périmée ou déjà utilisée.
func (s *Store) AcceptInvite(ctx context.Context, digest, hash string) (model.ID, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var uid model.ID
	if err = tx.QueryRowContext(ctx, `DELETE FROM user_invites WHERE token_digest = $1 AND expires_at > now() RETURNING user_id`, digest).Scan(&uid); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET password_hash = $2 WHERE id = $1`, uid, hash); err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, uid); err != nil {
		return 0, err
	}
	return uid, tx.Commit()
}

// ---- connexion ----

// PasswordHash : l'empreinte d'un compte actif ; ErrBadLogin si l'adresse est inconnue ou le compte en attente.
func (s *Store) PasswordHash(ctx context.Context, email string) (model.ID, string, error) {
	var id model.ID
	var h sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE email = $1`, NormEmail(email)).Scan(&id, &h)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !h.Valid) {
		return 0, "", ErrBadLogin
	}
	return id, h.String, err
}

// OpenSession enregistre une session pour un compte et purge les sessions périmées.
func (s *Store) OpenSession(ctx context.Context, uid model.ID, digest string) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM user_sessions WHERE expires_at < now()`); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO user_sessions(token_digest, user_id, expires_at) VALUES($1, $2, $3)`,
		digest, uid, time.Now().Add(SessionTTL)); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, uid)
	return err
}

// SessionUser : le compte d'une session valide, sql.ErrNoRows sinon.
func (s *Store) SessionUser(ctx context.Context, digest string) (model.User, error) {
	var id model.ID
	if err := s.DB.QueryRowContext(ctx, `SELECT user_id FROM user_sessions WHERE token_digest = $1 AND expires_at > now()`, digest).Scan(&id); err != nil {
		return model.User{}, err
	}
	return s.GetUser(ctx, id)
}

// CloseSession ferme une session (sans erreur si elle n'existe plus).
func (s *Store) CloseSession(ctx context.Context, digest string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_digest = $1`, digest)
	return err
}

// DisplayNameMax : longueur d'un pseudo, en caractères.
const DisplayNameMax = 30

// NormalizeDisplayName met un pseudo en forme (espaces rognés et réduits) et le vérifie : 2 à 30 caractères, des lettres,
// des chiffres, des espaces et . _ ' -. Vide est permis : la personne n'en a pas.
func NormalizeDisplayName(raw string) (string, error) {
	name := strings.Join(strings.Fields(raw), " ")
	if name == "" {
		return "", nil
	}
	n := 0
	for _, r := range name {
		n++
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" ._'-", r) {
			return "", invalid("Le pseudo ne peut contenir que des lettres, des chiffres, des espaces et . _ ' -")
		}
	}
	if n < 2 || n > DisplayNameMax {
		return "", invalid(fmt.Sprintf("Le pseudo fait de 2 à %d caractères.", DisplayNameMax))
	}
	return name, nil
}

// SetDisplayName enregistre le pseudo d'un compte (vide : l'efface).
func (s *Store) SetDisplayName(ctx context.Context, uid model.ID, raw string) error {
	name, err := NormalizeDisplayName(raw)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE users SET display_name = $2 WHERE id = $1`, uid, name)
	return err
}
