package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"monitoring/internal/model"
)

// Plages de maintenance planifiées. Les séries portent la règle ; leurs occurrences sont écrites à l'avance puis gardées.
// Toutes les écritures d'occurrences sont idempotentes (une par série et par début d'origine), et aucune ne touche à une
// occurrence commencée, sauf pour la terminer plus tôt.

// Horizon : les occurrences sont écrites jusqu'à cette distance. Un passage en écrit 200 au plus par série.
const (
	maintenanceHorizon = 8 * 24 * time.Hour
	maintenanceBatch   = 200
)

// generatedDone : une série ponctuelle écrite (ou une série terminée) n'est plus à parcourir.
var generatedDone = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// notSuspended : l'occurrence o n'est pas neutralisée par la suspension de sa série.
const notSuspended = `NOT EXISTS (SELECT 1 FROM maintenance_series ss WHERE ss.id = o.series_id
	AND ss.suspended_at IS NOT NULL AND o.starts_at >= ss.suspended_at)`

const occurrenceCols = `o.id, o.series_id, o.monitor_id, o.original_start, o.starts_at, o.ends_at, o.ended_at, o.mode, o.name, o.note, o.status`

func scanOccurrence(sc interface{ Scan(...any) error }, extra ...any) (model.Occurrence, error) {
	var o model.Occurrence
	err := sc.Scan(append([]any{&o.ID, &o.SeriesID, &o.MonitorID, &o.OriginalStart, &o.StartsAt, &o.EndsAt, &o.EndedAt,
		&o.Mode, &o.Name, &o.Note, &o.Status}, extra...)...)
	return o, err
}

func (s *Store) occurrences(ctx context.Context, where string, args ...any) ([]model.Occurrence, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+occurrenceCols+` FROM maintenance_occurrences o WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Occurrence
	for rows.Next() {
		o, err := scanOccurrence(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// PlannedState : la maintenance en cours de chaque URL (absente : aucune) et la fin de la dernière passée. Une seule requête
// pour toute la liste.
type PlannedState struct {
	Now     *model.PlannedNow
	EndedAt *time.Time
}

// PlannedStates lit l'état de maintenance planifiée des URL à l'instant at.
func (s *Store) PlannedStates(ctx context.Context, ids []model.ID, at time.Time) (map[model.ID]PlannedState, error) {
	out := map[model.ID]PlannedState{}
	if len(ids) == 0 {
		return out, nil
	}
	active, err := s.occurrences(ctx, `o.monitor_id = ANY($1) AND o.status = 'planned' AND o.starts_at <= $2
		AND o.ends_at > $2 AND COALESCE(o.ended_at, o.ends_at) > $2 AND `+notSuspended+` ORDER BY o.starts_at`, ids, at)
	if err != nil {
		return nil, err
	}
	byMonitor := map[model.ID][]model.Occurrence{}
	for _, o := range active {
		byMonitor[o.MonitorID] = append(byMonitor[o.MonitorID], o)
	}
	for id, list := range byMonitor {
		out[id] = PlannedState{Now: model.PlannedAt(list, at)}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT o.monitor_id, max(COALESCE(o.ended_at, o.ends_at)) FROM maintenance_occurrences o
		WHERE o.monitor_id = ANY($1) AND o.status = 'planned' AND o.ends_at > $2::timestamptz - interval '7 days'
		AND COALESCE(o.ended_at, o.ends_at) <= $2 AND `+notSuspended+`
		GROUP BY o.monitor_id`, ids, at)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id model.ID
		var end time.Time
		if err := rows.Scan(&id, &end); err != nil {
			return nil, err
		}
		x := out[id]
		x.EndedAt = &end
		out[id] = x
	}
	return out, rows.Err()
}

// attachPlanned complète les URL avec leur maintenance planifiée : leur état en dépend (model.ComputeStatus).
func (s *Store) attachPlanned(ctx context.Context, monitors []model.Monitor) error {
	ids := make([]model.ID, len(monitors))
	for i, m := range monitors {
		ids[i] = m.ID
	}
	states, err := s.PlannedStates(ctx, ids, time.Now())
	if err != nil {
		return err
	}
	for i := range monitors {
		x := states[monitors[i].ID]
		monitors[i].Planned, monitors[i].PlannedEndedAt = x.Now, x.EndedAt
	}
	return nil
}

