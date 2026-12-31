package httpapi

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/model"
	"monitoring/internal/telemetry"
)

// Tableau de bord de l'administration : une seule réponse, bornée et typée (model.Dashboard), calculée avec les règles qui
// servent ailleurs : l'état d'une URL (ComputeStatus), l'état d'un groupe (groupOverviews, règles ET / OU), la santé de la
// plateforme (telemetry.Evaluate). Rien n'est recalculé dans le navigateur, aucune mesure brute n'est lue (hors le décompte
// horaire des 24 dernières heures) et aucune donnée secrète n'en sort.

// Tailles maximales des listes : le tableau de bord montre cinq à huit lignes et peut en déplier davantage.
const (
	dashMaxIncidents   = 50
	dashMaxGroups      = 50
	dashMaxMaintenance = 30
	dashMaxWatch       = 10
	dashRecoveries     = 5
)

// adminDashboard : GET /api/admin/dashboard[?only=urls,groups]. « only » ne calcule que ces sections (nouvelle tentative d'une
// section en échec) ; une section inconnue est refusée.
func (s *Server) adminDashboard(w http.ResponseWriter, r *http.Request) {
	want := map[string]bool{}
	if only := r.URL.Query().Get("only"); only != "" {
		for _, name := range strings.Split(only, ",") {
			if !slices.Contains(model.DashSections, name) {
				writeErr(w, http.StatusBadRequest, "only : une section parmi "+strings.Join(model.DashSections, ", "))
				return
			}
			want[name] = true
		}
	}
	now := time.Now()
	// Les nombres portent sur tout le service ; seules les lignes que l'administration voit sont détaillées (voir visible).
	c := &dashCalc{s: s, ctx: db.Unfiltered(r.Context()), now: now}
	c.perimeter, c.scoped = db.PerimeterFrom(r.Context())
	d := model.Dashboard{At: now.UTC(), Unavailable: []string{}}
	steps := map[string]func(*model.Dashboard) error{
		"site": c.site, "collection": c.collection, "urls": c.urls, "groups": c.groups, "incidents": c.incidents,
		"maintenance": c.maintenance, "activity": c.activity, "ops": c.ops,
	}
	for _, name := range model.DashSections {
		if len(want) > 0 && !want[name] {
			continue
		}
		if err := steps[name](&d); err != nil {
			slog.Error("tableau de bord", "event", "dashboard.section_failed", "kind", name, "err", err)
			d.Unavailable = append(d.Unavailable, name)
		}
	}
	writeJSON(w, http.StatusOK, d)
}

// dashCalc : les lectures partagées entre sections, faites une seule fois (et seulement si une section en a besoin).
type dashCalc struct {
	s   *Server
	ctx context.Context
	now time.Time

	perimeter db.Perimeter
	scoped    bool

	counts    *dashCounts
	mons      []dashMonitor
	monsDone  bool
	monsErr   error
	health    *dashHealth
	groupsOv  []groupOverview
	groupsErr error
	groupsOK  bool
}

type dashCounts struct {
	c      db.DashCounts
	last   *time.Time
	byHour map[time.Time]int64
	checks int64
}

func (c *dashCalc) get() (db.DashCounts, error) {
	if c.counts != nil {
		return c.counts.c, nil
	}
	v, err := c.s.store.DashCounts(c.ctx)
	if err != nil {
		return v, err
	}
	c.counts = &dashCounts{c: v}
	return v, nil
}

// hours : les mesures reçues par heure sur les 24 dernières heures (heure en cours comprise), leur nombre exact sur 24 heures et
// la dernière mesure.
func (c *dashCalc) hours() (map[time.Time]int64, *time.Time, int64, error) {
	if c.counts != nil && c.counts.byHour != nil {
		return c.counts.byHour, c.counts.last, c.counts.checks, nil
	}
	if _, err := c.get(); err != nil {
		return nil, nil, 0, err
	}
	by, n24, last, err := c.s.store.ChecksByHour(c.ctx, dashStart(c.now))
	if err != nil {
		return nil, nil, 0, err
	}
	c.counts.byHour, c.counts.last, c.counts.checks = by, last, n24
	return by, last, n24, nil
}

// dashStart : le début de la première des 24 heures affichées (23 heures pleines avant l'heure en cours).
func dashStart(now time.Time) time.Time { return now.UTC().Truncate(time.Hour).Add(-23 * time.Hour) }

