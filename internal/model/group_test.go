package model

import (
	"slices"
	"testing"
)

// Sous-groupes : un sous-groupe compte comme un membre de son parent, avec son propre état et ses propres règles. Ici
// « Europe » (ET sur ses domaines) contient « France » (OU) : France tombe dès qu'un domaine tombe, Europe seulement quand
// tous ses membres (le domaine de-1 et le groupe France) sont tombés.
func TestEvaluateGroupsTree(t *testing.T) {
	or := GroupAlerts{Down: true, DownDomain: RuleAny, DownGroup: RuleAny, SlowDomain: RuleAny, SlowGroup: RuleAny}
	and := GroupAlerts{Down: true, DownDomain: RuleAny, DownGroup: RuleAll, SlowDomain: RuleAny, SlowGroup: RuleAll}
	groups := []TreeGroup{
		{ID: 1, Name: "Europe", Alerts: and, DomainIDs: []ID{10}},
		{ID: 2, ParentID: 1, Name: "France", Alerts: or, DomainIDs: []ID{20, 21}},
	}
	up := DomainTally{Known: 1}
	down := DomainTally{Known: 1, Down: 1, Slow: 1}
	tallies := map[ID]DomainTally{10: up, 20: down, 21: up}
	v := EvaluateGroups(groups, tallies, true)
	if v[2].Kind != "down" || v[1].Kind != "" || v[1].Counted != 2 {
		t.Fatalf("France en panne, Europe pas encore : %+v", v)
	}
	tallies[10] = down
	v = EvaluateGroups(groups, tallies, true)
	if v[1].Kind != "down" || len(v[1].Names) != 2 {
		t.Fatalf("Europe en panne avec ses deux membres : %+v", v[1])
	}
	// Les cases d'alerte coupées d'un sous-groupe ne l'empêchent pas de compter pour son parent.
	groups[1].Alerts.Down = false
	v = EvaluateGroups(groups, tallies, true)
	if v[2].Kind != "" || v[1].Kind != "down" {
		t.Fatalf("sous-groupe sans alerte : %+v", v)
	}
}

// AllDomainIDs réunit les domaines d'un groupe et de ses descendants, sans doublon ; un parent hors de la liste est oublié.
func TestFillGroupTree(t *testing.T) {
	p1, p2, gone := ID(1), ID(2), ID(99)
	gs := []Group{
		{ID: 1, DomainIDs: []ID{10}},
		{ID: 2, ParentID: &p1, DomainIDs: []ID{20, 10}},
		{ID: 3, ParentID: &p2, DomainIDs: []ID{30}},
		{ID: 4, ParentID: &gone, DomainIDs: []ID{40}},
	}
	FillGroupTree(gs)
	want := map[ID][]ID{1: {10, 20, 30}, 2: {20, 10, 30}, 3: {30}, 4: {40}}
	for _, g := range gs {
		if !slices.Equal(g.AllDomainIDs, want[g.ID]) {
			t.Errorf("groupe %d : %v, attendu %v", g.ID, g.AllDomainIDs, want[g.ID])
		}
	}
	if gs[3].ParentID != nil {
		t.Error("un parent invisible est oublié")
	}
}
