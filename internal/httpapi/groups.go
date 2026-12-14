package httpapi

import (
	"net/http"
	"slices"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
)

// Groupes de domaines.

// listGroups : GET /api/groups. Libre : la liste des domaines filtre par groupe.
func (s *Server) listGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

// createGroup : POST /api/groups {name}.
func (s *Server) createGroup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	g, err := s.store.CreateGroup(r.Context(), in.Name)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

// renameGroup : PATCH /api/groups/{id} {name}. Les domaines du groupe ne changent pas.
func (s *Server) renameGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	g, err := s.store.RenameGroup(r.Context(), id, in.Name)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// deleteGroup : DELETE /api/groups/{id}. Les domaines du groupe ne sont pas touchés.
func (s *Server) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteGroup(r.Context(), id); err != nil {
		dbErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// setGroupDomains : PUT /api/groups/{id}/domains {domain_ids} : les domaines du groupe deviennent cette liste.
func (s *Server) setGroupDomains(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		DomainIDs []model.ID `json:"domain_ids"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	g, err := s.store.SetGroupDomains(r.Context(), id, in.DomainIDs)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// groupAlertsOverview : GET /api/groups/alerts : les alertes de tous les groupes avec ceux qui les reçoivent (connecteurs et
// abonnés). Données privées : réservé à l'administration.
func (s *Server) groupAlertsOverview(w http.ResponseWriter, r *http.Request) {
	out, err := s.store.GroupAlertsOverview(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putGroupAlerts : PUT /api/groups/{id}/alerts {down, slow, down_domain, down_group, slow_domain, slow_group}. Les champs
// absents gardent leur valeur.
func (s *Server) putGroupAlerts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cur, err := s.store.GetGroup(r.Context(), id)
	if err != nil {
		dbErr(w, err)
		return
	}
	in := cur.Alerts
	if !decodeBody(w, r, &in) {
		return
	}
	g, err := s.store.SetGroupAlerts(r.Context(), id, in)
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// listGroupIncidents : GET /api/groups/incidents?status=&group_id=&range=&tz=&limit= : les pannes et lenteurs de groupes entiers.
func (s *Server) listGroupIncidents(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status != "open" && status != "resolved" {
		status = ""
	}
	groupID, ok := queryID(w, r, "group_id")
	if !ok {
		return
	}
	var since, until *time.Time
	if r.URL.Query().Get("range") != "" {
		f, t := period(r)
		since, until = &f, &t
	}
	list, err := s.store.ListGroupIncidents(r.Context(), status, groupID, since, until, queryInt(r, "limit", 100, 1000))
	if err != nil {
		dbErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// ungroupedName : l'entrée qui réunit les domaines qui ne sont dans aucun groupe.
const ungroupedName = "Sans groupe"

// withUngrouped ajoute aux groupes l'entrée « Sans groupe » (identifiant 0), quand il y a des groupes et des domaines qui
// n'en font partie d'aucun : sans elle, ces domaines disparaîtraient de l'affichage par groupe.
func withUngrouped(groups []model.Group, domains []model.DomainSummary) []model.Group {
	if len(groups) == 0 {
		return groups
	}
	in := map[model.ID]bool{}
	for _, g := range groups {
		for _, d := range g.DomainIDs {
			in[d] = true
		}
	}
	var rest []model.ID
	for _, d := range domains {
		if !in[d.ID] {
			rest = append(rest, d.ID)
		}
	}
	if len(rest) == 0 {
		return groups
	}
	return append(slices.Clone(groups), model.Group{Name: ungroupedName, DomainIDs: rest,
		Alerts: model.GroupAlerts{DownDomain: model.RuleAny, DownGroup: model.RuleAny, SlowDomain: model.RuleAny, SlowGroup: model.RuleAny}})
}

// groupOverview : l'état d'un groupe, tel que la liste le montre.
type groupOverview struct {
	ID              model.ID          `json:"id"`
	Ungrouped       bool              `json:"ungrouped"` // l'entrée « Sans groupe » : ses domaines ne sont dans aucun groupe
	Name            string            `json:"name"`
	DomainIDs       []model.ID        `json:"domain_ids"`
	Domains         int               `json:"domains"`
	Monitors        int               `json:"monitors"`
	Counts          model.Counts      `json:"counts"`           // URL par état
	DomainsDown     int               `json:"domains_down"`     // domaines dont une URL au moins est en panne
	DomainsDegraded int               `json:"domains_degraded"` // domaines sans panne dont une URL au moins est lente
	Status          string            `json:"status"`           // selon les règles du groupe (voir GroupAlerts)
	OpenIncident    string            `json:"open_incident"`    // "down", "slow" ou ""
	Alerts          model.GroupAlerts `json:"alerts"`
}

// groupsOverview : GET /api/groups/overview. L'état de chaque groupe suit ses règles ET / OU sur la dernière mesure de
// chaque URL, même quand ses alertes sont coupées. Les décomptes restent toujours visibles : en ET, un groupe peut être « en
// ligne » avec un domaine en panne.
func (s *Server) groupsOverview(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	summaries, byDomain, err := s.domainSummaries(r.Context(), 0)
	if err != nil {
		dbErr(w, err)
		return
	}
	groups = withUngrouped(groups, summaries)
	open, err := s.store.OpenGroupIncidents(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	names := map[model.ID]string{}
	for _, d := range summaries {
		names[d.ID] = d.Name
	}
	out := make([]groupOverview, 0, len(groups))
	for _, g := range groups {
		o := groupOverview{ID: g.ID, Ungrouped: g.ID == 0, Name: g.Name, DomainIDs: g.DomainIDs, Alerts: g.Alerts, OpenIncident: open[g.ID].Kind}
		var tallies []model.DomainTally
		for _, did := range g.DomainIDs {
			views := byDomain[did]
			if len(views) == 0 && names[did] == "" {
				continue // domaine disparu entre deux lectures
			}
			o.Domains++
			t := model.DomainTally{Name: names[did]}
			for _, v := range views {
				o.Monitors++
				o.Counts.Add(v.Status)
				switch v.Status {
				case model.StatusDown:
					t.Known, t.Down, t.Slow = t.Known+1, t.Down+1, t.Slow+1
				case model.StatusDegraded:
					t.Known, t.Slow = t.Known+1, t.Slow+1
				case model.StatusUp:
					t.Known++
				}
			}
			switch {
			case t.Down > 0:
				o.DomainsDown++
			case t.Slow > 0:
				o.DomainsDegraded++
			}
			tallies = append(tallies, t)
		}
		kind, _, counted := g.Alerts.Evaluate(tallies, false)
		switch {
		case kind == "down":
			o.Status = model.StatusDown
		case kind == "slow":
			o.Status = model.StatusDegraded
		case counted > 0:
			o.Status = model.StatusUp
		case o.Counts.Paused > 0 && o.Counts.NoData == 0:
			o.Status = model.StatusPaused
		default:
			o.Status = model.StatusNoData
		}
		out = append(out, o)
	}
	writeJSON(w, http.StatusOK, out)
}

// groupsSeries : GET /api/groups/series?range=&points= : l'historique de chaque groupe, réduit aux comptes de chaque tranche
// (requêtes, réussies, au-delà d'un seuil), somme de ses domaines. Même forme que /api/domains/series?fields=counts.
func (s *Server) groupsSeries(w http.ResponseWriter, r *http.Request) {
	from, to, points, ok := seriesParams(w, r)
	if !ok {
		return
	}
	groups, err := s.store.ListGroups(r.Context())
	if err != nil {
		dbErr(w, err)
		return
	}
	domains, err := s.store.ListDomains(r.Context(), 0)
	if err != nil {
		dbErr(w, err)
		return
	}
	groups = withUngrouped(groups, domains)
	ms, err := s.store.ListMonitors(r.Context(), 0, nil)
	if err != nil {
		dbErr(w, err)
		return
	}
	byDomain := map[model.ID][]model.Monitor{}
	for _, m := range ms {
		byDomain[m.DomainID] = append(byDomain[m.DomainID], m)
	}
	// Le pas de chaque groupe dépend de ses URL ; les domaines de tous les groupes qui ont le même pas sont lus en une fois
	// (un domaine commun à plusieurs groupes n'est compté qu'une fois en base), puis chaque groupe fait sa somme.
	floor := s.minStep(r.Context(), from)
	steps := make([]time.Duration, len(groups))
	byStep := map[time.Duration]map[model.ID]bool{}
	for i, g := range groups {
		var all []model.Monitor
		for _, d := range g.DomainIDs {
			all = append(all, byDomain[d]...)
		}
		steps[i] = chooseStep(to.Sub(from), points, max(minInterval(all), floor))
		if byStep[steps[i]] == nil {
			byStep[steps[i]] = map[model.ID]bool{}
		}
		for _, d := range g.DomainIDs {
			byStep[steps[i]][d] = true
		}
	}
	domainSeries := map[time.Duration]map[model.ID]model.Series{}
	for step, set := range byStep {
		ids := make([]model.ID, 0, len(set))
		for d := range set {
			ids = append(ids, d)
		}
		series, err := s.store.SeriesCounts(r.Context(), db.ByDomain, ids, from, to, step)
		if err != nil {
			dbErr(w, err)
			return
		}
		domainSeries[step] = map[model.ID]model.Series{}
		for _, x := range series {
			domainSeries[step][x.ID] = x
		}
	}
	out := make([]model.CountSeries, 0, len(groups))
	for i, g := range groups {
		sum := model.CountSeries{ID: g.ID, StepSeconds: int(steps[i].Seconds()), Buckets: []model.CountBucket{}}
		for _, d := range g.DomainIDs {
			for j, b := range domainSeries[steps[i]][d].Buckets {
				if j == len(sum.Buckets) {
					sum.Buckets = append(sum.Buckets, model.CountBucket{T: b.T})
				}
				sum.Buckets[j].Checks += b.Checks
				sum.Buckets[j].Successes += b.Successes
				sum.Buckets[j].Violations += b.Violations
			}
		}
		out = append(out, sum)
	}
	writeJSON(w, http.StatusOK, out)
}
