package db

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"monitoring/internal/model"
)

// Lecture par niveau : une période récente se lit dans les mesures brutes, la partie plus ancienne dans les cumuls d'une
// heure, et la plus ancienne dans les cumuls d'un jour. Les frontières ne dépendent pas des réglages mais de ce qui est
// réellement en base : changer la conservation ne laisse jamais de trou.

// tierPlan : [from, hourly[ se lit dans les cumuls d'un jour, [hourly, raw[ dans ceux d'une heure, [raw, to[ dans les
// mesures brutes.
type tierPlan struct{ hourly, raw time.Time }

func ceilTo(t time.Time, d time.Duration) time.Time {
	if t.Equal(t.Truncate(d)) {
		return t
	}
	return t.Truncate(d).Add(d)
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// monitorKey : l'expression qui désigne l'URL ou le domaine d'une ligne (m = monitors).
func monitorKey(by GroupBy) string {
	if by == ByDomain {
		return "m.domain_id"
	}
	return "m.id"
}

// bound lit la plus petite ou la plus grande date d'un cumul pour ces URL ou ces domaines dans [from, to[.
func (s *Store) bound(ctx context.Context, agg, table string, by GroupBy, ids []model.ID, from, to time.Time) (sql.NullTime, error) {
	var t sql.NullTime
	err := s.DB.QueryRowContext(ctx, `SELECT `+agg+`(r.t) FROM `+table+` r JOIN monitors m ON m.id = r.monitor_id
		WHERE `+monitorKey(by)+` = ANY($1) AND r.t >= $2 AND r.t < $3`, ids, from, to).Scan(&t)
	return t, err
}

// firstRawCheck : la plus ancienne mesure brute de ces URL ou domaines dans [from, to[, lue dans l'index de chaque URL.
func (s *Store) firstRawCheck(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time) (sql.NullTime, error) {
	var t sql.NullTime
	err := s.DB.QueryRowContext(ctx, `SELECT min(x) FROM (
			SELECT (SELECT min(checked_at) FROM checks WHERE monitor_id = m.id AND checked_at >= $2 AND checked_at < $3) AS x
			FROM monitors m WHERE `+monitorKey(by)+` = ANY($1)) s`, ids, from, to).Scan(&t)
	return t, err
}

// planTiers cherche les frontières. hourlyOK et dailyOK disent si la tranche demandée est un multiple d'une heure et
// d'un jour : sans cela, un cumul ne se découpe pas.
//
// Un cumul se lit en entier ou pas du tout : chaque mesure ne doit compter qu'une fois. La frontière entre les jours et
// les heures tombe donc sur un début de jour (UTC), celle entre les heures et les mesures brutes sur un début d'heure ;
// sans cumuls d'une heure, les mesures brutes commencent à un début de jour.
func (s *Store) planTiers(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time, hourlyOK, dailyOK bool) (tierPlan, error) {
	const day = 24 * time.Hour
	p := tierPlan{hourly: from, raw: from}
	if len(ids) == 0 || (!hourlyOK && !dailyOK) {
		return p, nil
	}
	firstRaw, err := s.firstRawCheck(ctx, by, ids, from, to)
	if err != nil {
		return p, err
	}
	// Les mesures brutes couvrent déjà le début de la période : rien à lire dans les cumuls.
	if firstRaw.Valid && firstRaw.Time.Before(from.Add(time.Hour)) {
		return p, nil
	}
	rawStart := to
	if firstRaw.Valid {
		rawStart = firstRaw.Time
	}
	var lastH, firstH, lastD, firstD sql.NullTime
	if hourlyOK {
		if lastH, err = s.bound(ctx, "max", hourlyTable, by, ids, from, to); err != nil {
			return p, err
		}
		if firstH, err = s.bound(ctx, "min", hourlyTable, by, ids, from, to); err != nil {
			return p, err
		}
	}
	if dailyOK {
		if lastD, err = s.bound(ctx, "max", dailyTable, by, ids, from, to); err != nil {
			return p, err
		}
		if firstD, err = s.bound(ctx, "min", dailyTable, by, ids, from, to); err != nil {
			return p, err
		}
	}
	// Aucun cumul ne se termine avant la première mesure brute : rien n'a été purgé (une URL créée pendant la période),
	// les mesures brutes disent tout.
	if (!firstH.Valid || firstH.Time.Add(time.Hour).After(rawStart)) && (!firstD.Valid || firstD.Time.Add(day).After(rawStart)) {
		return p, nil
	}
	switch {
	case lastH.Valid:
		p.raw = minTime(ceilTo(rawStart, time.Hour), lastH.Time.Add(time.Hour))
	case lastD.Valid:
		p.raw = minTime(ceilTo(rawStart, day), lastD.Time.Add(day))
	}
	p.hourly = from // sans cumuls d'un jour, les cumuls d'une heure remontent jusqu'au début de la période
	if lastD.Valid {
		switch {
		case !firstH.Valid:
			p.hourly = p.raw
		case firstH.Time.Truncate(day).Before(from):
			// Les heures commencent le premier jour de la période, dont le cumul d'un jour (antérieur à from) n'est pas lu.
		default:
			p.hourly = ceilTo(firstH.Time, day) // le jour où les heures commencent se lit en entier dans son cumul d'un jour
		}
		p.hourly = minTime(p.hourly, lastD.Time.Add(day))
		if p.hourly.After(p.raw) {
			p.raw = p.hourly // le jour est lu dans son cumul : les mesures brutes reprennent au jour suivant
		}
	}
	for _, t := range []*time.Time{&p.raw, &p.hourly} {
		if t.Before(from) {
			*t = from
		}
		if t.After(to) {
			*t = to
		}
	}
	return p, nil
}

// wavg : moyenne d'une colonne de cumul, pondérée par le nombre de requêtes mesurées de chaque ligne.
func wavg(col string) string {
	return `SUM(r.` + col + ` * r.measured) / NULLIF(SUM(r.measured) FILTER (WHERE r.` + col + ` IS NOT NULL), 0)`
}

// rollupBuckets lit les cumuls de [lo, hi[ regroupés par tranche de `step` (alignées sur `origin`).
// Les moyennes sont pondérées ; le minimum et le maximum restent exacts ; le p95 et la moyenne tronquée d'une tranche
// qui regroupe plusieurs cumuls sont la moyenne pondérée de ceux des cumuls (une approximation).
func (s *Store) rollupBuckets(ctx context.Context, table string, by GroupBy, ids []model.ID, lo, hi, origin time.Time,
	step time.Duration, each func(id model.ID, b model.Bucket)) error {
	key := "r.monitor_id"
	if by == ByDomain {
		key = "m.domain_id"
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+key+`, date_bin($2::interval, r.t, $3::timestamptz),
		SUM(r.checks)::int, SUM(r.successes)::int, SUM(r.violations)::int,
		`+strings.Join([]string{wavg("avg_dns_ms"), wavg("avg_connect_ms"), wavg("avg_proxy_ms"), wavg("avg_tls_ms"), wavg("avg_ttfb_ms"),
		wavg("avg_download_ms"), wavg("avg_total_ms"), wavg("p95_total_ms"), wavg("trim_mean_ms")}, ", ")+`,
		MIN(r.min_total_ms), MAX(r.max_total_ms), `+wavg("avg_size_bytes")+`
		FROM `+table+` r JOIN monitors m ON m.id = r.monitor_id
		WHERE `+monitorKey(by)+` = ANY($1) AND r.t >= $4 AND r.t < $5 GROUP BY 1, 2`,
		ids, fmt.Sprintf("%d seconds", int(step.Seconds())), origin, lo, hi)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id model.ID
			b  model.Bucket
		)
		if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs,
			&b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.P95TotalMs, &b.TrimMeanMs, &b.MinTotalMs, &b.MaxTotalMs, &b.AvgSize); err != nil {
			return err
		}
		each(id, b)
	}
	return rows.Err()
}

