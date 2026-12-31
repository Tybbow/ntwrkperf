package db

import (
	"context"
	"database/sql"
	"encoding/json"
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

// rawComplete : les mesures brutes de la tranche [t, t+unit[ sont-elles toutes là ? Oui si aucun cumul ne la couvre, ou si son
// cumul ne compte pas plus de requêtes qu'elles (une URL créée en cours de tranche, une tranche que la purge n'a pas touchée).
func (s *Store) rawComplete(ctx context.Context, table string, by GroupBy, ids []model.ID, t time.Time, unit time.Duration) (bool, error) {
	var ok bool
	err := s.DB.QueryRowContext(ctx, `SELECT
			COALESCE((SELECT SUM(r.checks) FROM `+table+` r JOIN monitors m ON m.id = r.monitor_id
				WHERE `+monitorKey(by)+` = ANY($1) AND r.t = $2), 0)
			<= (SELECT COUNT(*) FROM checks c JOIN monitors m ON m.id = c.monitor_id
				WHERE `+monitorKey(by)+` = ANY($1) AND c.checked_at >= $2 AND c.checked_at < $3)`,
		ids, t, t.Add(unit)).Scan(&ok)
	return ok, err
}

// coverage décrit ce que ce plan lit, sans rien relire en base : une tranche de cumul se lit en entier dès que son début est
// dans [de, à[ (voir les requêtes de MonitorStats), donc [a, b[ lu en cumuls de pas d couvre [ceilTo(a, d), ceilTo(b, d)[.
// Les mesures brutes se lisent exactement sur [raw, to[. Seuls les segments qui ont au moins une tranche sont listés.
func (p tierPlan) coverage(from, to time.Time) model.Coverage {
	const day = 24 * time.Hour
	c := model.Coverage{Resolutions: []string{}, Segments: []model.CoverageSegment{}}
	add := func(res string, a, b time.Time) {
		if a.Before(b) {
			c.Segments = append(c.Segments, model.CoverageSegment{Resolution: res, From: a.UTC(), To: b.UTC()})
			c.Resolutions = append(c.Resolutions, res)
		}
	}
	if from.Before(p.hourly) {
		add(model.ResolutionDaily, ceilTo(from, day), ceilTo(p.hourly, day))
	}
	if p.hourly.Before(p.raw) {
		add(model.ResolutionHourly, ceilTo(p.hourly, time.Hour), ceilTo(p.raw, time.Hour))
	}
	if p.raw.Before(to) {
		add(model.ResolutionRaw, p.raw, to)
	}
	if len(c.Segments) == 0 {
		c.EffectiveFrom, c.EffectiveTo = from.UTC(), to.UTC()
		return c
	}
	first, last := c.Segments[0], c.Segments[len(c.Segments)-1]
	c.EffectiveFrom, c.EffectiveTo = first.From, last.To
	c.BoundsAdjusted = !first.From.Equal(from) || !last.To.Equal(to)
	for i := 1; i < len(c.Segments); i++ {
		if !c.Segments[i-1].To.Equal(c.Segments[i].From) { // un trou ou un recouvrement entre deux résolutions
			c.BoundsAdjusted = true
		}
	}
	return c
}

// planTiers cherche les frontières. hourlyOK et dailyOK disent si la tranche demandée est un multiple d'une heure et
// d'un jour : sans cela, un cumul ne se découpe pas.
//
// Un cumul se lit en entier ou pas du tout : chaque mesure ne doit compter qu'une fois. La frontière entre les jours et
// les heures tombe donc sur un début de jour (UTC), celle entre les heures et les mesures brutes sur un début d'heure ;
// sans cumuls d'une heure, les mesures brutes commencent à un début de jour. La tranche où commencent les mesures brutes
// se lit dans son cumul si la purge en a retiré une partie, dans les mesures brutes sinon.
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
	rawStart := to
	if firstRaw.Valid {
		rawStart = firstRaw.Time
	}
	if !rawStart.After(from) {
		return p, nil // les mesures brutes couvrent tout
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
	// La tranche d'une heure, ou à défaut d'un jour, où commencent les mesures brutes : complète, elle s'y lit.
	hourStart, dayStart := rawStart.Truncate(time.Hour), rawStart.Truncate(day)
	hourComplete, dayComplete := true, true
	if lastH.Valid {
		if hourComplete, err = s.rawComplete(ctx, hourlyTable, by, ids, hourStart, time.Hour); err != nil {
			return p, err
		}
	}
	if lastD.Valid {
		if dayComplete, err = s.rawComplete(ctx, dailyTable, by, ids, dayStart, day); err != nil {
			return p, err
		}
	}
	// Aucun cumul avant cette tranche, et elle est complète : rien n'a été purgé (une URL créée pendant la période), les
	// mesures brutes disent tout.
	if (!firstH.Valid || !firstH.Time.Before(hourStart)) && (!firstD.Valid || !firstD.Time.Before(dayStart)) &&
		hourComplete && (lastH.Valid || dayComplete) {
		return p, nil
	}
	rawFrom := func(start time.Time, unit time.Duration, complete bool) time.Time {
		if complete {
			return start
		}
		return start.Add(unit)
	}
	switch {
	case lastH.Valid:
		p.raw = minTime(rawFrom(hourStart, time.Hour, hourComplete), lastH.Time.Add(time.Hour))
	case lastD.Valid:
		p.raw = minTime(rawFrom(dayStart, day, dayComplete), lastD.Time.Add(day))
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

// rollupBuckets lit les cumuls de [lo, hi[ regroupés par tranche de `step` (alignées sur `origin`).
// Les moyennes sont pondérées ; le minimum et le maximum restent exacts ; le p95 et la moyenne tronquée d'une tranche
// qui regroupe plusieurs cumuls sont la moyenne pondérée de ceux des cumuls (une approximation). Les temps en maintenance
// (maint_curve) se réunissent ici, par mergeMaint, comme les parts des cumuls qui mêlent plusieurs périmètres.
func (s *Store) rollupBuckets(ctx context.Context, table string, by GroupBy, ids []model.ID, lo, hi, origin time.Time,
	step time.Duration, scopes scopeSpans, each func(id model.ID, b model.Bucket)) error {
	key := "r.monitor_id"
	if by == ByDomain {
		key = "m.domain_id"
	}
	args := []any{ids, fmt.Sprintf("%d seconds", int(step.Seconds())), origin, lo, hi}
	join, fits := scopes.join("r.monitor_id", "r.t", &args), scopes.fits()
	wavg := func(col string) string { // moyenne d'une colonne, pondérée par le nombre de requêtes mesurées de chaque ligne
		return `SUM(r.` + col + ` * r.measured) FILTER (WHERE ` + fits + `) / NULLIF(SUM(r.measured) FILTER (WHERE ` + fits + ` AND r.` + col + ` IS NOT NULL), 0)`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+key+`, date_bin($2::interval, r.t, $3::timestamptz),
		SUM(r.checks)::int, SUM(r.successes)::int, SUM(r.violations)::int,
		`+strings.Join([]string{wavg("avg_dns_ms"), wavg("avg_connect_ms"), wavg("avg_proxy_ms"), wavg("avg_tls_ms"), wavg("avg_ttfb_ms"),
		wavg("avg_download_ms"), wavg("avg_total_ms"), wavg("p95_total_ms"), wavg("trim_mean_ms")}, ", ")+`,
		MIN(r.min_total_ms) FILTER (WHERE `+fits+`), MAX(r.max_total_ms) FILTER (WHERE `+fits+`), `+wavg("avg_size_bytes")+`,
		CASE WHEN bool_or(r.v < 3) THEN NULL ELSE `+wavg("px_connect_ms")+` END,
		COALESCE(SUM(r.maintenance - COALESCE(r.planned_maint, 0)), 0)::int, bool_or(r.maintenance IS NULL),
		COALESCE(SUM(r.planned), 0)::int, COALESCE(SUM(r.planned_fail), 0)::int,
		jsonb_agg(r.maint_curve) FILTER (WHERE r.maint_curve IS NOT NULL),
		COALESCE(bit_or(COALESCE(r.ran, `+fmt.Sprint(allPhases)+`)) FILTER (WHERE r.measured > 0 AND `+fits+`), 0),
		COALESCE(SUM(r.measured) FILTER (WHERE `+fits+`), 0)::int, COALESCE(SUM(`+okWeight+`) FILTER (WHERE NOT `+fits+`), 0)::int,
		COALESCE(bool_or(`+unscopedRollup+`) FILTER (WHERE r.measured > 0 AND `+fits+`), false),
		`+scopes.partsSQL("r.t")+`
		FROM `+table+` r JOIN monitors m ON m.id = r.monitor_id`+join+`
		WHERE `+monitorKey(by)+` = ANY($1) AND r.t >= $4 AND r.t < $5 GROUP BY 1, 2`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id           model.ID
			b            model.Bucket
			maint, parts []byte
			ran          model.PhaseSet
			measured     int
		)
		if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs,
			&b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.P95TotalMs, &b.TrimMeanMs, &b.MinTotalMs, &b.MaxTotalMs, &b.AvgSize,
			&b.PxConnect, &b.Maintenance, &b.MaintenanceUnknown, &b.Planned, &b.PlannedFail, &maint, &ran, &measured, &b.Excluded, &b.Unscoped, &parts); err != nil {
			return err
		}
		onlyRan(ran, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload)
		kept, err := keptParts(parts)
		if err != nil {
			return err
		}
		addParts(&b, measured, kept)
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

// pxWeighted : comme weighted, mais une partie inconnue (un cumul ancien) rend le tout inconnu : la mise en forme du proxy
// retombe alors sur l'ancienne règle plutôt que de déplacer une connexion fausse. Une partie sans durée (totalA ou totalB vide) ne
// compte pas.
func pxWeighted(a, totalA *float64, wa int, b, totalB *float64, wb int) *float64 {
	switch {
	case totalA == nil:
		return b
	case totalB == nil:
		return a
	case a == nil || b == nil:
		return nil
	}
	return weighted(a, wa, b, wb)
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

// phaseWeighted : weighted pour la moyenne d'une phase, rapportée à toutes les mesures d'une partie. Vide, elle n'a eu lieu dans
// aucune : elle y compte pour 0 si la partie a des mesures (une durée totale), pour que les phases empilées fassent toujours le total.
func phaseWeighted(a, totalA *float64, wa int, b, totalB *float64, wb int) *float64 {
	if a == nil && b == nil {
		return nil
	}
	if a == nil && totalA != nil {
		a = new(float64)
	}
	if b == nil && totalB != nil {
		b = new(float64)
	}
	return weighted(a, wa, b, wb)
}

// durations : les durées d'une tranche ; n : le nombre de requêtes qu'elles représentent.
func durations(b model.Bucket, n int) *model.MaintCurve {
	return &model.MaintCurve{N: n, AvgDNSMs: b.AvgDNSMs, AvgConnect: b.AvgConnect, AvgProxyMs: b.AvgProxyMs,
		AvgTLSMs: b.AvgTLSMs, AvgTTFBMs: b.AvgTTFBMs, AvgDownload: b.AvgDownload, AvgTotalMs: b.AvgTotalMs,
		P95TotalMs: b.P95TotalMs, TrimMeanMs: b.TrimMeanMs, MinTotalMs: b.MinTotalMs, MaxTotalMs: b.MaxTotalMs,
		AvgSize: b.AvgSize, PxConnect: b.PxConnect}
}

// addParts ajoute à une tranche, dont les durées représentent measured requêtes, celles des parts à garder de ses autres cumuls.
// b.Excluded compte les requêtes réussies de ces cumuls : il ne reste que celles des parts écartées.
func addParts(b *model.Bucket, measured int, parts []keptPart) {
	c := durations(*b, measured)
	if measured == 0 {
		c = nil
	}
	for _, p := range parts {
		if p.All != nil && p.All.N > 0 {
			c, b.Unscoped = mergeMaint(c, p.All), b.Unscoped || p.Class == model.ClassUnknown
		}
		if p.OK != nil {
			b.Excluded -= p.OK.N
		}
	}
	if c == nil {
		return
	}
	b.AvgDNSMs, b.AvgConnect, b.AvgProxyMs, b.AvgTLSMs = c.AvgDNSMs, c.AvgConnect, c.AvgProxyMs, c.AvgTLSMs
	b.AvgTTFBMs, b.AvgDownload, b.AvgTotalMs, b.P95TotalMs = c.AvgTTFBMs, c.AvgDownload, c.AvgTotalMs, c.P95TotalMs
	b.TrimMeanMs, b.MinTotalMs, b.MaxTotalMs, b.AvgSize, b.PxConnect = c.TrimMeanMs, c.MinTotalMs, c.MaxTotalMs, c.AvgSize, c.PxConnect
}

// mergeMaint réunit les durées de deux parties d'une même tranche (ses temps en maintenance, ou ceux des parts de ses cumuls),
// pondérées par leurs requêtes.
func mergeMaint(a, b *model.MaintCurve) *model.MaintCurve {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	wa, wb := a.N, b.N
	phase := func(x, y *float64) *float64 { return phaseWeighted(x, a.AvgTotalMs, wa, y, b.AvgTotalMs, wb) }
	return &model.MaintCurve{N: wa + wb,
		AvgDNSMs: phase(a.AvgDNSMs, b.AvgDNSMs), AvgConnect: phase(a.AvgConnect, b.AvgConnect),
		AvgProxyMs: phase(a.AvgProxyMs, b.AvgProxyMs), AvgTLSMs: phase(a.AvgTLSMs, b.AvgTLSMs),
		AvgTTFBMs: phase(a.AvgTTFBMs, b.AvgTTFBMs), AvgDownload: phase(a.AvgDownload, b.AvgDownload),
		AvgTotalMs: weighted(a.AvgTotalMs, wa, b.AvgTotalMs, wb), P95TotalMs: weighted(a.P95TotalMs, wa, b.P95TotalMs, wb),
		TrimMeanMs: weighted(a.TrimMeanMs, wa, b.TrimMeanMs, wb), MinTotalMs: lower(a.MinTotalMs, b.MinTotalMs),
		MaxTotalMs: higher(a.MaxTotalMs, b.MaxTotalMs), AvgSize: weighted(a.AvgSize, wa, b.AvgSize, wb),
		PxConnect: pxWeighted(a.PxConnect, a.AvgTotalMs, wa, b.PxConnect, b.AvgTotalMs, wb),
	}
}

// mergeBuckets réunit deux parties d'une même tranche (par exemple une heure cumulée et les mesures brutes qui la suivent). Les
// durées sont pondérées par les requêtes de chacune, sans celles que le périmètre écarte.
func mergeBuckets(a, b model.Bucket) model.Bucket {
	if a.Checks == 0 {
		b.T = a.T
		return b
	}
	if b.Checks == 0 {
		return a
	}
	wa, wb := a.Checks-a.Excluded, b.Checks-b.Excluded
	phase := func(x, y *float64) *float64 { return phaseWeighted(x, a.AvgTotalMs, wa, y, b.AvgTotalMs, wb) }
	return model.Bucket{
		T: a.T, Checks: a.Checks + b.Checks, Successes: a.Successes + b.Successes, Violations: a.Violations + b.Violations,
		Excluded: a.Excluded + b.Excluded, Unscoped: a.Unscoped || b.Unscoped,
		Planned: a.Planned + b.Planned, PlannedFail: a.PlannedFail + b.PlannedFail,
		Maintenance: a.Maintenance + b.Maintenance, MaintenanceUnknown: a.MaintenanceUnknown || b.MaintenanceUnknown,
		AvgDNSMs: phase(a.AvgDNSMs, b.AvgDNSMs), AvgConnect: phase(a.AvgConnect, b.AvgConnect),
		AvgProxyMs: phase(a.AvgProxyMs, b.AvgProxyMs),
		AvgTLSMs:   phase(a.AvgTLSMs, b.AvgTLSMs), AvgTTFBMs: phase(a.AvgTTFBMs, b.AvgTTFBMs),
		AvgDownload: phase(a.AvgDownload, b.AvgDownload), AvgTotalMs: weighted(a.AvgTotalMs, wa, b.AvgTotalMs, wb),
		P95TotalMs: weighted(a.P95TotalMs, wa, b.P95TotalMs, wb), TrimMeanMs: weighted(a.TrimMeanMs, wa, b.TrimMeanMs, wb),
		MinTotalMs: lower(a.MinTotalMs, b.MinTotalMs), MaxTotalMs: higher(a.MaxTotalMs, b.MaxTotalMs),
		AvgSize: weighted(a.AvgSize, wa, b.AvgSize, wb), PxConnect: pxWeighted(a.PxConnect, a.AvgTotalMs, wa, b.PxConnect, b.AvgTotalMs, wb),
		Maint: mergeMaint(a.Maint, b.Maint),
	}
}

// addRollups complète les séries avec les cumuls : [from, plan.hourly[ en jours, [plan.hourly, plan.raw[ en heures.
func (s *Store) addRollups(ctx context.Context, by GroupBy, ids []model.ID, from time.Time, step time.Duration, p tierPlan,
	scopes scopeSpans, out []model.Series, index map[model.ID]int) error {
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
		if err := s.rollupBuckets(ctx, hourlyTable, by, ids, p.hourly, p.raw, from, step, scopes, put); err != nil {
			return err
		}
	}
	if from.Before(p.hourly) {
		return s.rollupBuckets(ctx, dailyTable, by, ids, from, p.hourly, from, step, scopes, put)
	}
	return nil
}