// LiveOccurrences : les occurrences en cours ou qui commencent dans l'heure, par URL. Le checker les relit à chaque
// synchronisation et juge les bornes exactes au démarrage de chaque contrôle.
func (s *Store) LiveOccurrences(ctx context.Context, now time.Time) (map[model.ID][]model.Occurrence, error) {
	list, err := s.occurrences(ctx, `o.status = 'planned' AND o.ends_at > $1::timestamptz - interval '1 hour'
		AND o.starts_at < $1::timestamptz + interval '1 hour' AND COALESCE(o.ended_at, o.ends_at) > $1 AND `+notSuspended, now)
	if err != nil {
		return nil, err
	}
	out := map[model.ID][]model.Occurrence{}
	for _, o := range list {
		out[o.MonitorID] = append(out[o.MonitorID], o)
	}
	return out, nil
}

// PlannedIntervals : les plages passées ou en cours des URL qui recoupent [from, to[, pour les barres d'historique.
func (s *Store) PlannedIntervals(ctx context.Context, ids []model.ID, from, to time.Time) (map[model.ID][]model.PlannedInterval, error) {
	out := map[model.ID][]model.PlannedInterval{}
	if len(ids) == 0 {
		return out, nil
	}
	list, err := s.occurrences(ctx, `o.monitor_id = ANY($1) AND o.status = 'planned' AND o.starts_at < LEAST($3::timestamptz, now())
		AND COALESCE(o.ended_at, o.ends_at) > $2 AND `+notSuspended+` ORDER BY o.starts_at LIMIT 2000`, ids, from, to)
	if err != nil {
		return nil, err
	}
	for _, o := range list {
		out[o.MonitorID] = append(out[o.MonitorID], model.PlannedInterval{From: o.StartsAt, To: o.End(), Mode: o.Mode})
	}
	return out, nil
}

const seriesCols = `id, monitor_id, name, note, mode, timezone, rule, ends_before, suspended_at, created_at`

func (s *Store) maintenanceSeries(ctx context.Context, where string, args ...any) ([]model.MaintenanceSeries, []time.Time, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+seriesCols+`, generated_until FROM maintenance_series WHERE `+where, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out, until := []model.MaintenanceSeries{}, []time.Time{}
	for rows.Next() {
		var x model.MaintenanceSeries
		var rule []byte
		var g time.Time
		if err := rows.Scan(&x.ID, &x.MonitorID, &x.Name, &x.Note, &x.Mode, &x.Timezone, &rule, &x.EndsBefore, &x.SuspendedAt,
			&x.CreatedAt, &g); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(rule, &x.Rule); err != nil {
			return nil, nil, err
		}
		out, until = append(out, x), append(until, g)
	}
	return out, until, rows.Err()
}

// MaintenanceSeries : les programmations d'une URL, les plus récentes d'abord (200 au plus).
func (s *Store) MaintenanceSeries(ctx context.Context, monitorID model.ID) ([]model.MaintenanceSeries, error) {
	list, _, err := s.maintenanceSeries(ctx, `monitor_id = $1 ORDER BY created_at DESC, id DESC LIMIT 200`, monitorID)
	return list, err
}

// OneSeries : une programmation de cette URL ; sql.ErrNoRows si elle n'est pas à elle.
func (s *Store) OneSeries(ctx context.Context, monitorID, id model.ID) (model.MaintenanceSeries, error) {
	list, _, err := s.maintenanceSeries(ctx, `monitor_id = $1 AND id = $2`, monitorID, id)
	if err == nil && len(list) == 0 {
		err = sql.ErrNoRows
	}
	if err != nil {
		return model.MaintenanceSeries{}, err
	}
	return list[0], nil
}

