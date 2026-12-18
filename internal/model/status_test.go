package model

import (
	"testing"
	"time"
)

// Caractérisation de l'état d'une URL (ce que montrent les pastilles, les listes et la carte), sans le changer :
//   - en pause : l'URL est désactivée ;
//   - sans données : aucun contrôle, ou le dernier est plus vieux que StaleAfter ;
//   - en échec (down) : le dernier contrôle a échoué, un seul suffit (la panne confirmée est l'incident, après N) ;
//   - lent (degraded) : les N derniers contrôles ont réussi au-delà d'un seuil ;
//   - en ligne sinon.
func TestComputeStatus(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	limit := 500.0
	m := Monitor{Enabled: true, IntervalSeconds: 60, TimeoutSeconds: 10, FailureThreshold: 3, MaxTotalMs: &limit}
	chk := func(ago time.Duration, ok bool, total float64) Check {
		return Check{CheckedAt: now.Add(-ago), Success: ok, TotalMs: total}
	}
	fast, slow := 120.0, 900.0
	cases := []struct {
		name   string
		m      Monitor
		recent []Check
		want   string
	}{
		{"désactivée", Monitor{Enabled: false}, []Check{chk(time.Minute, false, 0)}, StatusPaused},
		{"aucun contrôle", m, nil, StatusNoData},
		{"dernier contrôle trop vieux", m, []Check{chk(m.StaleAfter()+time.Second, true, fast)}, StatusNoData},
		{"un seul échec suffit", m, []Check{chk(time.Minute, false, 0), chk(2*time.Minute, true, fast), chk(3*time.Minute, true, fast)}, StatusDown},
		{"lent N fois de suite", m, []Check{chk(time.Minute, true, slow), chk(2*time.Minute, true, slow), chk(3*time.Minute, true, slow)}, StatusDegraded},
		{"lent moins de N fois", m, []Check{chk(time.Minute, true, slow), chk(2*time.Minute, true, slow), chk(3*time.Minute, true, fast)}, StatusUp},
		{"moins de N contrôles", m, []Check{chk(time.Minute, true, slow), chk(2*time.Minute, true, slow)}, StatusUp},
		{"un échec parmi les N ne fait pas une lenteur", m, []Check{chk(time.Minute, true, slow), chk(2*time.Minute, false, 0), chk(3*time.Minute, true, slow)}, StatusUp},
		{"en ligne", m, []Check{chk(time.Minute, true, fast)}, StatusUp},
	}
	for _, c := range cases {
		if got := ComputeStatus(c.m, c.recent, now); got != c.want {
			t.Errorf("%s : %s, attendu %s", c.name, got, c.want)
		}
	}
}
