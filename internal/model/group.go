package model

import (
	"fmt"
	"slices"
	"strings"
)

// DomainTally : l'état des URL d'un domaine, pour juger un groupe. Seules comptent les URL dont l'état est connu.
type DomainTally struct {
	Name  string
	ID    ID   // le domaine, ou le sous-groupe (Group) : rempli par EvaluateGroups, pour dire quels membres sont touchés
	Group bool // un sous-groupe compté comme membre
	Known int  // URL dont l'état est connu
	Down  int  // URL en panne
	Slow  int  // URL lentes ou pires (une URL en panne compte aussi ici)
}

// RuleHit applique une règle ET / OU : hit constats vrais sur total. Sans constat vrai, elle ne l'est jamais.
func RuleHit(rule string, hit, total int) bool {
	if total == 0 || hit == 0 {
		return false
	}
	if rule == RuleAll {
		return hit == total
	}
	return true
}

// Evaluate dit ce que vaut le groupe d'après l'état de ses domaines : "down", "slow" ou "" (rien à signaler), avec les
// domaines touchés et le nombre de domaines comptés (ceux dont au moins une URL a un état connu). La panne l'emporte sur la
// lenteur. Les alertes coupées du groupe (Down, Slow) comptent seulement si respectFlags est vrai : le checker les respecte,
// l'affichage montre l'état du groupe même quand ses alertes sont coupées.
func (a GroupAlerts) Evaluate(domains []DomainTally, respectFlags bool) (kind string, names []string, counted int) {
	down, slow, counted := a.Hits(domains)
	switch {
	case (a.Down || !respectFlags) && RuleHit(a.DownGroup, len(down), counted):
		return "down", tallyNames(down), counted
	case (a.Slow || !respectFlags) && RuleHit(a.SlowGroup, len(slow), counted):
		return "slow", tallyNames(slow), counted
	}
	return "", nil, counted
}

// Hits applique la règle de domaine du groupe à chacun de ses membres : ceux qui sont en panne, ceux qui sont lents (une
// panne compte aussi comme une lenteur), et le nombre de membres comptés (ceux dont l'état est connu). La règle de groupe
// (Evaluate) décide ensuite si ces membres suffisent.
func (a GroupAlerts) Hits(domains []DomainTally) (down, slow []DomainTally, counted int) {
	for _, d := range domains {
		if d.Known == 0 {
			continue
		}
		counted++
		if RuleHit(a.DownDomain, d.Down, d.Known) {
			down = append(down, d)
		}
		if RuleHit(a.SlowDomain, d.Slow, d.Known) {
			slow = append(slow, d)
		}
	}
	return down, slow, counted
}

func tallyNames(list []DomainTally) []string {
	out := make([]string, len(list))
	for i, d := range list {
		out[i] = d.Name
	}
	return out
}

// DescribeDomains : « 2 domaines sur 5 : a.com, b.com » (cinq noms au plus).
func DescribeDomains(names []string, total int) string {
	shown := names
	if len(shown) > 5 {
		shown = append(slices.Clone(names[:5]), "…")
	}
	word := "domaine"
	if len(names) > 1 {
		word = "domaines"
	}
	return fmt.Sprintf("%d %s sur %d : %s", len(names), word, total, strings.Join(shown, ", "))
}

// MaxGroupDepth : un groupe, ses sous-groupes et les leurs, pas plus.
const MaxGroupDepth = 3

// FillGroupTree complète les groupes lus : AllDomainIDs (les domaines du groupe et de ses descendants, sans doublon, dans
// l'ordre de lecture), et ParentID retiré quand le parent n'est pas dans la liste (hors du périmètre d'un compte) : le groupe
// devient alors un premier niveau pour ce lecteur.
func FillGroupTree(groups []Group) {
	pos := make(map[ID]int, len(groups))
	for i, g := range groups {
		pos[g.ID] = i
	}
	children := map[ID][]int{}
	for i := range groups {
		if p := groups[i].ParentID; p != nil {
			if _, ok := pos[*p]; !ok {
				groups[i].ParentID = nil
				continue
			}
			children[*p] = append(children[*p], i)
		}
	}
	var collect func(i int, seen map[ID]bool, out *[]ID, depth int)
	collect = func(i int, seen map[ID]bool, out *[]ID, depth int) {
		for _, d := range groups[i].DomainIDs {
			if !seen[d] {
				seen[d] = true
				*out = append(*out, d)
			}
		}
		if depth > MaxGroupDepth+2 { // garde-fou contre une boucle écrite à la main dans la base
			return
		}
		for _, c := range children[groups[i].ID] {
			collect(c, seen, out, depth+1)
		}
	}
	for i := range groups {
		all := []ID{}
		collect(i, map[ID]bool{}, &all, 0)
		groups[i].AllDomainIDs = all
	}
}