type dashMonitor struct {
	m          model.Monitor
	status     string
	last       *model.Check
	streak     int
	violations []string
}

// monitors : l'état de chaque URL, comme dans views (mêmes mesures récentes, même règle), sans le reste.
func (c *dashCalc) monitors() ([]dashMonitor, error) {
	if c.monsDone {
		return c.mons, c.monsErr
	}
	c.monsDone = true
	ms, err := c.s.store.ListMonitors(c.ctx, 0, nil)
	if err != nil {
		c.monsErr = err
		return nil, err
	}
	_, recent, err := c.s.recentChecks(c.ctx, ms)
	if err != nil {
		c.monsErr = err
		return nil, err
	}
	c.mons = make([]dashMonitor, len(ms))
	for i, m := range ms {
		rc := recent[m.ID]
		dm := dashMonitor{m: m, status: model.ComputeStatus(m, rc, c.now)}
		if len(rc) > 0 {
			last := rc[0]
			dm.last, dm.violations = &last, m.Violations(last)
			if last.ViaProxy && last.FailedPhase != "" { // la phase en échec, nommée comme sur la page de l'URL
				shapeCheck(dm.last, c.s.proxyDisplay(c.ctx))
			}
		}
		for _, k := range rc {
			if k.Success {
				break
			}
			dm.streak++
		}
		c.mons[i] = dm
	}
	return c.mons, nil
}

func (c *dashCalc) groupViews() ([]groupOverview, error) {
	if c.groupsOK {
		return c.groupsOv, c.groupsErr
	}
	c.groupsOK = true
	c.groupsOv, c.groupsErr = c.s.groupOverviews(c.ctx)
	return c.groupsOv, c.groupsErr
}

type dashHealth struct {
	in    telemetry.HealthInput
	comps []telemetry.Component
}

func (c *dashCalc) healthInput() *dashHealth {
	if c.health == nil {
		in := c.s.PlatformInput(c.ctx, c.now)
		c.health = &dashHealth{in: in, comps: telemetry.Evaluate(in)}
	}
	return c.health
}

// visible : l'administration voit-elle ce domaine ? Sinon son contenu n'est pas détaillé.
func (c *dashCalc) visible(domain model.ID) bool { return !c.scoped || c.perimeter.Read[domain] }

// ---------- sections ----------

func (c *dashCalc) site(d *model.Dashboard) error {
	pres, err := c.s.store.Presentation(c.ctx)
	if err != nil {
		return err
	}
	d.Site = &model.DashSite{Presentation: pres, Private: c.s.privateMode(c.ctx)}
	return nil
}

func (c *dashCalc) collection(d *model.Dashboard) error {
	cnt, err := c.get()
	if err != nil {
		return err
	}
	_, last, checks24, err := c.hours()
	if err != nil {
		return err
	}
	h := c.healthInput()
	d.Collection = CollectionOf(h.in, h.comps, last, checks24, cnt.Active, cnt.FastestInterval, c.now)
	return nil
}

func (c *dashCalc) urls(d *model.Dashboard) error {
	cnt, err := c.get()
	if err != nil {
		return err
	}
	mons, err := c.monitors()
	if err != nil {
		return err
	}
	u := &model.DashURLs{Total: len(mons), Active: cnt.Active, Paused: len(mons) - cnt.Active, Domains: cnt.Domains}
	for _, m := range mons {
		u.ByStatus.Add(m.status)
	}
	u.Maintenance = u.ByStatus.Maintenance
	d.URLs = u
	return nil
}

// detected : la dernière mesure, récente (l'URL n'est ni en pause, ni sans données), a détecté la maintenance. Une URL en
// pause ou dont la dernière mesure est trop ancienne n'est jamais comptée.
func detected(m dashMonitor) bool {
	return m.status == model.StatusMaintenance && m.last != nil && m.last.Maintenance
}

