package db

import (
	"context"
	"database/sql"
	"time"

	"monitoring/internal/model"
)

// Incidents de groupe (voir group_incidents dans schema.sql). Un groupe a au plus un incident ouvert : une panne, ou à
// défaut une lenteur.

// OpenGroupIncidents : l'incident ouvert de chaque groupe, par identifiant de groupe.
func (s *Store) OpenGroupIncidents(ctx context.Context) (map[model.ID]model.GroupIncident, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.group_id, g.name, i.kind, i.started_at, i.detail
		FROM group_incidents i JOIN domain_groups g ON g.id = i.group_id WHERE i.resolved_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID]model.GroupIncident{}
	for rows.Next() {
		var i model.GroupIncident
		if err := rows.Scan(&i.ID, &i.GroupID, &i.GroupName, &i.Kind, &i.StartedAt, &i.Detail); err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.GroupsAll && !p.Groups[i.GroupID] {
			continue
		}
		out[i.GroupID] = i
	}
	return out, rows.Err()
}

// StartGroupIncident ouvre l'incident d'un groupe (l'index unique ignore un doublon).
func (s *Store) StartGroupIncident(ctx context.Context, groupID model.ID, kind, detail string, at time.Time) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO group_incidents (group_id, kind, started_at, detail)
		VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, groupID, kind, at, detail)
	return err
}

// UpdateGroupIncident met à jour la liste des domaines touchés tant que l'incident dure.
func (s *Store) UpdateGroupIncident(ctx context.Context, id model.ID, detail string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE group_incidents SET detail = $2 WHERE id = $1 AND detail <> $2`, id, detail)
	return err
}

// ResolveGroupIncident ferme l'incident.
func (s *Store) ResolveGroupIncident(ctx context.Context, id model.ID, at time.Time) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE group_incidents SET resolved_at = $2 WHERE id = $1 AND resolved_at IS NULL`, id, at)
	return err
}

