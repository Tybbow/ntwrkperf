package main

import (
	"context"
	"log/slog"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// Maintenance planifiée. Les occurrences en cours et proches sont relues à chaque synchronisation (dix secondes) ; les bornes
// se jugent à l'instant exact du départ de chaque contrôle. Une plage en mode « suspendre » : aucune requête, aucun contrôle
// inventé, et pas de rattrapage à la sortie (la boucle garde son rythme). En mode « continuer » : la mesure est faite et
// porte l'occurrence ; elle ne compte ni pour les incidents ni pour les alertes.

// plannedSet : les occurrences proches de chaque URL.
type plannedSet map[model.ID][]model.Occurrence

// syncMaintenance écrit les occurrences à venir, journalise les débuts et les fins, et relit les plages proches. Sur une
// erreur de lecture, le dernier état connu reste : une plage en cours n'est pas oubliée.
func (s *Scheduler) syncMaintenance(ctx context.Context) {
	now := time.Now()
	if err := s.store.MaterializeDue(ctx, now); err != nil {
		slog.Error("écriture des occurrences de maintenance", "event", "window.schedule_failed", "err", err)
	}
	transitions, err := s.store.Transitions(ctx, now)
	if err != nil {
		slog.Error("débuts et fins de maintenance", "event", "window.read_failed", "err", err)
	}
	for _, t := range transitions {
		event, message := "window.started", "maintenance planifiée commencée"
		if t.Ended {
			event, message = "window.ended", "maintenance planifiée terminée"
		}
		slog.Info(message, "event", event, "monitor_id", t.MonitorID, "occurrence_id", t.OccurrenceID, "series_id", t.SeriesID, "mode", t.Mode)
	}
	live, err := s.store.LiveOccurrences(ctx, now)
	if err != nil {
		slog.Error("lecture des maintenances planifiées", "event", "window.read_failed", "err", err)
		return
	}
	set := plannedSet(live)
	s.windows.Store(&set)
}

// plannedAt : la maintenance planifiée d'une URL à l'instant t, ou nil.
func (s *Scheduler) plannedAt(id model.ID, t time.Time) *model.PlannedNow {
	set := s.windows.Load()
	if set == nil {
		return nil
	}
	return model.PlannedAt((*set)[id], t)
}

// suspended : ce créneau tombe dans une plage qui suspend les contrôles. Aucune requête ne part.
func (s *Scheduler) suspended(ctx context.Context, m model.Monitor, at time.Time, missed int64) bool {
	p := s.plannedAt(m.ID, at)
	if p == nil || p.Mode != model.ModeSuspend {
		return false
	}
	s.tel.suspend(missed)
	logging.NewOp("run_id", "monitor_id", m.ID).Log(ctx, time.Time{}, logging.SlogLevelTrace, "", "check.suspended",
		"Contrôle suspendu par une maintenance planifiée", "occurrence_id", p.OccurrenceID, "mode", p.Mode)
	return true
}
