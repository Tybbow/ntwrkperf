package db

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"monitoring/internal/model"
)

// Groupes de domaines (voir domain_groups dans schema.sql).

const (
	maxGroupName = 60
	maxGroups    = 200
)

// ListGroups : tous les groupes par nom, chacun avec les domaines qu'il réunit.
func (s *Store) ListGroups(ctx context.Context) ([]model.Group, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.name, g.created_at, m.domain_id,
			g.alert_down, g.alert_slow, g.down_domain_rule, g.down_group_rule, g.slow_domain_rule, g.slow_group_rule
		FROM domain_groups g LEFT JOIN domain_group_members m ON m.group_id = g.id
		ORDER BY lower(g.name), g.id, m.domain_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Group{}
	for rows.Next() {
		var (
			g model.Group
			d sql.NullInt64
		)
		a := &g.Alerts
		if err := rows.Scan(&g.ID, &g.Name, &g.CreatedAt, &d, &a.Down, &a.Slow, &a.DownDomain, &a.DownGroup, &a.SlowDomain, &a.SlowGroup); err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.GroupsAll && !p.Groups[g.ID] {
			continue // groupe hors du périmètre du compte
		}
		if n := len(out); n == 0 || out[n-1].ID != g.ID {
			g.DomainIDs = []model.ID{}
			out = append(out, g)
		}
		if d.Valid {
			if p, ok := perimeterOf(ctx); ok && !p.Read[model.ID(d.Int64)] {
				continue // un domaine du groupe que le compte ne voit pas
			}
			last := &out[len(out)-1]
			last.DomainIDs = append(last.DomainIDs, model.ID(d.Int64))
		}
	}
	return out, rows.Err()
}

// cleanGroupName : espaces de début, de fin et doublons retirés, longueur vérifiée.
func cleanGroupName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch n := utf8.RuneCountInString(name); {
	case n == 0:
		return "", invalid("le nom du groupe est obligatoire")
	case n > maxGroupName:
		return "", invalid("le nom du groupe fait 60 caractères au plus")
	}
	return name, nil
}

// CreateGroup crée un groupe vide. Le nom est unique, sans tenir compte des majuscules.
func (s *Store) CreateGroup(ctx context.Context, name string) (model.Group, error) {
	name, err := cleanGroupName(name)
	if err != nil {
		return model.Group{}, err
	}
	var count int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM domain_groups`).Scan(&count); err != nil {
		return model.Group{}, err
	}
	if count >= maxGroups {
		return model.Group{}, invalid("200 groupes au plus : supprimez-en un avant d'en créer")
	}
	g := model.Group{Name: name, DomainIDs: []model.ID{}, Alerts: model.GroupAlerts{
		DownDomain: model.RuleAny, DownGroup: model.RuleAny, SlowDomain: model.RuleAny, SlowGroup: model.RuleAny}}
	err = s.DB.QueryRowContext(ctx, `INSERT INTO domain_groups (name) VALUES ($1) RETURNING id, created_at`, name).Scan(&g.ID, &g.CreatedAt)
	if err != nil && strings.Contains(err.Error(), "domain_groups_name_key") {
		return model.Group{}, invalid("un groupe porte déjà ce nom")
	}
	return g, err
}

// RenameGroup change le nom du groupe, sans toucher à ses domaines. Même règles qu'à la création.
func (s *Store) RenameGroup(ctx context.Context, id model.ID, name string) (model.Group, error) {
	name, err := cleanGroupName(name)
	if err != nil {
		return model.Group{}, err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE domain_groups SET name = $2 WHERE id = $1`, id, name)
	if err != nil && strings.Contains(err.Error(), "domain_groups_name_key") {
		return model.Group{}, invalid("un groupe porte déjà ce nom")
	}
	if err != nil {
		return model.Group{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Group{}, sql.ErrNoRows
	}
	return s.group(ctx, id)
}

// DeleteGroup supprime le groupe, pas ses domaines.
func (s *Store) DeleteGroup(ctx context.Context, id model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM domain_groups WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// SetGroupDomains remplace les domaines du groupe par cette liste. Un identifiant qui n'est pas un domaine est refusé.
func (s *Store) SetGroupDomains(ctx context.Context, id model.ID, domainIDs []model.ID) (model.Group, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Group{}, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM domain_groups WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return model.Group{}, err // sql.ErrNoRows : groupe introuvable
	}
	ids := make([]int64, 0, len(domainIDs))
	seen := map[model.ID]bool{}
	for _, d := range domainIDs {
		if !seen[d] {
			seen[d] = true
			ids = append(ids, int64(d))
		}
	}
	var found int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM domains WHERE id = ANY($1)`, ids).Scan(&found); err != nil {
		return model.Group{}, err
	}
	if found != len(ids) {
		return model.Group{}, invalid("un des domaines n'existe pas")
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM domain_group_members WHERE group_id = $1`, id); err != nil {
		return model.Group{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO domain_group_members (group_id, domain_id) SELECT $1, unnest($2::bigint[])`, id, ids); err != nil {
		return model.Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Group{}, err
	}
	return s.group(ctx, id)
}

// group : un groupe avec ses domaines.
func (s *Store) group(ctx context.Context, id model.ID) (model.Group, error) {
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return model.Group{}, err
	}
	for _, g := range groups {
		if g.ID == id {
			return g, nil
		}
	}
	return model.Group{}, sql.ErrNoRows
}

// SetGroupAlerts enregistre les règles d'alerte du groupe. Les règles doivent valoir « any » ou « all ».
func (s *Store) SetGroupAlerts(ctx context.Context, id model.ID, a model.GroupAlerts) (model.Group, error) {
	for _, r := range []string{a.DownDomain, a.DownGroup, a.SlowDomain, a.SlowGroup} {
		if !model.ValidRule(r) {
			return model.Group{}, invalid("règle inconnue : any (un seul suffit) ou all (tous ensemble)")
		}
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE domain_groups SET alert_down = $2, alert_slow = $3, down_domain_rule = $4,
		down_group_rule = $5, slow_domain_rule = $6, slow_group_rule = $7 WHERE id = $1`,
		id, a.Down, a.Slow, a.DownDomain, a.DownGroup, a.SlowDomain, a.SlowGroup)
	if err != nil {
		return model.Group{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Group{}, sql.ErrNoRows
	}
	return s.group(ctx, id)
}

// GetGroup : un groupe avec ses domaines et ses règles d'alerte (sql.ErrNoRows s'il n'existe pas).
func (s *Store) GetGroup(ctx context.Context, id model.ID) (model.Group, error) {
	return s.group(ctx, id)
}

// GroupsExist vérifie que tous ces groupes existent (ErrInvalid sinon) : à l'ajout d'une URL, avant de rien créer.
func (s *Store) GroupsExist(ctx context.Context, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	seen := map[model.ID]bool{}
	list := make([]int64, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			list = append(list, int64(id))
		}
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM domain_groups WHERE id = ANY($1)`, list).Scan(&n); err != nil {
		return err
	}
	if n != len(list) {
		return invalid("un des groupes n'existe pas")
	}
	return nil
}

// AddDomainToGroups verse le domaine dans ces groupes, en gardant ses autres groupes (et ceux qu'il a déjà dans cette liste).
func (s *Store) AddDomainToGroups(ctx context.Context, domainID model.ID, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	list := make([]int64, len(ids))
	for i, id := range ids {
		list[i] = int64(id)
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO domain_group_members (group_id, domain_id)
		SELECT g, $2 FROM unnest($1::bigint[]) AS g ON CONFLICT DO NOTHING`, list, domainID)
	return err
}
