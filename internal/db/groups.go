package db

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode/utf8"

	"monitoring/internal/model"
)

// Groupes de domaines (voir domain_groups dans schema.sql).

const (
	maxGroupName = 60
	maxGroups    = 200
)

// ListGroups : tous les groupes par nom, chacun avec son parent, ses domaines et ceux de ses sous-groupes (voir
// model.FillGroupTree).
func (s *Store) ListGroups(ctx context.Context) ([]model.Group, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.name, g.created_at, g.parent_id, m.domain_id,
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
			g      model.Group
			d, par sql.NullInt64
		)
		a := &g.Alerts
		if err := rows.Scan(&g.ID, &g.Name, &g.CreatedAt, &par, &d, &a.Down, &a.Slow, &a.DownDomain, &a.DownGroup, &a.SlowDomain, &a.SlowGroup); err != nil {
			return nil, err
		}
		if par.Valid {
			p := model.ID(par.Int64)
			g.ParentID = &p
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
				if p.Admin { // l'administration sait qu'il y en a, pas lesquels
					out[len(out)-1].HiddenDomains++
				}
				continue // un domaine du groupe que le compte ne voit pas
			}
			last := &out[len(out)-1]
			last.DomainIDs = append(last.DomainIDs, model.ID(d.Int64))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	model.FillGroupTree(out)
	return out, nil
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

// CreateGroup crée un groupe vide, au premier niveau ou dans parent. Le nom est unique, sans tenir compte des majuscules.
func (s *Store) CreateGroup(ctx context.Context, name string, parent *model.ID) (model.Group, error) {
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
	if err != nil || parent == nil {
		return g, err
	}
	created, err := s.SetGroupParent(ctx, g.ID, parent)
	if err != nil {
		s.DB.ExecContext(ctx, `DELETE FROM domain_groups WHERE id = $1`, g.ID) // le parent est refusé : rien n'est créé
		return model.Group{}, err
	}
	return created, nil
}

// groupTreeLock : les déplacements de groupes passent un par un, pour qu'aucun couple ne forme une boucle ni ne dépasse la
// profondeur permise.
const groupTreeLock = 727277

