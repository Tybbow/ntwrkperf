package model

import "time"

// Indicateurs d'une période choisie (15 min à 30 jours…) pour tous les domaines à la fois. Les champs suffixés _24h de
// DomainSummary et de MonitorView gardent leur sens : les dernières 24 h, quelle que soit la période demandée.

// PeriodCount : les contrôles d'une URL sur la période, et ceux qui ont réussi (maintenance comprise, comme partout).
type PeriodCount struct{ Checks, Successes int }

// Rate : la part des contrôles réussis, en %. nil sans contrôle : ni 0 % ni 100 %.
func (c PeriodCount) Rate() *float64 {
	if c.Checks == 0 {
		return nil
	}
	v := 100 * float64(c.Successes) / float64(c.Checks)
	return &v
}

// PeriodDomain : un domaine sur la période.
//
//   - UptimePct : la disponibilité du site, celle de sa page d'accueil ; sans page d'accueil désignée, la moyenne des URL
//     (UptimeSource dit laquelle). La même règle que DomainSummary.Uptime24h.
//   - UptimeURLsPct : la moyenne des disponibilités de ses URL. Chaque URL pèse autant, quelle que soit sa fréquence : ce n'est
//     donc pas Successes / Checks.
//   - Checks, Successes : la somme de ses URL. Ce sont les parts à additionner pour le taux de réussite d'un groupe.
//   - P95TotalMs : le p95 des contrôles réussis hors maintenance de toutes ses URL. nil s'il n'y en a aucun, s'il n'a pas été
//     demandé (fields=counts), ou si une partie des mesures brutes de la période a été purgée : il ne se déduit pas des p95
//     de chaque heure.
type PeriodDomain struct {
	ID            ID       `json:"id"`
	Checks        int      `json:"checks"`
	Successes     int      `json:"successes"`
	UptimePct     *float64 `json:"uptime_pct"`
	UptimeSource  string   `json:"uptime_source"` // home | urls
	UptimeURLsPct *float64 `json:"uptime_urls_pct"`
	P95TotalMs    *float64 `json:"p95_total_ms"`
}

// PeriodStats : GET /api/domains/stats?range=. Since et Until sont les bornes demandées, Coverage ce qui a été lu.
type PeriodStats struct {
	Since     time.Time      `json:"since"`
	Until     time.Time      `json:"until"`
	UptimePct *float64       `json:"uptime_pct"` // moyenne des disponibilités des domaines, comme Overview.Uptime24h
	Coverage  Coverage       `json:"coverage"`
	Domains   []PeriodDomain `json:"domains"`
}

// PeriodURL : une URL sur la période.
type PeriodURL struct {
	ID         ID       `json:"id"`
	Checks     int      `json:"checks"`
	Successes  int      `json:"successes"`
	UptimePct  *float64 `json:"uptime_pct"`
	P95TotalMs *float64 `json:"p95_total_ms"`
}

// DomainPeriodStats : GET /api/domains/{id}/stats?range= : un domaine et le détail de ses URL.
type DomainPeriodStats struct {
	Since    time.Time `json:"since"`
	Until    time.Time `json:"until"`
	Coverage Coverage  `json:"coverage"`
	PeriodDomain
	URLs []PeriodURL `json:"urls"`
}

// RawOnly : la période se lit entièrement dans les mesures brutes (rien n'a été purgé).
func (c Coverage) RawOnly() bool {
	for _, r := range c.Resolutions {
		if r != ResolutionRaw {
			return false
		}
	}
	return true
}

// NewPeriodDomain applique la règle de disponibilité d'un domaine aux comptes de ses URL.
func NewPeriodDomain(id ID, urls []Monitor, counts map[ID]PeriodCount) PeriodDomain {
	d := PeriodDomain{ID: id, UptimeSource: "urls"}
	var all, home []*float64
	for _, m := range urls {
		c := counts[m.ID]
		d.Checks += c.Checks
		d.Successes += c.Successes
		all = append(all, c.Rate())
		if m.IsHome {
			d.UptimeSource = "home"
			home = append(home, c.Rate())
		}
	}
	d.UptimeURLsPct = Mean(all)
	d.UptimePct = d.UptimeURLsPct
	if d.UptimeSource == "home" { // une page d'accueil sans contrôle donne « inconnu », pas la moyenne des autres URL
		d.UptimePct = Mean(home)
	}
	return d
}

// Mean : la moyenne des valeurs connues. nil s'il n'y en a aucune.
func Mean(values []*float64) *float64 {
	sum, n := 0.0, 0
	for _, v := range values {
		if v != nil {
			sum += *v
			n++
		}
	}
	if n == 0 {
		return nil
	}
	v := sum / float64(n)
	return &v
}
