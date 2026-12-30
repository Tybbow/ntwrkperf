package db

import (
	"context"

	"monitoring/internal/model"
)

// Vue d'ensemble des alertes de groupe, pour la page « Alertes par groupe » de l'administration (lecture seule). Elle réunit ce qui
// est réglé sur chaque groupe, ce que les URL alertent par elles-mêmes, et ceux qui reçoivent : connecteurs et abonnés. Les
// destinataires sont des données privées : seul l'administration y accède.

// AlertRecipient : un connecteur qui reçoit les alertes.
type AlertRecipient struct {
	ID      model.ID `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Enabled bool     `json:"enabled"`
}

// URLAlerts : les URL actives d'un ensemble de domaines et ce qu'elles alertent par leurs propres cases.
type URLAlerts struct {
	Domains   int `json:"domains"`
	URLs      int `json:"urls"`
	AlertDown int `json:"alert_down"` // URL dont la case Panne est cochée
	AlertSlow int `json:"alert_slow"` // URL dont la case Lenteur est cochée
}

// GroupAlertView : les alertes d'un groupe.
type GroupAlertView struct {
	ID           model.ID          `json:"id"`
	Name         string            `json:"name"`
	Alerts       model.GroupAlerts `json:"alerts"`
	URLs         URLAlerts         `json:"urls"`
	OpenIncident string            `json:"open_incident"` // "", "down" ou "slow"
	Channels     []AlertRecipient  `json:"channels"`      // les connecteurs qui suivent ce groupe
	SubscriberCount
}

// SubscriberCount : les abonnés d'un groupe, ou de tout le site. Un abonné suspendu ne reçoit rien : il n'est compté que là.
type SubscriberCount struct {
	Subscribers int `json:"subscribers"`         // confirmés
	Pending     int `json:"pending"`             // pas encore confirmés
	Suspended   int `json:"suspended,omitempty"` // l'adresse n'a pas, ou plus, le droit de suivre ce groupe
}

func (c *SubscriberCount) add(confirmed, suspended bool) {
	switch {
	case suspended:
		c.Suspended++
	case confirmed:
		c.Subscribers++
	default:
		c.Pending++
	}
}

// GroupAlertsOverview : tout ce qu'il faut pour lire les alertes de tous les groupes.
type GroupAlertsOverview struct {
	Groups []GroupAlertView `json:"groups"`
	// Everyone : ce qui reçoit les alertes de tous les groupes (et de tous les domaines) : connecteurs et abonnés « tous les domaines ».
	Everyone struct {
		Channels []AlertRecipient `json:"channels"`
		SubscriberCount
	} `json:"everyone"`
	Ungrouped URLAlerts `json:"ungrouped"` // les domaines qui ne sont dans aucun groupe
}

// GroupAlertsOverview lit les règles de chaque groupe, les cases des URL, les connecteurs et les abonnés concernés.
func (s *Store) GroupAlertsOverview(ctx context.Context) (GroupAlertsOverview, error) {
	var out GroupAlertsOverview
	out.Groups = []GroupAlertView{}
	out.Everyone.Channels = []AlertRecipient{}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return out, err
	}
	open, err := s.OpenGroupIncidents(ctx)
	if err != nil {
		return out, err
	}
	pos := map[model.ID]int{}
	for _, g := range groups {
		pos[g.ID] = len(out.Groups)
		out.Groups = append(out.Groups, GroupAlertView{ID: g.ID, Name: g.Name, Alerts: g.Alerts, OpenIncident: open[g.ID].Kind, Channels: []AlertRecipient{}})
	}

	// Les URL actives de chaque groupe, et leurs cases d'alerte.
	rows, err := s.DB.QueryContext(ctx, `SELECT gm.group_id, COUNT(DISTINCT gm.domain_id), COUNT(m.id),
			COUNT(m.id) FILTER (WHERE m.alert_enabled), COUNT(m.id) FILTER (WHERE m.alert_slow)
		FROM domain_group_all_members gm LEFT JOIN monitors m ON m.domain_id = gm.domain_id AND m.enabled
		GROUP BY gm.group_id`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id model.ID
		var u URLAlerts
		if err := rows.Scan(&id, &u.Domains, &u.URLs, &u.AlertDown, &u.AlertSlow); err != nil {
			rows.Close()
			return out, err
		}
		if i, ok := pos[id]; ok {
			out.Groups[i].URLs = u
		}
	}
	rows.Close()
	// Les domaines qui ne sont dans aucun groupe.
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT d.id), COUNT(m.id), COUNT(m.id) FILTER (WHERE m.alert_enabled),
			COUNT(m.id) FILTER (WHERE m.alert_slow)
		FROM domains d LEFT JOIN monitors m ON m.domain_id = d.id AND m.enabled
		WHERE NOT EXISTS (SELECT 1 FROM domain_group_members gm WHERE gm.domain_id = d.id)`).
		Scan(&out.Ungrouped.Domains, &out.Ungrouped.URLs, &out.Ungrouped.AlertDown, &out.Ungrouped.AlertSlow); err != nil {
		return out, err
	}

	// Les connecteurs : ceux d'un groupe, et ceux qui suivent tout.
	rows, err = s.DB.QueryContext(ctx, `SELECT c.id, c.name, c.kind, c.enabled, c.all_domains, cg.group_id
		FROM channels c LEFT JOIN channel_groups cg ON cg.channel_id = c.id
		ORDER BY lower(c.name)`)
	if err != nil {
		return out, err
	}
	seenAll := map[model.ID]bool{}
	for rows.Next() {
		var r AlertRecipient
		var all bool
		var gid *model.ID
		if err := rows.Scan(&r.ID, &r.Name, &r.Kind, &r.Enabled, &all, &gid); err != nil {
			rows.Close()
			return out, err
		}
		switch {
		case all && !seenAll[r.ID]:
			seenAll[r.ID] = true
			out.Everyone.Channels = append(out.Everyone.Channels, r)
		case gid != nil:
			if i, ok := pos[*gid]; ok {
				out.Groups[i].Channels = append(out.Groups[i].Channels, r)
			}
		}
	}
	rows.Close()

	// Les abonnés : à un groupe, et à tous les domaines, avec leurs droits du moment.
	subs, err := s.MarkedSubscribers(ctx)
	if err != nil {
		return out, err
	}
	for _, sub := range subs {
		for _, g := range sub.Groups {
			if i, ok := pos[g.ID]; ok {
				out.Groups[i].add(sub.Confirmed, g.Suspended)
			}
		}
		if sub.AllDomains {
			out.Everyone.add(sub.Confirmed, sub.AllSuspended)
		}
	}
	return out, nil
}
