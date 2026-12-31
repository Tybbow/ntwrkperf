package db

// Changement du périmètre de la mesure : ce que montrent les statistiques et les graphiques, avec les mesures brutes, avec les cumuls,
// puis une fois les mesures brutes et les cumuls d'une heure purgés. La référence se calcule ici, en Go, à partir de la liste des mesures
// écrites : elle ne reprend rien des requêtes ni des cumuls.

import (
	"context"
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"monitoring/internal/model"
)

// ---------- les règles SQL disent la même chose que celles du modèle ----------

func TestScopeSQLMatchesModel(t *testing.T) {
	s, ctx := openRetentionStore(t)
	sets := []any{nil}
	for _, r := range []model.PhaseReport{
		{Executed: [6]bool{true, true, false, true, true, true}}, {Executed: [6]bool{false, false, false, false, true, true}},
		{Executed: [6]bool{true, true, false, true, true, true}, RedirectIgnored: true},
		{Executed: [6]bool{true, true, true, true, true, true}, TTFBUnavailable: true}, {Executed: [6]bool{true}, Stop: model.PhaseDNS},
	} {
		set, ok := r.Encode()
		if !ok {
			t.Fatalf("%+v ne s'encode pas", r)
		}
		sets = append(sets, int(set))
	}
	n := 0
	for _, scope := range []any{nil, 1, 2, 3} {
		for _, redirects := range []any{nil, 0, 1, 9} {
			for _, phases := range sets {
				var c model.Check
				if scope != nil {
					c.Scope = model.Scope(scope.(int))
				}
				if redirects != nil {
					v := redirects.(int)
					c.Redirects = &v
				}
				if phases != nil {
					v := model.PhaseSet(phases.(int))
					c.PhaseSet = &v
				}
				for _, m := range []model.Monitor{
					{FollowRedirects: true, MeasureScope: "path"}, {FollowRedirects: true, MeasureScope: "final"}, {MeasureScope: "path"}, {MeasureScope: "final"},
				} {
					for _, origin := range []any{nil, 1, 2, 3} {
						m.ScopeOrigin = model.ScopeUnknown
						if origin != nil {
							m.ScopeOrigin = model.Scope(origin.(int))
						}
						var class, conf int
						var comparable, known bool
						var ran model.PhaseSet
						if err := s.DB.QueryRowContext(ctx, `SELECT `+classSQL("c.")+`, `+scopeSQL+`, `+comparableSQL+`, `+ranSQL("c.")+`, `+ttfbKnownSQL("c.")+`
							FROM (SELECT $1::smallint AS scope, $2::smallint AS redirects, $3::smallint AS phases) c,
								(SELECT $4::boolean AS follow_redirects, $5::text AS measure_scope, $6::smallint AS scope_origin) m`,
							scope, redirects, phases, m.FollowRedirects, m.MeasureScope, origin).Scan(&class, &conf, &comparable, &ran, &known); err != nil {
							t.Fatal(err)
						}
						r, recorded := c.Phases()
						for _, p := range model.TimedPhases {
							if want := !recorded || r.Ran(p); (ran&model.PhaseBit(p) != 0) != want {
								t.Errorf("phase %v de %v : SQL %v, modèle %v", p, phases, !want, want)
							}
						}
						if model.ScopeClass(class) != c.Class() || model.Scope(conf) != m.Scope() || comparable != m.Comparable(c) || known == r.TTFBUnavailable {
							t.Errorf("périmètre %v, redirections %v, phases %v, suivi %v, réglage %s, origine %v : SQL %d %d %v %v, modèle %d %d %v %v",
								scope, redirects, phases, m.FollowRedirects, m.MeasureScope, origin, class, conf, comparable, known,
								c.Class(), m.Scope(), m.Comparable(c), !r.TTFBUnavailable)
						}
						n++
					}
				}
			}
		}
	}
	if n != 4*4*6*4*4 {
		t.Errorf("%d cas comparés", n)
	}
}

// ---------- l'historique des périmètres d'une URL ----------

type scopeWorld struct {
	t      *testing.T
	s      *Store
	ctx    context.Context
	m      model.Monitor
	list   []model.Check          // tout ce qui a été écrit, dans l'ordre
	judged map[time.Time]judgment // par jour (voir rollup)
	always bool                   // l'URL redirige à chaque mesure : sa dernière requête réutilise toujours la connexion
}

// judgment : ce que le cumul d'un jour dit des seuils. Il garde les réglages de son calcul : seul un cumul d'une heure se recalcule.
type judgment struct{ checks, slow int }

