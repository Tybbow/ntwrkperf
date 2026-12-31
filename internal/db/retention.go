package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// Conservation des mesures : trois niveaux de précision. Les mesures brutes (checks) sont gardées RawDays jours ; chaque
// heure puis chaque jour terminé en est tiré un cumul (checks_hourly, checks_daily) qui reste bien après la purge des
// mesures brutes. Les cumuls sont calculés depuis les mesures brutes, jamais depuis d'autres cumuls : le minimum, le
// maximum et le p95 de chaque tranche sont donc exacts.

const settingRetention = "retention"

// oldestCheckSQL : la plus ancienne mesure brute, lue dans l'index de chaque URL (un min() sur toute la table la
// parcourrait en entier).
const oldestCheckSQL = `SELECT min(x) FROM (SELECT (SELECT min(checked_at) FROM checks WHERE monitor_id = m.id) AS x FROM monitors m) s`

const (
	hourlyTable = "checks_hourly"
	dailyTable  = "checks_daily"
)

// ErrRetentionUnreadable : le réglage de conservation enregistré est illisible ou hors limites. Le planificateur ne purge
// rien tant qu'il l'est : une installation réglée sur 365 jours ne doit pas retomber en silence sur 40.
var ErrRetentionUnreadable = errors.New("réglage de conservation illisible : ni cumul ni purge tant qu'il n'est pas corrigé (Paramètres > Données > Base de données)")

// Retention lit la conservation réglée dans Paramètres ; sans réglage, celle d'origine. Un réglage illisible renvoie les
// valeurs d'origine avec ErrRetentionUnreadable.
func (s *Store) Retention(ctx context.Context) (model.Retention, error) {
	r := model.DefaultRetention()
	raw, found, err := s.Setting(ctx, settingRetention)
	if err != nil || !found {
		return r, err
	}
	if err := json.Unmarshal([]byte(raw), &r); err != nil || ValidRetention(r) != nil {
		return model.DefaultRetention(), ErrRetentionUnreadable
	}
	return r, nil
}

// ValidRetention vérifie une conservation. Les durées s'entendent depuis maintenant : les heures et les jours gardés
// doivent donc couvrir au moins les mesures brutes, sinon il y aurait un trou.
func ValidRetention(r model.Retention) error {
	switch {
	case r.RawDays < 2 || r.RawDays > 3650:
		return invalid("mesures brutes : entre 2 et 3650 jours")
	case r.HourlyDays != 0 && (r.HourlyDays < r.RawDays || r.HourlyDays > 3650):
		return invalid("cumuls d'une heure : 0 (aucun) ou entre la durée des mesures brutes et 3650 jours")
	case r.DailyDays != 0 && (r.DailyDays < r.RawDays || r.DailyDays < r.HourlyDays || r.DailyDays > 36500):
		return invalid("cumuls d'un jour : 0 (sans limite) ou au moins la durée des cumuls d'une heure, jusqu'à 36500 jours")
	}
	return nil
}

// SetRetention enregistre la conservation.
func (s *Store) SetRetention(ctx context.Context, r model.Retention) error {
	if err := ValidRetention(r); err != nil {
		return err
	}
	raw, _ := json.Marshal(r)
	return s.SetSetting(ctx, settingRetention, string(raw))
}

// ResetRetention revient à la conservation d'origine.
func (s *Store) ResetRetention(ctx context.Context) error {
	return s.DeleteSetting(ctx, settingRetention)
}

// RollupChecks calcule les cumuls des heures et des jours terminés depuis le dernier calcul. À appeler avant la purge :
// une tranche doit être cumulée avant que ses mesures brutes disparaissent. Sans cumuls d'une heure (HourlyDays = 0),
// seuls les jours sont calculés.
func (s *Store) RollupChecks(ctx context.Context, r model.Retention) error {
	if err := s.rebuildRollups(ctx, r); err != nil {
		return fmt.Errorf("recalcul des cumuls : %w", err)
	}
	if r.HourlyDays > 0 {
		if err := s.rollup(ctx, hourlyTable, time.Hour); err != nil {
			return fmt.Errorf("cumuls d'une heure : %w", err)
		}
	}
	if err := s.rollup(ctx, dailyTable, 24*time.Hour); err != nil {
		return fmt.Errorf("cumuls d'un jour : %w", err)
	}
	if err := s.refreshMarked(ctx, r); err != nil {
		return fmt.Errorf("tranches marquées par une mesure en retard : %w", err)
	}
	if r.HourlyDays > 0 {
		if err := s.refreshLimits(ctx); err != nil {
			return fmt.Errorf("cumuls d'une heure aux anciens seuils : %w", err)
		}
	}
	return nil
}

