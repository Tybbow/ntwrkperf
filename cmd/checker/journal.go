package main

// Journaux d'une exécution (voir docs/journalisation.md) : chaque exécution finit par une synthèse, quelle que soit sa
// sortie. Les étapes de la sonde sont dans probe.Journal.

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// summary : ce que la synthèse d'une exécution dit. Elle est écrite une seule fois, au niveau DEBUG.
type summary struct {
	check    *model.Check
	result   string // success, unexpected_status, check_failed, maintenance, no_response, discarded
	reason   string // pourquoi le résultat a été écarté
	rawWrite string // confirmed, failed, unknown, not_attempted
	incident string // décision (voir trackIncident)
	exceeded string // phases au-delà d'un seuil
	probe    time.Duration
	write    time.Duration
}

// finished écrit la synthèse. Une durée indisponible est absente, pas nulle.
func finished(ctx context.Context, s *summary, started time.Time) {
	if !slog.Default().Enabled(ctx, slog.LevelDebug) {
		return
	}
	args := []any{"target_result", s.result, "reason", s.reason, "raw_write", s.rawWrite, "incident", s.incident, "exceeded", s.exceeded}
	if c := s.check; c != nil {
		if c.ID != 0 {
			args = append(args, "check_id", c.ID)
		}
		if c.StatusCode != 0 {
			args = append(args, "http_status", c.StatusCode)
		}
		if s.result == "no_response" || s.result == "interrupted" {
			args = append(args, "err_code", logging.TextCode(c.Error))
		}
		if r, ok := c.Phases(); ok { // une phase qui n'a pas eu lieu est absente ; une phase de 0 ms est écrite
			for _, p := range model.TimedPhases {
				if r.Ran(p) && r.State(p) != model.StateUnavailable {
					args = append(args, p.String()+"_ms", c.PhaseMs(p))
				}
			}
		}
		args = append(args, "phase", c.FailedPhase, "measure_scope", c.MeasureScope)
		if c.FailedStep != 0 {
			args = append(args, "step", c.FailedStep)
		}
		if c.RedirectMs != nil {
			args = append(args, "redirects", *c.Redirects, "redirect_ms", *c.RedirectMs)
		}
	}
	if s.probe > 0 {
		args = append(args, "probe_ms", s.probe)
	}
	if s.write > 0 {
		args = append(args, "db_write_ms", s.write)
	}
	logging.Debug(ctx, "", "check.finished", "Contrôle terminé", append(args, "pipeline_ms", time.Since(started))...)
}

// idList : des identifiants en un seul champ (cinquante au plus ; le compte est donné à côté).
func idList(ids []model.ID) string {
	if len(ids) > 50 {
		ids = ids[:50]
	}
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = id.String()
	}
	return strings.Join(s, ",")
}

// jobStep exécute une étape d'une tâche de fond : début et durée au niveau TRACE, échec en erreur. fn retourne le nombre
// de lignes touchées, ou -1 s'il n'est pas connu.
func jobStep(ctx context.Context, service, task, failure string, fn func() (int64, error)) error {
	start := time.Now()
	logging.Trace(ctx, service, "task.started", "Étape de la tâche lancée", "kind", task)
	n, err := fn()
	if err != nil {
		logging.Error(ctx, service, "task.failed", failure, "kind", task, "err", err, "duration_ms", time.Since(start))
		return err
	}
	args := []any{"kind", task, "duration_ms", time.Since(start)}
	if n >= 0 {
		args = append(args, "rows", n)
	}
	logging.Trace(ctx, service, "task.completed", "Étape de la tâche terminée", args...)
	return nil
}