// CreateSeries enregistre une programmation et écrit ses premières occurrences. from : aucune occurrence ne commence avant.
// Un même request_key rend la série déjà créée (created faux).
func (s *Store) CreateSeries(ctx context.Context, x *model.MaintenanceSeries, from time.Time) (created bool, err error) {
	rule, err := json.Marshal(x.Rule)
	if err != nil {
		return false, err
	}
	var key any
	if x.RequestKey != "" {
		key = x.RequestKey
	}
	err = s.DB.QueryRowContext(ctx, `INSERT INTO maintenance_series (monitor_id, name, note, mode, timezone, rule, generated_until, request_key)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (monitor_id, request_key) WHERE request_key IS NOT NULL DO NOTHING RETURNING id, created_at`,
		x.MonitorID, x.Name, x.Note, x.Mode, x.Timezone, rule, from, key).Scan(&x.ID, &x.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) { // déjà créée par le premier envoi du formulaire
		list, _, err := s.maintenanceSeries(ctx, `monitor_id = $1 AND request_key = $2`, x.MonitorID, x.RequestKey)
		if err != nil || len(list) == 0 {
			return false, errors.Join(err, sql.ErrNoRows)
		}
		*x = list[0]
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.materialize(ctx, *x, from, time.Now())
}

// materialize écrit les occurrences d'une série de from jusqu'à l'horizon, et avance son repère.
func (s *Store) materialize(ctx context.Context, x model.MaintenanceSeries, from, now time.Time) error {
	loc, err := time.LoadLocation(x.Timezone)
	if err != nil {
		return fmt.Errorf("fuseau de la série : %w", err)
	}
	to := now.Add(maintenanceHorizon)
	if x.Rule.Kind == "once" {
		to = time.Time{}
	}
	slots := x.Rule.Slots(loc, from, to, maintenanceBatch)
	next := to
	written := 0
	for _, slot := range slots {
		if slot.Skipped != "" || slot.Start.Before(from) || x.EndsBefore != nil && !slot.Start.Before(*x.EndsBefore) {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO maintenance_occurrences
			(series_id, monitor_id, original_start, starts_at, ends_at, mode, name, note) VALUES ($1, $2, $3, $3, $4, $5, $6, $7)
			ON CONFLICT (series_id, original_start) DO NOTHING`,
			x.ID, x.MonitorID, slot.Start, slot.End, x.Mode, x.Name, x.Note); err != nil {
			return err
		}
		if written++; written >= maintenanceBatch {
			next = slot.Start.Add(time.Second) // le reste au passage suivant
		}
	}
	if x.Rule.Kind == "once" {
		next = generatedDone
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE maintenance_series SET generated_until = $2 WHERE id = $1 AND generated_until < $2`, x.ID, next)
	return err
}

// MaterializeDue écrit les occurrences des séries dont le repère approche. Sans effet si tout est à jour : une requête.
func (s *Store) MaterializeDue(ctx context.Context, now time.Time) error {
	list, until, err := s.maintenanceSeries(ctx, `generated_until < $1 AND suspended_at IS NULL
		AND (ends_before IS NULL OR ends_before > generated_until) ORDER BY generated_until LIMIT 100`, now.Add(maintenanceHorizon-24*time.Hour))
	if err != nil {
		return err
	}
	for i, x := range list {
		if err := s.materialize(ctx, x, until[i], now); err != nil {
			return err
		}
	}
	return nil
}

// EnsureOccurrence écrit (si besoin) et rend l'occurrence d'une série désignée par son début d'origine.
func (s *Store) EnsureOccurrence(ctx context.Context, x model.MaintenanceSeries, original time.Time) (model.Occurrence, error) {
	loc, err := time.LoadLocation(x.Timezone)
	if err != nil {
		return model.Occurrence{}, err
	}
	find := func() (model.Occurrence, error) {
		list, err := s.occurrences(ctx, `o.series_id = $1 AND o.original_start = $2`, x.ID, original)
		if err != nil || len(list) == 0 {
			return model.Occurrence{}, errors.Join(err, sql.ErrNoRows)
		}
		return list[0], nil
	}
	if o, err := find(); err == nil {
		return o, nil
	}
	for _, slot := range x.Rule.Slots(loc, original, original.Add(time.Second), 0) {
		if slot.Skipped == "" && slot.Start.Equal(original) && (x.EndsBefore == nil || slot.Start.Before(*x.EndsBefore)) {
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO maintenance_occurrences
				(series_id, monitor_id, original_start, starts_at, ends_at, mode, name, note) VALUES ($1, $2, $3, $3, $4, $5, $6, $7)
				ON CONFLICT (series_id, original_start) DO NOTHING`,
				x.ID, x.MonitorID, slot.Start, slot.End, x.Mode, x.Name, x.Note); err != nil {
				return model.Occurrence{}, err
			}
			return find()
		}
	}
	return model.Occurrence{}, sql.ErrNoRows
}

// SeriesOccurrences : les occurrences écrites d'une URL qui ne sont pas terminées à after (en cours et à venir), 500 au plus.
func (s *Store) SeriesOccurrences(ctx context.Context, monitorID model.ID, after time.Time) ([]model.Occurrence, error) {
	return s.occurrences(ctx, `o.monitor_id = $1 AND o.ends_at > $2::timestamptz - interval '32 days' AND COALESCE(o.ended_at, o.ends_at) > $2
		ORDER BY o.starts_at LIMIT 500`, monitorID, after)
}

// UpdateOccurrence modifie une occurrence qui n'a pas commencé (false : elle a commencé).
func (s *Store) UpdateOccurrence(ctx context.Context, o model.Occurrence) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE maintenance_occurrences SET starts_at = $2, ends_at = $3, mode = $4, name = $5, note = $6,
		status = $7 WHERE id = $1 AND starts_at > now()`, o.ID, o.StartsAt, o.EndsAt, o.Mode, o.Name, o.Note, o.Status)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// StopSeries termine maintenant les occurrences en cours d'une série : l'heure prévue reste, l'heure effective est notée.
func (s *Store) StopSeries(ctx context.Context, id model.ID, at time.Time) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE maintenance_occurrences SET ended_at = $2
		WHERE series_id = $1 AND status = 'planned' AND starts_at <= $2 AND COALESCE(ended_at, ends_at) > $2`, id, at)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// CutSeries : plus d'occurrence à partir de at. Les occurrences à venir non commencées sont retirées (cancel : elles sont
// gardées comme annulées, pour l'historique d'une programmation ponctuelle). Ce qui a commencé ne change pas.
func (s *Store) CutSeries(ctx context.Context, id model.ID, at time.Time, cancel bool) error {
	// at passé ou présent : toutes les occurrences à venir, même déplacées depuis un début d'origine antérieur.
	const coming = ` WHERE series_id = $1 AND starts_at > now() AND (original_start >= $2 OR $2::timestamptz <= now())`
	q := `DELETE FROM maintenance_occurrences` + coming
	if cancel {
		q = `UPDATE maintenance_occurrences SET status = 'cancelled'` + coming
	}
	if _, err := s.DB.ExecContext(ctx, q, id, at); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE maintenance_series SET ends_before = LEAST(COALESCE(ends_before, $2), $2), updated_at = now()
		WHERE id = $1`, id, at)
	return err
}

// SuspendSeries suspend une série : ses occurrences qui n'ont pas commencé n'ont plus lieu tant qu'elle l'est.
func (s *Store) SuspendSeries(ctx context.Context, id model.ID, at time.Time) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE maintenance_series SET suspended_at = $2, updated_at = now() WHERE id = $1 AND suspended_at IS NULL`, id, at)
	return err
}

// ResumeSeries reprend une série : ce qui aurait commencé pendant la suspension est noté ignoré (rien de rétroactif).
func (s *Store) ResumeSeries(ctx context.Context, x model.MaintenanceSeries, now time.Time) error {
	if x.SuspendedAt == nil {
		return nil
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE maintenance_occurrences SET status = 'skipped'
		WHERE series_id = $1 AND status = 'planned' AND starts_at >= $2 AND starts_at <= $3`, x.ID, *x.SuspendedAt, now); err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE maintenance_series SET suspended_at = NULL, updated_at = now(),
		generated_until = LEAST(generated_until, $2) WHERE id = $1`, x.ID, now); err != nil {
		return err
	}
	x.SuspendedAt = nil
	return s.materialize(ctx, x, now, now)
}

// History : les occurrences passées, en cours, ignorées ou annulées d'une URL, de la plus récente à la plus ancienne, avec
// les mesures faites pendant chacune (-1 : les mesures brutes de cette époque ont été purgées). before, beforeID : la
// dernière reçue.
func (s *Store) History(ctx context.Context, monitorID model.ID, before *time.Time, beforeID model.ID, limit int) ([]model.Occurrence, error) {
	args := []any{monitorID, limit}
	after := ""
	if before != nil {
		after = ` AND (o.starts_at, o.id) < ($3, $4)`
		args = append(args, *before, beforeID)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+occurrenceCols+`, m.checks, m.failures
		FROM maintenance_occurrences o
		CROSS JOIN LATERAL (SELECT
			CASE WHEN o.starts_at < COALESCE((SELECT min(checked_at) FROM checks WHERE monitor_id = o.monitor_id), o.starts_at)
				THEN -1 ELSE count(c.id) END AS checks,
			count(c.id) FILTER (WHERE NOT c.success) AS failures
			FROM checks c WHERE c.monitor_id = o.monitor_id AND c.checked_at >= o.starts_at
				AND c.checked_at < COALESCE(o.ended_at, o.ends_at) AND c.planned_id IS NOT NULL) m
		WHERE o.monitor_id = $1 AND (o.starts_at <= now() OR o.status <> 'planned')`+after+`
		ORDER BY o.starts_at DESC, o.id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Occurrence{}
	for rows.Next() {
		var checks, failures int
		o, err := scanOccurrence(rows, &checks, &failures)
		if err != nil {
			return nil, err
		}
		o.Checks, o.Failures = checks, failures
		out = append(out, o)
	}
	return slices.Clip(out), rows.Err()
}

