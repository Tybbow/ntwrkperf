package main

import (
	"cmp"
	"context"
	"strings"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// phaseNames : le nom des phases dans les textes que le service de collecte enregistre, en français. Les mails et le site les réécrivent
// dans la langue du lecteur (slowCause, errorText.ts) : un nom changé ici doit y rester connu, avec l'ancien.
var phaseNames = func() map[string]string {
	out := map[string]string{"total": "Total"}
	for _, p := range model.TimedPhases {
		out[p.String()] = p.Title()
	}
	return out
}()

// connectAndProxy : par un proxy, le seuil de connexion vaut pour la connexion au proxy et sa réponse.
const connectAndProxy = "TCP et proxy"

// trackIncident ouvre ou ferme l'incident du monitor après chaque check.
//   - panne ("down")   : N échecs consécutifs ; fermée au premier succès ;
//   - lenteur ("slow") : N checks réussis consécutifs au-delà d'un seuil ; fermée au premier check normal. Si le périmètre de la mesure
//     a changé et qu'aucune mesure du nouveau n'a été lente, rien ne dit que l'URL est redevenue rapide : l'incident se ferme avec cette
//     raison, sans être annoncé comme un retour à la normale.
//
// N est le « failure_threshold » du monitor. Les pannes ne sont suivies que si les alertes de panne sont activées,
// les lenteurs si celles de lenteur le sont (ou celles de panne : l'incident est alors noté, sans mail). Une URL en
// maintenance détectée ou planifiée ne change rien : ni ouverture ni fermeture, et ses mesures ne comptent pas dans les N.
// Après une plage planifiée, les N se comptent sur des mesures faites depuis sa fin.
// Un check qui ferme un incident peut en ouvrir un autre : une panne qui suit une lenteur (ou l'inverse) est notée.
//
// La décision est retournée (« unchanged », « opened », « resolved », « deferred », « skipped »…) et écrite au niveau TRACE
// avec la règle qui l'a motivée.
func (s *Scheduler) trackIncident(ctx context.Context, m model.Monitor, c model.Check) (decision string) {
	n := max(1, m.FailureThreshold)
	var reason, kind string
	var incident model.ID
	failures := -1 // inconnu
	defer func() {
		if !logging.Tracing() {
			return
		}
		msg := "Aucun incident à ouvrir"
		switch decision {
		case "opened":
			msg = "Incident ouvert"
		case "resolved":
			msg = "Incident résolu"
			if reason == model.ClosedScopeChanged {
				msg = "Incident fermé sans retour à la normale constaté"
			}
		case "deferred":
			msg = "Seuil d'ouverture non atteint"
		case "ongoing":
			msg = "Incident toujours ouvert"
		case "skipped":
			msg = "Incidents non évalués"
		case "failed":
			msg = "Évaluation des incidents en échec"
		}
		args := []any{"decision", decision, "reason", reason, "kind", kind, "threshold", n}
		if incident != 0 {
			args = append(args, "incident_id", incident)
		}
		if failures >= 0 {
			args = append(args, "consecutive_failures", failures)
		}
		logging.Trace(ctx, "", "incident.evaluated", msg, args...)
	}()
	if c.Maintenance {
		reason = "maintenance"
		return "skipped"
	}
	if c.PlannedID != 0 {
		reason = "planned_maintenance"
		return "skipped"
	}
	open, err := s.store.OpenIncident(ctx, m.ID)
	if err != nil {
		logging.Error(ctx, "", "incident.read_failed", "lecture de l'incident", "err", err)
		return "failed"
	}
	trackDown, trackSlow := m.AlertEnabled, m.AlertEnabled || m.AlertSlow
	viol := s.violations(m, c)
	slow := c.Success && len(viol.phases) > 0

	closed := ""
	if open != nil {
		incident, kind = open.ID, open.Kind
		switch {
		case (open.Kind == "down" && !trackDown) || (open.Kind == "slow" && !trackSlow):
			reason = "alerts_disabled"
		case open.Kind == "down" && !c.Success:
			if c.Error != open.LastError {
				_ = s.store.UpdateIncidentError(ctx, open.ID, c.Error)
			}
			reason = "still_failing"
			return "ongoing"
		case open.Kind == "slow" && slow:
			if msg := slowMessage(viol, c); msg != open.LastError {
				_ = s.store.UpdateIncidentError(ctx, open.ID, msg)
			}
			reason = "still_slow"
			return "ongoing"
		}
		why, err := s.closingReason(ctx, m, open)
		if err != nil {
			logging.Error(ctx, "", "incident.read_failed", "lecture des derniers checks", "err", err)
			return "failed"
		}
		if !s.closeIncident(ctx, m, open, c, why) {
			return "failed"
		}
		closed, reason = "resolved", cmp.Or(why, reason)
	}
	if !trackDown && !trackSlow {
		reason = "alerts_disabled"
		return cmp.Or(closed, "skipped")
	}
	recent, err := s.store.FreshStateChecks(ctx, []model.ID{m.ID}, n)
	if err != nil {
		logging.Error(ctx, "", "incident.read_failed", "lecture des derniers checks", "err", err)
		return "failed"
	}
	checks := recent[m.ID]
	failures = 0
	for _, x := range checks { // les plus récents d'abord
		if x.Success {
			break
		}
		failures++
	}
	allFail, allSlow := true, true
	for _, x := range checks {
		allFail = allFail && !x.Success
		allSlow = allSlow && x.Success && len(s.violations(m, x).phases) > 0
	}
	if len(checks) >= n {
		since := checks[len(checks)-1].CheckedAt // premier check de la série
		var id model.ID
		switch {
		case allFail && trackDown:
			id, err = s.openIncident(ctx, m, "down", c.Error, since)
			kind = "down"
		case allSlow && trackSlow:
			id, err = s.openIncident(ctx, m, "slow", slowMessage(viol, c), since)
			kind = "slow"
		default:
			id = 0
		}
		if err != nil {
			return "failed"
		}
		if id != 0 {
			incident, reason = id, "threshold_reached"
			return "opened"
		}
	}
	switch {
	case closed != "":
		return closed
	case !c.Success && trackDown, slow && trackSlow:
		reason = "threshold_not_reached"
		return "deferred"
	}
	incident, kind, reason = 0, "", "healthy"
	return "unchanged"
}

// slowness : les phases au-delà d'un seuil, et le temps habituel quand c'est lui qui a fait la différence.
type slowness struct {
	phases []string
	usual  float64 // ms ; > 0 : la durée totale dépasse le temps habituel de l'URL (et aucun seuil Total n'est réglé)
}

// violations : les phases du check au-delà des seuils réglés sur l'URL ; pour une URL qui alerte sur les lenteurs sans
// seuil Total, la durée totale est aussi comparée à son temps habituel (voir Store.RefreshBaselines).
func (s *Scheduler) violations(m model.Monitor, c model.Check) slowness {
	return s.slowness(m, c, m.AlertSlow)
}

// slowness : comme violations, avec le choix de comparer ou non la durée au temps habituel (useBaseline). Les alertes d'un
// groupe s'en servent sans tenir compte de la case « Lenteur » de l'URL.
func (s *Scheduler) slowness(m model.Monitor, c model.Check, useBaseline bool) slowness {
	if c.Maintenance {
		return slowness{}
	}
	v := slowness{phases: m.Violations(c)}
	if !c.Success || !useBaseline || m.MaxTotalMs != nil || !m.Comparable(c) {
		return v
	}
	if b, ok := s.baselines.Load().get(m.ID); ok && b.Ready {
		if limit := s.globals().SlowAfter(b); c.TotalMs > limit {
			v.phases = append(v.phases, "total")
			v.usual = b.P50Ms
		}
	}
	return v
}

// incidentFields : monitor_id est déjà sur les lignes d'une exécution.
func incidentFields(ctx context.Context, m model.Monitor, args ...any) []any {
	if logging.OpFrom(ctx) == nil {
		return append(args, "monitor_id", m.ID)
	}
	return args
}

func (s *Scheduler) openIncident(ctx context.Context, m model.Monitor, kind, msg string, since time.Time) (model.ID, error) {
	id, err := s.store.StartIncidentID(ctx, m.ID, kind, msg, since)
	if err != nil {
		logging.Error(ctx, "", "incident.open_failed", "ouverture de l'incident", incidentFields(ctx, m, "kind", kind, "err", err)...)
		return 0, err
	}
	if id != 0 {
		logging.Warn(ctx, "", "incident.opened", "incident ouvert", incidentFields(ctx, m, "incident_id", id, "kind", kind,
			"threshold", max(1, m.FailureThreshold), "since", since)...)
	}
	return id, nil
}

// closingReason : pourquoi un incident se ferme, si ce n'est pas sur un retour à la normale (voir model.Incident.ClosedReason). La
// mesure d'avant celle qui le ferme est la dernière à l'avoir gardé ouvert : si elle ne se compare plus à ce que l'URL mesure
// aujourd'hui, le changement de périmètre est la seule différence connue. Seule une URL qui en a changé demande cette lecture.
func (s *Scheduler) closingReason(ctx context.Context, m model.Monitor, i *model.Incident) (string, error) {
	if i.Kind != "slow" || m.ScopeOrigin == model.ScopeUnknown {
		return "", nil
	}
	recent, err := s.store.RecentStateChecks(ctx, []model.ID{m.ID}, 2)
	if err != nil {
		return "", err
	}
	if last := recent[m.ID]; len(last) == 2 && !m.Comparable(last[1]) {
		return model.ClosedScopeChanged, nil
	}
	return "", nil
}

func (s *Scheduler) closeIncident(ctx context.Context, m model.Monitor, i *model.Incident, c model.Check, why string) bool {
	if err := s.store.EndIncident(ctx, i.ID, c.CheckedAt, why); err != nil {
		logging.Error(ctx, "", "incident.resolve_failed", "fermeture de l'incident", incidentFields(ctx, m, "incident_id", i.ID, "err", err)...)
		return false
	}
	args := incidentFields(ctx, m, "incident_id", i.ID, "kind", i.Kind)
	if why != "" {
		logging.Info(ctx, "", "incident.resolved", "incident fermé : le périmètre de la mesure a changé", append(args, "reason", why)...)
		return true
	}
	logging.Info(ctx, "", "incident.resolved", "incident résolu", args...)
	return true
}

func slowMessage(v slowness, c model.Check) string {
	if v.usual > 0 && len(v.phases) == 1 {
		return "Plus lent que d'habitude : " + fmtMs("fr", c.TotalMs) + " au lieu de " + fmtMs("fr", v.usual) + " en général"
	}
	names := make([]string, len(v.phases))
	for i, p := range v.phases {
		if names[i] = phaseNames[p]; p == "connect" && c.ProxyMs > 0 {
			names[i] = connectAndProxy
		}
	}
	msg := "Au-delà du seuil : " + strings.Join(names, ", ")
	if v.usual > 0 {
		msg += " (le total est aussi plus lent que d'habitude : " + fmtMs("fr", c.TotalMs) + " au lieu de " + fmtMs("fr", v.usual) + ")"
	}
	return msg
}