// refreshMarked refait les tranches marquées par une mesure en retard (voir insertCheck), puis retire leurs marques. Une tranche
// que le calcul habituel n'a pas encore faite garde sa marque : il la fera, et le passage suivant la retirera. Une tranche plus
// ancienne que le plus ancien cumul (purgé) n'est pas recréée ; sans cumuls d'une heure, les marques des heures sont seulement
// retirées. Une marque renouvelée pendant le recalcul (autre mesure en retard, gen) reste pour le passage suivant. Une erreur
// laisse les marques : les séries continuent de lire les mesures brutes, et rien n'est purgé.
func (s *Store) refreshMarked(ctx context.Context, r model.Retention) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT daily, t, array_agg(monitor_id), array_agg(gen) FROM rollup_dirty GROUP BY 1, 2 ORDER BY 2`)
	if err != nil {
		return err
	}
	type tranche struct {
		daily bool
		t     time.Time
		ids   []int64
		gens  []int64
	}
	var todo []tranche
	types := pgtype.NewMap()
	for rows.Next() {
		var x tranche
		if err := rows.Scan(&x.daily, &x.t, types.SQLScanner(&x.ids), types.SQLScanner(&x.gens)); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range todo {
		table, step := hourlyTable, time.Hour
		if x.daily {
			table, step = dailyTable, 24*time.Hour
		}
		if x.t.Add(step).After(time.Now().Add(-rollupDelay)) {
			continue // pas encore cumulable : le calcul habituel la fera
		}
		if x.daily || r.HourlyDays > 0 {
			var oldest sql.NullTime
			if err := s.DB.QueryRowContext(ctx, `SELECT min(t) FROM `+table).Scan(&oldest); err != nil {
				return err
			}
			if !oldest.Valid || !x.t.Before(oldest.Time) {
				ids := make([]model.ID, len(x.ids))
				for i, id := range x.ids {
					ids[i] = model.ID(id)
				}
				if err := s.rollupRange(ctx, table, step, x.t, x.t.Add(step), true, ids); err != nil {
					return err
				}
			}
		}
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM rollup_dirty d USING unnest($1::bigint[], $2::bigint[]) AS x(m, g)
			WHERE d.monitor_id = x.m AND d.gen = x.g AND d.daily = $3 AND d.t = $4`, x.ids, x.gens, x.daily, x.t); err != nil {
			return err
		}
	}
	return nil
}