func (c *dashCalc) groups(d *model.Dashboard) error {
	ov, err := c.groupViews()
	if err != nil {
		return err
	}
	urlInc, err := c.s.store.OpenIncidentDomains(c.ctx)
	if err != nil {
		return err
	}
	byID := map[model.ID]groupOverview{}
	for _, g := range ov {
		byID[g.ID] = g
	}
	g := &model.DashGroups{Items: []model.DashGroup{}}
	for _, o := range ov {
		if o.Ungrouped {
			continue
		}
		root := o.ParentID == nil
		g.Evaluated++
		if root {
			g.Roots++
		} else {
			g.Subgroups++
		}
		if o.Status != model.StatusDown && o.Status != model.StatusDegraded {
			continue
		}
		if root {
			g.RootsHit++
		} else {
			g.SubgroupsHit++
		}
		if o.Status == model.StatusDown {
			g.Down++
		} else {
			g.Slow++
		}
		related := 0
		for _, id := range o.DomainIDs {
			related += urlInc[id]
		}
		g.Items = append(g.Items, model.DashGroup{ID: o.ID, Name: o.Name, Path: groupPath(byID, o.ID), Root: root, Status: o.Status, Alerts: o.Alerts,
			Members: o.Why.Members, Counted: o.Why.Counted, DownCount: len(o.Why.Down), SlowCount: len(o.Why.Slow), OpenIncident: o.OpenIncident, URLIncidents: related})
	}
	slices.SortStableFunc(g.Items, func(a, b model.DashGroup) int {
		return cmp.Or(cmp.Compare(model.Severity(a.Status), model.Severity(b.Status)), cmp.Compare(strings.Join(a.Path, "›"), strings.Join(b.Path, "›")), cmp.Compare(a.ID, b.ID))
	})
	g.Items = g.Items[:min(len(g.Items), dashMaxGroups)]
	g.Linked = []model.DashLinked{}
	if on, err := c.s.store.Dependencies(c.ctx); err == nil && on {
		if g.Linked, g.LinkedTotal, err = c.linked(ov, byID); err != nil {
			return err
		}
	}
	d.Groups = g
	return nil
}

// linked : les groupes qui ne sont ni en échec ni lents eux-mêmes et dont une dépendance déclarée est touchée (impact potentiel,
// calculé par model.DependencyImpacts sur les mêmes états que la liste). Un par groupe : la dépendance touchée la plus grave, puis
// la plus proche.
func (c *dashCalc) linked(ov []groupOverview, byID map[model.ID]groupOverview) ([]model.DashLinked, int, error) {
	edges, err := c.s.store.ListDependencies(c.ctx)
	if err != nil || len(edges) == 0 {
		return []model.DashLinked{}, 0, err
	}
	status := map[model.ID]string{}
	for _, o := range ov {
		if !o.Ungrouped {
			status[o.ID] = o.Status
		}
	}
	label := map[[2]model.ID]string{}
	for _, e := range edges {
		label[[2]model.ID{e.GroupID, e.DependsOn}] = e.Label
	}
	best := map[model.ID]model.DependencyImpact{}
	for _, i := range model.DependencyImpacts(edges, status) {
		if status[i.Group] == model.StatusDown || status[i.Group] == model.StatusDegraded {
			continue // déjà affecté lui-même : il est dans la liste des groupes affectés
		}
		old, ok := best[i.Group]
		if !ok || model.Severity(i.TargetStatus) < model.Severity(old.TargetStatus) ||
			(model.Severity(i.TargetStatus) == model.Severity(old.TargetStatus) && len(i.Path) < len(old.Path)) {
			best[i.Group] = i
		}
	}
	out := make([]model.DashLinked, 0, len(best))
	for id, i := range best {
		names := make([]string, len(i.Path))
		for k, p := range i.Path {
			names[k] = byID[p].Name
		}
		out = append(out, model.DashLinked{ID: id, Name: byID[id].Name, GroupPath: groupPath(byID, id), TargetID: i.Target, TargetName: byID[i.Target].Name,
			TargetStatus: i.TargetStatus, Via: names, Direct: len(i.Path) == 2, Required: i.Required, Label: label[[2]model.ID{i.Path[0], i.Path[1]}]})
	}
	slices.SortStableFunc(out, func(a, b model.DashLinked) int {
		return cmp.Or(cmp.Compare(model.Severity(a.TargetStatus), model.Severity(b.TargetStatus)), cmp.Compare(strings.Join(a.GroupPath, "›"), strings.Join(b.GroupPath, "›")), cmp.Compare(a.ID, b.ID))
	})
	total := len(out)
	return out[:min(total, dashMaxGroups)], total, nil
}

// groupPath : « Production › Europe » : le nom de chaque ancêtre, puis celui du groupe (trois niveaux au plus, boucle impossible
// par construction, bornée quand même).
func groupPath(byID map[model.ID]groupOverview, id model.ID) []string {
	var rev []string
	for cur, n := id, 0; n < 6; n++ {
		g, ok := byID[cur]
		if !ok {
			break
		}
		rev = append(rev, g.Name)
		if g.ParentID == nil {
			break
		}
		cur = *g.ParentID
	}
	slices.Reverse(rev)
	return rev
}