// SetGroupParent range le groupe dans parent (nil : au premier niveau). Refusé si parent est le groupe lui-même ou l'un de ses
// sous-groupes (une boucle), ou si le groupe et ses sous-groupes dépasseraient trois niveaux.
func (s *Store) SetGroupParent(ctx context.Context, id model.ID, parent *model.ID) (model.Group, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Group{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, groupTreeLock); err != nil {
		return model.Group{}, err
	}
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM domain_groups WHERE id = $1`, id).Scan(&exists); err != nil {
		return model.Group{}, err // sql.ErrNoRows : groupe introuvable
	}
	if parent != nil {
		if *parent == id {
			return model.Group{}, invalid("un groupe ne peut pas se contenir lui-même")
		}
		// Profondeur du parent (1 : premier niveau) et hauteur du groupe déplacé (1 : sans sous-groupe).
		var depth int
		err := tx.QueryRowContext(ctx, `WITH RECURSIVE up(id, parent_id, n) AS (
				SELECT id, parent_id, 1 FROM domain_groups WHERE id = $1
				UNION ALL SELECT g.id, g.parent_id, up.n + 1 FROM up JOIN domain_groups g ON g.id = up.parent_id WHERE up.n < 10
			) SELECT max(n) FROM up`, *parent).Scan(&depth)
		if err != nil || depth == 0 {
			return model.Group{}, invalid("le groupe parent n'existe pas")
		}
		var inside bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM domain_group_tree WHERE ancestor_id = $1 AND group_id = $2)`,
			id, *parent).Scan(&inside); err != nil {
			return model.Group{}, err
		}
		if inside {
			return model.Group{}, invalid("un groupe ne peut pas aller dans l'un de ses sous-groupes")
		}
		var height int
		if err := tx.QueryRowContext(ctx, `WITH RECURSIVE down(id, n) AS (
				SELECT id, 1 FROM domain_groups WHERE id = $1
				UNION ALL SELECT g.id, down.n + 1 FROM down JOIN domain_groups g ON g.parent_id = down.id WHERE down.n < 10
			) SELECT max(n) FROM down`, id).Scan(&height); err != nil {
			return model.Group{}, err
		}
		if depth+height > model.MaxGroupDepth {
			return model.Group{}, invalid("trois niveaux de groupes au plus : un groupe, ses sous-groupes et les leurs")
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE domain_groups SET parent_id = $2 WHERE id = $1`, id, parent); err != nil {
		return model.Group{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Group{}, err
	}
	return s.group(ctx, id)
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

// DeleteGroup supprime le groupe, pas ses domaines. Ses sous-groupes remontent au premier niveau.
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

// SetGroupDomains remplace les domaines du groupe par cette liste. Un identifiant qui n'est pas un domaine est refusé, comme
// l'ajout du domaine d'un espace : un groupe s'ouvre à des comptes qui ne sont pas membres de cet espace.
func (s *Store) SetGroupDomains(ctx context.Context, id model.ID, domainIDs []model.ID) (model.Group, error) {
	kept := domainIDs
	// Une liste complète ne retire pas ce que son auteur ne voit pas : ces domaines ne figurent pas dans ce qu'il a lu.
	if p, ok := perimeterOf(ctx); ok {
		rows, err := s.DB.QueryContext(ctx, `SELECT domain_id FROM domain_group_members WHERE group_id = $1`, id)
		if err != nil {
			return model.Group{}, err
		}
		defer rows.Close()
		kept = slices.Clone(domainIDs)
		for rows.Next() {
			var d model.ID
			if err := rows.Scan(&d); err != nil {
				return model.Group{}, err
			}
			if !p.Read[d] {
				kept = append(kept, d)
			}
		}
		if err := rows.Err(); err != nil {
			return model.Group{}, err
		}
	}
	return s.groupDomains(ctx, id, domainIDs, `DELETE FROM domain_group_members WHERE group_id = $1 AND domain_id <> ALL($2::bigint[])`, kept)
}

// ChangeGroupDomains ajoute et retire ces domaines, et laisse tous les autres : un domaine que l'appelant ne connaît pas reste dans le groupe.
func (s *Store) ChangeGroupDomains(ctx context.Context, id model.ID, add, remove []model.ID) (model.Group, error) {
	return s.groupDomains(ctx, id, add, `DELETE FROM domain_group_members WHERE group_id = $1 AND domain_id = ANY($2::bigint[])`, remove)
}

// groupDomains retire des domaines du groupe (requête del, sur la liste dels), puis y met ceux de add, en une transaction.
func (s *Store) groupDomains(ctx context.Context, id model.ID, add []model.ID, del string, dels []model.ID) (model.Group, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Group{}, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, `SELECT true FROM domain_groups WHERE id = $1 FOR UPDATE`, id).Scan(&exists); err != nil {
		return model.Group{}, err // sql.ErrNoRows : groupe introuvable
	}
	ids := make([]int64, 0, len(add))
	seen := map[model.ID]bool{}
	for _, d := range add {
		if !seen[d] {
			seen[d] = true
			ids = append(ids, int64(d))
		}
	}
	gone := make([]int64, 0, len(dels)) // jamais nil : « <> ALL(NULL) » ne retirerait rien
	for _, d := range dels {
		gone = append(gone, int64(d))
	}
	var found, spaces int
	if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE d.space_id IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM domain_group_members m WHERE m.group_id = $2 AND m.domain_id = d.id))
		FROM domains d WHERE d.id = ANY($1)`, ids, id).Scan(&found, &spaces); err != nil {
		return model.Group{}, err
	}
	if found != len(ids) {
		return model.Group{}, invalid("un des domaines n'existe pas")
	}
	if spaces > 0 { // ajouté maintenant : un domaine d'espace déjà dans le groupe peut y rester
		return model.Group{}, invalid("Un domaine d'espace ne rejoint pas les groupes du site.")
	}
	if _, err := tx.ExecContext(ctx, del, id, gone); err != nil {
		return model.Group{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO domain_group_members (group_id, domain_id) SELECT $1, unnest($2::bigint[])
		ON CONFLICT DO NOTHING`, id, ids); err != nil {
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
