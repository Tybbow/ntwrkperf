package db

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// RecentChecks retourne les n derniers checks de chaque monitor (ordre décroissant).
func (s *Store) RecentChecks(ctx context.Context, ids []model.ID, n int) (map[model.ID][]model.Check, error) {
	out := map[model.ID][]model.Check{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+checkCols+`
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

// Agg24h : uptime et p95 (checks réussis, comparables au dernier périmètre) sur 24 h.
type Agg24h struct {
	Uptime *float64
	P95    *float64
}

func (s *Store) Stats24h(ctx context.Context, ids []model.ID) (map[model.ID]Agg24h, error) {
	out := map[model.ID]Agg24h{}
	if len(ids) == 0 {
		return out, nil
	}
	logs, err := s.scopeLogs(ctx, ByMonitor, ids, time.Now())
	if err != nil {
		return nil, err
	}
	scopes, args := spansOf(logs, onePeriod), []any{ids}
	rows, err := s.DB.QueryContext(ctx, `SELECT monitor_id,
		100.0 * COUNT(*) FILTER (WHERE `+availableSQL("")+`) / COUNT(*),
		percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE `+okSQL("")+` AND `+scopes.kept("c.")+`)
		FROM checks c`+scopes.join("monitor_id", "checked_at", &args)+` WHERE monitor_id = ANY($1) AND checked_at > now() - interval '24 hours'
		GROUP BY monitor_id`, args...)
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

// StatusSince retourne le premier check de la série en cours (réussite ou échec ininterrompu). Les mesures faites pendant une
// maintenance planifiée ne l'interrompent pas.
func (s *Store) StatusSince(ctx context.Context, monitorID model.ID, success bool) (*time.Time, error) {
	var t *time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT MIN(checked_at) FROM checks WHERE monitor_id = $1 AND planned_id IS NULL
		AND checked_at > COALESCE((SELECT checked_at FROM checks WHERE monitor_id = $1 AND planned_id IS NULL AND success <> $2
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

// violationsSQL : la mesure d'une URL (c = checks, m = monitors) réussie, hors maintenance, mais au-delà d'un de ses seuils.
// Une page de maintenance n'est ni une panne ni une lenteur : elle se compte à part (colonne maintenance). Les seuils valent pour ce
// que l'URL mesure aujourd'hui : une mesure d'un autre périmètre n'est pas jugée (model.Monitor.Violations fait de même).
var violationsSQL = `c.success AND NOT c.maintenance AND c.planned_id IS NULL AND (
			c.dns_ms > m.max_dns_ms OR c.connect_ms + c.proxy_ms > m.max_connect_ms OR c.tls_ms > m.max_tls_ms OR
			c.ttfb_ms > m.max_ttfb_ms OR c.download_ms > m.max_download_ms OR c.total_ms > m.max_total_ms) AND ` + comparableSQL

// Lecture d'une série, en trois parties qui ne se recouvrent jamais (chaque mesure compte une fois) :
//
//   - [from, plan.raw[ : les mesures brutes n'existent plus, on lit les cumuls d'un jour et d'une heure (addRollups) ;
//   - [plan.raw, cut[ : des heures entières déjà cumulées, lues dans leur cumul quand il donne exactement ce que les mesures
//     brutes donneraient (voir hourlyCut) ;
//   - [cut, to[ : les mesures brutes.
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
	put := func(id model.ID, b model.Bucket) {
		if i, ok := index[id]; ok {
			if pos := int(b.T.Sub(from) / step); pos >= 0 && pos < len(out[i].Buckets) {
				out[i].Buckets[pos] = mergeBuckets(out[i].Buckets[pos], b)
			}
		}
	}

	// Les mesures brutes ne couvrent peut-être pas toute la période : le début se lit dans les cumuls. Un filtre par code
	// HTTP ne se lit que dans les mesures brutes (les cumuls n'en gardent pas le détail).
	filtered := len(f.Classes)+len(f.Codes) > 0
	plan := tierPlan{hourly: from, raw: from}
	if !filtered {
		var err error
		if plan, err = s.planTiers(ctx, by, ids, from, to, step%time.Hour == 0, step%(24*time.Hour) == 0); err != nil {
			return nil, err
		}
	}
	// Les périmètres : dans chaque tranche, seules comptent pour les durées les mesures comparables à celui en vigueur à sa fin.
	var scopes scopeSpans
	var logs map[model.ID]scopeLog
	if !light {
		var err error
		if logs, err = s.scopeLogs(ctx, by, ids, to); err != nil {
			return nil, err
		}
		scopes = spansOf(logs, func(at time.Time) time.Time { return from.Add(max(at.Sub(from), 0).Truncate(step)) })
		if by == ByMonitor {
			for i := range out {
				out[i].ScopeChanges = logs[out[i].ID].within(from, to)
			}
		}
	}
	// Un cumul d'une heure remplace exactement ses mesures brutes pour des comptes (ils s'additionnent), et pour toute une
	// tranche d'une URL qui dure une heure (son p95 et sa moyenne tronquée sont ceux de l'heure). Pas pour le p95 de plusieurs
	// heures ni de plusieurs URL : il ne se déduit pas des p95 de chaque heure.
	cut := plan.raw
	if !filtered && step%time.Hour == 0 && (light || (by == ByMonitor && step == time.Hour)) {
		var err error
		if cut, err = s.hourlyCut(ctx, by, ids, plan.raw, to, step, from, light, scopes, put); err != nil {
			return nil, err
		}
	}
	if logging.Tracing() {
		traceSeries(ctx, step, from, to, plan.raw, cut, filtered, light, by, len(ids), len(out[0].Buckets))
	}
	if cut.Before(to) {
		if err := s.rawBuckets(ctx, by, ids, from, step, cut, to, f, light, scopes, put); err != nil {
			return nil, err
		}
	}
	if err := s.addRollups(ctx, by, ids, from, step, plan, scopes, out, index); err != nil {
		return nil, err
	}
	if by == ByMonitor && !light {
		for i := range out {
			out[i].MeasureScope = nameScopes(out[i].Buckets, logs[out[i].ID], step)
		}
	}
	return out, nil
}

// nameScopes donne à chaque tranche d'une URL le périmètre de ses durées, et rend celui de la dernière qui en a.
func nameScopes(buckets []model.Bucket, l scopeLog, step time.Duration) (last string) {
	for i := range buckets {
		if b := &buckets[i]; b.AvgTotalMs != nil {
			if !b.Unscoped {
				b.Scope = l.before(b.T.Add(step))
			}
			last = b.Scope.String()
		}
	}
	return last
}

// traceSeries dit d'où vient une série : mesures brutes, cumuls ou les deux, et pourquoi le brut sert quand il sert seul.
func traceSeries(ctx context.Context, step time.Duration, from, to, rawFrom, cut time.Time, filtered, light bool, by GroupBy, series, buckets int) {
	rolled, raw := cut.After(from) || rawFrom.After(from), cut.Before(to)
	source, reason := "raw", ""
	switch {
	case rolled && raw:
		source = "mixed"
	case rolled:
		source = "rollup"
	case filtered:
		reason = "status_filter"
	case step%time.Hour != 0:
		reason = "step_not_whole_hours"
	case !light && (by != ByMonitor || step != time.Hour):
		reason = "exact_percentile"
	default:
		reason = "rollup_unavailable"
	}
	logging.Trace(ctx, "", "data.series", "Série calculée", "source", source, "reason", reason, "step_s", int(step.Seconds()),
		"from_utc", from, "to_utc", to, "series", series, "buckets", buckets)
}

// rawBuckets lit les mesures brutes de [lo, hi[ par tranche de `step` (alignées sur origin) et passe chaque tranche à put.
//
// « Chronométré » : réussi, ou en échec avec une durée relevée (503, 403, délai dépassé pendant le DNS…) : le graphique
// montre ce qui s'est passé, comme le mode « données brutes ». Seul un échec sans aucune durée (erreur avant la première
// mesure) reste hors des moyennes. Les requêtes en maintenance détectée forment leurs propres lignes (GROUP BY) : leurs
// temps vont dans Maint et n'entrent dans aucune moyenne de la tranche (la page de maintenance répond vite).
//
// Le p95 et la moyenne tronquée (on écarte floor(5 %) des plus lents) se calculent ici, sur les durées de chaque tranche :
// la base les envoie sans les trier, ce qui lui laisse agréger en parallèle, sans trier toutes les mesures de la période.
func (s *Store) rawBuckets(ctx context.Context, by GroupBy, ids []model.ID, origin time.Time, step time.Duration, lo, hi time.Time,
	f StatusFilter, light bool, scopes scopeSpans, put func(model.ID, model.Bucket)) error {
	key := string(by)
	interval := fmt.Sprintf("%d seconds", int(step.Seconds()))
	if light {
		rows, err := s.DB.QueryContext(ctx, `SELECT `+key+` AS gid, date_bin($2::interval, c.checked_at, $3::timestamptz) AS t,
				COUNT(*), COUNT(*) FILTER (WHERE c.success), COUNT(*) FILTER (WHERE `+violationsSQL+`),
				COUNT(*) FILTER (WHERE c.maintenance AND c.planned_id IS NULL), COUNT(c.planned_id),
				COUNT(*) FILTER (WHERE c.planned_id IS NOT NULL AND NOT c.success)
			FROM checks c JOIN monitors m ON m.id = c.monitor_id
			WHERE `+key+` = ANY($1) AND c.checked_at >= $4 AND c.checked_at < $5
			GROUP BY 1, 2`, ids, interval, origin, lo, hi)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				id model.ID
				b  model.Bucket
			)
			if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.Maintenance, &b.Planned, &b.PlannedFail); err != nil {
				return err
			}
			put(id, b)
		}
		return rows.Err()
	}
	args := []any{ids, interval, origin, lo, hi, f.Classes, f.Codes}
	join, kept := scopes.join("c.monitor_id", "c.checked_at", &args), scopes.kept("c.")
	rows, err := s.DB.QueryContext(ctx, `SELECT gid, t, COUNT(*), COUNT(*) FILTER (WHERE success), COUNT(*) FILTER (WHERE slow),
			AVG(dns_ms) FILTER (WHERE timed), AVG(connect_ms) FILTER (WHERE timed), AVG(proxy_ms) FILTER (WHERE timed),
			AVG(tls_ms) FILTER (WHERE timed), AVG(ttfb_ms) FILTER (WHERE timed),
			AVG(download_ms) FILTER (WHERE timed), AVG(total_ms) FILTER (WHERE timed),
			MIN(total_ms) FILTER (WHERE timed), MAX(total_ms) FILTER (WHERE timed), AVG(size_bytes) FILTER (WHERE timed),
			AVG(px_connect_ms) FILTER (WHERE timed), array_agg(total_ms) FILTER (WHERE timed),
			COUNT(*) FILTER (WHERE maintenance AND planned_id IS NULL), COUNT(planned_id),
			COUNT(*) FILTER (WHERE planned_id IS NOT NULL AND NOT success), maintenance,
			COALESCE(bit_or(ran) FILTER (WHERE timed), 0), COUNT(*) FILTER (WHERE excluded), COALESCE(bool_or(unscoped) FILTER (WHERE timed), false)
		FROM (SELECT `+key+` AS gid, date_bin($2::interval, c.checked_at, $3::timestamptz) AS t, c.success,
				(`+timedSQL("c.")+` AND (c.maintenance OR `+kept+`)) AS timed, (`+okSQL("c.")+` AND NOT `+kept+`) AS excluded,
				(`+violationsSQL+`) AS slow, c.maintenance, c.planned_id, (`+ranSQL("c.")+`) AS ran, `+unscopedSQL("c.")+` AS unscoped,
				CASE WHEN c.via_proxy THEN c.connect_ms ELSE 0 END AS px_connect_ms,
				c.dns_ms, c.connect_ms, c.proxy_ms, c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes
			FROM checks c JOIN monitors m ON m.id = c.monitor_id`+join+`
			WHERE `+key+` = ANY($1) AND c.checked_at >= $4 AND c.checked_at < $5
			  AND (cardinality($6::int[]) + cardinality($7::int[]) = 0 OR c.status_code / 100 = ANY($6::int[]) OR c.status_code = ANY($7::int[]))
		) x GROUP BY 1, 2, maintenance`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	types := pgtype.NewMap()
	for rows.Next() {
		var (
			id    model.ID
			b     model.Bucket
			times []float64
			maint bool
			ran   model.PhaseSet
		)
		if err := rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs,
			&b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.MinTotalMs, &b.MaxTotalMs, &b.AvgSize,
			&b.PxConnect, types.SQLScanner(&times), &b.Maintenance, &b.Planned, &b.PlannedFail, &maint, &ran, &b.Excluded, &b.Unscoped); err != nil {
			return err
		}
		onlyRan(ran, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload)
		slices.Sort(times)
		b.P95TotalMs, b.TrimMeanMs = percentileCont(times, 0.95), trimmedMean(times)
		if maint {
			b = asMaintenance(b, len(times))
		}
		put(id, b)
	}
	return rows.Err()
}

// asMaintenance range les temps d'une ligne de requêtes en maintenance dans Maint : la tranche garde ses comptes et aucune
// durée. n : le nombre de requêtes chronométrées.
func asMaintenance(b model.Bucket, n int) model.Bucket {
	out := model.Bucket{T: b.T, Checks: b.Checks, Successes: b.Successes, Violations: b.Violations,
		Maintenance: b.Maintenance, Planned: b.Planned, PlannedFail: b.PlannedFail}
	if n > 0 {
		out.Maint = durations(b, n)
	}
	return out
}

// percentileCont : la fonction percentile_cont de PostgreSQL sur des valeurs triées, au bit près (même formule, mêmes
// arrondis). nil sans valeur.
func percentileCont(sorted []float64, p float64) *float64 {
	n := len(sorted)
	if n == 0 {
		return nil
	}
	pos := p * float64(n-1)
	first := math.Floor(pos)
	v := sorted[int(first)]
	if second := math.Ceil(pos); second != first {
		lo, hi := v, sorted[int(second)]
		v = lo + float64((pos-first)*(hi-lo)) // la conversion empêche une multiplication-addition fusionnée : même arrondi qu'en SQL
	}
	return &v
}

// trimmedMean : la moyenne des valeurs triées sans les floor(5 %) plus lentes, additionnées de la plus petite à la plus grande
// comme le faisait la requête SQL. nil sans valeur.
func trimmedMean(sorted []float64) *float64 {
	k := len(sorted) - len(sorted)/20
	if k == 0 {
		return nil
	}
	sum := 0.0
	for _, v := range sorted[:k] {
		sum += v
	}
	v := sum / float64(k)
	return &v
}

// hourlyCut lit dans les cumuls d'une heure les heures entières de [lo, to[ déjà cumulées, et rend la fin de cette partie
// (lo si rien ne s'y lit). Un cumul y remplace ses mesures brutes seulement s'il en donne exactement le résultat :
//
//   - l'heure est terminée et cumulée : avant le dernier cumul fait (un calcul couvre toutes les URL à la fois, d'une heure à
//     la suivante ; une mesure écrite après le cumul de son heure le recalcule, voir InsertCheck), et finie depuis au moins
//     rollupDelay (une heure que le calcul habituel ne cumulerait pas encore n'est jamais lue dans un cumul), et non marquée par
//     une mesure arrivée en retard (rollup_dirty : son cumul ne la compte peut-être pas encore). Une heure cumulée sans
//     ligne pour une URL est une heure où elle n'a rien mesuré, à condition que la purge des cumuls ne l'ait pas touchée : si
//     les cumuls d'une heure commencent après lo alors qu'il reste des mesures brutes avant eux (conservation des heures égale
//     à celle des mesures brutes), rien ne s'y lit ;
//   - le cumul a été calculé avec les seuils actuels de l'URL (colonne limits) et les règles actuelles (v ≥ 5) : sinon, ses
//     requêtes au-delà d'un seuil ne seraient pas celles d'aujourd'hui. Un seul cumul qui ne convient pas, et toute la
//     période se lit dans les mesures brutes (le calcul de chaque heure remet ensuite les cumuls à jour, voir refreshLimits) ;
//   - ses mesures à garder forment la ligne entière ou une seule de ses parts : le p95 de deux parts ne se déduit pas des leurs.
//
// light : seulement les comptes (ils s'additionnent). Sinon (une URL, des tranches d'une heure) : toute la tranche.
func (s *Store) hourlyCut(ctx context.Context, by GroupBy, ids []model.ID, lo, to time.Time, step time.Duration, origin time.Time,
	light bool, scopes scopeSpans, put func(model.ID, model.Bucket)) (time.Time, error) {
	var first, last sql.NullTime
	var marked bool
	if err := s.DB.QueryRowContext(ctx, `SELECT min(t), max(t), EXISTS (SELECT 1 FROM rollup_dirty d JOIN monitors m ON m.id = d.monitor_id
			WHERE NOT d.daily AND `+monitorKey(by)+` = ANY($1) AND d.t >= $2 AND d.t < $3) FROM `+hourlyTable, ids, lo, to).
		Scan(&first, &last, &marked); err != nil || !last.Valid || marked {
		return lo, err
	}
	cut := minTime(minTime(last.Time.Add(time.Hour), to.Truncate(time.Hour)), time.Now().Add(-rollupDelay).Truncate(time.Hour))
	if !cut.After(lo) || !lo.Equal(lo.Truncate(time.Hour)) {
		return lo, nil
	}
	if first.Time.After(lo) { // des cumuls purgés avant first, ou rien à cumuler avant eux ?
		var purged bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM monitors m WHERE `+monitorKey(by)+` = ANY($1) AND EXISTS (
				SELECT 1 FROM checks c WHERE c.monitor_id = m.id AND c.checked_at >= $2 AND c.checked_at < $3))`,
			ids, lo, first.Time).Scan(&purged); err != nil || purged {
			return lo, err
		}
	}
	valid := `r.v >= ` + rollupVersion + ` AND r.limits IS NOT DISTINCT FROM ` + limitsSQL
	var (
		rows *sql.Rows
		err  error
		scan func(*sql.Rows) (model.ID, model.Bucket, bool, error)
	)
	if light {
		rows, err = s.DB.QueryContext(ctx, `SELECT `+monitorKey(by)+`, date_bin($2::interval, r.t, $3::timestamptz),
				SUM(r.checks)::int, SUM(r.successes)::int, SUM(r.violations)::int,
				COALESCE(SUM(r.maintenance - COALESCE(r.planned_maint, 0)), 0)::int, COALESCE(SUM(r.planned), 0)::int,
				COALESCE(SUM(r.planned_fail), 0)::int,
				bool_and(`+valid+`)
			FROM `+hourlyTable+` r JOIN monitors m ON m.id = r.monitor_id
			WHERE `+monitorKey(by)+` = ANY($1) AND r.t >= $4 AND r.t < $5 GROUP BY 1, 2`,
			ids, fmt.Sprintf("%d seconds", int(step.Seconds())), origin, lo, cut)
		scan = func(rows *sql.Rows) (id model.ID, b model.Bucket, ok bool, err error) {
			err = rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.Maintenance, &b.Planned, &b.PlannedFail, &ok)
			return
		}
	} else {
		args := []any{ids, lo, cut}
		join := scopes.join("r.monitor_id", "r.t", &args)
		rows, err = s.DB.QueryContext(ctx, `SELECT r.monitor_id, r.t, r.checks, r.successes, r.violations, r.avg_dns_ms,
				r.avg_connect_ms, r.avg_proxy_ms, r.avg_tls_ms, r.avg_ttfb_ms, r.avg_download_ms, r.avg_total_ms, r.p95_total_ms,
				r.trim_mean_ms, r.min_total_ms, r.max_total_ms, r.avg_size_bytes, r.px_connect_ms, COALESCE(r.maintenance - COALESCE(r.planned_maint, 0), 0),
				COALESCE(r.planned, 0), COALESCE(r.planned_fail, 0), r.maint_curve,
				`+valid+`, COALESCE(r.ran, `+fmt.Sprint(allPhases)+`), r.successes - r.maintenance, `+unscopedRollup+`, `+scopes.fits()+`, `+scopes.onePartsSQL()+`
			FROM `+hourlyTable+` r JOIN monitors m ON m.id = r.monitor_id`+join+`
			WHERE r.monitor_id = ANY($1) AND r.t >= $2 AND r.t < $3`, args...)
		scan = func(rows *sql.Rows) (id model.ID, b model.Bucket, ok bool, err error) {
			var (
				maint, raw []byte
				ran        model.PhaseSet
				successes  int // hors maintenance
				fits       bool
			)
			if err = rows.Scan(&id, &b.T, &b.Checks, &b.Successes, &b.Violations, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs,
				&b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload, &b.AvgTotalMs, &b.P95TotalMs, &b.TrimMeanMs, &b.MinTotalMs,
				&b.MaxTotalMs, &b.AvgSize, &b.PxConnect, &b.Maintenance, &b.Planned, &b.PlannedFail, &maint, &ok, &ran, &successes, &b.Unscoped, &fits, &raw); err != nil {
				return
			}
			onlyRan(ran, &b.AvgDNSMs, &b.AvgConnect, &b.AvgProxyMs, &b.AvgTLSMs, &b.AvgTTFBMs, &b.AvgDownload)
			if !fits {
				var parts []keptPart
				if parts, err = keptParts(raw); err != nil {
					return
				}
				b = model.Bucket{T: b.T, Checks: b.Checks, Successes: b.Successes, Violations: b.Violations, Maintenance: b.Maintenance,
					Planned: b.Planned, PlannedFail: b.PlannedFail, Excluded: successes}
				addParts(&b, 0, parts)
				ok = ok && len(parts) <= 1
			}
			if maint != nil {
				err = json.Unmarshal(maint, &b.Maint)
			}
			return
		}
	}
	if err != nil {
		return lo, err
	}
	defer rows.Close()
	type part struct {
		id model.ID
		b  model.Bucket
	}
	var parts []part
	for rows.Next() {
		id, b, ok, err := scan(rows)
		if err != nil {
			return lo, err
		}
		if !ok {
			return lo, nil // un cumul calculé avec d'autres seuils ou d'autres règles, ou à prendre par morceaux : les mesures brutes
		}
		parts = append(parts, part{id, b})
	}
	if err := rows.Err(); err != nil {
		return lo, err
	}
	for _, p := range parts {
		put(p.id, p.b)
	}
	return cut, nil
}