func (c *dashCalc) incidents(d *model.Dashboard) error {
	cnt, err := c.get()
	if err != nil {
		return err
	}
	mons, err := c.monitors()
	if err != nil {
		return err
	}
	byMonitor := make(map[model.ID]dashMonitor, len(mons))
	for _, m := range mons {
		byMonitor[m.m.ID] = m
	}
	openURL, err := c.s.store.ListIncidents(c.ctx, "open", 0, 0, nil, nil, 1000)
	if err != nil {
		return err
	}
	openGroup, err := c.s.store.ListGroupIncidents(c.ctx, "open", 0, nil, nil, 1000)
	if err != nil {
		return err
	}
	ov, err := c.groupViews()
	if err != nil {
		return err
	}
	urlInc, err := c.s.store.OpenIncidentDomains(c.ctx)
	if err != nil {
		return err
	}
	byGroup := map[model.ID]groupOverview{}
	for _, g := range ov {
		byGroup[g.ID] = g
	}
	in := &model.DashIncidents{
		OpenURLDown: cnt.OpenURLDown, OpenURLSlow: cnt.OpenURLSlow, OpenGroupDown: cnt.OpenGroupDown, OpenGroupSlow: cnt.OpenGroupSlow,
		Opened24hURL: cnt.Opened24hURL, Opened24hGroup: cnt.Opened24hGroup, Items: []model.DashIncident{}, Watch: []model.DashWatch{}, Recent: []model.DashRecovery{},
	}
	for _, i := range openURL {
		if !c.visible(i.DomainID) {
			in.HiddenOpen++
			continue
		}
		it := model.DashIncident{Kind: "url", ID: i.ID, TargetID: i.MonitorID, Name: i.MonitorName, Domain: i.Domain, DomainID: i.DomainID, State: i.Kind, StartedAt: i.StartedAt, Error: i.LastError}
		if m, ok := byMonitor[i.MonitorID]; ok && m.last != nil {
			it.StatusCode, it.Violations, it.ViaProxy = m.last.StatusCode, m.violations, m.last.ViaProxy
			at := m.last.CheckedAt
			it.LastCheckAt = &at
			if m.last.Error != "" {
				it.Error, it.FailedPhase, it.FailedStep = m.last.Error, m.last.FailedPhase, m.last.FailedStep
			}
		}
		in.Items = append(in.Items, it)
	}
	for _, i := range openGroup {
		it := model.DashIncident{Kind: "group", ID: i.ID, TargetID: i.GroupID, Name: i.GroupName, Path: groupPath(byGroup, i.GroupID), State: i.Kind, StartedAt: i.StartedAt}
		if o, ok := byGroup[i.GroupID]; ok {
			it.Counted = o.Why.Counted
			it.Hit = len(o.Why.Down)
			if i.Kind == "slow" {
				it.Hit = len(o.Why.Slow)
			}
			for _, id := range o.DomainIDs {
				it.URLIncidents += urlInc[id]
			}
		}
		in.Items = append(in.Items, it)
	}
	SortDashIncidents(in.Items)
	in.Items = in.Items[:min(len(in.Items), dashMaxIncidents)]

	// Signaux à surveiller : une URL en échec dont l'incident n'est pas ouvert. Jamais comptés avec les incidents.
	for _, m := range mons {
		if m.status != model.StatusDown {
			continue
		}
		reason := ""
		required := max(1, m.m.FailureThreshold)
		switch {
		case !m.m.AlertEnabled:
			reason = "alerts_off"
		case m.streak < required:
			reason = "pending"
		default:
			continue // l'incident est (ou va être) ouvert : il est dans la liste des incidents
		}
		in.WatchTotal++
		if !c.visible(m.m.DomainID) {
			in.WatchHidden++
			continue
		}
		if len(in.Watch) < dashMaxWatch {
			w := model.DashWatch{MonitorID: m.m.ID, Name: m.m.Name, Domain: m.m.Domain, Reason: reason, Streak: m.streak, Required: required}
			if m.last != nil {
				w.StatusCode, w.Error, w.FailedPhase, w.FailedStep = m.last.StatusCode, m.last.Error, m.last.FailedPhase, m.last.FailedStep
			}
			if since, err := c.s.store.StatusSince(c.ctx, m.m.ID, false); err == nil {
				w.Since = since
			}
			in.Watch = append(in.Watch, w)
		}
	}
	slices.SortStableFunc(in.Watch, func(a, b model.DashWatch) int {
		return cmp.Or(cmp.Compare(b.Streak, a.Streak), cmp.Compare(a.Domain, b.Domain), cmp.Compare(a.MonitorID, b.MonitorID))
	})
	all, err := c.s.store.RecentRecoveries(c.ctx, 10*dashRecoveries) // de quoi en montrer assez après le tri
	if err != nil {
		return err
	}
	rec := []model.DashRecovery{}
	for _, x := range all {
		if len(rec) < dashRecoveries && (x.Kind == "group" || c.visible(x.DomainID)) {
			rec = append(rec, x)
		}
	}
	byG := map[model.ID]groupOverview{}
	for _, g := range ov {
		byG[g.ID] = g
	}
	for i := range rec {
		if rec[i].Kind == "group" {
			rec[i].Path = groupPath(byG, rec[i].TargetID)
		}
	}
	in.Recent = rec
	d.Incidents = in
	return nil
}

