package db

// Les lectures de séries et de statistiques telles qu'elles étaient avant la 2.5.0 (une seule requête SQL qui trie toutes les
// mesures, sans lecture des cumuls d'une heure à la place des mesures brutes). Gardées ici comme référence : les tests
// d'égalité (equality_test.go) et le banc de vitesse (vitesse_test.go) comparent le code actuel à elles. La lecture des cumuls y est
// celle d'avant l'enregistrement du périmètre des mesures : une URL qui n'en change pas garde ses résultats.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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
		return out, s.addRollupsAvant(ctx, by, ids, from, step, plan, out, index)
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
	return out, s.addRollupsAvant(ctx, by, ids, from, step, plan, out, index)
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
		err = s.addRollupStatsAvant(ctx, &st, monitorID, from, plan, okRaw)
	}
	st.FillShares()
	return st, err
}

func okAvg(col string) string {
	return `SUM(` + okCol(col) + ` * ` + okWeight + `) / NULLIF(SUM(` + okWeight + `) FILTER (WHERE ` + okCol(col) + ` IS NOT NULL), 0)`
}

func (s *Store) addRollupStatsAvant(ctx context.Context, st *model.Stats, monitorID model.ID, from time.Time, plan tierPlan, okRaw int) error {
	var checks, successes, weight, maintenance int
	var maintUnknown, pxUnknown bool
	var dns, connect, proxy, tls, ttfb, download, total, p95, trim, minMs, maxMs, size, px *float64
	cols := `v, checks, successes, measured, avg_dns_ms, avg_connect_ms, avg_proxy_ms, avg_tls_ms, avg_ttfb_ms, avg_download_ms,
		avg_total_ms, p95_total_ms, trim_mean_ms, min_total_ms, max_total_ms, avg_size_bytes, ok_avg_dns_ms, ok_avg_connect_ms,
		ok_avg_proxy_ms, ok_avg_tls_ms, ok_avg_ttfb_ms, ok_avg_download_ms, ok_avg_total_ms, ok_p95_total_ms, ok_trim_mean_ms,
		ok_min_total_ms, ok_max_total_ms, ok_avg_size_bytes, maintenance, ok_px_connect_ms, planned, planned_fail, planned_maint`
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(checks), 0), COALESCE(SUM(successes + COALESCE(planned_fail, 0)), 0), COALESCE(SUM(`+okWeight+`), 0),
			`+strings.Join([]string{okAvg("avg_dns_ms"), okAvg("avg_connect_ms"), okAvg("avg_proxy_ms"), okAvg("avg_tls_ms"), okAvg("avg_ttfb_ms"),
		okAvg("avg_download_ms"), okAvg("avg_total_ms"), okAvg("p95_total_ms"), okAvg("trim_mean_ms")}, ", ")+`,
			MIN(`+okCol("min_total_ms")+`), MAX(`+okCol("max_total_ms")+`), `+okAvg("avg_size_bytes")+`,
			COALESCE(SUM(maintenance + COALESCE(planned, 0) - COALESCE(planned_maint, 0)), 0),
			COALESCE(bool_or(maintenance IS NULL), false), COALESCE(bool_or(v < 3), false),
			SUM(ok_px_connect_ms * `+okWeight+`) / NULLIF(SUM(`+okWeight+`) FILTER (WHERE ok_px_connect_ms IS NOT NULL), 0)
		FROM (SELECT `+cols+` FROM checks_daily WHERE monitor_id = $1 AND t >= $2 AND t < $3
			UNION ALL SELECT `+cols+` FROM checks_hourly WHERE monitor_id = $1 AND t >= $3 AND t < $4) r`,
		monitorID, from, plan.hourly, plan.raw).Scan(&checks, &successes, &weight, &dns, &connect, &proxy, &tls, &ttfb, &download,
		&total, &p95, &trim, &minMs, &maxMs, &size, &maintenance, &maintUnknown, &pxUnknown, &px)
	if err != nil || checks == 0 {
		return err
	}
	if pxUnknown {
		st.PxConnect = nil
	} else {
		st.PxConnect = pxWeighted(st.PxConnect, st.AvgConnectMs, okRaw, px, connect, weight)
	}
	w := okRaw // les moyennes des mesures brutes ne portent que sur les requêtes réussies, hors maintenance
	st.AvgDNSMs, st.AvgConnectMs = weighted(st.AvgDNSMs, w, dns, weight), weighted(st.AvgConnectMs, w, connect, weight)
	st.AvgProxyMs = weighted(st.AvgProxyMs, w, proxy, weight)
	st.AvgTLSMs, st.AvgTTFBMs = weighted(st.AvgTLSMs, w, tls, weight), weighted(st.AvgTTFBMs, w, ttfb, weight)
	st.AvgDownload, st.AvgTotalMs = weighted(st.AvgDownload, w, download, weight), weighted(st.AvgTotalMs, w, total, weight)
	st.P95TotalMs, st.TrimMeanMs = weighted(st.P95TotalMs, w, p95, weight), weighted(st.TrimMeanMs, w, trim, weight)
	st.AvgSizeBytes = weighted(st.AvgSizeBytes, w, size, weight)
	st.MinTotalMs, st.MaxTotalMs = lower(st.MinTotalMs, minMs), higher(st.MaxTotalMs, maxMs)
	st.P50TotalMs, st.P99TotalMs = nil, nil // une médiane ne se retrouve pas depuis des cumuls
	st.Estimated = true
	st.Checks += checks
	st.Successes += successes
	st.Maintenance += maintenance
	st.MaintenanceUnknown = maintUnknown
	u := 100 * float64(st.Successes) / float64(st.Checks)
	st.UptimePct = &u
	return nil
}

func wavg(col string) string {
	return `SUM(r.` + col + ` * r.measured) / NULLIF(SUM(r.measured) FILTER (WHERE r.` + col + ` IS NOT NULL), 0)`
}

func (s *Store) rollupBucketsAvant(ctx context.Context, table string, by GroupBy, ids []model.ID, lo, hi, origin time.Time,
	step time.Duration, each func(id model.ID, b model.Bucket)) error {
	key := "r.monitor_id"
	if by == ByDomain {
		key = "m.domain_id"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+key+`, date_bin($2::interval, r.t, $3::timestamptz),
		SUM(r.checks)::int, SUM(r.successes)::int, SUM(r.violations)::int,
		`+strings.Join([]string{wavg("avg_dns_ms"), wavg("avg_connect_ms"), wavg("avg_proxy_ms"), wavg("avg_tls_ms"), wavg("avg_ttfb_ms"),
		wavg("avg_download_ms"), wavg("avg_total_ms"), wavg("p95_total_ms"), wavg("trim_mean_ms")}, ", ")+`,
		MIN(r.min_total_ms), MAX(r.max_total_ms), `+wavg("avg_size_bytes")+`,
		CASE WHEN bool_or(r.v < 3) THEN NULL ELSE `+wavg("px_connect_ms")+` END,
		COALESCE(SUM(r.maintenance - COALESCE(r.planned_maint, 0)), 0)::int, bool_or(r.maintenance IS NULL),
		COALESCE(SUM(r.planned), 0)::int, COALESCE(SUM(r.planned_fail), 0)::int,
		jsonb_agg(r.maint_curve) FILTER (WHERE r.maint_curve IS NOT NULL)
		FROM `+table+` r JOIN monitors m ON m.id = r.monitor_id
		WHERE `+monitorKey(by)+` = ANY($1) AND r.t >= $4 AND r.t < $5 GROUP BY 1, 2`,
		ids, fmt.Sprintf("%d seconds", int(step.Seconds())), origin, lo, hi)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id    model.ID
			b     model.Bucket
			maint []byte
		)
		if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs,
			&b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.P95TotalMs, &b.TrimMeanMs, &b.MinTotalMs, &b.MaxTotalMs, &b.AvgSize,
			&b.PxConnect, &b.Maintenance, &b.MaintenanceUnknown, &b.Planned, &b.PlannedFail, &maint); err != nil {
			return err
		}
		if maint != nil {
			var parts []model.MaintCurve
			if err := json.Unmarshal(maint, &parts); err != nil {
				return err
			}
			for i := range parts {
				b.Maint = mergeMaint(b.Maint, &parts[i])
			}
		}
		each(id, b)
	}
	return rows.Err()
}

func (s *Store) addRollupsAvant(ctx context.Context, by GroupBy, ids []model.ID, from time.Time, step time.Duration, p tierPlan,
	out []model.Series, index map[model.ID]int) error {
	put := func(id model.ID, b model.Bucket) {
		i, ok := index[id]
		if !ok {
			return
		}
		if pos := int(b.T.Sub(from) / step); pos >= 0 && pos < len(out[i].Buckets) {
			out[i].Buckets[pos] = mergeBuckets(out[i].Buckets[pos], b)
		}
	}
	if p.hourly.Before(p.raw) {
		if err := s.rollupBucketsAvant(ctx, hourlyTable, by, ids, p.hourly, p.raw, from, step, put); err != nil {
			return err
		}
	}
	if from.Before(p.hourly) {
		return s.rollupBucketsAvant(ctx, dailyTable, by, ids, from, p.hourly, from, step, put)
	}
	return nil
}