func weighted(a *float64, wa int, b *float64, wb int) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	if wa+wb == 0 {
		return a
	}
	v := (*a*float64(wa) + *b*float64(wb)) / float64(wa+wb)
	return &v
}

func lower(a, b *float64) *float64 {
	if a == nil || (b != nil && *b < *a) {
		return b
	}
	return a
}

func higher(a, b *float64) *float64 {
	if a == nil || (b != nil && *b > *a) {
		return b
	}
	return a
}

// mergeBuckets réunit deux parties d'une même tranche (par exemple une heure cumulée et les mesures brutes qui la suivent).
func mergeBuckets(a, b model.Bucket) model.Bucket {
	if a.Checks == 0 {
		b.T = a.T
		return b
	}
	if b.Checks == 0 {
		return a
	}
	wa, wb := a.Checks, b.Checks
	return model.Bucket{
		T: a.T, Checks: wa + wb, Successes: a.Successes + b.Successes, Violations: a.Violations + b.Violations,
		AvgDNSMs: weighted(a.AvgDNSMs, wa, b.AvgDNSMs, wb), AvgConnect: weighted(a.AvgConnect, wa, b.AvgConnect, wb),
		AvgProxyMs: weighted(a.AvgProxyMs, wa, b.AvgProxyMs, wb),
		AvgTLSMs:   weighted(a.AvgTLSMs, wa, b.AvgTLSMs, wb), AvgTTFBMs: weighted(a.AvgTTFBMs, wa, b.AvgTTFBMs, wb),
		AvgDownload: weighted(a.AvgDownload, wa, b.AvgDownload, wb), AvgTotalMs: weighted(a.AvgTotalMs, wa, b.AvgTotalMs, wb),
		P95TotalMs: weighted(a.P95TotalMs, wa, b.P95TotalMs, wb), TrimMeanMs: weighted(a.TrimMeanMs, wa, b.TrimMeanMs, wb),
		MinTotalMs: lower(a.MinTotalMs, b.MinTotalMs), MaxTotalMs: higher(a.MaxTotalMs, b.MaxTotalMs),
		AvgSize: weighted(a.AvgSize, wa, b.AvgSize, wb),
	}
}

// addRollups complète les séries avec les cumuls : [from, plan.hourly[ en jours, [plan.hourly, plan.raw[ en heures.
func (s *Store) addRollups(ctx context.Context, by GroupBy, ids []model.ID, from time.Time, step time.Duration, p tierPlan,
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
		if err := s.rollupBuckets(ctx, hourlyTable, by, ids, p.hourly, p.raw, from, step, put); err != nil {
			return err
		}
	}
	if from.Before(p.hourly) {
		return s.rollupBuckets(ctx, dailyTable, by, ids, from, p.hourly, from, step, put)
	}
	return nil
}