// refreshLimits recalcule les cumuls d'une heure dont les mesures brutes existent encore et qui ont été calculés avec d'autres
// seuils de lenteur que ceux de leur URL aujourd'hui (un seuil changé depuis). Tant qu'il en reste un, les séries qui le
// couvrent se lisent dans les mesures brutes (voir hourlyCut). Jour par jour, seulement pour les URL concernées, et seulement
// des heures déjà cumulées (de la première à la dernière concernées) : cumuler une heure pas encore faite pour une seule URL
// ferait croire aux lectures qu'elle est faite pour toutes. Une heure que la purge a entamée n'est pas remplacée : son
// recalcul compte moins de mesures que son cumul (voir rollupRange).
func (s *Store) refreshLimits(ctx context.Context) error {
	var first sql.NullTime
	if err := s.DB.QueryRowContext(ctx, oldestCheckSQL).Scan(&first); err != nil || !first.Valid {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT min(r.t), max(r.t), array_agg(DISTINCT r.monitor_id)
		FROM `+hourlyTable+` r JOIN monitors m ON m.id = r.monitor_id
		WHERE r.t >= $1 AND r.limits IS DISTINCT FROM `+limitsSQL+`
		GROUP BY date_bin('1 day', r.t, timestamptz '1970-01-01 00:00:00+00') ORDER BY 1`, first.Time.Truncate(time.Hour))
	if err != nil {
		return err
	}
	type stale struct {
		from, last time.Time
		ids        []int64
	}
	var todo []stale
	types := pgtype.NewMap()
	for rows.Next() {
		var x stale
		if err := rows.Scan(&x.from, &x.last, types.SQLScanner(&x.ids)); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, x := range todo {
		ids := make([]model.ID, len(x.ids))
		for i, id := range x.ids {
			ids[i] = model.ID(id)
		}
		if err := s.rollupRange(ctx, hourlyTable, time.Hour, x.from, x.last.Add(time.Hour), true, ids); err != nil {
			return err
		}
	}
	return nil
}

// Version des cumuls : 2 = avec les moyennes des requêtes réussies (colonnes ok_*) ; 3 = avec le nombre de requêtes en
// maintenance et la connexion des requêtes passées par un proxy ; 4 = sans les requêtes en maintenance dans les durées
// (mesurées et ok_*) ; 5 = avec les seuils de lenteur utilisés (colonne limits), pour que les séries lisent un cumul à la
// place de ses mesures brutes (voir hourlyCut) ; 6 = sans les requêtes en maintenance dans les violations,
// et avec les comptes des mesures faites pendant une maintenance planifiée (planned*) ; 7 = avec les temps des requêtes en
// maintenance, à part, pour la courbe (maint_curve). Gardée dans app_settings, pour ne recalculer qu'une fois.
const (
	settingRollupVersion = "rollup_version"
	rollupVersion        = "7"
)

// limitsSQL : ce qui a servi à juger les lenteurs d'une URL (m = monitors), dans l'ordre de la colonne limits des cumuls : ses seuils,
// puis, si elle a changé de périmètre, celui de ses réglages et le premier (les seuils ne jugent que les mesures qui s'y comparent).
var limitsSQL = `(ARRAY[m.max_dns_ms, m.max_connect_ms, m.max_tls_ms, m.max_ttfb_ms, m.max_download_ms, m.max_total_ms]::double precision[]
	|| CASE WHEN m.scope_origin IS NULL THEN '{}'::double precision[] ELSE ARRAY[` + scopeSQL + `, m.scope_origin]::double precision[] END)`

// rebuildRollups recalcule une fois, depuis les mesures brutes encore gardées, les cumuls faits par une version précédente.
// Une tranche dont le début est déjà purgé garde son ancien cumul (v < 4) : il compte plus de requêtes que ce qui reste.
// Le calcul se fait jour par jour : une base de 40 jours n'est pas triée d'un bloc.
func (s *Store) rebuildRollups(ctx context.Context, r model.Retention) error {
	v, _, err := s.Setting(ctx, settingRollupVersion)
	if err != nil || v == rollupVersion {
		return err
	}
	var first sql.NullTime
	if err := s.DB.QueryRowContext(ctx, oldestCheckSQL).Scan(&first); err != nil {
		return err
	}
	if first.Valid {
		for _, x := range []struct {
			table string
			step  time.Duration
		}{{hourlyTable, time.Hour}, {dailyTable, 24 * time.Hour}} {
			if x.table == hourlyTable && r.HourlyDays == 0 {
				continue
			}
			// Seulement les tranches déjà cumulées : les suivantes viennent du calcul habituel (rollup), qui part de la dernière.
			var last sql.NullTime
			if err := s.DB.QueryRowContext(ctx, `SELECT max(t) FROM `+x.table).Scan(&last); err != nil {
				return err
			}
			if !last.Valid {
				continue
			}
			to := last.Time.Add(x.step)
			for from := ceilTo(first.Time, x.step); from.Before(to); {
				next := minTime(from.Truncate(24*time.Hour).Add(24*time.Hour), to)
				if err := s.rollupRange(ctx, x.table, x.step, from, next, true, nil); err != nil {
					return err
				}
				from = next
			}
		}
	}
	return s.SetSetting(ctx, settingRollupVersion, rollupVersion)
}

// rollupDelay : une tranche n'est cumulée que ce temps après sa fin. Une mesure porte l'heure de son départ et s'enregistre à
// sa fin, jusqu'à 5 minutes plus tard (délai maximal d'une requête) : cumulée trop tôt, l'heure la perdrait pour toujours.
//
// Les seuils de lenteur (violations) sont ceux de l'URL au moment du cumul : changer un seuil ne réécrit pas les cumuls passés.
const rollupDelay = 10 * time.Minute

// rollup cumule les mesures des tranches terminées de `step`, depuis la dernière tranche déjà cumulée (recalculée, au cas
// où une mesure serait arrivée après) ou, la première fois, depuis la plus ancienne mesure.
func (s *Store) rollup(ctx context.Context, table string, step time.Duration) error {
	var last sql.NullTime
	if err := s.DB.QueryRowContext(ctx, `SELECT max(t) FROM `+table).Scan(&last); err != nil {
		return err
	}
	var from time.Time
	if last.Valid {
		from = last.Time
	} else {
		var first sql.NullTime
		if err := s.DB.QueryRowContext(ctx, oldestCheckSQL).Scan(&first); err != nil || !first.Valid {
			return err
		}
		from = first.Time.Truncate(step)
	}
	to := time.Now().Add(-rollupDelay).Truncate(step) // la tranche en cours n'est pas finie
	if !from.Before(to) {
		return nil
	}
	return s.rollupRange(ctx, table, step, from, to, false, nil)
}

// measureRowSQL : une mesure (c = checks, m = monitors) telle que les cumuls la lisent. timed, measured et ok disent dans quelles
// durées elle compte (voir populations.go), slow si elle dépasse un seuil, class et ran son périmètre et ses phases.
var measureRowSQL = `c.success, c.maintenance, c.planned_id, (` + timedSQL("c.") + `) AS timed, (` + measuredSQL("c.") + `) AS measured,
				(` + okSQL("c.") + `) AS ok, (` + violationsSQL + `) AS slow, ` + classSQL("c.") + ` AS class, ` + ranSQL("c.") + ` AS ran,
				(` + ttfbKnownSQL("c.") + `) AS ttfb_known, c.phases IS NOT NULL AS recorded, CASE WHEN c.via_proxy THEN c.connect_ms ELSE 0 END AS px_connect_ms, c.via_proxy,
				c.redirect_ms, c.total_ms + CASE WHEN c.scope = ` + fmt.Sprint(int(model.ScopeFinal)) + ` THEN c.redirect_ms ELSE 0 END AS path_ms,
				c.dns_ms, c.connect_ms, c.proxy_ms, c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes`

// trimmed : la condition de rang de la moyenne tronquée, sans floor(5 %) des plus lentes.
func trimmed(rank, n string) string { return rank + ` <= ` + n + ` - floor(` + n + ` * 0.05)` }

// curveSQL : les durées des mesures qui remplissent pop, en JSON (voir model.MaintCurve). Une phase qui n'a eu lieu dans aucune est
// vide. trim : la condition de rang de la moyenne tronquée. ttfb : le TTFB d'une mesure.
func curveSQL(pop, trim, ttfb, more string) string {
	in := ` FILTER (WHERE ` + pop + `)`
	phase := func(p model.Phase, col string) string {
		return fmt.Sprintf(`CASE WHEN bit_or(ran)%s & %d <> 0 THEN AVG(%s)%s END`, in, model.PhaseBit(p), col, in)
	}
	return `jsonb_build_object('n', COUNT(*)` + in + `,
				'avg_dns_ms', ` + phase(model.PhaseDNS, "dns_ms") + `, 'avg_connect_ms', ` + phase(model.PhaseConnect, "connect_ms") + `,
				'avg_proxy_ms', ` + phase(model.PhaseProxy, "proxy_ms") + `, 'avg_tls_ms', ` + phase(model.PhaseTLS, "tls_ms") + `,
				'avg_ttfb_ms', ` + phase(model.PhaseTTFB, ttfb) + `, 'avg_download_ms', ` + phase(model.PhaseDownload, "download_ms") + `,
				'avg_total_ms', AVG(total_ms)` + in + `, 'p95_total_ms', percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms)` + in + `,
				'trim_mean_total_ms', AVG(total_ms) FILTER (WHERE ` + pop + ` AND ` + trim + `),
				'min_total_ms', MIN(total_ms)` + in + `, 'max_total_ms', MAX(total_ms)` + in + `,
				'avg_size_bytes', AVG(size_bytes)` + in + `, 'px_connect_ms', AVG(px_connect_ms)` + in + more + `)`
}

// ttfbKnown : le TTFB d'une requête réussie, sans une durée relevée en partie seulement (l'autre population la garde : les phases
// empilées d'un graphique font la durée totale).
const ttfbKnown = `CASE WHEN ttfb_known THEN ttfb_ms ELSE 0 END`

// okRunsSQL : combien de requêtes réussies ont eu chaque phase (un TTFB indisponible n'y compte pas), puis combien se sont connectées à
// un proxy, parmi celles dont l'état des phases a été enregistré (voir model.Stats.PxChecks).
var okRunsSQL = func() string {
	out := make([]string, len(model.TimedPhases))
	for i, p := range model.TimedPhases {
		known := ""
		if p == model.PhaseTTFB {
			known = " AND ttfb_known"
		}
		out[i] = fmt.Sprintf(`COUNT(*) FILTER (WHERE ok AND ran & %d <> 0%s)::int`, model.PhaseBit(p), known)
	}
	return strings.Join(out, ", ") + fmt.Sprintf(`, COUNT(*) FILTER (WHERE ok AND via_proxy AND recorded AND ran & %d <> 0)::int`, model.PhaseBit(model.PhaseConnect))
}()

// usualRunsSQL : ce que les autres colonnes suffisent à dire de ces comptes : toutes les requêtes réussies, ou aucune.
var usualRunsSQL = func() string {
	out := make([]string, len(model.TimedPhases))
	for i, p := range model.TimedPhases {
		out[i] = fmt.Sprintf(`CASE WHEN z.ran & %d <> 0 THEN z.n_ok ELSE 0 END`, model.PhaseBit(p))
	}
	return `ARRAY[` + strings.Join(out, ", ") + `, CASE WHEN ` + onlyProxySQL("z.") + ` THEN z.n_ok ELSE 0 END]`
}()

// onlyProxySQL : sans autre précision, toutes les requêtes réussies de ce cumul se sont connectées à un proxy. Un cumul dont des mesures
// n'ont pas enregistré l'état de leurs phases, comme ceux des versions précédentes, ne permet pas de le dire.
func onlyProxySQL(alias string) string {
	return fmt.Sprintf(`%sok_px_connect_ms > 0 AND COALESCE(%sclasses, %d) & %d = 0`, alias, alias, model.ClassUnknown, model.ClassUnknown)
}

// partsSQL : les durées de chaque classe d'une tranche (z) qui en mêle plusieurs, relues dans ses mesures ; NULL sinon.
var partsSQL = `CASE WHEN z.classes & (z.classes - 1) <> 0 THEN (SELECT jsonb_agg(part) FROM (
				SELECT jsonb_build_object('class', class,
					'all', ` + curveSQL("measured", trimmed("rn", "n_m"), "ttfb_ms", "") + `,
					'ok', ` + curveSQL("ok", trimmed("rn_s", "n_s"), ttfbKnown, `,
				'runs', jsonb_build_array(`+okRunsSQL+`), 'redirected', COUNT(redirect_ms) FILTER (WHERE ok), 'redirect_ms', COALESCE(SUM(redirect_ms) FILTER (WHERE ok), 0),
				'path_ms', COALESCE(SUM(path_ms) FILTER (WHERE ok AND redirect_ms IS NOT NULL), 0)`) + `) AS part
				FROM (SELECT x.*, row_number() OVER (PARTITION BY class ORDER BY total_ms) AS rn, COUNT(*) OVER (PARTITION BY class) AS n_m,
						row_number() OVER (PARTITION BY class ORDER BY NOT ok, total_ms) AS rn_s, COUNT(*) FILTER (WHERE ok) OVER (PARTITION BY class) AS n_s
					FROM (SELECT ` + measureRowSQL + ` FROM checks c JOIN monitors m ON m.id = c.monitor_id
						WHERE c.monitor_id = z.monitor_id AND c.checked_at >= z.t AND c.checked_at < z.t + $1::interval) x
					WHERE measured) y
				GROUP BY class ORDER BY class) q) END`

// rollupCols : les colonnes d'un cumul et leur calcul sur les mesures d'une tranche (y, voir rollupRange), puis sur ce résultat (z).
var rollupCols = []struct{ name, sql string }{
	{"checks", "COUNT(*)"}, {"successes", "COUNT(*) FILTER (WHERE success)"}, {"measured", "COUNT(*) FILTER (WHERE measured)"},
	{"violations", "COUNT(*) FILTER (WHERE slow)"},
	{"avg_dns_ms", "AVG(dns_ms) FILTER (WHERE measured)"}, {"avg_connect_ms", "AVG(connect_ms) FILTER (WHERE measured)"},
	{"avg_proxy_ms", "AVG(proxy_ms) FILTER (WHERE measured)"}, {"avg_tls_ms", "AVG(tls_ms) FILTER (WHERE measured)"},
	{"avg_ttfb_ms", "AVG(ttfb_ms) FILTER (WHERE measured)"}, {"avg_download_ms", "AVG(download_ms) FILTER (WHERE measured)"},
	{"avg_total_ms", "AVG(total_ms) FILTER (WHERE measured)"},
	{"p95_total_ms", "percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE measured)"},
	{"trim_mean_ms", "AVG(total_ms) FILTER (WHERE measured AND " + trimmed("rn", "n_m") + ")"},
	{"min_total_ms", "MIN(total_ms) FILTER (WHERE measured)"}, {"max_total_ms", "MAX(total_ms) FILTER (WHERE measured)"},
	{"avg_size_bytes", "AVG(size_bytes) FILTER (WHERE measured)"}, {"px_connect_ms", "AVG(px_connect_ms) FILTER (WHERE measured)"},
	{"v", rollupVersion},
	{"ok_avg_dns_ms", "AVG(dns_ms) FILTER (WHERE ok)"}, {"ok_avg_connect_ms", "AVG(connect_ms) FILTER (WHERE ok)"},
	{"ok_avg_proxy_ms", "AVG(proxy_ms) FILTER (WHERE ok)"}, {"ok_avg_tls_ms", "AVG(tls_ms) FILTER (WHERE ok)"},
	{"ok_avg_ttfb_ms", "AVG(" + ttfbKnown + ") FILTER (WHERE ok)"}, {"ok_avg_download_ms", "AVG(download_ms) FILTER (WHERE ok)"},
	{"ok_avg_total_ms", "AVG(total_ms) FILTER (WHERE ok)"},
	{"ok_p95_total_ms", "percentile_cont(0.95) WITHIN GROUP (ORDER BY total_ms) FILTER (WHERE ok)"},
	{"ok_trim_mean_ms", "AVG(total_ms) FILTER (WHERE ok AND " + trimmed("rn_s", "n_s") + ")"},
	{"ok_min_total_ms", "MIN(total_ms) FILTER (WHERE ok)"}, {"ok_max_total_ms", "MAX(total_ms) FILTER (WHERE ok)"},
	{"ok_avg_size_bytes", "AVG(size_bytes) FILTER (WHERE ok)"}, {"ok_px_connect_ms", "AVG(px_connect_ms) FILTER (WHERE ok)"},
	{"maintenance", "COUNT(*) FILTER (WHERE maintenance)"}, {"planned", "COUNT(planned_id)"},
	{"planned_fail", "COUNT(*) FILTER (WHERE planned_id IS NOT NULL AND NOT success)"},
	{"planned_maint", "COUNT(*) FILTER (WHERE planned_id IS NOT NULL AND maintenance)"},
	{"maint_curve", "CASE WHEN bool_or(maintenance AND timed) THEN " + curveSQL("maintenance AND timed", trimmed("rn", "n_m"), "ttfb_ms", "") + " END"},
	{"classes", "bit_or(class) FILTER (WHERE measured)"}, {"ran", "bit_or(ran) FILTER (WHERE measured)"},
	{"ok_redirected", "NULLIF(COUNT(redirect_ms) FILTER (WHERE ok), 0)"}, {"ok_redirect_ms", "AVG(redirect_ms) FILTER (WHERE ok)"},
	{"ok_path_ms", "AVG(path_ms) FILTER (WHERE ok AND redirect_ms IS NOT NULL)"},
}

var rollupLastCols = []struct{ name, sql string }{
	{"limits", limitsSQL}, {"ok_runs", "NULLIF(z.runs, " + usualRunsSQL + ")"}, {"parts", partsSQL},
}

// rollupRange cumule les mesures de [from, to[ par tranche de `step`. Une tranche déjà cumulée n'est remplacée que par un
// cumul qui compte plus de requêtes (des mesures purgées entre-temps ne l'appauvrissent jamais) ; rebuild : aussi par un
// cumul qui en compte autant (recalcul d'une formule).
//
// Tranches UTC : date_bin part de minuit UTC (1970-01-01 00:00 +00), donc un cumul d'un jour couvre minuit à minuit UTC, pas
// le jour local de l'utilisateur. Les heures sont les mêmes partout sauf pour les fuseaux décalés d'une demi-heure. Les lectures
// (tiers.go, time.Truncate) font la même hypothèse : la changer demanderait de recalculer tous les cumuls.
//
// Deux populations : les requêtes « mesurées » (réussies, ou en échec avec une durée : avg_*, p95, comme les graphiques) et
// les requêtes réussies seulement (ok_* : les statistiques d'une URL). Ni l'une ni l'autre ne compte les requêtes en
// maintenance : la page de maintenance répond vite et ne dit rien de la vitesse du site. Elles restent dans checks et
// successes (la disponibilité), et leurs temps sont gardés à part dans maint_curve (voir model.MaintCurve) : la courbe les
// dessine quand la tranche n'a rien d'autre.
//
// Les deux réunissent tous les périmètres : un cumul ne dépend pas des changements de réglage. Une tranche qui en mêle plusieurs
// garde aussi les durées de chacun dans parts (voir scopes.go).
//
// limits garde les seuils avec lesquels les violations ont été comptées. monitors : seulement ces URL (nil : toutes).
func (s *Store) rollupRange(ctx context.Context, table string, step time.Duration, from, to time.Time, rebuild bool, monitors []model.ID) error {
	replace := `EXCLUDED.checks > ` + table + `.checks`
	if rebuild {
		replace = `EXCLUDED.checks >= ` + table + `.checks`
	}
	if monitors == nil {
		monitors = []model.ID{}
	}
	var names, inner, outer, set []string
	for _, c := range rollupCols {
		names, inner, outer = append(names, c.name), append(inner, c.sql+` AS `+c.name), append(outer, `z.`+c.name)
	}
	for _, c := range rollupLastCols {
		names, outer = append(names, c.name), append(outer, c.sql)
	}
	for _, n := range names {
		set = append(set, n+` = EXCLUDED.`+n)
	}
	start := time.Now()
	window := []any{"table", table, "resolution", resolution(step), "from_utc", from, "to_utc", to}
	logging.Trace(ctx, logging.ServiceDB, "rollup.started", "Calcul des agrégats lancé", window...)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO `+table+` (monitor_id, t, `+strings.Join(names, ", ")+`)
		WITH x AS (
			SELECT c.monitor_id, date_bin($1::interval, c.checked_at, timestamptz '1970-01-01 00:00:00+00') AS t, `+measureRowSQL+`
			FROM checks c JOIN monitors m ON m.id = c.monitor_id
			WHERE c.checked_at >= $2 AND c.checked_at < $3 AND (cardinality($4::bigint[]) = 0 OR c.monitor_id = ANY($4))
		), y AS (
			-- rn, n_m : le rang parmi les requêtes chronométrées, à part selon la maintenance (les mesurées ; celles en maintenance).
			SELECT x.*, row_number() OVER (PARTITION BY monitor_id, t, maintenance ORDER BY NOT timed, total_ms) AS rn,
				COUNT(*) FILTER (WHERE timed) OVER (PARTITION BY monitor_id, t, maintenance) AS n_m,
				row_number() OVER (PARTITION BY monitor_id, t ORDER BY NOT ok, total_ms) AS rn_s,
				COUNT(*) FILTER (WHERE ok) OVER (PARTITION BY monitor_id, t) AS n_s
			FROM x
		)
		SELECT z.monitor_id, z.t, `+strings.Join(outer, ", ")+`
		FROM (SELECT monitor_id, t, COUNT(*) FILTER (WHERE ok)::int AS n_ok, ARRAY[`+okRunsSQL+`] AS runs, `+strings.Join(inner, ", ")+`
			FROM y GROUP BY 1, 2) z JOIN monitors m ON m.id = z.monitor_id
		ON CONFLICT (monitor_id, t) DO UPDATE SET `+strings.Join(set, ", ")+`
			WHERE `+replace,
		fmt.Sprintf("%d seconds", int(step.Seconds())), from, to, monitors)
	if err != nil {
		// Dans la maintenance (job_id), l'échec est une erreur à part entière, avec sa fenêtre. Ailleurs, l'appelant la signale.
		if logging.OpFrom(ctx).Key() == "job_id" {
			logging.Error(ctx, logging.ServiceDB, "rollup.failed", "calcul des agrégats en échec",
				append(window, "err", err, "duration_ms", time.Since(start), "attempt", 1)...)
		}
		return err
	}
	if logging.Tracing() {
		n, _ := res.RowsAffected()
		logging.Trace(ctx, logging.ServiceDB, "rollup.completed", "Calcul des agrégats terminé",
			append(window, "rows", n, "duration_ms", time.Since(start))...)
	}
	return nil
}

