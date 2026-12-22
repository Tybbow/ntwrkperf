package model

import "testing"

func TestPeriodDomainRule(t *testing.T) {
	near := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || *got < want-1e-9 || *got > want+1e-9 {
			t.Errorf("%s : %v, attendu %v", name, got, want)
		}
	}
	home, other := Monitor{ID: 1, IsHome: true}, Monitor{ID: 2}

	// Page d'accueil désignée : la sienne, quelle que soit l'autre URL. La moyenne des URL reste à part.
	d := NewPeriodDomain(9, []Monitor{home, other}, map[ID]PeriodCount{1: {168, 132}, 2: {2016, 2016}})
	near("page d'accueil", d.UptimePct, 100*132.0/168)
	near("moyenne des URL", d.UptimeURLsPct, (100*132.0/168+100)/2)
	if d.UptimeSource != "home" || d.Checks != 2184 || d.Successes != 2148 {
		t.Errorf("source %s, %d/%d", d.UptimeSource, d.Successes, d.Checks)
	}

	// Sans page d'accueil : chaque URL pèse autant (50 %), le rapport global (10 %) n'est pas la disponibilité du domaine.
	d = NewPeriodDomain(9, []Monitor{{ID: 1}, other}, map[ID]PeriodCount{1: {1, 1}, 2: {9, 0}})
	near("moyenne des URL", d.UptimePct, 50)
	if d.UptimeSource != "urls" || d.Checks != 10 || d.Successes != 1 {
		t.Errorf("source %s, %d/%d", d.UptimeSource, d.Successes, d.Checks)
	}

	// Zéro contrôle : inconnu. Zéro réussite sur dix : 0 %.
	if d = NewPeriodDomain(9, []Monitor{other}, nil); d.UptimePct != nil || d.UptimeURLsPct != nil {
		t.Errorf("sans contrôle : %v", d.UptimePct)
	}
	near("dix échecs", NewPeriodDomain(9, []Monitor{other}, map[ID]PeriodCount{2: {10, 0}}).UptimePct, 0)
	// La page d'accueil n'a rien mesuré : inconnu, la moyenne des autres URL ne prend pas sa place.
	d = NewPeriodDomain(9, []Monitor{home, other}, map[ID]PeriodCount{2: {10, 10}})
	if d.UptimePct != nil || d.UptimeSource != "home" {
		t.Errorf("page d'accueil sans contrôle : %v (%s)", d.UptimePct, d.UptimeSource)
	}
	near("autres URL", d.UptimeURLsPct, 100)
}
