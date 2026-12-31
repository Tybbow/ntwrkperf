package main

import (
	"context"
	"log/slog"
	"maps"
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
//
// Un changement de périmètre suit la même règle : une URL lente avant lui le reste, pour un incident ouvert, jusqu'à N mesures du
// nouveau périmètre. Si l'incident se ferme alors sans qu'elles aient montré de lenteur, ce n'est pas un retour à la normale : il se
// ferme avec cette raison (voir regauged). Pour ouvrir un incident, seules comptent les mesures du périmètre actuel.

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
// deux sont les mêmes hors des suites d'une maintenance planifiée. last : les mesures qui ont donné le second.
func (s *Scheduler) groupStates(ctx context.Context, ids []model.ID, byID map[model.ID]model.Monitor, size int) (open, keep map[model.ID]urlState,
	last map[model.ID][]model.Check, err error) {
	fresh, err := s.store.FreshStateChecks(ctx, ids, size)
	if err != nil {
		return nil, nil, nil, err
	}
	var short []model.ID // pas assez de mesures depuis la dernière plage : leurs mesures d'avant servent de repli
	for id, m := range byID {
		if len(fresh[id]) < max(1, m.FailureThreshold) {
			short = append(short, id)
		}
	}
	carried, err := s.store.RecentStateChecks(ctx, short, size)
	if err != nil {
		return nil, nil, nil, err
	}
	open, keep = make(map[model.ID]urlState, len(ids)), make(map[model.ID]urlState, len(ids))
	last = make(map[model.ID][]model.Check, len(ids))
	for id, m := range byID {
		st := s.urlStateOf(m, fresh[id])
		open[id], keep[id], last[id] = st, st, fresh[id]
		if st == stateUnknown {
			keep[id], last[id] = s.urlStateOf(m, carried[id]), carried[id]
			if keep[id] == stateOK {
				open[id] = stateOK
			}
		}
	}
	return open, keep, last, nil
}

// regauged : les URL qu'un incident ouvert dit lentes d'après une mesure qui ne se compare plus aux leurs, leur périmètre ayant changé
// depuis, avec la classe de cette mesure. Une URL y reste tant qu'une mesure du nouveau périmètre n'a pas montré de lenteur à son tour.
func regauged(inc model.GroupIncident, byID map[model.ID]model.Monitor) map[model.ID]model.ScopeClass {
	out := map[model.ID]model.ScopeClass{}
	for id, class := range inc.SlowURLs {
		if m, ok := byID[id]; ok && class&m.Scope().Comparable(m.ScopeOrigin) == 0 {
			out[id] = class
		}
	}
	return out
}

// settled : les N dernières mesures de l'URL se comparent à son périmètre actuel. Son état ne doit alors plus rien au précédent.
func settled(m model.Monitor, checks []model.Check) bool {
	n := max(1, m.FailureThreshold)
	if len(checks) < n {
		return false
	}
	for _, c := range checks[:n] {
		if !m.Comparable(c) {
			return false
		}
	}
	return true
}

// groupURLs : les URL de chaque groupe, avec celles de ses sous-groupes.
func groupURLs(groups []db.GroupSet) map[model.ID][]model.ID {
	parent := map[model.ID]model.ID{}
	for _, g := range groups {
		parent[g.ID] = g.ParentID
	}
	out := map[model.ID][]model.ID{}
	for _, g := range groups {
		for _, d := range g.Domains {
			for _, m := range d.Monitors {
				for id, level := g.ID, 0; id != 0 && level < model.MaxGroupDepth; id, level = parent[id], level+1 {
					out[id] = append(out[id], m.ID)
				}
			}
		}
	}
	return out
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
	states, keep, last, err := s.groupStates(ctx, ids, byID, size)
	if err != nil {
		slog.Error("lecture des mesures des groupes", "event", "group.read_failed", "err", err)
		return
	}
	slowNow := map[model.ID]model.ScopeClass{} // les URL lentes, avec la classe de la mesure qui le montre
	for id, st := range keep {
		if st == stateSlow {
			slowNow[id] = last[id][0].Class()
		}
	}
	members := groupURLs(groups)
	slowURLs := func(g model.ID) map[model.ID]model.ScopeClass {
		out := map[model.ID]model.ScopeClass{}
		for _, id := range members[g] {
			if class, ok := slowNow[id]; ok {
				out[id] = class
			}
		}
		return out
	}
	changed := map[model.ID]map[model.ID]model.ScopeClass{} // par groupe
	for _, g := range groups {
		changed[g.ID] = regauged(open[g.ID], byID)
		for id := range changed[g.ID] {
			if keep[id] == stateOK && !settled(byID[id], last[id]) { // aucune mesure ne dit encore qu'elle n'est plus lente
				keep[id] = stateSlow
			}
		}
	}
	// Les URL d'un espace suspendu ne comptent plus. frozen : ce que leurs dernières mesures disaient, pour ne pas annoncer
	// comme un retour à la normale un incident qui ne se ferme que parce qu'elles ne comptent plus.
	frozen, since := map[model.ID]urlState{}, map[model.ID]time.Time{}
	for _, g := range groups {
		for _, d := range g.Domains {
			if d.SuspendedAt == nil {
				continue
			}
			for _, m := range d.Monitors {
				frozen[m.ID], since[m.ID] = keep[m.ID], *d.SuspendedAt
				states[m.ID], keep[m.ID] = stateUnknown, stateUnknown
				for _, c := range changed {
					delete(c, m.ID)
				}
			}
		}
	}
	verdicts, kept := groupVerdicts(groups, states), groupVerdicts(groups, keep)
	// lost : l'incident se ferme seulement parce que des URL ont changé de périmètre. Si elles étaient restées lentes, il durerait.
	lost := func(g model.ID) bool {
		if len(changed[g]) == 0 {
			return false
		}
		before := maps.Clone(keep)
		for id := range changed[g] {
			if before[id] == stateOK {
				before[id] = stateSlow
			}
		}
		return groupVerdicts(groups, before)[g].Kind == "slow"
	}
	// suspended : l'incident ouvert durerait si les URL suspendues depuis son début comptaient encore.
	suspended := func(inc model.GroupIncident) bool {
		before, any := maps.Clone(keep), false
		for _, id := range members[inc.GroupID] {
			if at, ok := since[id]; ok && inc.StartedAt.Before(at) {
				before[id], any = frozen[id], true
			}
		}
		return any && groupVerdicts(groups, before)[inc.GroupID].Kind != ""
	}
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
		why := "" // pourquoi l'incident se ferme, si ce n'est pas sur un retour à la normale
		if has && cur.Kind == "slow" && kind != "slow" && lost(g.ID) {
			why = model.ClosedScopeChanged
		}
		if has && kind != cur.Kind && suspended(cur) {
			why = model.ClosedSuspended
		}
		switch {
		case has && kind == "":
			s.closeGroupIncident(ctx, cur, now, why)
		case has && cur.Kind != kind: // une panne qui devient lenteur, ou l'inverse : deux incidents qui se suivent
			s.closeGroupIncident(ctx, cur, now, why)
			s.openGroupIncident(ctx, g, kind, detail, now, slowURLs(g.ID))
		case has:
			if err := s.store.UpdateGroupIncident(ctx, cur.ID, detail); err != nil {
				slog.Error("mise à jour d'un incident de groupe", "event", "group.update_failed", "group_id", g.ID, "incident_id", cur.ID, "err", err)
			}
			slow := slowURLs(g.ID)
			for id, class := range changed[g.ID] {
				if _, again := slow[id]; !again {
					slow[id] = class
				}
			}
			if kind == "slow" && !maps.Equal(slow, cur.SlowURLs) {
				s.noteSlowURLs(ctx, cur.ID, slow)
			}
		case kind != "":
			s.openGroupIncident(ctx, g, kind, detail, now, slowURLs(g.ID))
		}
	}
}