// ListGroupIncidents : status "open", "resolved" ou "" (tous), groupe 0 = tous les groupes. since et until : incidents
// actifs pendant [since, until[, comme pour les incidents d'URL.
func (s *Store) ListGroupIncidents(ctx context.Context, status string, groupID model.ID, since, until *time.Time, limit int) ([]model.GroupIncident, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.group_id, g.name, i.kind, i.started_at, i.resolved_at, i.detail
		FROM group_incidents i JOIN domain_groups g ON g.id = i.group_id
		WHERE ($1::text = '' OR ($1 = 'open' AND i.resolved_at IS NULL) OR ($1 = 'resolved' AND i.resolved_at IS NOT NULL))
		AND ($2::bigint = 0 OR i.group_id = $2)
		AND ($4::timestamptz IS NULL OR i.resolved_at IS NULL OR i.resolved_at >= $4)
		AND ($5::timestamptz IS NULL OR i.started_at < $5)
		ORDER BY i.started_at DESC LIMIT $3`, status, groupID, limit, since, until)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.GroupIncident{}
	for rows.Next() {
		var i model.GroupIncident
		if err := rows.Scan(&i.ID, &i.GroupID, &i.GroupName, &i.Kind, &i.StartedAt, &i.ResolvedAt, &i.Detail); err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.GroupsAll && !p.Groups[i.GroupID] {
			continue
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// GroupMember : un domaine d'un groupe avec ses URL actives.
type GroupMember struct {
	DomainID model.ID
	Domain   string
	Monitors []model.Monitor // les URL actives du domaine
}

// GroupSet : un groupe, ses règles et ses domaines, tels que le checker les évalue.
type GroupSet struct {
	ID      model.ID
	Name    string
	Alerts  model.GroupAlerts
	Domains []GroupMember
}

// AlertGroups : les groupes dont au moins un type d'alerte est activé, avec leurs domaines et les URL actives de ceux-ci.
func (s *Store) AlertGroups(ctx context.Context) ([]GroupSet, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT g.id, g.name, g.alert_down, g.alert_slow, g.down_domain_rule, g.down_group_rule,
			g.slow_domain_rule, g.slow_group_rule, d.id, d.name, m.id, m.failure_threshold, m.max_total_ms,
			m.max_dns_ms, m.max_connect_ms, m.max_tls_ms, m.max_ttfb_ms, m.max_download_ms
		FROM domain_groups g
		JOIN domain_group_members gm ON gm.group_id = g.id
		JOIN domains d ON d.id = gm.domain_id
		LEFT JOIN monitors m ON m.domain_id = d.id AND m.enabled
		WHERE g.alert_down OR g.alert_slow
		ORDER BY lower(g.name), g.id, d.name, d.id, m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []GroupSet
	for rows.Next() {
		var (
			g, d, m sql.NullInt64
			gs      GroupSet
			dn      string
			a       model.GroupAlerts
			thr     sql.NullInt64
			maxes   [6]sql.NullFloat64
		)
		if err := rows.Scan(&g, &gs.Name, &a.Down, &a.Slow, &a.DownDomain, &a.DownGroup, &a.SlowDomain, &a.SlowGroup,
			&d, &dn, &m, &thr, &maxes[0], &maxes[1], &maxes[2], &maxes[3], &maxes[4], &maxes[5]); err != nil {
			return nil, err
		}
		gid := model.ID(g.Int64)
		if n := len(out); n == 0 || out[n-1].ID != gid {
			out = append(out, GroupSet{ID: gid, Name: gs.Name, Alerts: a})
		}
		grp := &out[len(out)-1]
		did := model.ID(d.Int64)
		if n := len(grp.Domains); n == 0 || grp.Domains[n-1].DomainID != did {
			grp.Domains = append(grp.Domains, GroupMember{DomainID: did, Domain: dn})
		}
		if m.Valid {
			mon := model.Monitor{ID: model.ID(m.Int64), DomainID: did, FailureThreshold: int(thr.Int64)}
			for i, dst := range []**float64{&mon.MaxTotalMs, &mon.MaxDNSMs, &mon.MaxConnectMs, &mon.MaxTLSMs, &mon.MaxTTFBMs, &mon.MaxDownloadMs} {
				if maxes[i].Valid {
					v := maxes[i].Float64
					*dst = &v
				}
			}
			dm := &grp.Domains[len(grp.Domains)-1]
			dm.Monitors = append(dm.Monitors, mon)
		}
	}
	return out, rows.Err()
}

// RecentStateChecks : les n derniers checks de chaque URL, hors maintenance (une mesure en maintenance ne change pas l'état
// d'une URL), du plus récent au plus ancien.
func (s *Store) RecentStateChecks(ctx context.Context, ids []model.ID, n int) (map[model.ID][]model.Check, error) {
	out := map[model.ID][]model.Check{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.monitor_id, c.checked_at, c.success, c.status_code,
		c.error, c.dns_ms, c.connect_ms, c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes, c.tls_expiry, c.ip, c.dns_server, c.maintenance, c.proxy_ms, c.via_proxy
		FROM unnest($1::bigint[]) AS mid
		CROSS JOIN LATERAL (SELECT * FROM checks WHERE monitor_id = mid AND NOT maintenance ORDER BY checked_at DESC LIMIT $2) c
		ORDER BY c.monitor_id, c.checked_at DESC`, ids, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out[c.MonitorID] = append(out[c.MonitorID], c)
	}
	return out, rows.Err()
}

// GroupNotice : l'ouverture ou la fermeture d'un incident de groupe qui attend son annonce.
type GroupNotice struct {
	IncidentID     model.ID
	GroupID        model.ID
	Group          string
	Kind           string // down ou slow
	StartedAt      time.Time
	ResolvedAt     *time.Time
	Detail         string
	OpenPending    bool
	ResolvePending bool
	AlertDown      bool // le groupe alerte encore sur les pannes
	AlertSlow      bool // le groupe alerte encore sur les lenteurs
}

