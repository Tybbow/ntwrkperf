package db

import (
	"context"
	"database/sql"
	"encoding/binary"
	"math"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"monitoring/internal/model"
)

// planPerPeriod : un plan calculé à chaque lecture, avec ses vraies bornes. Une requête préparée reçoit après cinq exécutions un
// plan générique, qui ignore la durée demandée : sur deux semaines, le p95 passait de 0,5 s à 8 s.
const planPerPeriod = pgx.QueryExecModeCacheDescribe

// PeriodCounts compte les contrôles de chaque URL sur [from, to[, en une lecture pour toutes. Des comptes s'additionnent : les
// heures entières se lisent dans leur cumul quand il donne exactement ce que les mesures brutes donneraient (hourlyCut), et la
// partie purgée dans les cumuls d'un jour et d'une heure (planTiers), comme les séries. La couverture dit ce qui a été lu.
func (s *Store) PeriodCounts(ctx context.Context, ids []model.ID, from, to time.Time) (map[model.ID]model.PeriodCount, model.Coverage, error) {
	out := map[model.ID]model.PeriodCount{}
	plan, err := s.planTiers(ctx, ByMonitor, ids, from, to, true, true)
	cover := plan.coverage(from, to)
	if err != nil || len(ids) == 0 {
		return out, cover, err
	}
	add := func(id model.ID, checks, successes int) {
		c := out[id]
		out[id] = model.PeriodCount{Checks: c.Checks + checks, Successes: c.Successes + successes}
	}
	read := func(query string, args ...any) error {
		rows, err := s.DB.QueryContext(ctx, query, append([]any{planPerPeriod}, args...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id model.ID
			var checks, successes int
			if err := rows.Scan(&id, &checks, &successes); err != nil {
				return err
			}
			add(id, checks, successes)
		}
		return rows.Err()
	}
	raw := func(lo, hi time.Time) error {
		if !lo.Before(hi) {
			return nil
		}
		return read(`SELECT monitor_id, COUNT(*), COUNT(*) FILTER (WHERE `+availableSQL("")+`) FROM checks
			WHERE monitor_id = ANY($1) AND checked_at >= $2 AND checked_at < $3 GROUP BY 1`, ids, lo, hi)
	}
	// La période commence rarement à une heure pile : le début se lit en brut, puis les heures entières, puis la fin en brut.
	// Une seule tranche couvre toutes les heures (le pas dépasse la période).
	cut := plan.raw
	if hours := ceilTo(plan.raw, time.Hour); hours.Before(to) {
		end, err := s.hourlyCut(ctx, ByMonitor, ids, hours, to, to.Sub(hours).Truncate(time.Hour)+time.Hour, hours, true, scopeSpans{},
			func(id model.ID, b model.Bucket) { add(id, b.Checks, b.Successes+b.PlannedFail) })
		if err != nil {
			return nil, cover, err
		}
		if end.After(hours) {
			if err := raw(plan.raw, hours); err != nil {
				return nil, cover, err
			}
			cut = end
		}
	}
	if err := raw(cut, to); err != nil {
		return nil, cover, err
	}
	if from.Before(plan.raw) { // la partie dont les mesures brutes n'existent plus
		err = read(`SELECT monitor_id, SUM(checks)::int, SUM(successes + COALESCE(planned_fail, 0))::int FROM (
				SELECT monitor_id, checks, successes, planned_fail FROM `+dailyTable+` WHERE monitor_id = ANY($1) AND t >= $2 AND t < $3
				UNION ALL SELECT monitor_id, checks, successes, planned_fail FROM `+hourlyTable+` WHERE monitor_id = ANY($1) AND t >= $3 AND t < $4) r
			GROUP BY 1`, ids, from, plan.hourly, plan.raw)
	}
	return out, cover, err
}

// PeriodP95 : le p95 des contrôles réussis hors maintenance de chaque URL ou de chaque domaine sur [from, to[, lu dans les
// mesures brutes : à n'appeler que si elles couvrent la période (Coverage.RawOnly). ids : des URL, quel que soit `by`. Seules comptent
// les mesures comparables au périmètre que chaque URL avait à la fin de la période.
//
// La base envoie les durées sans les trier et le percentile se calcule ici, comme dans MonitorStats : elle agrège alors en
// parallèle, là où percentile_cont trie toutes les mesures de la période sur le disque (15 fois plus long sur 30 jours). Les
// durées voyagent en binaire (float8send) : un tableau passerait par du texte, deux fois plus long pour des millions de
// valeurs. Une seule liste est en mémoire à la fois.
func (s *Store) PeriodP95(ctx context.Context, by GroupBy, ids []model.ID, from, to time.Time) (map[model.ID]*float64, error) {
	out := map[model.ID]*float64{}
	if len(ids) == 0 {
		return out, nil
	}
	logs, err := s.scopeLogs(ctx, ByMonitor, ids, to)
	if err != nil {
		return nil, err
	}
	scopes, args := spansOf(logs, onePeriod), []any{ids, from, to}
	join := scopes.join("c.monitor_id", "c.checked_at", &args)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+string(by)+`, string_agg(float8send(c.total_ms), ''::bytea)
		FROM checks c JOIN monitors m ON m.id = c.monitor_id`+join+`
		WHERE m.id = ANY($1) AND c.checked_at >= $2 AND c.checked_at < $3 AND `+okSQL("c.")+` AND `+scopes.kept("c.")+` GROUP BY 1`,
		append([]any{planPerPeriod}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id model.ID
		var raw sql.RawBytes
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		times := make([]float64, len(raw)/8)
		for i := range times {
			times[i] = math.Float64frombits(binary.BigEndian.Uint64(raw[i*8:]))
		}
		slices.Sort(times)
		out[id] = percentileCont(times, 0.95)
	}
	return out, rows.Err()
}