func (s *Scheduler) noteSlowURLs(ctx context.Context, incident model.ID, slow map[model.ID]model.ScopeClass) {
	if err := s.store.SetSlowURLs(ctx, incident, slow); err != nil {
		slog.Error("mise à jour d'un incident de groupe", "event", "group.update_failed", "incident_id", incident, "err", err)
	}
}

func (s *Scheduler) openGroupIncident(ctx context.Context, g db.GroupSet, kind, detail string, at time.Time, slow map[model.ID]model.ScopeClass) {
	id, err := s.store.StartGroupIncidentID(ctx, g.ID, kind, detail, at)
	if err != nil {
		slog.Error("ouverture d'un incident de groupe", "event", "group.open_failed", "group_id", g.ID, "kind", kind, "err", err)
		return
	}
	if id != 0 {
		slog.Warn("incident de groupe", "event", "group.incident_opened", "group_id", g.ID, "incident_id", id, "kind", kind, "domains", len(g.Domains))
		if kind == "slow" {
			s.noteSlowURLs(ctx, id, slow)
		}
	}
}

func (s *Scheduler) closeGroupIncident(ctx context.Context, inc model.GroupIncident, at time.Time, why string) {
	if err := s.store.EndGroupIncident(ctx, inc.ID, at, why); err != nil {
		slog.Error("fermeture d'un incident de groupe", "event", "group.resolve_failed", "incident_id", inc.ID, "err", err)
		return
	}
	if why == model.ClosedSuspended {
		slog.Info("incident de groupe fermé : un espace a été suspendu", "event", "group.incident_resolved",
			"incident_id", inc.ID, "kind", inc.Kind, "reason", why)
		return
	}
	if why != "" {
		slog.Info("incident de groupe fermé : le périmètre de la mesure d'une URL a changé", "event", "group.incident_resolved",
			"incident_id", inc.ID, "kind", inc.Kind, "reason", why)
		return
	}
	slog.Info("incident de groupe terminé", "event", "group.incident_resolved", "incident_id", inc.ID, "kind", inc.Kind)
}
