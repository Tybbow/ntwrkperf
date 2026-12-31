package db

import (
	"context"
	"database/sql"
	"time"

	"monitoring/internal/model"
)

// Utilisation de la plateforme : des nombres par espace et par compte, jamais le contenu. Le nombre de requêtes ne dépend pas du
// nombre de comptes, et toutes lisent le même instant de la base.

// Usage lit l'utilisation sur les 24 heures qui précèdent now.
func (s *Store) Usage(ctx context.Context, now time.Time) (model.Usage, error) {
	now = now.UTC().Truncate(time.Second)
	u := model.Usage{Since: now.Add(-24 * time.Hour), Until: now, Accounts: []model.UsageAccount{}}
	limits, _, _, err := s.SpaceSettings(ctx)
	if err != nil {
		return u, err
	}
	u.MaxURLs = limits.MaxURLs
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return u, err
	}
	defer tx.Rollback()
	each := func(query string, args []any, row func(*sql.Rows) error) error {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := row(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}

	// Les ressources de chaque espace (0 : le site). Les URL d'un espace suspendu comptent comme en pause.
	spaces := map[model.ID]*model.UsageCounts{}
	of := func(space model.ID) *model.UsageCounts {
		c := spaces[space]
		if c == nil {
			c = &model.UsageCounts{}
			spaces[space] = c
		}
		return c
	}
	err = each(`SELECT COALESCE(d.space_id, 0), COUNT(DISTINCT d.id), COUNT(m.id), COUNT(m.id) FILTER (WHERE m.enabled AND sg.id IS NULL),
			MIN(m.interval_seconds) FILTER (WHERE m.enabled AND sg.id IS NULL),
			COUNT(m.id) FILTER (WHERE m.enabled AND sg.id IS NULL AND m.interval_seconds <= 60),
			COUNT(m.id) FILTER (WHERE m.enabled AND sg.id IS NULL AND m.interval_seconds > 60 AND m.interval_seconds <= 300),
			COUNT(m.id) FILTER (WHERE m.enabled AND sg.id IS NULL AND m.interval_seconds > 300 AND m.interval_seconds <= 900),
			COUNT(m.id) FILTER (WHERE m.enabled AND sg.id IS NULL AND m.interval_seconds > 900)
		FROM domains d LEFT JOIN user_groups sg ON sg.id = d.space_id AND sg.suspended_at IS NOT NULL
			LEFT JOIN monitors m ON m.domain_id = d.id GROUP BY 1`, nil, func(rows *sql.Rows) error {
		var space model.ID
		var c model.UsageCounts
		if err := rows.Scan(&space, &c.Domains, &c.URLs, &c.Active, &c.Fastest, &c.Every[0], &c.Every[1], &c.Every[2], &c.Every[3]); err != nil {
			return err
		}
		c.Paused = c.URLs - c.Active
		*of(space) = c
		return nil
	})
	if err != nil {
		return u, err
	}

	// Les contrôles : les heures entières déjà cumulées se lisent dans les cumuls d'une heure, les deux bords dans les mesures
	// brutes. Une heure marquée par une mesure en retard, et les suivantes, se lisent aussi dans les mesures brutes.
	first := u.Since.Truncate(time.Hour)
	if first.Before(u.Since) {
		first = first.Add(time.Hour)
	}
	var last, dirty sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT max(t), (SELECT min(t) FROM rollup_dirty WHERE NOT daily AND t >= $1) FROM checks_hourly`,
		first).Scan(&last, &dirty); err != nil {
		return u, err
	}
	cut := first
	if last.Valid {
		cut = minTime(last.Time.Add(time.Hour), u.Until.Add(-rollupDelay).Truncate(time.Hour))
		if dirty.Valid {
			cut = minTime(cut, dirty.Time)
		}
		if cut.Before(first) {
			cut = first
		}
	}
	err = each(`SELECT COALESCE(d.space_id, 0), SUM(x.n)::bigint FROM (
			SELECT monitor_id, checks AS n FROM checks_hourly WHERE t >= $2 AND t < $3
			UNION ALL SELECT monitor_id, 1 FROM checks WHERE checked_at >= $1 AND checked_at < $2
			UNION ALL SELECT monitor_id, 1 FROM checks WHERE checked_at >= $3 AND checked_at < $4
		) x JOIN monitors m ON m.id = x.monitor_id JOIN domains d ON d.id = m.domain_id GROUP BY 1`,
		[]any{u.Since, first, cut, u.Until}, func(rows *sql.Rows) error {
			var space model.ID
			var n int64
			if err := rows.Scan(&space, &n); err != nil {
				return err
			}
			of(space).Checks = n
			return nil
		})
	if err != nil {
		return u, err
	}
	u.Site = *of(0)

	// Les comptes, tous, avec ou sans surveillance.
	at := map[model.ID]int{}
	err = each(`SELECT u.id, u.email, u.created_at, u.last_login_at, NOT `+activeUser+` FROM users u ORDER BY u.email`, nil,
		func(rows *sql.Rows) error {
			a := model.UsageAccount{Groups: []string{}}
			if err := rows.Scan(&a.ID, &a.Email, &a.CreatedAt, &a.LastLoginAt, &a.Pending); err != nil {
				return err
			}
			at[a.ID] = len(u.Accounts)
			u.Accounts = append(u.Accounts, a)
			return nil
		})
	if err != nil {
		return u, err
	}
	members := map[model.ID]int{}
	err = each(`SELECT m.user_id, g.id, COALESCE(g.owner_id, 0), g.is_admin, g.name, g.suspended_at, g.suspended_by
		FROM user_group_members m JOIN user_groups g ON g.id = m.user_group_id ORDER BY lower(g.name), g.id`, nil, func(rows *sql.Rows) error {
		var user, group, owner model.ID
		var admin bool
		var name, by string
		var suspended *time.Time
		if err := rows.Scan(&user, &group, &owner, &admin, &name, &suspended, &by); err != nil {
			return err
		}
		i, ok := at[user]
		if !ok {
			return nil
		}
		a := &u.Accounts[i]
		switch {
		case owner == 0:
			a.Groups = append(a.Groups, name)
			a.Admin = a.Admin || admin
		case owner == user:
			a.Space = &model.UsageSpace{ID: group, SuspendedAt: suspended, SuspendedBy: by}
		default:
			a.MemberOf++
			members[group]++
		}
		return nil
	})
	if err != nil {
		return u, err
	}
	for i := range u.Accounts {
		if sp := u.Accounts[i].Space; sp != nil {
			sp.Invited = members[sp.ID]
			if c := spaces[sp.ID]; c != nil {
				sp.UsageCounts = *c
			}
		}
	}
	err = each(`SELECT u.id, s.all_domains,
			(SELECT COUNT(*) FROM subscriptions x JOIN domains d ON d.id = x.domain_id WHERE x.subscriber_id = s.id AND d.space_id IS NULL),
			(SELECT COUNT(*) FROM subscriber_groups g WHERE g.subscriber_id = s.id),
			(SELECT COUNT(*) FROM subscriptions x JOIN domains d ON d.id = x.domain_id WHERE x.subscriber_id = s.id AND d.space_id IS NOT NULL)
		FROM subscribers s JOIN users u ON u.email = s.email`, nil, func(rows *sql.Rows) error {
		var user model.ID
		var x model.UsageSubs
		if err := rows.Scan(&user, &x.All, &x.Domains, &x.Groups, &x.SpaceDomains); err != nil {
			return err
		}
		if i, ok := at[user]; ok {
			u.Accounts[i].Subscriptions = &x
		}
		return nil
	})
	if err != nil {
		return u, err
	}
	err = each(`SELECT user_id, max(last_used_at) FROM user_api_keys GROUP BY user_id`, nil, func(rows *sql.Rows) error {
		var user model.ID
		var last *time.Time
		if err := rows.Scan(&user, &last); err != nil {
			return err
		}
		if i, ok := at[user]; ok {
			u.Accounts[i].LastKeyUsedAt = last
		}
		return nil
	})
	return u, err
}

// HiddenURLs : les URL privées d'espaces que l'administration ne liste pas, et le nombre d'espaces où elles sont.
func (s *Store) HiddenURLs(ctx context.Context) (urls, spaces int, err error) {
	p, ok := perimeterOf(ctx)
	if !ok {
		return 0, 0, nil
	}
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COUNT(DISTINCT d.space_id) FROM monitors m JOIN domains d ON d.id = m.domain_id
		WHERE d.space_id IS NOT NULL AND NOT (d.id = ANY($1))`, p.DomainIDs()).Scan(&urls, &spaces)
	return urls, spaces, err
}
