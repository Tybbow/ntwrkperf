package model

import "time"

// États d'un monitor, du plus grave au moins grave (voir Severity).
const (
	StatusDown     = "down"     // dernier check en échec
	StatusDegraded = "degraded" // réussi, mais seuil de temps dépassé N fois de suite
	StatusNoData   = "nodata"   // aucun check, ou plus de check depuis trop longtemps
	StatusUp       = "up"
	StatusPaused   = "paused" // monitor désactivé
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
	case StatusUp:
		return 3
	default:
		return 4
	}
}

// Violations retourne les phases du check qui dépassent les seuils du monitor.
func (m Monitor) Violations(c Check) []string {
	out := []string{}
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

// ComputeStatus détermine l'état à partir des checks les plus récents (ordre décroissant).
func ComputeStatus(m Monitor, recent []Check, now time.Time) string {
	switch {
	case !m.Enabled:
		return StatusPaused
	case len(recent) == 0 || now.Sub(recent[0].CheckedAt) > m.StaleAfter():
		return StatusNoData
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
		if !c.Success || len(m.Violations(c)) == 0 {
			return StatusUp
		}
	}
	return StatusDegraded
}