// SortDashIncidents : les plus graves d'abord (panne avant lenteur), puis les plus anciens, puis un ordre stable (URL avant
// groupe, identifiant) : deux lectures successives donnent le même ordre tant que rien ne change.
func SortDashIncidents(list []model.DashIncident) {
	slices.SortStableFunc(list, func(a, b model.DashIncident) int {
		return cmp.Or(
			cmp.Compare(stateRank(a.State), stateRank(b.State)),
			a.StartedAt.Compare(b.StartedAt),
			cmp.Compare(b.Kind, a.Kind), // « url » avant « group »
			cmp.Compare(a.ID, b.ID),
		)
	})
}

func stateRank(state string) int {
	if state == "down" {
		return 0
	}
	return 1
}

func (c *dashCalc) maintenance(d *model.Dashboard) error {
	mons, err := c.monitors()
	if err != nil {
		return err
	}
	out := &model.DashMaintenance{Items: []model.DashMaintenanceURL{}}
	var list []dashMonitor
	for _, m := range mons {
		if m.status != model.StatusMaintenance {
			continue
		}
		list = append(list, m)
		if m.m.Planned != nil {
			out.Planned++
		}
		if detected(m) {
			out.Detected++
		}
	}
	seen := func(m dashMonitor) time.Time {
		if m.last == nil {
			return time.Time{}
		}
		return m.last.CheckedAt
	}
	// Les plus récemment mesurées d'abord, puis par nom : un ordre stable.
	slices.SortStableFunc(list, func(a, b dashMonitor) int {
		return cmp.Or(seen(b).Compare(seen(a)), cmp.Compare(a.m.Domain, b.m.Domain), cmp.Compare(a.m.ID, b.m.ID))
	})
	out.Total = len(list)
	list = slices.DeleteFunc(list, func(m dashMonitor) bool { return !c.visible(m.m.DomainID) })
	out.Hidden = out.Total - len(list)
	from := c.now.Add(-24 * time.Hour)
	for _, m := range list[:min(len(list), dashMaxMaintenance)] {
		it := model.DashMaintenanceURL{MonitorID: m.m.ID, Name: m.m.Name, Domain: m.m.Domain, LastSeenAt: seen(m),
			Detected: detected(m), Planned: m.m.Planned}
		if it.Detected {
			if since, before, err := c.s.store.MaintenanceSince(c.ctx, m.m.ID, from); err == nil {
				it.Since, it.SinceBefore = since, before
			}
		}
		out.Items = append(out.Items, it)
	}
	d.Maintenance = out
	return nil
}

func (c *dashCalc) activity(d *model.Dashboard) error {
	start := dashStart(c.now)
	checks, _, _, err := c.hours()
	if err != nil {
		return err
	}
	url, group, err := c.s.store.IncidentsOpenedByHour(c.ctx, start)
	if err != nil {
		return err
	}
	a := BuildHours(start, checks, url, group)
	d.Activity = a
	return nil
}