// Transition : une plage qui vient de commencer ou de finir, pour le journal.
type Transition struct {
	OccurrenceID, SeriesID, MonitorID model.ID
	Mode                              string
	Ended                             bool
}

// Transitions marque et rend les débuts et fins pas encore journalisés : chacun une seule fois, redémarrages compris.
func (s *Store) Transitions(ctx context.Context, now time.Time) ([]Transition, error) {
	var out []Transition
	for _, x := range []struct {
		flag, at string
		ended    bool
	}{{"start_logged", "o.starts_at", false}, {"end_logged", "COALESCE(o.ended_at, o.ends_at)", true}} {
		rows, err := s.DB.QueryContext(ctx, `UPDATE maintenance_occurrences o SET `+x.flag+` = true
			WHERE o.status = 'planned' AND NOT o.end_logged AND NOT o.`+x.flag+` AND `+x.at+` <= $1 AND `+notSuspended+`
			RETURNING o.id, o.series_id, o.monitor_id, o.mode`, now)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			t := Transition{Ended: x.ended}
			if err := rows.Scan(&t.OccurrenceID, &t.SeriesID, &t.MonitorID, &t.Mode); err != nil {
				rows.Close()
				return nil, err
			}
			out = append(out, t)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// NextMaintenances : la prochaine occurrence de chaque URL qui en a une, rangée par domaine (pour filtrer par droits). Les
// séries sont calculées : une occurrence au-delà de l'horizon d'écriture est annoncée aussi.
func (s *Store) NextMaintenances(ctx context.Context, now time.Time) (map[model.ID]map[model.ID]model.PlannedInterval, error) {
	series, _, err := s.maintenanceSeries(ctx, `suspended_at IS NULL AND (ends_before IS NULL OR ends_before > $1)
		AND (rule->>'kind' <> 'once' OR created_at > $1::timestamptz - interval '2 years') ORDER BY id LIMIT 5000`, now)
	if err != nil {
		return nil, err
	}
	written, err := s.occurrences(ctx, `o.ends_at > $1 AND o.starts_at > $1`, now)
	if err != nil {
		return nil, err
	}
	seen := map[model.ID]map[int64]bool{}
	next := map[model.ID]model.PlannedInterval{}
	keep := func(monitor model.ID, p model.PlannedInterval) {
		if cur, ok := next[monitor]; !ok || p.From.Before(cur.From) {
			next[monitor] = p
		}
	}
	for _, o := range written {
		if seen[o.SeriesID] == nil {
			seen[o.SeriesID] = map[int64]bool{}
		}
		seen[o.SeriesID][o.OriginalStart.Unix()] = true
		if o.Status == model.OccurrencePlanned {
			keep(o.MonitorID, model.PlannedInterval{From: o.StartsAt, To: o.EndsAt, Mode: o.Mode})
		}
	}
	for _, x := range series {
		loc, err := time.LoadLocation(x.Timezone)
		if err != nil {
			continue
		}
		for _, slot := range x.Rule.Slots(loc, now, time.Time{}, len(seen[x.ID])+2) {
			if slot.Skipped != "" || !slot.Start.After(now) || seen[x.ID][slot.Start.Unix()] || x.EndsBefore != nil && !slot.Start.Before(*x.EndsBefore) {
				continue
			}
			keep(x.MonitorID, model.PlannedInterval{From: slot.Start, To: slot.End, Mode: x.Mode})
			break
		}
	}
	ids := make([]model.ID, 0, len(next))
	for id := range next {
		ids = append(ids, id)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, domain_id FROM monitors WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID]map[model.ID]model.PlannedInterval{}
	for rows.Next() {
		var id, domain model.ID
		if err := rows.Scan(&id, &domain); err != nil {
			return nil, err
		}
		if out[domain] == nil {
			out[domain] = map[model.ID]model.PlannedInterval{}
		}
		out[domain][id] = next[id]
	}
	return out, rows.Err()
}
