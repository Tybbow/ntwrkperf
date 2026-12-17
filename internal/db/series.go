package db

import (
	"context"
	"fmt"
	"time"

	"monitoring/internal/model"
)

// RecentChecks retourne les n derniers checks de chaque monitor (ordre décroissant).
func (s *Store) RecentChecks(ctx context.Context, ids []model.ID, n int) (map[model.ID][]model.Check, error) {
	out := map[model.ID][]model.Check{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.monitor_id, c.checked_at, c.success, c.status_code,
		c.error, c.dns_ms, c.connect_ms, c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes, c.tls_expiry, c.ip, c.dns_server, c.maintenance, c.proxy_ms, c.via_proxy
		FROM unnest($1::bigint[]) AS mid
		CROSS JOIN LATERAL (SELECT * FROM checks WHERE monitor_id = mid ORDER BY checked_at DESC LIMIT $2) c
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

// Agg24h : uptime et p95 (checks réussis) sur 24 h.
type Agg24h struct {
	Uptime *float64
	P95    *float64
}

func (s *Store) Stats24h(ctx context.Context, ids []model.ID) (map[model.ID]Agg24h, error) {
	out := map[model.ID]Agg24h{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT monitor_id,
		100.0 * COUNT(*) FILTER (WHERE success) / COUNT(*),
		percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE success AND NOT maintenance)
		FROM checks WHERE monitor_id = ANY($1) AND checked_at > now() - interval '24 hours'
		GROUP BY monitor_id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id model.ID
		var a Agg24h
		if err := rows.Scan(&id, &a.Uptime, &a.P95); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}

// StatusSince retourne le premier check de la série en cours (réussite ou échec ininterrompu).
func (s *Store) StatusSince(ctx context.Context, monitorID model.ID, success bool) (*time.Time, error) {
	var t *time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT MIN(checked_at) FROM checks WHERE monitor_id = $1
		AND checked_at > COALESCE((SELECT checked_at FROM checks WHERE monitor_id = $1 AND success <> $2
			ORDER BY checked_at DESC LIMIT 1), '-infinity')`, monitorID, success).Scan(&t)
	return t, err
}

// GroupBy choisit la clé d'agrégation des séries.
type GroupBy string

const (
	ByMonitor GroupBy = "c.monitor_id"
	ByDomain  GroupBy = "m.domain_id"
)

// Series agrège les checks par tranche de `step` entre from et to, pour chaque id
// (monitor ou domaine selon `by`). Les tranches sans check sont présentes avec Checks=0.
func (s *Store) Series(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration) ([]model.Series, error) {
	return s.SeriesWhere(ctx, by, ids, from, to, step, StatusFilter{})
}

// StatusFilter retient les checks dont le code HTTP est dans l'une des classes (2 pour 2xx, 0 pour « sans réponse »)
// ou égal à l'un des codes. Vide : aucun filtre.
type StatusFilter struct{ Classes, Codes []int }

// SeriesWhere : Series, restreinte aux checks qui passent le filtre.
func (s *Store) SeriesWhere(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration, f StatusFilter) ([]model.Series, error) {
	return s.series(ctx, by, ids, from, to, step, f, false)
}

// SeriesCounts : Series, où seuls les comptes de chaque tranche (requêtes, réussies, au-delà d'un seuil) sont remplis.
// Elle ne trie pas les mesures, donc elle va 4 à 7 fois plus vite : c'est ce qu'il faut aux barres d'historique.
func (s *Store) SeriesCounts(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration) ([]model.Series, error) {
	return s.series(ctx, by, ids, from, to, step, StatusFilter{}, true)
}

// violationsSQL : la mesure d'une URL (c = checks, m = monitors) réussie mais au-delà d'un de ses seuils.
const violationsSQL = `c.success AND (
			c.dns_ms > m.max_dns_ms OR c.connect_ms + c.proxy_ms > m.max_connect_ms OR c.tls_ms > m.max_tls_ms OR
			c.ttfb_ms > m.max_ttfb_ms OR c.download_ms > m.max_download_ms OR c.total_ms > m.max_total_ms)`

func (s *Store) series(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration, f StatusFilter, light bool) ([]model.Series, error) {
	if f.Classes == nil {
		f.Classes = []int{}
	}
	if f.Codes == nil {
		f.Codes = []int{}
	}
	if by != ByMonitor && by != ByDomain {
		return nil, fmt.Errorf("regroupement inconnu: %s", by)
	}
	from = from.Truncate(step) // aligne les tranches (et donc l'origine de date_bin)
	out := make([]model.Series, 0, len(ids))
	index := map[model.ID]int{}
	for _, id := range ids {
		index[id] = len(out)
		out = append(out, model.Series{ID: id, StepSeconds: int(step.Seconds()), Buckets: emptyBuckets(from, to, step)})
	}
	if len(ids) == 0 {
		return out, nil
	}
	// La tranche en cours n'est pas terminée : sans requête pour l'instant, elle n'est pas « sans données ».
	defer func() {
		for i := range out {
			b := out[i].Buckets
			if n := len(b); n > 0 && b[n-1].Checks == 0 && b[n-1].T.Add(step).After(to) {
				out[i].Buckets = b[:n-1]
			}
		}
	}()

	// Les mesures brutes ne couvrent peut-être pas toute la période : le début se lit dans les cumuls. Un filtre par code
	// HTTP ne se lit que dans les mesures brutes (les cumuls n'en gardent pas le détail).
	plan := tierPlan{hourly: from, raw: from}
	if len(f.Classes)+len(f.Codes) == 0 {
		var err error
		if plan, err = s.planTiers(ctx, by, ids, from, to, step%time.Hour == 0, step%(24*time.Hour) == 0); err != nil {
			return nil, err
		}
	}

	key := string(by)
	if light {
		rows, err := s.DB.QueryContext(ctx, `SELECT `+key+` AS gid, date_bin($2::interval, c.checked_at, $3::timestamptz) AS t,
				COUNT(*), COUNT(*) FILTER (WHERE c.success), COUNT(*) FILTER (WHERE `+violationsSQL+`)
			FROM checks c JOIN monitors m ON m.id = c.monitor_id
			WHERE `+key+` = ANY($1) AND c.checked_at >= $5 AND c.checked_at < $4
			GROUP BY 1, 2`, ids, fmt.Sprintf("%d seconds", int(step.Seconds())), from, to, plan.raw)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				id model.ID
				b  model.Bucket
			)
			if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations); err != nil {
				return nil, err
			}
			if i, ok := index[id]; ok {
				if pos := int(b.T.Sub(from) / step); pos >= 0 && pos < len(out[i].Buckets) {
					out[i].Buckets[pos] = b
				}
			}
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
		if err := s.addRollups(ctx, by, ids, from, step, plan, out, index); err != nil {
			return nil, err
		}
		return out, nil
	}

	// x : checks de la période avec leur tranche ; y : rang des checks « mesurés » dans leur tranche
	// (du plus rapide au plus lent), pour la moyenne tronquée (on écarte floor(5 %) des plus lents).
	// « Mesuré » : réussi, ou en échec avec une durée relevée (503, 403, délai dépassé pendant le DNS…) : le graphique
	// montre ce qui s'est passé, comme le mode « données brutes ». Seul un échec sans aucune durée (erreur avant la
	// première mesure) reste hors des moyennes, comme une requête en maintenance (la page de maintenance répond vite).
	rows, err := s.DB.QueryContext(ctx, `WITH x AS (
			SELECT `+key+` AS gid, date_bin($2::interval, c.checked_at, $3::timestamptz) AS t, c.success,
				((c.success OR c.total_ms > 0) AND NOT c.maintenance) AS measured, CASE WHEN c.via_proxy THEN c.connect_ms ELSE 0 END AS px_connect_ms,
				c.dns_ms, c.connect_ms, c.proxy_ms, c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes,
				m.max_dns_ms, m.max_connect_ms, m.max_tls_ms, m.max_ttfb_ms, m.max_download_ms, m.max_total_ms
			FROM checks c JOIN monitors m ON m.id = c.monitor_id
			WHERE `+key+` = ANY($1) AND c.checked_at >= $7 AND c.checked_at < $4
			  AND (cardinality($5::int[]) + cardinality($6::int[]) = 0 OR c.status_code / 100 = ANY($5::int[]) OR c.status_code = ANY($6::int[]))
		), y AS (
			SELECT x.*, row_number() OVER (PARTITION BY gid, t ORDER BY NOT measured, total_ms) AS rn,
				COUNT(*) FILTER (WHERE measured) OVER (PARTITION BY gid, t) AS n_ok
			FROM x
		)
		SELECT gid, t,
		COUNT(*), COUNT(*) FILTER (WHERE success),
		COUNT(*) FILTER (WHERE success AND (
			dns_ms > max_dns_ms OR connect_ms + proxy_ms > max_connect_ms OR tls_ms > max_tls_ms OR
			ttfb_ms > max_ttfb_ms OR download_ms > max_download_ms OR total_ms > max_total_ms)),
		AVG(dns_ms) FILTER (WHERE measured), AVG(connect_ms) FILTER (WHERE measured), AVG(proxy_ms) FILTER (WHERE measured),
		AVG(tls_ms) FILTER (WHERE measured), AVG(ttfb_ms) FILTER (WHERE measured),
		AVG(download_ms) FILTER (WHERE measured), AVG(total_ms) FILTER (WHERE measured),
		percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE measured),
		AVG(total_ms) FILTER (WHERE measured AND rn <= n_ok - floor(n_ok * 0.05)),
		MIN(total_ms) FILTER (WHERE measured), MAX(total_ms) FILTER (WHERE measured), AVG(size_bytes) FILTER (WHERE measured),
		AVG(px_connect_ms) FILTER (WHERE measured)
		FROM y GROUP BY 1, 2`, ids, fmt.Sprintf("%d seconds", int(step.Seconds())), from, to, f.Classes, f.Codes, plan.raw)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id model.ID
			b  model.Bucket
		)
		if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs,
			&b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.P95TotalMs, &b.TrimMeanMs, &b.MinTotalMs, &b.MaxTotalMs, &b.AvgSize,
			&b.PxConnect); err != nil {
			return nil, err
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		pos := int(b.T.Sub(from) / step)
		if pos >= 0 && pos < len(out[i].Buckets) {
			out[i].Buckets[pos] = b
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := s.addRollups(ctx, by, ids, from, step, plan, out, index); err != nil {
		return nil, err
	}
	return out, nil
}

func emptyBuckets(from, to time.Time, step time.Duration) []model.Bucket {
	var out []model.Bucket
	for t := from; t.Before(to); t = t.Add(step) {
		out = append(out, model.Bucket{T: t.UTC()})
	}
	return out
}

// ErrorGroups regroupe les échecs identiques d'un monitor depuis `since`.
func (s *Store) ErrorGroups(ctx context.Context, monitorID model.ID, from, to time.Time) ([]model.ErrorGroup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT error, status_code, COUNT(*), MIN(checked_at), MAX(checked_at)
		FROM checks WHERE monitor_id = $1 AND NOT success AND checked_at >= $2 AND checked_at < $3
		GROUP BY error, status_code ORDER BY COUNT(*) DESC, MAX(checked_at) DESC LIMIT 50`, monitorID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ErrorGroup{}
	for rows.Next() {
		var g model.ErrorGroup
		if err := rows.Scan(&g.Error, &g.StatusCode, &g.Count, &g.First, &g.Last); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// StatusCodes compte les checks d'un monitor par code HTTP (0 : aucune réponse) sur la période.
func (s *Store) StatusCodes(ctx context.Context, monitorID model.ID, from, to time.Time) ([]model.CodeCount, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT status_code, COUNT(*) FROM checks
		WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at < $3 GROUP BY status_code ORDER BY status_code`, monitorID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.CodeCount{}
	for rows.Next() {
		var c model.CodeCount
		if err := rows.Scan(&c.Code, &c.Count); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
