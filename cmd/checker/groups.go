package main

import (
	"context"
	"log/slog"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Alertes de groupe. Un groupe peut s'alerter quand il est en panne ou lent, d'après deux règles par type :
//   - un domaine est touché quand une (OU) ou toutes (ET) de ses URL le sont ;
//   - le groupe est touché quand un (OU) ou tous (ET) de ses membres le sont : ses domaines, et ses sous-groupes, chacun
//     touché selon ses propres règles.
//
// L'état d'une URL ne dépend pas de ses propres cases Panne et Lenteur : on peut les décocher pour ne recevoir que
// l'alerte du groupe. Il se lit dans les mesures, comme l'ouverture d'un incident d'URL : en panne quand ses N dernières
// mesures ont échoué, lente quand ses N dernières ont réussi au-delà d'un seuil (N est le nombre d'échecs de l'URL).
// Les mesures en maintenance, détectée ou planifiée, ne comptent pas. Rien n'est gardé en mémoire : l'évaluation relit les
// mesures, donc un redémarrage du checker ne change rien.
//
// Autour d'une maintenance planifiée, une URL n'ouvre rien et ne clôt rien du seul fait du calendrier : pendant la plage, son
// état reste celui de ses dernières mesures ; après, un incident de groupe ne s'ouvre que sur des mesures faites depuis la
// fin (une URL qui allait bien avant compte en attendant comme telle), et un incident déjà ouvert le reste tant que des
// mesures nouvelles ne le démentent pas.

// urlState : l'état d'une URL pour les groupes.
type urlState int

const (
	stateUnknown urlState = iota // pas assez de mesures
	stateOK
	stateSlow
	stateDown
)

// urlStateOf : l'état d'une URL d'après ses dernières mesures (la plus récente d'abord, maintenance exclue).
func (s *Scheduler) urlStateOf(m model.Monitor, checks []model.Check) urlState {
	n := max(1, m.FailureThreshold)
	if len(checks) < n {
		return stateUnknown
	}
	checks = checks[:n]
	down, slow := true, true
	for _, c := range checks {
		down = down && !c.Success
		slow = slow && c.Success && len(s.slowness(m, c, true).phases) > 0
	}
	switch {
	case down:
		return stateDown
	case slow:
		return stateSlow
	}
	return stateOK
}

// domainTallies : l'état de chaque domaine des groupes, d'après celui de ses URL.
func domainTallies(groups []db.GroupSet, states map[model.ID]urlState) map[model.ID]model.DomainTally {
	out := map[model.ID]model.DomainTally{}
	for _, g := range groups {
		for _, d := range g.Domains {
			if _, done := out[d.DomainID]; done {
				continue
			}
			t := model.DomainTally{Name: d.Domain}
			for _, m := range d.Monitors {
				switch states[m.ID] {
				case stateDown:
					t.Known, t.Down, t.Slow = t.Known+1, t.Down+1, t.Slow+1
				case stateSlow:
					t.Known, t.Slow = t.Known+1, t.Slow+1
				case stateOK:
					t.Known++
				}
			}
			out[d.DomainID] = t
		}
	}
	return out
}

// groupVerdicts : ce que vaut chaque groupe d'après l'état de ses URL et de ses sous-groupes (voir model.EvaluateGroups), en
// respectant ses cases d'alerte.
func groupVerdicts(groups []db.GroupSet, states map[model.ID]urlState) map[model.ID]model.GroupVerdict {
	tree := make([]model.TreeGroup, len(groups))
	for i, g := range groups {
		ids := make([]model.ID, len(g.Domains))
		for j, d := range g.Domains {
			ids[j] = d.DomainID
		}
		tree[i] = model.TreeGroup{ID: g.ID, ParentID: g.ParentID, Name: g.Name, Alerts: g.Alerts, DomainIDs: ids}
	}
	return model.EvaluateGroups(tree, domainTallies(groups, states), true)
}

// groupVerdict : ce que vaut un groupe seul. kind : "down", "slow" ou "" (rien à signaler) ; detail : les membres touchés,
// pour le message.
func groupVerdict(g db.GroupSet, states map[model.ID]urlState) (kind, detail string) {
	g.ParentID = 0
	v := groupVerdicts([]db.GroupSet{g}, states)[g.ID]
	if v.Kind == "" {
		return "", ""
	}
	return v.Kind, model.DescribeDomains(v.Names, v.Counted)
}

// groupStates : l'état de chaque URL pour ouvrir un incident de groupe, et celui qui garde ouvert un incident existant. Les
// deux sont les mêmes hors des suites d'une maintenance planifiée.
func (s *Scheduler) groupStates(ctx context.Context, ids []model.ID, byID map[model.ID]model.Monitor, size int) (open, keep map[model.ID]urlState, err error) {
	fresh, err := s.store.FreshStateChecks(ctx, ids, size)
	if err != nil {
		return nil, nil, err
	}
	var short []model.ID // pas assez de mesures depuis la dernière plage : leurs mesures d'avant servent de repli
	for id, m := range byID {
		if len(fresh[id]) < max(1, m.FailureThreshold) {
			short = append(short, id)
		}
	}
	carried, err := s.store.RecentStateChecks(ctx, short, size)
	if err != nil {
		return nil, nil, err
	}
	open, keep = make(map[model.ID]urlState, len(ids)), make(map[model.ID]urlState, len(ids))
	for id, m := range byID {
		st := s.urlStateOf(m, fresh[id])
		open[id], keep[id] = st, st
		if st == stateUnknown {
			keep[id] = s.urlStateOf(m, carried[id])
			if keep[id] == stateOK {
				open[id] = stateOK
			}
		}
	}
	return open, keep, nil
}

// evalGroups ouvre, met à jour et ferme les incidents de groupe. Appelée à chaque synchronisation.
func (s *Scheduler) evalGroups(ctx context.Context) {
	groups, err := s.store.AlertGroups(ctx)
	if err != nil {
		slog.Error("lecture des groupes", "event", "group.read_failed", "err", err)
		return
	}
	open, err := s.store.OpenGroupIncidents(ctx)
	if err != nil {
		slog.Error("lecture des incidents de groupe", "event", "group.read_failed", "err", err)
		return
	}
	now := time.Now()
	known := map[model.ID]bool{} // les groupes qui alertent
	for _, g := range groups {
		if g.Alerts.Down || g.Alerts.Slow {
			known[g.ID] = true
		}
	}
	// Un groupe sans alerte, sans domaine ou supprimé de la liste : son incident ouvert n'a plus de raison d'être.
	for gid, inc := range open {
		if !known[gid] {
			if err := s.store.ResolveGroupIncident(ctx, inc.ID, now); err != nil {
				slog.Error("fermeture d'un incident de groupe", "event", "group.resolve_failed", "group_id", gid, "incident_id", inc.ID, "err", err)
			}
			delete(open, gid)
		}
	}
	if len(groups) == 0 {
		return
	}
	var ids []model.ID
	size := 1
	byID := map[model.ID]model.Monitor{}
	for _, g := range groups {
		for _, d := range g.Domains {
			for _, m := range d.Monitors {
				if _, ok := byID[m.ID]; !ok {
					byID[m.ID] = m
					ids = append(ids, m.ID)
					size = max(size, m.FailureThreshold)
				}
			}
		}
	}
	states, keep, err := s.groupStates(ctx, ids, byID, size)
	if err != nil {
		slog.Error("lecture des mesures des groupes", "event", "group.read_failed", "err", err)
		return
	}
	verdicts, kept := groupVerdicts(groups, states), groupVerdicts(groups, keep)
	for _, g := range groups {
		if !known[g.ID] {
			continue
		}
		v := verdicts[g.ID]
		cur, has := open[g.ID]
		if has {
			v = kept[g.ID] // un incident ouvert ne se ferme que sur des mesures, pas parce qu'une plage a commencé ou fini
		}
		kind, detail := v.Kind, ""
		if kind != "" {
			detail = model.DescribeDomains(v.Names, v.Counted)
		}
		switch {
		case has && kind == "":
			s.closeGroupIncident(ctx, cur, now)
		case has && cur.Kind != kind: // une panne qui devient lenteur, ou l'inverse : deux incidents qui se suivent
			s.closeGroupIncident(ctx, cur, now)
			s.openGroupIncident(ctx, g, kind, detail, now)
		case has:
			if err := s.store.UpdateGroupIncident(ctx, cur.ID, detail); err != nil {
				slog.Error("mise à jour d'un incident de groupe", "event", "group.update_failed", "group_id", g.ID, "incident_id", cur.ID, "err", err)
			}
		case kind != "":
			s.openGroupIncident(ctx, g, kind, detail, now)
		}
	}
}

func (s *Scheduler) openGroupIncident(ctx context.Context, g db.GroupSet, kind, detail string, at time.Time) {
	id, err := s.store.StartGroupIncidentID(ctx, g.ID, kind, detail, at)
	if err != nil {
		slog.Error("ouverture d'un incident de groupe", "event", "group.open_failed", "group_id", g.ID, "kind", kind, "err", err)
		return
	}
	if id != 0 {
		slog.Warn("incident de groupe", "event", "group.incident_opened", "group_id", g.ID, "incident_id", id, "kind", kind, "domains", len(g.Domains))
	}
}

func (s *Scheduler) closeGroupIncident(ctx context.Context, inc model.GroupIncident, at time.Time) {
	if err := s.store.ResolveGroupIncident(ctx, inc.ID, at); err != nil {
		slog.Error("fermeture d'un incident de groupe", "event", "group.resolve_failed", "incident_id", inc.ID, "err", err)
		return
	}
	slog.Info("incident de groupe terminé", "event", "group.incident_resolved", "incident_id", inc.ID, "kind", inc.Kind)
}