func newScopeWorld(t *testing.T, name string) *scopeWorld {
	t.Helper()
	s, ctx := openRetentionStore(t)
	clean := func() {
		s.DB.Exec(`DELETE FROM domains WHERE name = $1`, name)
		s.DB.Exec(`DELETE FROM checks_hourly`)
		s.DB.Exec(`DELETE FROM checks_daily`)
		s.DB.Exec(`DELETE FROM rollup_dirty`)
	}
	clean()
	t.Cleanup(clean)
	ttfb, total := 90.0, 160.0
	w := &scopeWorld{t: t, s: s, ctx: ctx, m: model.Monitor{URL: "https://" + name + "/", Enabled: true, IntervalSeconds: 60, FollowRedirects: true,
		AlertSlow: true, MaxTTFBMs: &ttfb, MaxTotalMs: &total}}
	if err := s.CreateMonitor(ctx, &w.m); err != nil {
		t.Fatal(err)
	}
	for d := range 8 {
		if err := s.EnsurePartition(ctx, time.Now().AddDate(0, 0, -d)); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// set change les réglages de l'URL, comme le ferait le formulaire.
func (w *scopeWorld) set(scope model.Scope) {
	w.t.Helper()
	w.m.FollowRedirects = scope != model.ScopeFirst
	switch scope {
	case model.ScopeFinal:
		w.m.MeasureScope = model.MeasureFinal
	case model.ScopePath:
		w.m.MeasureScope = model.MeasurePath
	}
	if err := w.s.UpdateMonitor(w.ctx, &w.m); err != nil {
		w.t.Fatal(err)
	}
}

// history : « périmètre@heure » de chaque changement suivi d'une mesure, puis « périmètre? » de celui qui attend la sienne.
func (w *scopeWorld) history() string {
	w.t.Helper()
	rows, err := w.s.DB.QueryContext(w.ctx, `SELECT scope, applied_at FROM monitor_scopes WHERE monitor_id = $1 ORDER BY applied_at, saved_at`, w.m.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := fmt.Sprint("origine ", w.m.ScopeOrigin)
	for rows.Next() {
		var scope model.Scope
		var at *time.Time
		if err := rows.Scan(&scope, &at); err != nil {
			w.t.Fatal(err)
		}
		if at == nil {
			out += fmt.Sprint(", ", scope, "?")
		} else {
			out += fmt.Sprint(", ", scope, "@", at.UTC().Format("15:04"))
		}
	}
	return out
}

func TestScopeHistory(t *testing.T) {
	w := newScopeWorld(t, "perimetre-historique.example")
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-48 * time.Hour)
	add := func(hour int, scope model.Scope) {
		t.Helper()
		zero := 0
		c := model.Check{MonitorID: w.m.ID, CheckedAt: day.Add(time.Duration(hour) * time.Hour), Success: true, StatusCode: 200, TotalMs: 10, Scope: scope, Redirects: &zero}
		if err := w.s.InsertCheck(w.ctx, &c); err != nil {
			t.Fatal(err)
		}
	}
	want := func(step, history string) {
		t.Helper()
		m, err := w.s.GetMonitor(w.ctx, w.m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if m.ScopeOrigin != w.m.ScopeOrigin || m.Scope() != w.m.Scope() {
			t.Errorf("%s : relu %v (origine %v), attendu %v (origine %v)", step, m.Scope(), m.ScopeOrigin, w.m.Scope(), w.m.ScopeOrigin)
		}
		if got := w.history(); got != history {
			t.Errorf("%s : %s, attendu %s", step, got, history)
		}
	}
	add(1, model.ScopePath)
	want("jamais changé", "origine ")
	w.m.Name = "autre nom"
	w.set(model.ScopePath)
	want("un autre réglage changé", "origine ")

	w.set(model.ScopeFinal)
	want("requête finale, pas encore mesurée", "origine path, final?")
	add(2, model.ScopePath) // une mesure partie avant que le service de collecte relise le réglage
	want("une mesure de l'ancien périmètre ne date pas le changement", "origine path, final?")
	add(3, model.ScopeFinal)
	add(4, model.ScopeFinal)
	want("première mesure", "origine path, final@03:00")

	w.set(model.ScopeFirst)
	w.set(model.ScopePath)
	want("deux changements sans mesure : le dernier compte", "origine path, final@03:00, path?")
	w.set(model.ScopeFinal)
	want("revenu au périmètre de la dernière mesure", "origine path, final@03:00")
	w.set(model.ScopeFirst)
	add(5, model.ScopeFirst)
	w.set(model.ScopePath)
	add(6, model.ScopePath)
	want("retour au premier", "origine path, final@03:00, first_response@05:00, path@06:00")

	logs, err := w.s.scopeLogs(w.ctx, ByMonitor, []model.ID{w.m.ID}, day.Add(5*time.Hour+30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	log := logs[w.m.ID]
	for h, scope := range map[int]model.Scope{1: model.ScopePath, 3: model.ScopePath, 4: model.ScopeFinal, 5: model.ScopeFinal} {
		if got := log.before(day.Add(time.Duration(h) * time.Hour)); got != scope {
			t.Errorf("avant %d h : %v, attendu %v", h, got, scope)
		}
	}
	if got := fmt.Sprint(log.within(day.Add(3*time.Hour), day.Add(5*time.Hour))); got != fmt.Sprint([]model.ScopeChange{{At: day.Add(3 * time.Hour), From: "path", To: "final"}}) {
		t.Errorf("changements de 3 h à 5 h : %s", got)
	}
}

// ---------- la référence ----------

// refPop : des mesures prises ensemble. Les phases y sont des sommes, avec le nombre de mesures où elles ont eu lieu.
type refPop struct {
	n      int
	totals []float64
	sum    [6]float64
	ran    [6]int
	ttfb   float64 // le TTFB des seules mesures qui l'ont relevé en entier
	noTTFB int
	px     float64 // la connexion des mesures passées par un proxy
	pxRan  int     // celles dont l'état des phases a été enregistré
	size   float64
}

func (p *refPop) add(c model.Check) {
	p.n, p.size = p.n+1, p.size+float64(c.SizeBytes)
	p.totals = append(p.totals, c.TotalMs)
	r, recorded := c.Phases()
	for i, ph := range model.TimedPhases {
		p.sum[i] += c.PhaseMs(ph)
		if !recorded || r.Ran(ph) {
			p.ran[i]++
		}
	}
	if r.TTFBUnavailable {
		p.noTTFB++
	} else {
		p.ttfb += c.TTFBMs
	}
	if c.ViaProxy {
		p.px += c.ConnectMs
		if recorded && r.Ran(model.PhaseConnect) {
			p.pxRan++
		}
	}
}

func (p refPop) mean() float64 {
	sum := 0.0
	for _, v := range p.totals {
		sum += v
	}
	return sum / float64(p.n)
}

// p95, trimmed : par interpolation entre les deux rangs voisins ; sans les 5 % les plus lentes (partie entière).
func (p refPop) p95() float64 {
	v := slices.Sorted(slices.Values(p.totals))
	at := 0.95 * float64(p.n-1)
	i := int(at)
	if i+1 >= p.n {
		return v[p.n-1]
	}
	return v[i] + (at-float64(i))*(v[i+1]-v[i])
}

func (p refPop) trimmed() float64 {
	q := refPop{totals: slices.Sorted(slices.Values(p.totals))[:p.n-p.n/20]}
	q.n = len(q.totals)
	return q.mean()
}

// refTimes : ce qu'une lecture doit donner. pieces : les cumuls lus, chacun avec son propre p95 ; un seul pour des mesures brutes.
type refTimes struct {
	all    refPop
	pieces []refPop
}

func (r refTimes) weighted(f func(refPop) float64) float64 {
	sum := 0.0
	for _, p := range r.pieces {
		sum += f(p) * float64(p.n)
	}
	return sum / float64(r.all.n)
}

func okCheck(c model.Check) bool       { return c.Success && !c.Maintenance }
func measuredCheck(c model.Check) bool { return (c.Success || c.TotalMs > 0) && !c.Maintenance }

// times : les mesures de [from, to[ qui comptent, comparables au périmètre `scope`. tranche : les cumuls lus (0 : mesures brutes). Un
// cumul dont toutes les mesures comptent donne leur p95 ; sinon chaque périmètre retenu donne le sien.
func (w *scopeWorld) times(counts func(model.Check) bool, from, to time.Time, scope model.Scope, tranche time.Duration) (out refTimes, excluded int) {
	keep := func(c model.Check) bool {
		if c.Scope == model.ScopeUnknown {
			return scope == model.ScopePath // le premier réglage de ces essais
		}
		return *c.Redirects == 0 && !ignored(c) || c.Scope == scope
	}
	type key struct {
		t     time.Time
		class model.ScopeClass
	}
	whole := map[time.Time]bool{}
	for _, c := range w.list {
		if t := c.CheckedAt.Truncate(max(tranche, 1)); measuredCheck(c) {
			if all, seen := whole[t]; !seen || all {
				whole[t] = keep(c)
			}
		}
	}
	pieces := map[key]*refPop{}
	for _, c := range w.list {
		if c.CheckedAt.Before(from) || !c.CheckedAt.Before(to) || !counts(c) {
			continue
		}
		if !keep(c) {
			if okCheck(c) {
				excluded++
			}
			continue
		}
		var k key
		if tranche > 0 {
			k.t = c.CheckedAt.Truncate(tranche)
			if !whole[k.t] {
				k.class = c.Class()
			}
		}
		if pieces[k] == nil {
			pieces[k] = &refPop{}
		}
		pieces[k].add(c)
		out.all.add(c)
	}
	for _, p := range pieces {
		out.pieces = append(out.pieces, *p)
	}
	return out, excluded
}

func ignored(c model.Check) bool { r, _ := c.Phases(); return r.RedirectIgnored }

// comparableNow : la mesure dit ce que l'URL mesure aujourd'hui. Les seuils et le temps habituel ne jugent que celles-là.
func (w *scopeWorld) comparableNow(c model.Check) bool {
	kept, _ := (&scopeWorld{list: []model.Check{c}}).times(func(model.Check) bool { return true }, c.CheckedAt, c.CheckedAt.Add(1), w.m.Scope(), 0)
	return kept.all.n == 1 || w.m.ScopeOrigin == model.ScopeUnknown
}

// inForce : le périmètre de la dernière mesure d'avant t.
func (w *scopeWorld) inForce(t time.Time) model.Scope {
	in := model.ScopePath
	for _, c := range w.list {
		if c.CheckedAt.Before(t) && c.Scope != model.ScopeUnknown {
			in = c.Scope
		}
	}
	return in
}

func near(a *float64, b float64) bool {
	return a != nil && math.Abs(*a-b) <= 1e-9*math.Max(1, math.Abs(b))
}

// checkStats compare les statistiques d'une période à la référence.
func (w *scopeWorld) checkStats(label string, from, to time.Time, tranche time.Duration) {
	w.t.Helper()
	st, err := w.s.MonitorStats(w.ctx, w.m.ID, from, to)
	if err != nil {
		w.t.Fatal(err)
	}
	checks, up := 0, 0
	for _, c := range w.list {
		if !c.CheckedAt.Before(from) && c.CheckedAt.Before(to) {
			checks++
			if c.Success {
				up++
			}
		}
	}
	scope := w.inForce(to)
	want, excluded := w.times(okCheck, from, to, scope, tranche)
	fail := func(what string, got, want any) {
		w.t.Errorf("%s, de %s à %s, %s : %v, attendu %v", label, from.Format("02 15:04"), to.Format("02 15:04"), what, got, want)
	}
	if st.Checks != checks || st.Successes != up {
		fail("disponibilité", fmt.Sprint(st.Successes, "/", st.Checks), fmt.Sprint(up, "/", checks))
	}
	if st.LatencyChecks != want.all.n || st.ExcludedChecks != excluded {
		fail("mesures retenues et écartées", fmt.Sprint(st.LatencyChecks, " et ", st.ExcludedChecks), fmt.Sprint(want.all.n, " et ", excluded))
		return
	}
	unscoped, redirected, redirect, path := 0, 0, 0.0, 0.0
	var first, last time.Time
	for _, c := range w.list {
		if c.CheckedAt.Before(from) || !c.CheckedAt.Before(to) || !okCheck(c) {
			continue
		}
		if class := c.Class(); class&scope.Comparable(w.m.ScopeOrigin) == 0 {
			continue
		} else if class == model.ClassUnknown {
			unscoped++
		}
		if c.RedirectMs != nil {
			p, _, _ := c.PathTimes()
			redirected, redirect, path = redirected+1, redirect+*c.RedirectMs, path+p
		}
		if first.IsZero() {
			first = c.CheckedAt
		}
		last = c.CheckedAt
	}
	if st.UnscopedChecks != unscoped || st.RedirectedChecks != redirected {
		fail("mesures sans périmètre, redirigées", fmt.Sprint(st.UnscopedChecks, ", ", st.RedirectedChecks), fmt.Sprint(unscoped, ", ", redirected))
	}
	if want.all.n == 0 {
		if st.AvgTotalMs != nil || st.LatencyFrom != nil || st.MeasureScope != "" {
			fail("aucune durée", show(st.AvgTotalMs), "nil")
		}
		return
	}
	if redirected > 0 && (!near(st.AvgRedirectMs, redirect/float64(redirected)) || !near(st.AvgPathMs, path/float64(redirected)) ||
		!near(st.AvgFinalMs, (path-redirect)/float64(redirected))) {
		fail("redirections, parcours, dernière requête", fmt.Sprint(show(st.AvgRedirectMs), show(st.AvgPathMs), show(st.AvgFinalMs)),
			fmt.Sprint(redirect/float64(redirected), path/float64(redirected)))
	}
	if tranche > 0 {
		first, last = first.Truncate(tranche), last.Truncate(tranche).Add(tranche)
	}
	if !st.LatencyFrom.Equal(first) || !st.LatencyTo.Equal(last) {
		fail("bornes exploitées", fmt.Sprint(st.LatencyFrom, st.LatencyTo), fmt.Sprint(first, last))
	}
	name := scope.String()
	if unscoped == want.all.n {
		name = ""
	}
	if st.MeasureScope != name {
		fail("périmètre", st.MeasureScope, name)
	}
	for _, v := range []struct {
		what string
		got  *float64
		want float64
	}{
		{"moyenne", st.AvgTotalMs, want.all.mean()}, {"minimum", st.MinTotalMs, slices.Min(want.all.totals)}, {"maximum", st.MaxTotalMs, slices.Max(want.all.totals)},
		{"p95", st.P95TotalMs, want.weighted(refPop.p95)}, {"moyenne tronquée", st.TrimMeanMs, want.weighted(refPop.trimmed)},
		{"taille moyenne", st.AvgSizeBytes, want.all.size / float64(want.all.n)},
	} {
		if !near(v.got, v.want) {
			fail(v.what, show(v.got), v.want)
		}
	}
	for i, got := range []*float64{st.AvgDNSMs, st.AvgConnectMs, st.AvgProxyMs, st.AvgTLSMs, st.AvgTTFBMs, st.AvgDownload} {
		name, n, sum := model.TimedPhases[i].String(), want.all.ran[i], want.all.sum[i]
		if model.TimedPhases[i] == model.PhaseTTFB {
			n, sum = n-want.all.noTTFB, want.all.ttfb
		}
		if n == 0 && got != nil || n > 0 && !near(got, sum/float64(n)) {
			fail("phase "+name, show(got), fmt.Sprint(sum, "/", n))
		}
		if c, partial := st.PhaseChecks[name]; partial != (n > 0 && n < want.all.n) || partial && c != n {
			fail("mesures de la phase "+name, fmt.Sprint(c, partial), n)
		}
	}
	if !near(st.PxConnect, want.all.px/float64(want.all.n)) || st.PxChecks != want.all.pxRan {
		fail("connexion à un proxy", fmt.Sprint(show(st.PxConnect), " et ", st.PxChecks), fmt.Sprint(want.all.px/float64(want.all.n), " et ", want.all.pxRan))
	}
}

// judge compte les mesures de [from, to[, et celles au-delà d'un seuil avec les réglages actuels.
func (w *scopeWorld) judge(from, to time.Time) (j judgment) {
	for _, c := range w.list {
		if c.CheckedAt.Before(from) || !c.CheckedAt.Before(to) {
			continue
		}
		j.checks++
		if okCheck(c) && w.comparableNow(c) && (c.TTFBMs > *w.m.MaxTTFBMs || c.TotalMs > *w.m.MaxTotalMs) {
			j.slow++
		}
	}
	return j
}

// rollup calcule les cumuls. Celui d'un jour n'est refait que s'il lui manquait des mesures.
func (w *scopeWorld) rollup() {
	w.t.Helper()
	if err := w.s.RollupChecks(w.ctx, model.DefaultRetention()); err != nil {
		w.t.Fatal(err)
	}
	if w.judged == nil {
		w.judged = map[time.Time]judgment{}
	}
	for day := w.list[0].CheckedAt.Truncate(24 * time.Hour); !day.After(w.list[len(w.list)-1].CheckedAt); day = day.Add(24 * time.Hour) {
		if j := w.judge(day, day.Add(24*time.Hour)); j.checks > w.judged[day].checks {
			w.judged[day] = j
		}
	}
}

// checkSeries compare un graphique à la référence, tranche par tranche : chacune suit le périmètre en vigueur à sa fin.
func (w *scopeWorld) checkSeries(label string, from, to time.Time, step, tranche time.Duration) {
	w.t.Helper()
	list, err := w.s.Series(w.ctx, ByMonitor, []model.ID{w.m.ID}, from, to, step)
	if err != nil {
		w.t.Fatal(err)
	}
	total, last := 0, ""
	for _, b := range list[0].Buckets {
		end := b.T.Add(step)
		want, _ := w.times(measuredCheck, b.T, end, w.inForce(end), tranche)
		_, excluded := w.times(okCheck, b.T, end, w.inForce(end), tranche)
		fail := func(what string, got, want any) {
			w.t.Errorf("%s, tranche de %v à %s, %s : %v, attendu %v", label, step, b.T.Format("02 15:04"), what, got, want)
		}
		total += b.Checks
		slow := w.judge(b.T, end).slow
		if tranche == 24*time.Hour {
			slow = w.judged[b.T].slow
		}
		if b.Violations != slow {
			fail("mesures au-delà d'un seuil", b.Violations, slow)
		}
		if b.Excluded != excluded {
			fail("mesures écartées", b.Excluded, excluded)
		}
		if want.all.n == 0 {
			if b.AvgTotalMs != nil || b.Scope != model.ScopeUnknown {
				fail("aucune durée", show(b.AvgTotalMs)+" "+b.Scope.String(), "nil")
			}
			continue
		}
		// Le périmètre de la tranche n'est dit que si toutes ses mesures l'ont enregistré.
		scope := w.inForce(end)
		if slices.ContainsFunc(w.list, func(c model.Check) bool {
			return !c.CheckedAt.Before(b.T) && c.CheckedAt.Before(end) && measuredCheck(c) && c.Scope == model.ScopeUnknown && scope == model.ScopePath
		}) {
			scope = model.ScopeUnknown
		}
		if last = scope.String(); b.Scope != scope {
			fail("périmètre", b.Scope.String(), scope.String())
		}
		sum := 0.0
		for i, got := range []*float64{b.AvgDNSMs, b.AvgConnect, b.AvgProxyMs, b.AvgTLSMs, b.AvgTTFBMs, b.AvgDownload} {
			if n := want.all.ran[i]; n == 0 && got != nil || n > 0 && !near(got, want.all.sum[i]/float64(want.all.n)) {
				fail("phase "+model.TimedPhases[i].String(), show(got), fmt.Sprint(want.all.sum[i], "/", want.all.n, " (", n, " fois)"))
			}
			if got != nil {
				sum += *got
			}
		}
		if !near(b.PxConnect, want.all.px/float64(want.all.n)) {
			fail("connexion à un proxy", show(b.PxConnect), want.all.px/float64(want.all.n))
		}
		if !near(b.AvgTotalMs, want.all.mean()) || !near(b.AvgTotalMs, sum) {
			fail("moyenne, et somme des phases", fmt.Sprint(show(b.AvgTotalMs), " et ", sum), want.all.mean())
		}
		if !near(b.AvgSize, want.all.size/float64(want.all.n)) {
			fail("taille moyenne", show(b.AvgSize), want.all.size/float64(want.all.n))
		}
		if !near(b.MinTotalMs, slices.Min(want.all.totals)) || !near(b.MaxTotalMs, slices.Max(want.all.totals)) {
			fail("minimum et maximum", show(b.MinTotalMs)+" "+show(b.MaxTotalMs), fmt.Sprint(slices.Min(want.all.totals), slices.Max(want.all.totals)))
		}
		if !near(b.P95TotalMs, want.weighted(refPop.p95)) || !near(b.TrimMeanMs, want.weighted(refPop.trimmed)) {
			fail("p95 et moyenne tronquée", show(b.P95TotalMs)+" "+show(b.TrimMeanMs), fmt.Sprint(want.weighted(refPop.p95), want.weighted(refPop.trimmed)))
		}
	}
	if list[0].MeasureScope != last {
		w.t.Errorf("%s, tranches de %v : périmètre de la série %q, attendu %q", label, step, list[0].MeasureScope, last)
	}
	if total != len(w.list) && !from.After(w.list[0].CheckedAt) && to.After(w.list[len(w.list)-1].CheckedAt) {
		w.t.Errorf("%s, tranches de %v : %d mesures comptées sur %d", label, step, total, len(w.list))
	}
}

// ---------- les mesures ----------

// measure : une mesure faite avec ce périmètre. kind : ce que l'URL a fait ce jour-là.
func measure(i int, at time.Time, scope model.Scope, kind string) model.Check {
	c := model.Check{CheckedAt: at, Success: true, StatusCode: 200, SizeBytes: int64(1000 + i%13), Scope: scope}
	ms := func(k int) float64 { return float64((i*k)%37) + 1 }
	redirect, final := 0.0, [6]float64{0, 0, 0, 0, ms(7) * 3, ms(5)} // connexion gardée : ni DNS, ni TCP, ni TLS à la dernière étape
	hops := 0
	r := model.PhaseReport{Executed: [6]bool{true, true, false, true, true, true}}
	add := [6]float64{ms(2) / 4, ms(3) / 2, 0, ms(11) / 2, ms(13) * 4, ms(17) / 4} // la première étape
	switch kind {
	case "redirige":
		hops = 1
	case "direct":
		final, add = add, [6]float64{}
	case "échec": // 503 après la redirection : chronométré, mais pas réussi
		hops, c.Success, c.StatusCode, c.Error = 1, false, 503, "code 503 inattendu"
	case "maintenance":
		hops, c.Maintenance = 1, true
	case "TTFB indisponible": // la réponse a commencé avant la fin de l'envoi
		hops, r.TTFBUnavailable = 1, true
	}
	if i/150%3 == 1 { // un proxy réglé pendant une partie du temps
		c.ViaProxy, r.Executed[2], add[2] = true, true, ms(19)
		if kind == "direct" {
			final[2], add = add[2], [6]float64{}
		}
	}
	if scope == model.ScopeFirst && hops > 0 {
		hops, final, add, r.RedirectIgnored, c.StatusCode = 0, add, [6]float64{}, true, 301
	}
	if hops > 0 {
		for _, v := range add {
			redirect += v
		}
		c.RedirectMs = &redirect
		if scope == model.ScopeFinal {
			r.Executed = [6]bool{4: true, 5: true}
		} else {
			for i := range final {
				final[i] += add[i]
			}
		}
	}
	c.DNSMs, c.ConnectMs, c.ProxyMs, c.TLSMs, c.TTFBMs, c.DownloadMs = final[0], final[1], final[2], final[3], final[4], final[5]
	for _, v := range final {
		c.TotalMs += v
	}
	c.Redirects = &hops
	set, ok := r.Encode()
	if !ok {
		panic("phases impossibles")
	}
	c.PhaseSet = &set
	if scope == model.ScopeUnknown { // mesure antérieure : rien de tout cela n'était enregistré
		c.Redirects, c.RedirectMs, c.PhaseSet = nil, nil, nil
	}
	return c
}

// write écrit les mesures d'un intervalle, une toutes les 90 s. La première passe par InsertCheck (elle date le changement), les autres
// d'un bloc.
func (w *scopeWorld) write(from, to time.Time, scope model.Scope) {
	w.t.Helper()
	var bulk []model.Check
	for at := from; at.Before(to); at = at.Add(90 * time.Second) {
		i := len(w.list)
		kind := "redirige"
		switch {
		case i%29 == 7:
			kind = "maintenance"
		case i%23 == 5:
			kind = "échec"
		case i%31 == 9:
			kind = "TTFB indisponible"
		case i%4 == 3 && !w.always:
			kind = "direct"
		}
		c := measure(i, at, scope, kind)
		c.MonitorID = w.m.ID
		w.list = append(w.list, c)
		if at.Equal(from) {
			if err := w.s.InsertCheck(w.ctx, &c); err != nil {
				w.t.Fatal(err)
			}
		} else {
			bulk = append(bulk, c)
		}
	}
	tx, err := w.s.DB.BeginTx(w.ctx, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback()
	st, err := tx.PrepareContext(w.ctx, `INSERT INTO checks (monitor_id, checked_at, success, status_code, maintenance, dns_ms, connect_ms, proxy_ms, tls_ms,
		ttfb_ms, download_ms, total_ms, size_bytes, redirects, scope, phases, redirect_ms, via_proxy)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NULLIF($15::smallint,0),$16,$17,$18)`)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, c := range bulk {
		if _, err := st.ExecContext(w.ctx, c.MonitorID, c.CheckedAt, c.Success, c.StatusCode, c.Maintenance, c.DNSMs, c.ConnectMs, c.ProxyMs, c.TLSMs,
			c.TTFBMs, c.DownloadMs, c.TotalMs, c.SizeBytes, c.Redirects, c.Scope, c.PhaseSet, c.RedirectMs, c.ViaProxy); err != nil {
			w.t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		w.t.Fatal(err)
	}
}

// checkStorage : une tranche ordinaire ne garde rien de plus. parts n'existe que si elle mêle des classes, ok_runs que si une phase n'a eu
// lieu que dans une partie des requêtes.
func (w *scopeWorld) checkStorage() {
	w.t.Helper()
	for _, table := range []string{hourlyTable, dailyTable} {
		var rows, mixed, wrongParts, wrongRuns int
		if err := w.s.DB.QueryRowContext(w.ctx, `SELECT COUNT(*), COUNT(*) FILTER (WHERE bit_count(classes::int::bit(32)) > 1),
				COUNT(*) FILTER (WHERE (bit_count(classes::int::bit(32)) > 1) <> (parts IS NOT NULL)),
				COUNT(*) FILTER (WHERE ok_runs IS NOT NULL AND (SELECT bool_and(x IN (0, successes - maintenance)) FROM unnest(ok_runs[1:6]) x) AND ok_px_connect_ms = 0)
			FROM `+table+` WHERE monitor_id = $1`, w.m.ID).Scan(&rows, &mixed, &wrongParts, &wrongRuns); err != nil {
			w.t.Fatal(err)
		}
		if rows == 0 || mixed == 0 || wrongParts > 0 || wrongRuns > 0 {
			w.t.Errorf("%s : %d lignes, %d mêlent des classes, %d gardent des parts à tort ou en manquent, %d des comptes inutiles", table, rows, mixed, wrongParts, wrongRuns)
		}
	}
}

// Les changements demandés, avec les mesures brutes, après leur cumul, puis après chaque purge : la disponibilité ne perd aucune mesure,
// les durées ne mélangent jamais deux périmètres, et le nombre de mesures écartées est dit.
func TestScopeChangesBeforeAndAfterPurge(t *testing.T) {
	const path, final, first, old = model.ScopePath, model.ScopeFinal, model.ScopeFirst, model.ScopeUnknown
	type phase struct {
		minutes int
		scope   model.Scope
	}
	for name, plan := range map[string][]phase{
		"parcours vers finale":                  {{31*60 + 20, path}, {16*60 + 40, final}},
		"finale vers parcours":                  {{600, path}, {21*60 + 10, final}, {17 * 60, path}},
		"parcours, finale, parcours":            {{9*60 + 30, path}, {13 * 60, final}, {25*60 + 30, path}},
		"plusieurs dans une heure":              {{14*60 + 6, path}, {12, final}, {15, path}, {12, first}, {33*60 + 15, final}},
		"plusieurs dans une journée":            {{25 * 60, path}, {4*60 + 30, final}, {5 * 60, first}, {6 * 60, path}, {7*60 + 30, final}},
		"mesures antérieures, parcours, finale": {{20 * 60, old}, {10*60 + 15, path}, {17*60 + 45, final}},
		"mesures antérieures, puis finale":      {{29*60 + 45, old}, {18*60 + 15, final}},
		"jamais changé":                         {{20 * 60, old}, {28 * 60, path}},
		"toujours redirigée":                    {{20*60 + 30, path}, {27*60 + 30, final}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newScopeWorld(t, "perimetre-change.example")
			w.always = name == "toujours redirigée"
			start := time.Now().UTC().Truncate(24 * time.Hour).Add(-4 * 24 * time.Hour)
			at := start
			var exact [][2]time.Time // finies à l'instant d'un changement, ou commencées à cet instant
			for i, p := range plan {
				if i > 0 {
					w.rollup() // comme en service : les cumuls se calculent avec les réglages du moment
					exact = append(exact, [2]time.Time{start, at}, [2]time.Time{at, at.Add(90 * time.Minute)})
				}
				if p.scope != old && w.m.Scope() != p.scope {
					w.set(p.scope)
				}
				next := at.Add(time.Duration(p.minutes) * time.Minute)
				w.write(at, next, p.scope)
				at = next
			}
			end := at // deux jours entiers
			windows := [][2]time.Time{{start, end}, {start.Add(5 * time.Hour), start.Add(29 * time.Hour)}, {start.Add(24 * time.Hour), end}, {start, start.Add(24 * time.Hour)}}
			all := func(label string, tranche time.Duration, steps ...time.Duration) {
				t.Helper()
				for _, x := range windows {
					if tranche == 24*time.Hour && !x[0].Equal(x[0].Truncate(tranche)) {
						continue // un cumul d'un jour ne se découpe pas
					}
					w.checkStats(label, x[0], x[1], tranche)
				}
				for _, step := range steps {
					w.checkSeries(label, start, end, step, tranche)
				}
			}
			all("mesures brutes", 0, 15*time.Minute, time.Hour, 6*time.Hour, 24*time.Hour)
			for _, x := range exact {
				w.checkStats("mesures brutes", x[0], x[1], 0)
			}
			w.rollup()
			all("cumuls faits", 0, 15*time.Minute, time.Hour, 6*time.Hour, 24*time.Hour)
			w.checkStorage()
			if _, err := w.s.DB.ExecContext(w.ctx, `DELETE FROM checks WHERE monitor_id = $1`, w.m.ID); err != nil {
				t.Fatal(err)
			}
			all("mesures brutes purgées", time.Hour, time.Hour, 6*time.Hour, 24*time.Hour)
			if _, err := w.s.DB.ExecContext(w.ctx, `DELETE FROM checks_hourly`); err != nil {
				t.Fatal(err)
			}
			all("cumuls d'une heure purgés", 24*time.Hour, 24*time.Hour)
		})
	}
}

// Les lectures sur les dernières 24 heures (listes, domaines), le p95 d'une période et le temps habituel des alertes de lenteur suivent la
// même règle, avant et après la première mesure du nouveau périmètre.
func TestScopeChangeInRecentReadings(t *testing.T) {
	const path, final, first = model.ScopePath, model.ScopeFinal, model.ScopeFirst
	w := newScopeWorld(t, "perimetre-recent.example")
	start := time.Now().UTC().Truncate(time.Hour).Add(-22 * time.Hour)
	check := func(label string, scope model.Scope) {
		t.Helper()
		from, to := start, time.Now()
		want, _ := w.times(okCheck, from, to, scope, 0)
		stats, err := w.s.Stats24h(w.ctx, []model.ID{w.m.ID})
		if err != nil {
			t.Fatal(err)
		}
		byURL, err := w.s.PeriodP95(w.ctx, ByMonitor, []model.ID{w.m.ID}, from, to)
		if err != nil {
			t.Fatal(err)
		}
		byDomain, err := w.s.PeriodP95(w.ctx, ByDomain, []model.ID{w.m.ID}, from, to)
		if err != nil {
			t.Fatal(err)
		}
		domains, err := w.s.ListDomains(w.ctx, w.m.DomainID)
		if err != nil || len(domains) != 1 {
			t.Fatalf("%d domaines, %v", len(domains), err)
		}
		if want.all.n == 0 {
			t.Fatalf("%s : la référence est vide", label)
		}
		for what, got := range map[string]*float64{"24 h, URL": stats[w.m.ID].P95, "24 h, domaine": domains[0].P95Total24h,
			"période, URL": byURL[w.m.ID], "période, domaine": byDomain[w.m.DomainID]} {
			if !near(got, want.all.p95()) {
				t.Errorf("%s, p95 (%s) : %s, attendu %v", label, what, show(got), want.all.p95())
			}
		}
		up := 0
		for _, c := range w.list {
			if c.Success {
				up++
			}
		}
		if uptime := 100 * float64(up) / float64(len(w.list)); !near(&uptime, *stats[w.m.ID].Uptime) {
			t.Errorf("%s, disponibilité : %s, attendu %v", label, show(stats[w.m.ID].Uptime), uptime)
		}
	}
	// Le temps habituel suit le réglage de l'URL, dès qu'il est enregistré : c'est lui que jugeront les prochaines mesures.
	baseline := func(label string) {
		t.Helper()
		if err := w.s.RefreshBaselines(w.ctx); err != nil {
			t.Fatal(err)
		}
		all, err := w.s.Baselines(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		one, err := w.s.GetBaseline(w.ctx, w.m.ID)
		if err != nil {
			t.Fatal(err)
		}
		var ref refPop
		for _, c := range w.list {
			if okCheck(c) && w.comparableNow(c) {
				ref.add(c)
			}
		}
		b, found := all[w.m.ID]
		if ref.n == 0 {
			if found || one != nil {
				t.Errorf("%s : un temps habituel sans mesure comparable", label)
			}
			return
		}
		if !found || one == nil || b.Samples != ref.n || one.Samples != ref.n || !near(&b.P95Ms, ref.p95()) || !near(&one.P95Ms, ref.p95()) {
			t.Errorf("%s, temps habituel : %+v et %+v, attendu %d mesures et %v", label, b, one, ref.n, ref.p95())
		}
	}
	stale := func(label string) { // juste après un changement, avant le recalcul : l'ancien temps habituel ne vaut plus
		t.Helper()
		all, err := w.s.Baselines(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		one, err := w.s.GetBaseline(w.ctx, w.m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, found := all[w.m.ID]; found || one != nil {
			t.Errorf("%s : l'ancien temps habituel est encore donné", label)
		}
	}

	w.write(start, start.Add(6*time.Hour), path)
	check("jamais changé", path)
	baseline("jamais changé")
	w.set(final)
	check("changé, pas encore mesuré", path)
	stale("changé, pas encore mesuré")
	w.write(start.Add(6*time.Hour), start.Add(13*time.Hour), final)
	check("requête finale", final)
	stale("requête finale, avant le recalcul")
	baseline("requête finale")
	w.set(first)
	w.write(start.Add(13*time.Hour), start.Add(15*time.Hour), first)
	check("première réponse", first)
	baseline("première réponse")
	w.set(path)
	w.write(start.Add(15*time.Hour), start.Add(21*time.Hour), path)
	check("retour au parcours", path)
	baseline("retour au parcours")
}