// resolution : « hour » ou « day », pour les journaux.
func resolution(step time.Duration) string {
	if step >= 24*time.Hour {
		return "day"
	}
	return "hour"
}

// PurgeRollups supprime les cumuls plus vieux que la conservation : tous ceux d'une heure si elle est à 0, aucun de jour
// si elle est à 0 (sans limite). Retourne le nombre de lignes supprimées.
func (s *Store) PurgeRollups(ctx context.Context, r model.Retention) (int64, error) {
	var n int64
	del := func(table string, days int) error {
		var res sql.Result
		var err error
		if days == 0 && table == hourlyTable {
			res, err = s.DB.ExecContext(ctx, `DELETE FROM `+table)
		} else if days > 0 {
			res, err = s.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE t < $1`, time.Now().AddDate(0, 0, -days))
		} else {
			return nil
		}
		if err != nil {
			return err
		}
		c, _ := res.RowsAffected()
		n += c
		return nil
	}
	if err := del(hourlyTable, r.HourlyDays); err != nil {
		return n, err
	}
	return n, del(dailyTable, r.DailyDays)
}

// RetentionUsage : ce que chaque niveau occupe (lignes et octets, index compris).
type RetentionUsage struct {
	Raw, Hourly, Daily      Tier
	OldestRaw, OldestHourly *time.Time
	OldestDaily             *time.Time
}

// Tier : le volume d'un niveau.
type Tier struct {
	Rows  int64 `json:"rows"`
	Bytes int64 `json:"bytes"`
}

// RetentionUsage mesure les trois niveaux. Le nombre de mesures brutes est une estimation de PostgreSQL quand la table
// dépasse 256 Mo (pas de comptage complet).
func (s *Store) RetentionUsage(ctx context.Context) (RetentionUsage, error) {
	var u RetentionUsage
	for _, t := range []struct {
		name string
		tier *Tier
		old  **time.Time
	}{{"checks", &u.Raw, &u.OldestRaw}, {hourlyTable, &u.Hourly, &u.OldestHourly}, {dailyTable, &u.Daily, &u.OldestDaily}} {
		oldest := `SELECT min(t) FROM ` + t.name
		if t.name == "checks" {
			oldest = oldestCheckSQL
		}
		// Toutes les partitions de checks, ou la table elle-même (pg_partition_tree ne dit rien d'une table ordinaire).
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(sum(pg_total_relation_size(m.relid)), 0)::bigint,
			COALESCE(sum(GREATEST(c.reltuples, 0)), 0)::bigint
			FROM (SELECT oid AS relid FROM pg_class WHERE oid = $1::regclass AND relkind <> 'p'
				UNION ALL SELECT relid FROM pg_partition_tree($1::regclass) WHERE isleaf) m
			JOIN pg_class c ON c.oid = m.relid`, t.name).
			Scan(&t.tier.Bytes, &t.tier.Rows); err != nil {
			return u, err
		}
		if t.tier.Bytes < 256<<20 {
			if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM `+t.name).Scan(&t.tier.Rows); err != nil {
				return u, err
			}
		}
		var old sql.NullTime
		if err := s.DB.QueryRowContext(ctx, oldest).Scan(&old); err != nil {
			return u, err
		}
		if old.Valid {
			v := old.Time
			*t.old = &v
		}
	}
	return u, nil
}
