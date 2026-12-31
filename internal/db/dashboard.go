package db

import (
	"context"
	"time"

	"monitoring/internal/model"
)

// Lectures du tableau de bord de l'administration (voir model.Dashboard et httpapi/dashboard.go). Pas de périmètre ici : les
// nombres portent sur tout le service, et l'appelant ne détaille que ce que l'administration voit.

// DashCounts : ce que le tableau de bord lit d'un coup dans la base, sans aucune mesure brute (hors le décompte horaire).
type DashCounts struct {
	Domains                      int
	Monitors, Active             int
	FastestInterval              *int
	OpenURLDown, OpenURLSlow     int
	OpenGroupDown, OpenGroupSlow int
	Opened24hURL, Opened24hGroup int
	Subscribers, Confirmed       int
	DatabaseBytes                int64
}

func (s *Store) DashCounts(ctx context.Context) (DashCounts, error) {
	var c DashCounts
	err := s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM domains),
		(SELECT COUNT(*) FROM monitors),
		(SELECT COUNT(*) FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.enabled AND NOT `+suspendedDomain+`),
		(SELECT MIN(m.interval_seconds) FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.enabled AND NOT `+suspendedDomain+`),
		(SELECT COUNT(*) FROM incidents WHERE resolved_at IS NULL AND kind = 'down'),
		(SELECT COUNT(*) FROM incidents WHERE resolved_at IS NULL AND kind = 'slow'),
		(SELECT COUNT(*) FROM group_incidents WHERE resolved_at IS NULL AND kind = 'down'),
		(SELECT COUNT(*) FROM group_incidents WHERE resolved_at IS NULL AND kind = 'slow'),
		(SELECT COUNT(*) FROM incidents WHERE started_at > now() - interval '24 hours'),
		(SELECT COUNT(*) FROM group_incidents WHERE started_at > now() - interval '24 hours'),
		(SELECT COUNT(*) FROM subscribers),
		(SELECT COUNT(*) FROM subscribers WHERE confirmed_at IS NOT NULL),
		pg_database_size(current_database())`).
		Scan(&c.Domains, &c.Monitors, &c.Active, &c.FastestInterval, &c.OpenURLDown, &c.OpenURLSlow, &c.OpenGroupDown, &c.OpenGroupSlow,
			&c.Opened24hURL, &c.Opened24hGroup, &c.Subscribers, &c.Confirmed, &c.DatabaseBytes)
	return c, err
}

// EstimatedChecks : le nombre de mesures enregistrées, estimé par PostgreSQL (voir AdminStats).
func (s *Store) EstimatedChecks(ctx context.Context, last24h int64) (int64, error) {
	return s.estimatedChecks(ctx, last24h)
}

// ChecksByHour : les mesures reçues pendant chacune des heures pleines depuis from (heure en cours, partielle, comprise), le
// nombre de mesures des 24 dernières heures exactes et l'instant de la dernière mesure. Une seule lecture groupée des mesures
// des 24 dernières heures : celle que faisait déjà le décompte du tableau de bord. Les heures sans mesure sont absentes.
func (s *Store) ChecksByHour(ctx context.Context, from time.Time) (byHour map[time.Time]int64, last24h int64, last *time.Time, err error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT date_trunc('hour', checked_at), COUNT(*),
			COUNT(*) FILTER (WHERE checked_at > now() - interval '24 hours'), MAX(checked_at)
		FROM checks WHERE checked_at >= $1 GROUP BY 1`, from)
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()
	byHour = map[time.Time]int64{}
	for rows.Next() {
		var h, m time.Time
		var n, n24 int64
		if err := rows.Scan(&h, &n, &n24, &m); err != nil {
			return nil, 0, nil, err
		}
		byHour[h.UTC()] = n
		last24h += n24
		if last == nil || m.After(*last) {
			mm := m
			last = &mm
		}
	}
	return byHour, last24h, last, rows.Err()
}

// IncidentsOpenedByHour : les incidents ouverts depuis from, par heure d'ouverture, résolus ou non (URL puis groupes).
func (s *Store) IncidentsOpenedByHour(ctx context.Context, from time.Time) (url, group map[time.Time]int, err error) {
	read := func(table string) (map[time.Time]int, error) {
		rows, err := s.DB.QueryContext(ctx, `SELECT date_trunc('hour', started_at), COUNT(*) FROM `+table+` WHERE started_at >= $1 GROUP BY 1`, from)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := map[time.Time]int{}
		for rows.Next() {
			var h time.Time
			var n int
			if err := rows.Scan(&h, &n); err != nil {
				return nil, err
			}
			out[h.UTC()] = n
		}
		return out, rows.Err()
	}
	if url, err = read("incidents"); err != nil {
		return nil, nil, err
	}
	group, err = read("group_incidents")
	return url, group, err
}

// RecentRecoveries : les derniers incidents résolus (URL et groupes réunis), le plus récent d'abord. Un suivi arrêté sans retour à la
// normale constaté (closed_reason) n'en est pas un.
func (s *Store) RecentRecoveries(ctx context.Context, limit int) ([]model.DashRecovery, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, target_id, name, domain, state, started_at, resolved_at, domain_id FROM (
			SELECT 'url' AS kind, i.monitor_id AS target_id, m.name, d.name AS domain, i.kind AS state, i.started_at, i.resolved_at, d.id AS domain_id
			FROM incidents i JOIN monitors m ON m.id = i.monitor_id JOIN domains d ON d.id = m.domain_id
			WHERE i.resolved_at IS NOT NULL AND i.closed_reason = ''
			UNION ALL
			SELECT 'group', i.group_id, g.name, '', i.kind, i.started_at, i.resolved_at, 0
			FROM group_incidents i JOIN domain_groups g ON g.id = i.group_id WHERE i.resolved_at IS NOT NULL AND i.closed_reason = ''
		) r ORDER BY resolved_at DESC, kind, target_id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DashRecovery{}
	for rows.Next() {
		var r model.DashRecovery
		if err := rows.Scan(&r.Kind, &r.TargetID, &r.Name, &r.Domain, &r.State, &r.StartedAt, &r.ResolvedAt, &r.DomainID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// MaintenanceSince : le début observé de la série de mesures en maintenance d'une URL, dans les 24 dernières heures. Aucune
// mesure sans maintenance depuis from : la série dépasse la fenêtre, le début est inconnu (nil, before vrai).
func (s *Store) MaintenanceSince(ctx context.Context, monitorID model.ID, from time.Time) (since *time.Time, before bool, err error) {
	var last *time.Time
	if err = s.DB.QueryRowContext(ctx, `SELECT MAX(checked_at) FROM checks WHERE monitor_id = $1 AND checked_at >= $2 AND NOT maintenance`,
		monitorID, from).Scan(&last); err != nil {
		return nil, false, err
	}
	if last == nil {
		return nil, true, nil
	}
	err = s.DB.QueryRowContext(ctx, `SELECT MIN(checked_at) FROM checks WHERE monitor_id = $1 AND checked_at > $2`, monitorID, *last).Scan(&since)
	return since, false, err
}

// OpenIncidentDomains : le domaine de chaque incident d'URL ouvert, pour rapprocher les incidents d'URL de ceux d'un groupe.
func (s *Store) OpenIncidentDomains(ctx context.Context) (map[model.ID]int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.domain_id, COUNT(*) FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE i.resolved_at IS NULL GROUP BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID]int{}
	for rows.Next() {
		var d model.ID
		var n int
		if err := rows.Scan(&d, &n); err != nil {
			return nil, err
		}
		out[d] = n
	}
	return out, rows.Err()
}
