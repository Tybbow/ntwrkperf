package model

import "time"

// États d'un monitor, du plus grave au moins grave (voir Severity).
const (
	StatusDown     = "down"     // dernier check en échec
	StatusDegraded = "degraded" // réussi, mais seuil de temps dépassé N fois de suite
	StatusNoData   = "nodata"   // aucun check, ou plus de check depuis trop longtemps
	StatusUp       = "up"
	StatusPaused   = "paused" // monitor désactivé
	// StatusMaintenance : plage planifiée en cours, ou page de maintenance détectée à la dernière mesure. Le résultat
	// technique (code, erreur) reste lisible dans la mesure.
	StatusMaintenance = "maintenance"
)

// MaxFailureThreshold : le plus grand nombre de requêtes de suite avant un incident (failure_threshold). Les listes lisent
// autant de requêtes par URL pour calculer leur état : au-delà, elles ne verraient pas ce que voit le checker.
const MaxFailureThreshold = 20

// Severity : plus la valeur est faible, plus l'état est grave (tri des listes).
func Severity(status string) int {
	switch status {
	case StatusDown:
		return 0
	case StatusDegraded:
		return 1
	case StatusNoData:
		return 2
	case StatusMaintenance:
		return 3
	case StatusUp:
		return 4
	default:
		return 5
	}
}

// Violations retourne les phases du check qui dépassent les seuils du monitor. Les seuils valent pour ce que l'URL mesure aujourd'hui :
// une mesure d'un autre périmètre n'est pas jugée.
func (m Monitor) Violations(c Check) []string {
	out := []string{}
	if !m.Comparable(c) {
		return out
	}
	add := func(name string, limit *float64, v float64) {
		if limit != nil && v > *limit {
			out = append(out, name)
		}
	}
	add("dns", m.MaxDNSMs, c.DNSMs)
	add("connect", m.MaxConnectMs, c.ConnectMs+c.ProxyMs) // via un proxy : la connexion et la réponse du proxy au CONNECT
	add("tls", m.MaxTLSMs, c.TLSMs)
	add("ttfb", m.MaxTTFBMs, c.TTFBMs)
	add("download", m.MaxDownloadMs, c.DownloadMs)
	add("total", m.MaxTotalMs, c.TotalMs)
	return out
}

// StaleAfter : au-delà de ce délai sans check, le monitor passe « sans données ».
func (m Monitor) StaleAfter() time.Duration {
	return 2*m.Interval() + m.Timeout() + 30*time.Second
}

// Awaiting : la maintenance planifiée est finie et aucune mesure n'a encore été faite depuis : rien ne permet de conclure.
func Awaiting(m Monitor, recent []Check) bool {
	return m.Enabled && !m.Suspended && m.Planned == nil && m.PlannedEndedAt != nil && (len(recent) == 0 || recent[0].CheckedAt.Before(*m.PlannedEndedAt))
}

// ComputeStatus détermine l'état à partir des checks les plus récents (ordre décroissant). La pause (manuelle, ou espace
// suspendu) l'emporte sur tout, puis la maintenance planifiée, quel que soit le résultat des mesures.
func ComputeStatus(m Monitor, recent []Check, now time.Time) string {
	switch {
	case !m.Enabled || m.Suspended:
		return StatusPaused
	case m.Planned != nil:
		return StatusMaintenance
	case len(recent) == 0 || now.Sub(recent[0].CheckedAt) > m.StaleAfter() || Awaiting(m, recent):
		return StatusNoData
	case recent[0].Maintenance:
		return StatusMaintenance
	case !recent[0].Success:
		return StatusDown
	}
	n := m.FailureThreshold
	if n < 1 {
		n = 1
	}
	if len(recent) < n {
		return StatusUp
	}
	for _, c := range recent[:n] {
		if !c.Success || c.PlannedID != 0 || len(m.Violations(c)) == 0 {
			return StatusUp
		}
	}
	return StatusDegraded
}

// TallyStatus : l'état qu'une URL en maintenance (ou en attente après elle) garde pour les règles de ses groupes : celui de
// ses dernières mesures hors maintenance (real, la plus récente d'abord). Le calendrier ne déclenche rien, ne clôt rien et
// n'invente aucun succès. "" : aucune mesure à retenir.
func TallyStatus(m Monitor, real []Check) string {
	if len(real) == 0 {
		return ""
	}
	m.Planned, m.PlannedEndedAt = nil, nil
	return ComputeStatus(m, real, real[0].CheckedAt)
}
