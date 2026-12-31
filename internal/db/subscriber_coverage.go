package db

import (
	"context"
	"database/sql"
	"slices"

	"monitoring/internal/model"
)

// SubscribersWithCoverage : les abonnés de l'administration, avec ce que leurs abonnements actifs touchent parmi les domaines du
// site. Les droits suivent la même règle qu'à l'envoi. Deux lectures de plus, quel que soit le nombre d'abonnés. only non nul :
// cet abonné seul, avec les noms des domaines qui lui viennent des groupes.
func (s *Store) SubscribersWithCoverage(ctx context.Context, only model.ID) ([]model.Subscriber, error) {
	list, err := s.ListSubscribers(ctx)
	if err != nil {
		return nil, err
	}
	if only != 0 {
		list = slices.DeleteFunc(list, func(x model.Subscriber) bool { return x.ID != only })
	}
	rights, err := s.SubscriberRights(ctx)
	if err != nil {
		return nil, err
	}

	type domain struct {
		id   model.ID
		name string
		urls int
	}
	var site []domain
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.name, count(m.id) FROM domains d LEFT JOIN monitors m ON m.domain_id = d.id
		WHERE d.space_id IS NULL GROUP BY d.id ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d domain
		if err := rows.Scan(&d.id, &d.name, &d.urls); err != nil {
			return nil, err
		}
		site = append(site, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	members := map[model.ID][]model.ID{} // chaque groupe, avec les domaines de ses sous-groupes
	groups, err := s.DB.QueryContext(ctx, `SELECT g.id, m.domain_id FROM domain_groups g
		LEFT JOIN domain_group_all_members m ON m.group_id = g.id`)
	if err != nil {
		return nil, err
	}
	defer groups.Close()
	for groups.Next() {
		var g model.ID
		var d sql.NullInt64
		if err := groups.Scan(&g, &d); err != nil {
			return nil, err
		}
		if d.Valid {
			members[g] = append(members[g], model.ID(d.Int64))
		} else {
			members[g] = append(members[g], 0)
		}
	}
	if err := groups.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		sub := rights.Mark(list[i])
		c := &model.SubscriberCoverage{}
		direct := map[model.ID]bool{}
		for _, d := range sub.Domains {
			if !d.Suspended {
				direct[d.ID] = true
			}
		}
		inherited := map[model.ID]bool{}
		for g, ids := range members {
			chosen := slices.ContainsFunc(sub.Groups, func(x model.GroupRef) bool { return x.ID == g && !x.Suspended })
			if chosen {
				for _, d := range ids {
					inherited[d] = true
				}
			}
			if chosen || sub.AllDomains && (sub.AllGranted || rights.seesGroup(sub.Email, g)) {
				c.Groups++
			}
		}
		for _, d := range site {
			switch {
			case direct[d.id] || sub.AllDomains && rights.Domain(sub, d.id):
			case inherited[d.id]:
				c.Inherited++
				if only != 0 {
					c.InheritedNames = append(c.InheritedNames, d.name)
				}
			default:
				continue
			}
			c.Domains++
			c.URLs += d.urls
		}
		sub.Coverage = c
		list[i] = sub
	}
	return list, nil
}
