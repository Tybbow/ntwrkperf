package model

import (
	"cmp"
	"slices"
	"time"
)

// Dépendances fonctionnelles entre groupes : une couche d'affichage de la carte. « A → B » veut dire « A dépend de B » ;
// l'impact potentiel va de B vers A. Elles ne changent ni l'état d'un groupe, ni ses alertes, ni ses incidents : elles
// orientent l'investigation, elles ne prouvent pas une cause.

// GroupDependency : le groupe GroupID dépend du groupe DependsOn. Required : indispensable (true) ou facultative.
type GroupDependency struct {
	ID        ID        `json:"id"`
	GroupID   ID        `json:"group_id"`
	DependsOn ID        `json:"depends_on"`
	Label     string    `json:"label"`
	Required  bool      `json:"required"`
	CreatedAt time.Time `json:"created_at"`
}

// MaxDependencyLabel : la longueur d'un libellé de dépendance, en caractères.
const MaxDependencyLabel = 120

// DependencyPath : le chemin from → … → to en suivant les dépendances (chaque groupe dépend du suivant), le plus court ;
// nil s'il n'y en a pas. Parcours en largeur, chaque groupe visité une fois : une boucle écrite à la main dans la base ne
// le fait pas tourner sans fin.
func DependencyPath(edges []GroupDependency, from, to ID) []ID {
	if from == to {
		return []ID{from}
	}
	out := map[ID][]ID{}
	for _, e := range edges {
		out[e.GroupID] = append(out[e.GroupID], e.DependsOn)
	}
	prev := map[ID]ID{from: from}
	queue := []ID{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, next := range out[cur] {
			if _, seen := prev[next]; seen {
				continue
			}
			prev[next] = cur
			if next == to {
				path := []ID{to}
				for at := cur; at != from; at = prev[at] {
					path = append([]ID{at}, path...)
				}
				return append([]ID{from}, path...)
			}
			queue = append(queue, next)
		}
	}
	return nil
}

// DependencyImpact : un groupe touché (en panne, lent ou sans données) que Group atteint en suivant ses dépendances. Path va
// de Group à Target, tous deux compris (deux groupes : dépendance directe). Required : toutes les dépendances du chemin
// sont indispensables.
type DependencyImpact struct {
	Group        ID     `json:"group_id"`
	Target       ID     `json:"target_id"`
	TargetStatus string `json:"target_status"`
	Path         []ID   `json:"path"`
	Required     bool   `json:"required"`
}

// DependencyImpacts : pour chaque groupe, les groupes touchés qu'il atteint par ses dépendances, directes ou indirectes, un
// seul impact par groupe touché (le chemin le plus court, en préférant un chemin tout indispensable) : un diamant ne compte
// pas deux fois. status : l'état de chaque groupe (StatusDown, StatusDegraded, StatusNoData… ; un groupe absent n'est pas
// suivi). Parcours en largeur depuis chaque groupe, sans revenir sur ses pas : le coût reste proportionnel au nombre de
// groupes multiplié par le nombre de dépendances, boucles héritées comprises.
func DependencyImpacts(edges []GroupDependency, status map[ID]string) []DependencyImpact {
	out := map[ID][]GroupDependency{}
	var from []ID
	for _, e := range edges {
		if _, ok := status[e.GroupID]; !ok {
			continue
		}
		if _, ok := status[e.DependsOn]; !ok {
			continue
		}
		if len(out[e.GroupID]) == 0 {
			from = append(from, e.GroupID)
		}
		out[e.GroupID] = append(out[e.GroupID], e)
	}
	var res []DependencyImpact
	type step struct {
		path     []ID
		required bool
	}
	for _, start := range from {
		best := map[ID]step{start: {path: []ID{start}, required: true}}
		frontier := []ID{start}
		for len(frontier) > 0 {
			var next []ID
			for _, at := range frontier {
				s := best[at] // lu au moment de l'étendre : un chemin plus sûr trouvé dans la même couche l'a peut-être remplacé
				for _, e := range out[at] {
					cand := step{path: append(append([]ID{}, s.path...), e.DependsOn), required: s.required && e.Required}
					old, seen := best[e.DependsOn]
					if seen && (len(old.path) < len(cand.path) || old.required || !cand.required) {
						continue // déjà atteint par un chemin plus court, ou aussi court et au moins aussi sûr
					}
					if !seen {
						next = append(next, e.DependsOn)
					}
					best[e.DependsOn] = cand
				}
			}
			frontier = next
		}
		var mine []DependencyImpact
		for id, s := range best {
			if id == start {
				continue
			}
			if st := status[id]; st == StatusDown || st == StatusDegraded || st == StatusNoData {
				mine = append(mine, DependencyImpact{Group: start, Target: id, TargetStatus: st, Path: s.path, Required: s.required})
			}
		}
		slices.SortFunc(mine, func(a, b DependencyImpact) int { // les plus proches d'abord, dans un ordre stable
			if d := len(a.Path) - len(b.Path); d != 0 {
				return d
			}
			return cmp.Compare(a.Target, b.Target)
		})
		res = append(res, mine...)
	}
	return res
}