// TreeGroup : un groupe tel que l'évaluation le voit.
type TreeGroup struct {
	ID        ID
	ParentID  ID // 0 : premier niveau
	Name      string
	Alerts    GroupAlerts
	DomainIDs []ID // ses domaines à lui
}

// GroupVerdict : ce que vaut un groupe : Kind ("down", "slow" ou ""), les membres touchés (domaines et sous-groupes) et le
// nombre de membres comptés (ceux dont l'état est connu). Members, Down et Slow expliquent le verdict : tous ses membres
// (ses domaines à lui et ses sous-groupes), puis ceux que la règle de domaine juge en panne ou lents, que la règle de groupe
// ait suffi ou non (voir GroupAlerts.Hits).
type GroupVerdict struct {
	Kind       string
	Names      []string
	Counted    int
	Members    int
	Down, Slow []MemberRef
}

// MemberRef : un membre d'un groupe, domaine ou sous-groupe.
type MemberRef struct {
	ID    ID   `json:"id"`
	Group bool `json:"group,omitempty"`
}

func memberRefs(list []DomainTally) []MemberRef {
	out := make([]MemberRef, len(list))
	for i, d := range list {
		out[i] = MemberRef{ID: d.ID, Group: d.Group}
	}
	return out
}

// EvaluateGroups évalue chaque groupe d'après ses domaines (tallies, par identifiant) et ses sous-groupes : un sous-groupe
// compte comme un membre, touché par une panne ou une lenteur selon son propre état. L'état qui remonte d'un sous-groupe ne
// dépend jamais de ses cases d'alerte ; respectFlags ne s'applique qu'au verdict du groupe lui-même (voir Evaluate).
func EvaluateGroups(groups []TreeGroup, tallies map[ID]DomainTally, respectFlags bool) map[ID]GroupVerdict {
	children := map[ID][]int{}
	for i, g := range groups {
		if g.ParentID != 0 {
			children[g.ParentID] = append(children[g.ParentID], i)
		}
	}
	state := make(map[ID]GroupVerdict, len(groups)) // sans tenir compte des cases d'alerte
	members := func(i int) []DomainTally {
		g := groups[i]
		list := make([]DomainTally, 0, len(g.DomainIDs)+len(children[g.ID]))
		for _, d := range g.DomainIDs {
			t := tallies[d]
			t.ID, t.Group = d, false
			list = append(list, t)
		}
		for _, c := range children[g.ID] {
			cs := state[groups[c].ID]
			t := DomainTally{Name: "groupe " + groups[c].Name, ID: groups[c].ID, Group: true}
			if cs.Counted > 0 {
				t.Known = 1
				switch cs.Kind {
				case "down":
					t.Down, t.Slow = 1, 1
				case "slow":
					t.Slow = 1
				}
			}
			list = append(list, t)
		}
		return list
	}
	var visit func(i, depth int)
	done := map[ID]bool{}
	visit = func(i, depth int) {
		g := groups[i]
		if done[g.ID] || depth > MaxGroupDepth+2 {
			return
		}
		done[g.ID] = true
		for _, c := range children[g.ID] {
			visit(c, depth+1)
		}
		state[g.ID] = verdictOf(g.Alerts, members(i), false)
	}
	for i := range groups {
		visit(i, 0)
	}
	if !respectFlags {
		return state
	}
	out := make(map[ID]GroupVerdict, len(groups))
	for i, g := range groups {
		out[g.ID] = verdictOf(g.Alerts, members(i), true)
	}
	return out
}

// verdictOf : le verdict d'un groupe d'après ses membres, avec ce qui l'explique.
func verdictOf(a GroupAlerts, members []DomainTally, respectFlags bool) GroupVerdict {
	kind, names, counted := a.Evaluate(members, respectFlags)
	down, slow, _ := a.Hits(members)
	return GroupVerdict{Kind: kind, Names: names, Counted: counted, Members: len(members), Down: memberRefs(down), Slow: memberRefs(slow)}
}

// VerdictOf : le verdict d'un groupe évalué seul, sans sous-groupe (l'entrée « Sans groupe » de la liste).
func VerdictOf(a GroupAlerts, domains map[ID]DomainTally, ids []ID) GroupVerdict {
	list := make([]DomainTally, 0, len(ids))
	for _, id := range ids {
		t := domains[id]
		t.ID = id
		list = append(list, t)
	}
	return verdictOf(a, list, false)
}
