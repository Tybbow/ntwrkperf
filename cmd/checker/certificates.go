package main

import (
	"context"
	"time"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// Certificats que rencontrent les mesures : celui de l'adresse de l'URL et ceux des hôtes où mènent ses redirections. Ils sont relevés
// pendant la mesure, sans requête de plus. Celui d'un proxy n'en fait pas partie (voir model.DestCert).

// certRefresh : un certificat qui ne change pas n'est réécrit qu'à ce rythme, pour dater sa dernière rencontre (db.CertKept).
const certRefresh = time.Hour

// certMemo : ce que le service a déjà enregistré des certificats d'une URL. Seule la boucle de l'URL y touche.
type certMemo struct {
	version time.Time // l'URL telle qu'elle était (updated_at) : après une modification, tout est à réécrire
	written map[string]certWritten
	saved   time.Time // dernier passage dans la base, qui oublie aussi les destinations trop anciennes
}

type certWritten struct {
	sha     string
	step    int
	refused bool
	at      time.Time
}

// keepCerts enregistre les certificats nouveaux, changés, ou dont la date de rencontre est à renouveler, et oublie au moins une fois
// par heure les destinations qui ne sont plus rencontrées, même quand la mesure n'en a vu aucune. Faux si l'écriture a échoué : la mesure
// suivante la refera.
func (s *Scheduler) keepCerts(ctx context.Context, m model.Monitor, certs []model.DestCert, now time.Time) bool {
	memo := &certMemo{version: m.UpdatedAt, written: map[string]certWritten{}}
	if v, ok := s.certs.Load(m.ID); ok && v.(*certMemo).version.Equal(m.UpdatedAt) {
		memo = v.(*certMemo)
	}
	var due []model.DestCert
	for _, c := range certs {
		if w, ok := memo.written[c.Name()]; !ok || w.sha != c.SHA256 || w.step != c.Step || w.refused != c.Refused ||
			now.Sub(w.at) >= certRefresh {
			due = append(due, c)
		}
	}
	if len(due) == 0 && now.Sub(memo.saved) < certRefresh {
		return true
	}
	if err := s.store.SaveCerts(ctx, m, due, now); err != nil {
		logging.Error(ctx, "", "cert.save_failed", "enregistrement des certificats rencontrés", "err", err)
		return false
	}
	for _, c := range due {
		memo.written[c.Name()] = certWritten{c.SHA256, c.Step, c.Refused, now}
	}
	memo.saved = now
	s.certs.Store(m.ID, memo)
	return true
}

// certAlert : une alerte de certificat déjà notée pour un domaine.
type certAlert struct {
	domain model.ID
	end    int64
	level  string
}

// certAlerts note les certificats de la mesure qui passent sous un seuil (orange ou rouge). Un certificat ne donne qu'une alerte par
// domaine et par seuil, quel que soit le nombre d'URL qui le rencontrent (voir db.AddCertAlerts) ; le mail ou le canal la retrouve
// dans la base.
func (s *Scheduler) certAlerts(ctx context.Context, m model.Monitor, certs []model.DestCert) {
	g := s.globals()
	if !m.AlertEnabled || !g.CertAlerts {
		return
	}
	for _, c := range certs {
		days := time.Until(c.NotAfter).Hours() / 24
		level := ""
		switch {
		case days <= float64(g.CertCritDays):
			level = "crit"
		case days <= float64(g.CertWarnDays):
			level = "warn"
		default:
			continue
		}
		key := certAlert{m.DomainID, c.NotAfter.Unix(), level}
		if _, noted := s.certSeen.Load(key); noted {
			continue
		}
		s.certMu.Lock()
		domains, added, err := s.store.AddCertAlerts(ctx, c, level)
		s.certMu.Unlock()
		if err != nil {
			logging.Error(ctx, "", "cert.alert_failed", "alerte de certificat", "err", err)
			return
		}
		for _, d := range domains { // celui de m n'y est pas si l'URL vient d'être modifiée : la mesure suivante recommencera
			s.certSeen.Store(certAlert{d, key.end, level}, true)
		}
		if added > 0 {
			logging.Warn(ctx, "", "cert.expiring", "certificat bientôt expiré", "days", int(days), "kind", level, "step", c.Step)
		}
	}
}