// BuildHours : les 24 heures du tableau de bord. Une heure sans aucune mesure est inconnue (Known faux) : la collecte ne
// l'a pas vue, ses compteurs d'incidents ne valent pas « zéro incident ».
func BuildHours(start time.Time, checks map[time.Time]int64, url, group map[time.Time]int) *model.DashActivity {
	a := &model.DashActivity{From: start, Hours: make([]model.DashHour, 24)}
	for i := range a.Hours {
		at := start.Add(time.Duration(i) * time.Hour)
		n := checks[at]
		a.Hours[i] = model.DashHour{At: at, Known: n > 0, Checks: n, URL: url[at], Group: group[at]}
	}
	return a
}

func (c *dashCalc) ops(d *model.Dashboard) error {
	cnt, err := c.get()
	if err != nil {
		return err
	}
	_, _, checks24, err := c.hours()
	if err != nil {
		return err
	}
	total, err := c.s.store.EstimatedChecks(c.ctx, checks24)
	if err != nil {
		return err
	}
	chans, err := c.s.store.ListChannels(c.ctx)
	if err != nil {
		return err
	}
	o := &model.DashOps{Checks24h: checks24, ChecksTotal: total, DatabaseBytes: cnt.DatabaseBytes,
		Subscribers:    model.SubscriberTotals{Total: cnt.Subscribers, Confirmed: cnt.Confirmed, Pending: cnt.Subscribers - cnt.Confirmed},
		MailConfigured: c.s.mailCfg(c.ctx).Configured(), Notifications: telemetry.StateUnknown}
	o.Channels.Total = len(chans)
	for _, ch := range chans {
		if ch.Enabled {
			o.Channels.Enabled++
			if ch.LastError != "" {
				o.Channels.Failing++
			}
		}
	}
	for _, comp := range c.healthInput().comps {
		if comp.ID == "notifications" {
			o.Notifications = comp.State
		}
	}
	d.Ops = o
	return nil
}

// ---------- la collecte ----------

// CollectionOf : l'état de la collecte et la fraîcheur des chiffres. Un nouveau calcul de l'API ne prouve pas qu'une nouvelle
// mesure est arrivée : l'état se juge sur le signal du service de collecte (seuils de la santé de la plateforme) et sur l'âge de
// la dernière mesure (la fréquence de l'URL la plus rapide, comme la page « Version et état »).
func CollectionOf(in telemetry.HealthInput, comps []telemetry.Component, lastCheck *time.Time, checks24h int64, active int, fastest *int, now time.Time) *model.DashCollection {
	out := &model.DashCollection{BeatAt: in.BeatAt, LastCheckAt: lastCheck, Checks24h: checks24h, Overall: telemetry.Worst(comps), Components: []model.DashComponent{}}
	for _, c := range comps {
		out.Components = append(out.Components, model.DashComponent{ID: c.ID, State: c.State})
	}
	var checker, collection telemetry.Component
	for _, c := range comps {
		switch c.ID {
		case "checker":
			checker = c
		case "collection":
			collection = c
		}
	}
	if in.Checker != nil {
		cw := telemetry.WindowOf(*in.Checker, in.CheckerPrev)
		out.Coverage = cw.Coverage()
	}
	allowed := time.Duration(max(3*valueOr(fastest, 300), 120)+60) * time.Second
	late := active > 0 && (lastCheck == nil || now.Sub(*lastCheck) > allowed)
	set := func(state string, fresh bool, c telemetry.Component) *model.DashCollection {
		out.State, out.Fresh, out.Reason, out.Hint, out.Params = state, fresh, c.Reason, c.Hint, c.Params
		return out
	}
	switch {
	case checker.State == telemetry.StateStopped:
		return set(model.CollectionStopped, false, checker)
	case checker.State == telemetry.StateUnknown:
		return set(model.CollectionUnknown, false, checker)
	case checker.State == telemetry.StateStale:
		return set(model.CollectionStale, false, checker)
	case active == 0:
		return set(model.CollectionIdle, true, telemetry.Component{})
	case late && lastCheck == nil && in.Checker != nil && now.Sub(in.Checker.Started) <= allowed:
		return set(model.CollectionWaiting, true, telemetry.Component{})
	case late:
		return set(model.CollectionLate, false, telemetry.Component{Reason: "late_check", Hint: "checker_logs"})
	case checker.State == telemetry.StateDegraded: // réseau du service de collecte interrompu : des mesures sont écartées
		return set(model.CollectionDegraded, false, checker)
	case collection.State == telemetry.StateDegraded:
		return set(model.CollectionDegraded, true, collection)
	}
	return set(model.CollectionOK, true, telemetry.Component{})
}

func valueOr(v *int, def int) int {
	if v == nil {
		return def
	}
	return *v
}