func emptyBuckets(from, to time.Time, step time.Duration) []model.Bucket {
	var out []model.Bucket
	for t := from; t.Before(to); t = t.Add(step) {
		out = append(out, model.Bucket{T: t.UTC()})
	}
	return out
}

// maxErrorGroups : les groupes d'erreurs rendus, les plus fréquents d'abord.
const maxErrorGroups = 50

// ErrorGroups regroupe les échecs identiques d'un monitor sur [from, to[. Deux anciens messages qui ne diffèrent que par une valeur
// masquée (voir safeError) forment un seul groupe : le tri et la limite s'appliquent donc après la lecture.
func (s *Store) ErrorGroups(ctx context.Context, monitorID model.ID, from, to time.Time) ([]model.ErrorGroup, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT error, status_code, COUNT(*), MIN(checked_at), MAX(checked_at)
		FROM checks WHERE monitor_id = $1 AND NOT `+availableSQL("")+` AND checked_at >= $2 AND checked_at < $3
		GROUP BY error, status_code`, monitorID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type key struct {
		text string
		code int
	}
	out, at := []model.ErrorGroup{}, map[key]int{}
	for rows.Next() {
		var g model.ErrorGroup
		if err := rows.Scan(safeError{&g.Error}, &g.StatusCode, &g.Count, &g.First, &g.Last); err != nil {
			return nil, err
		}
		k := key{g.Error, g.StatusCode}
		i, seen := at[k]
		if !seen {
			at[k] = len(out)
			out = append(out, g)
			continue
		}
		o := &out[i]
		o.Count += g.Count
		if g.First.Before(o.First) {
			o.First = g.First
		}
		if g.Last.After(o.Last) {
			o.Last = g.Last
		}
	}
	slices.SortFunc(out, func(a, b model.ErrorGroup) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), b.Last.Compare(a.Last), cmp.Compare(a.Error, b.Error))
	})
	return out[:min(len(out), maxErrorGroups)], rows.Err()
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
