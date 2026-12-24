package db

// Les lectures de séries et de statistiques telles qu'elles étaient avant la 2.5.0 (une seule requête SQL qui trie toutes les
// mesures, sans lecture des cumuls d'une heure à la place des mesures brutes). Gardées ici comme référence : les tests
// d'égalité (equality_test.go) et le banc de vitesse (vitesse_test.go) comparent le code actuel à elles.

import (
	"context"
	"fmt"
	"time"

	"monitoring/internal/model"
)

func (s *Store) seriesAvant(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, step time.Duration, f StatusFilter, light bool) ([]model.Series, error) {
	if f.Classes == nil {
		f.Classes = []int{}
	}
	if f.Codes == nil {
		f.Codes = []int{}
	}
	if by != ByMonitor && by != ByDomain {
		return nil, fmt.Errorf("regroupement inconnu: %s", by)
	}
	from = from.Truncate(step)
	out := make([]model.Series, 0, len(ids))
	index := map[model.ID]int{}
	for _, id := range ids {
		index[id] = len(out)
		out = append(out, model.Series{ID: id, StepSeconds: int(step.Seconds()), Buckets: emptyBuckets(from, to, step)})
	}
	if len(ids) == 0 {
		return out, nil
	}
	defer func() {
		for i := range out {
			b := out[i].Buckets
			if n := len(b); n > 0 && b[n-1].Checks == 0 && b[n-1].T.Add(step).After(to) {
				out[i].Buckets = b[:n-1]
			}
		}
	}()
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
				COUNT(*), COUNT(*) FILTER (WHERE c.success), COUNT(*) FILTER (WHERE `+violationsSQL+`),
				COUNT(*) FILTER (WHERE c.maintenance AND c.planned_id IS NULL), COUNT(c.planned_id),
				COUNT(*) FILTER (WHERE c.planned_id IS NOT NULL AND NOT c.success)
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
			if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.Maintenance, &b.Planned, &b.PlannedFail); err != nil {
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
		return out, s.addRollups(ctx, by, ids, from, step, plan, out, index)
	}
	rows, err := s.DB.QueryContext(ctx, `WITH x AS (
			SELECT `+key+` AS gid, date_bin($2::interval, c.checked_at, $3::timestamptz) AS t, c.success,
				(`+measuredSQL("c.")+`) AS measured, CASE WHEN c.via_proxy THEN c.connect_ms ELSE 0 END AS px_connect_ms, c.maintenance, c.planned_id,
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
		COUNT(*) FILTER (WHERE success AND NOT maintenance AND planned_id IS NULL AND (
			dns_ms > max_dns_ms OR connect_ms + proxy_ms > max_connect_ms OR tls_ms > max_tls_ms OR
			ttfb_ms > max_ttfb_ms OR download_ms > max_download_ms OR total_ms > max_total_ms)),
		AVG(dns_ms) FILTER (WHERE measured), AVG(connect_ms) FILTER (WHERE measured), AVG(proxy_ms) FILTER (WHERE measured),
		AVG(tls_ms) FILTER (WHERE measured), AVG(ttfb_ms) FILTER (WHERE measured),
		AVG(download_ms) FILTER (WHERE measured), AVG(total_ms) FILTER (WHERE measured),
		percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE measured),
		AVG(total_ms) FILTER (WHERE measured AND rn <= n_ok - floor(n_ok * 0.05)),
		MIN(total_ms) FILTER (WHERE measured), MAX(total_ms) FILTER (WHERE measured), AVG(size_bytes) FILTER (WHERE measured),
		AVG(px_connect_ms) FILTER (WHERE measured), COUNT(*) FILTER (WHERE maintenance AND planned_id IS NULL),
		COUNT(planned_id), COUNT(*) FILTER (WHERE planned_id IS NOT NULL AND NOT success)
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
			&b.PxConnect, &b.Maintenance, &b.Planned, &b.PlannedFail); err != nil {
			return nil, err
		}
		i, ok := index[id]
		if !ok {
			continue
		}
		if pos := int(b.T.Sub(from) / step); pos >= 0 && pos < len(out[i].Buckets) {
			out[i].Buckets[pos] = b
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.addRollups(ctx, by, ids, from, step, plan, out, index)
}

func (s *Store) statsAvant(ctx context.Context, monitorID model.ID, from, to time.Time) (model.Stats, error) {
	st := model.Stats{Since: from, Until: to}
	plan, err := s.planTiers(ctx, ByMonitor, []model.ID{monitorID}, from, to, true, true)
	if err != nil {
		return st, err
	}
	rawFrom := plan.raw
	st.Coverage = plan.coverage(from, to)
	var okRaw int
	ok := okSQL("")
	err = s.DB.QueryRowContext(ctx, `SELECT
		COUNT(*), COUNT(*) FILTER (WHERE success OR planned_id IS NOT NULL),
		COUNT(*) FILTER (WHERE maintenance OR planned_id IS NOT NULL), COUNT(*) FILTER (WHERE `+ok+`),
		AVG(dns_ms) FILTER (WHERE `+ok+`), AVG(connect_ms) FILTER (WHERE `+ok+`), AVG(proxy_ms) FILTER (WHERE `+ok+`),
		AVG(tls_ms) FILTER (WHERE `+ok+`), AVG(ttfb_ms) FILTER (WHERE `+ok+`),
		AVG(download_ms) FILTER (WHERE `+ok+`), AVG(total_ms) FILTER (WHERE `+ok+`),
		MIN(total_ms) FILTER (WHERE `+ok+`),
		percentile_cont(0.5)  WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE `+ok+`),
		percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE `+ok+`),
		percentile_cont(0.99) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE `+ok+`),
		MAX(total_ms) FILTER (WHERE `+ok+`), AVG(size_bytes) FILTER (WHERE `+ok+`),
		AVG(CASE WHEN via_proxy THEN connect_ms ELSE 0 END) FILTER (WHERE `+ok+`)
		FROM checks WHERE monitor_id=$1 AND checked_at >= $2 AND checked_at < $3`, monitorID, rawFrom, to).Scan(
		&st.Checks, &st.Successes, &st.Maintenance, &okRaw, &st.AvgDNSMs, &st.AvgConnectMs, &st.AvgProxyMs, &st.AvgTLSMs, &st.AvgTTFBMs,
		&st.AvgDownload, &st.AvgTotalMs, &st.MinTotalMs, &st.P50TotalMs, &st.P95TotalMs, &st.P99TotalMs,
		&st.MaxTotalMs, &st.AvgSizeBytes, &st.PxConnect)
	if err != nil {
		return st, err
	}
	if st.Checks > 0 {
		u := 100 * float64(st.Successes) / float64(st.Checks)
		st.UptimePct = &u
	}
	err = s.DB.QueryRowContext(ctx, `SELECT AVG(total_ms) FROM (
			SELECT total_ms, row_number() OVER (ORDER BY total_ms) AS rn, COUNT(*) OVER () AS n
			FROM checks WHERE monitor_id=$1 AND checked_at >= $2 AND checked_at < $3 AND `+ok+`) t
		WHERE rn <= n - floor(n * 0.05)`, monitorID, rawFrom, to).Scan(&st.TrimMeanMs)
	if err != nil {
		return st, err
	}
	if rawFrom.After(from) {
		err = s.addRollupStats(ctx, &st, monitorID, from, plan, okRaw)
	}
	st.FillShares()
	return st, err
}