func scanGroupNotices(rows *sql.Rows) ([]GroupNotice, error) {
	defer rows.Close()
	var out []GroupNotice
	for rows.Next() {
		var n GroupNotice
		if err := rows.Scan(&n.IncidentID, &n.GroupID, &n.Group, &n.Kind, &n.StartedAt, &n.ResolvedAt, &n.Detail,
			&n.OpenPending, &n.ResolvePending, &n.AlertDown, &n.AlertSlow); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// PendingGroupNotices : les incidents de groupe dont l'ouverture ou la fermeture n'a pas encore été annoncée par mail.
func (s *Store) PendingGroupNotices(ctx context.Context) ([]GroupNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.group_id, g.name, i.kind, i.started_at, i.resolved_at, i.detail,
			i.opened_notified_at IS NULL, i.resolved_at IS NOT NULL AND i.resolved_notified_at IS NULL, g.alert_down, g.alert_slow
		FROM group_incidents i JOIN domain_groups g ON g.id = i.group_id
		WHERE i.opened_notified_at IS NULL OR (i.resolved_at IS NOT NULL AND i.resolved_notified_at IS NULL)
		ORDER BY lower(g.name), i.id`)
	if err != nil {
		return nil, err
	}
	return scanGroupNotices(rows)
}

// MarkGroupNotified marque comme traitées l'ouverture (et la fermeture, si l'incident est clos) des incidents donnés.
func (s *Store) MarkGroupNotified(ctx context.Context, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE group_incidents SET opened_notified_at = COALESCE(opened_notified_at, now()),
		resolved_notified_at = CASE WHEN resolved_at IS NOT NULL THEN COALESCE(resolved_notified_at, now()) END
		WHERE id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	return s.forgetDeliveries(ctx, []string{DeliveryGroupOpen, DeliveryGroupResolve}, ids)
}

// ChannelGroupNotices : les incidents de groupe que ce canal n'a pas encore reçus. Seuls comptent les incidents nés après la
// création du canal, dans la fenêtre d'une journée, pour les groupes qu'il suit (ou tous, s'il suit tous les domaines).
func (s *Store) ChannelGroupNotices(ctx context.Context, ch model.Channel) ([]GroupNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.group_id, g.name, i.kind, i.started_at, i.resolved_at, i.detail,
			NOT EXISTS (SELECT 1 FROM channel_group_deliveries x WHERE x.channel_id = $1 AND x.group_incident_id = i.id AND x.event = 'open'),
			i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM channel_group_deliveries x WHERE x.channel_id = $1 AND x.group_incident_id = i.id AND x.event = 'resolve'),
			g.alert_down, g.alert_slow
		FROM group_incidents i JOIN domain_groups g ON g.id = i.group_id
		WHERE ((i.kind = 'down' AND g.alert_down) OR (i.kind = 'slow' AND g.alert_slow)) AND i.started_at >= $2 AND i.started_at > $3
		  AND ($4 OR g.id IN (SELECT group_id FROM channel_groups WHERE channel_id = $1))
		  AND (NOT EXISTS (SELECT 1 FROM channel_group_deliveries x WHERE x.channel_id = $1 AND x.group_incident_id = i.id AND x.event = 'open')
		       OR (i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM channel_group_deliveries x WHERE x.channel_id = $1 AND x.group_incident_id = i.id AND x.event = 'resolve')))
		ORDER BY lower(g.name), i.id`, ch.ID, ch.CreatedAt, time.Now().Add(-channelWindow), ch.AllDomains)
	if err != nil {
		return nil, err
	}
	return scanGroupNotices(rows)
}

// RecordGroupDeliveries note ce qu'un canal a reçu : l'ouverture des incidents opens, la fermeture des incidents resolves.
func (s *Store) RecordGroupDeliveries(ctx context.Context, channelID model.ID, opens, resolves []model.ID) error {
	for event, ids := range map[string][]model.ID{"open": opens, "resolve": resolves} {
		if len(ids) == 0 {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO channel_group_deliveries (channel_id, group_incident_id, event)
			SELECT $1, i, $3 FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, channelID, ids, event); err != nil {
			return err
		}
	}
	return nil
}
