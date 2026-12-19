package model

import (
	"slices"
	"testing"
)

func dep(a, b ID, required bool) GroupDependency {
	return GroupDependency{GroupID: a, DependsOn: b, Required: required}
}

// Recette du lot B : Boutique (3) → API (2) → Authentification (1), Paiement (4) sans relation. Authentification en
// échec : l'API est touchée directement, la Boutique indirectement, le Paiement pas du tout, et aucun état ne change.
func TestDependencyImpacts(t *testing.T) {
	edges := []GroupDependency{dep(2, 1, true), dep(3, 2, true)}
	status := map[ID]string{1: StatusDown, 2: StatusUp, 3: StatusDegraded, 4: StatusUp}
	got := DependencyImpacts(edges, status)
	if len(got) != 2 {
		t.Fatalf("deux impacts attendus : %+v", got)
	}
	if got[0].Group != 2 || got[0].Target != 1 || !slices.Equal(got[0].Path, []ID{2, 1}) || got[0].TargetStatus != StatusDown || !got[0].Required {
		t.Fatalf("impact direct : %+v", got[0])
	}
	if got[1].Group != 3 || !slices.Equal(got[1].Path, []ID{3, 2, 1}) {
		t.Fatalf("impact indirect : %+v", got[1])
	}
	if status[2] != StatusUp || status[3] != StatusDegraded {
		t.Fatal("les états mesurés ne changent pas")
	}
	// Rétablissement : plus aucun impact.
	status[1] = StatusUp
	if got := DependencyImpacts(edges, status); len(got) != 0 {
		t.Fatalf("après rétablissement : %+v", got)
	}
}

// Dépendances multiples et diamant : A (1) dépend de B (2) et C (3), qui dépendent tous deux de D (4), en échec. D ne
// compte qu'une fois pour A ; une dépendance facultative le dit (Required faux) ; un état inconnu est signalé.
func TestDependencyImpactsDiamond(t *testing.T) {
	edges := []GroupDependency{dep(1, 2, false), dep(1, 3, true), dep(2, 4, true), dep(3, 4, true), dep(1, 5, false)}
	status := map[ID]string{1: StatusUp, 2: StatusUp, 3: StatusUp, 4: StatusDown, 5: StatusNoData}
	var forA []DependencyImpact
	for _, i := range DependencyImpacts(edges, status) {
		if i.Group == 1 {
			forA = append(forA, i)
		}
	}
	if len(forA) != 2 {
		t.Fatalf("D une seule fois, et E : %+v", forA)
	}
	if forA[0].Target != 5 || forA[0].Required || forA[0].TargetStatus != StatusNoData {
		t.Fatalf("dépendance facultative à l'état inconnu : %+v", forA[0])
	}
	if forA[1].Target != 4 || !forA[1].Required || !slices.Equal(forA[1].Path, []ID{1, 3, 4}) {
		t.Fatalf("diamant : le chemin indispensable est préféré : %+v", forA[1])
	}
}

// Une boucle héritée (écrite à la main dans la base) ne fait pas tourner le calcul, et le chemin d'une boucle se lit.
func TestDependencyCycle(t *testing.T) {
	edges := []GroupDependency{dep(1, 2, true), dep(2, 3, true), dep(3, 1, true)}
	status := map[ID]string{1: StatusDown, 2: StatusUp, 3: StatusUp}
	got := DependencyImpacts(edges, status)
	if len(got) != 2 {
		t.Fatalf("2 et 3 atteignent 1 : %+v", got)
	}
	if p := DependencyPath(edges, 3, 2); !slices.Equal(p, []ID{3, 1, 2}) {
		t.Fatalf("chemin 3 → 1 → 2 : %v", p)
	}
	if p := DependencyPath(edges[:2], 2, 1); p != nil {
		t.Fatalf("aucun chemin : %v", p)
	}
	// Un groupe inconnu du lecteur (hors périmètre) n'est pas suivi.
	if got := DependencyImpacts(edges, map[ID]string{2: StatusUp, 3: StatusUp}); len(got) != 0 {
		t.Fatalf("groupe absent : %+v", got)
	}
}
