package main

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"monitoring/internal/model"
)

var phaseNames = map[string]string{
	"dns": "DNS", "connect": "Connexion", "tls": "TLS", "ttfb": "TTFB", "download": "Download", "total": "Total",
}

// trackIncident ouvre ou ferme l'incident du monitor après chaque check.
//   - panne ("down")   : N échecs consécutifs ; fermée au premier succès ;
//   - lenteur ("slow") : N checks réussis consécutifs au-delà d'un seuil ; fermée au premier check normal.
//
// N est le « failure_threshold » du monitor. Les pannes ne sont suivies que si les alertes de panne sont activées,
// les lenteurs si celles de lenteur le sont (ou celles de panne : l'incident est alors noté, sans mail). Une URL en
// maintenance ne change rien : ni ouverture ni fermeture.
func (s *Scheduler) trackIncident(ctx context.Context, m model.Monitor, c model.Check) {
	if c.Maintenance {
		return
	}
	open, err := s.store.OpenIncident(ctx, m.ID)
	if err != nil {
		slog.Error("lecture de l'incident", "monitor", m.Name, "err", err)
		return
	}
	trackDown, trackSlow := m.AlertEnabled, m.AlertEnabled || m.AlertSlow
	viol := s.violations(m, c)
	slow := c.Success && len(viol.phases) > 0

	if open != nil && ((open.Kind == "down" && !trackDown) || (open.Kind == "slow" && !trackSlow)) {
		s.closeIncident(ctx, m, open, c)
		return
	}
	if !trackDown && !trackSlow {
		return
	}

	switch {
	case open == nil:
		n := max(1, m.FailureThreshold)
		recent, err := s.store.RecentChecks(ctx, []model.ID{m.ID}, n)
		if err != nil {
			slog.Error("lecture des derniers checks", "monitor", m.Name, "err", err)
			return
		}
		checks := recent[m.ID]
		if len(checks) < n {
			return
		}
		allFail, allSlow := true, true
		for _, x := range checks {
			allFail = allFail && !x.Success
			allSlow = allSlow && x.Success && len(s.violations(m, x).phases) > 0
		}
		since := checks[len(checks)-1].CheckedAt // premier check de la série
		switch {
		case allFail && trackDown:
			s.openIncident(ctx, m, "down", c.Error, since)
		case allSlow && trackSlow:
			s.openIncident(ctx, m, "slow", slowMessage(viol, c), since)
		}
	case open.Kind == "down":
		if c.Success {
			s.closeIncident(ctx, m, open, c)
		} else if c.Error != open.LastError {
			_ = s.store.UpdateIncidentError(ctx, open.ID, c.Error)
		}
	default: // slow
		if !slow {
			s.closeIncident(ctx, m, open, c)
		} else if msg := slowMessage(viol, c); msg != open.LastError {
			_ = s.store.UpdateIncidentError(ctx, open.ID, msg)
		}
	}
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
	if !c.Success || !useBaseline || m.MaxTotalMs != nil {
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

func (s *Scheduler) openIncident(ctx context.Context, m model.Monitor, kind, msg string, since time.Time) {
	if err := s.store.StartIncident(ctx, m.ID, kind, msg, since); err != nil {
		slog.Error("ouverture de l'incident", "monitor", m.Name, "err", err)
		return
	}
	slog.Warn("incident ouvert", "monitor", m.Name, "type", kind, "détail", msg)
}

func (s *Scheduler) closeIncident(ctx context.Context, m model.Monitor, i *model.Incident, c model.Check) {
	if err := s.store.ResolveIncident(ctx, i.ID, c.CheckedAt); err != nil {
		slog.Error("fermeture de l'incident", "monitor", m.Name, "err", err)
		return
	}
	slog.Info("incident résolu", "monitor", m.Name, "type", i.Kind)
}

func slowMessage(v slowness, c model.Check) string {
	if v.usual > 0 && len(v.phases) == 1 {
		return "Plus lent que d'habitude : " + fmtMs("fr", c.TotalMs) + " au lieu de " + fmtMs("fr", v.usual) + " en général"
	}
	names := make([]string, len(v.phases))
	for i, p := range v.phases {
		names[i] = phaseNames[p]
	}
	msg := "Au-delà du seuil : " + strings.Join(names, ", ")
	if v.usual > 0 {
		msg += " (le total est aussi plus lent que d'habitude : " + fmtMs("fr", c.TotalMs) + " au lieu de " + fmtMs("fr", v.usual) + ")"
	}
	return msg
}
