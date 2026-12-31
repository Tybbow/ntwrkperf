package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"monitoring/internal/model"
)

// Changement de périmètre (voir model/scope.go). Les durées d'une période ou d'une tranche ne portent que sur les mesures comparables
// au périmètre en vigueur à sa fin ; les autres restent enregistrées, comptent dans la disponibilité et sont dites écartées.
//
//   - mesures brutes : chacune a son périmètre (colonnes scope, redirects, phases) ;
//   - cumuls : la ligne réunit toutes les mesures de sa tranche. Si elles sont de plusieurs classes, parts garde en plus les durées de
//     chaque classe : le tri reste possible une fois les mesures brutes purgées, dans un sens comme dans l'autre.
//
// Une URL qui n'a jamais changé de périmètre se lit comme avant : aucun filtre.

// scopeLog : les périmètres d'une URL au fil du temps.
type scopeLog struct {
	current model.Scope // celui de ses réglages
	origin  model.Scope // celui d'avant son premier changement ; ScopeUnknown : jamais changé
	changes []scopeStep // les changements qu'une mesure a suivis, du plus ancien au plus récent
}

type scopeStep struct {
	at    time.Time // la première mesure avec ce périmètre
	scope model.Scope
}

// scopeLogs lit les périmètres de ces URL (ou de celles de ces domaines ; nil : toutes) jusqu'à `to`.
func (s *Store) scopeLogs(ctx context.Context, by GroupBy, ids []model.ID, to time.Time) (map[model.ID]scopeLog, error) {
	out := map[model.ID]scopeLog{}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, `+scopeSQL+`, COALESCE(m.scope_origin, 0), x.scope, x.applied_at
		FROM monitors m LEFT JOIN monitor_scopes x ON x.monitor_id = m.id AND x.applied_at < $2
		WHERE $1::bigint[] IS NULL OR `+monitorKey(by)+` = ANY($1) ORDER BY m.id, x.applied_at`, ids, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id    model.ID
			l     scopeLog
			scope sql.NullInt16
			at    sql.NullTime
		)
		if err := rows.Scan(&id, &l.current, &l.origin, &scope, &at); err != nil {
			return nil, err
		}
		if seen, ok := out[id]; ok {
			l = seen
		}
		if scope.Valid {
			l.changes = append(l.changes, scopeStep{at.Time, model.Scope(scope.Int16)})
		}
		out[id] = l
	}
	return out, rows.Err()
}

// before : le périmètre en vigueur juste avant t. Un réglage changé qu'aucune mesure n'a encore suivi n'y compte pas.
func (l scopeLog) before(t time.Time) model.Scope {
	if l.origin == model.ScopeUnknown {
		return l.current
	}
	in := l.origin
	for _, c := range l.changes {
		if c.at.Before(t) {
			in = c.scope
		}
	}
	return in
}

// within : les changements de [from, to[.
func (l scopeLog) within(from, to time.Time) []model.ScopeChange {
	var out []model.ScopeChange
	in := l.origin
	for _, c := range l.changes {
		if !c.at.Before(from) && c.at.Before(to) {
			out = append(out, model.ScopeChange{At: c.at.UTC(), From: in.String(), To: c.scope.String()})
		}
		in = c.scope
	}
	return out
}

// scopeSpans : par URL et par intervalle de temps, les classes de mesures à garder. Une URL absente garde toutes ses mesures.
type scopeSpans struct {
	ids    []model.ID
	lo, hi []time.Time
	keep   []int32
}

var farFuture = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// onePeriod : toute la période est une seule tranche.
func onePeriod(time.Time) time.Time { return time.Time{} }

// spansOf découpe le temps des URL qui ont changé de périmètre. bin rend le début de la tranche d'un instant : le périmètre en vigueur
// à la fin d'une tranche vaut pour toute la tranche.
func spansOf(logs map[model.ID]scopeLog, bin func(time.Time) time.Time) scopeSpans {
	var out scopeSpans
	for id, l := range logs {
		if l.origin == model.ScopeUnknown {
			continue
		}
		add := func(lo, hi time.Time, in model.Scope) {
			if lo.Before(hi) {
				out.ids, out.lo, out.hi = append(out.ids, id), append(out.lo, lo), append(out.hi, hi)
				out.keep = append(out.keep, int32(in.Comparable(l.origin)))
			}
		}
		start, in := time.Time{}, l.origin
		for _, c := range l.changes {
			t := bin(c.at)
			add(start, t, in)
			start, in = t, c.scope
		}
		add(start, farFuture, in)
	}
	return out
}

func (s scopeSpans) none() bool { return len(s.ids) == 0 }

// join : la jointure qui donne à chaque ligne d'une lecture les classes à garder (k.keep ; NULL : toutes). id et at sont l'URL et
// l'instant de la ligne ; args reçoit les paramètres.
func (s scopeSpans) join(id, at string, args *[]any) string {
	if s.none() {
		return ""
	}
	n := len(*args)
	*args = append(*args, s.ids, s.lo, s.hi, s.keep)
	return fmt.Sprintf(` LEFT JOIN unnest($%d::bigint[], $%d::timestamptz[], $%d::timestamptz[], $%d::int[]) AS k(id, lo, hi, keep)
			ON k.id = %s AND %s >= k.lo AND %s < k.hi`, n+1, n+2, n+3, n+4, id, at, at)
}

// kept : cette mesure brute compte dans les durées. fits : toutes les mesures de ce cumul (r) y comptent.
func (s scopeSpans) kept(alias string) string {
	if s.none() {
		return "true"
	}
	return `(k.keep IS NULL OR (` + classSQL(alias) + `) & k.keep <> 0)`
}

func (s scopeSpans) fits() string {
	if s.none() {
		return "true"
	}
	return fmt.Sprintf(`(k.keep IS NULL OR COALESCE(r.classes, %d) & ~k.keep = 0)`, model.ClassUnknown)
}

// unscopedRollup : au moins une des mesures de ce cumul (r) n'a pas enregistré son périmètre.
var unscopedRollup = fmt.Sprintf(`COALESCE(r.classes, %[1]d) & %[1]d <> 0`, model.ClassUnknown)

// partsSQL : de quoi choisir dans les parts des cumuls d'un groupe de lignes qui ne conviennent pas en entier (voir keptParts). end : la
// fin de la tranche d'une ligne.
func (s scopeSpans) partsSQL(end string) string {
	if s.none() {
		return "NULL::jsonb"
	}
	return `jsonb_agg(jsonb_build_object('keep', k.keep, 'from', r.t, 'to', ` + end + `, 'parts', r.parts))
			FILTER (WHERE NOT ` + s.fits() + ` AND r.parts IS NOT NULL)`
}

// onePartsSQL : partsSQL pour une seule ligne, sans regroupement.
func (s scopeSpans) onePartsSQL() string {
	if s.none() {
		return "NULL::jsonb"
	}
	return `CASE WHEN r.parts IS NOT NULL THEN jsonb_build_array(jsonb_build_object('keep', k.keep, 'from', r.t, 'to', r.t, 'parts', r.parts)) END`
}

// scopePart : les durées des mesures d'une classe dans la tranche d'un cumul, pour les deux populations : All, les requêtes mesurées
// (colonnes avg_*, p95…), et OK, les réussies (colonnes ok_*).
type scopePart struct {
	Class model.ScopeClass  `json:"class"`
	All   *model.MaintCurve `json:"all"`
	OK    *okPart           `json:"ok"`
}

// okPart : une MaintCurve, dont les moyennes par phase portent sur toutes les requêtes, avec le nombre de celles où chaque phase a eu
// lieu, et les redirections suivies.
type okPart struct {
	model.MaintCurve
	Runs       [7]int  `json:"runs"` // les six phases, puis les connexions à un proxy
	Redirected int     `json:"redirected"`
	RedirectMs float64 `json:"redirect_ms"` // sommes, pas moyennes
	PathMs     float64 `json:"path_ms"`
}

// keptPart : une part à garder, et la tranche de son cumul.
type keptPart struct {
	scopePart
	from, to time.Time
}

// keptParts choisit dans ce que partsSQL a rendu les parts des classes à garder.
func keptParts(raw []byte) ([]keptPart, error) {
	if raw == nil {
		return nil, nil
	}
	var rows []struct {
		Keep  model.ScopeClass `json:"keep"`
		From  time.Time        `json:"from"`
		To    time.Time        `json:"to"`
		Parts []scopePart      `json:"parts"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	var out []keptPart
	for _, r := range rows {
		for _, p := range r.Parts {
			if p.Class&r.Keep != 0 {
				out = append(out, keptPart{p, r.From, r.To})
			}
		}
	}
	return out, nil
}

// saveScope note le changement de périmètre d'une URL, dans la transaction de ses réglages. Un changement qu'aucune mesure n'a suivi est
// remplacé par le nouveau, ou effacé s'il revient à celui de la dernière mesure.
func saveScope(ctx context.Context, tx *sql.Tx, id model.ID, scope model.Scope) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_scopes WHERE monitor_id = $1 AND applied_at IS NULL`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO monitor_scopes (monitor_id, saved_at, scope)
		SELECT id, clock_timestamp(), $2 FROM monitors WHERE id = $1 AND $2 <> COALESCE(
			(SELECT scope FROM monitor_scopes WHERE monitor_id = $1 ORDER BY applied_at DESC LIMIT 1), scope_origin)`, id, scope)
	return err
}

// phaseSum : une phase sur plusieurs mesures. n : celles où elle a eu lieu.
type phaseSum struct {
	ms float64
	n  int
}

// latencies : ce que les mesures retenues d'une période disent de leurs durées. Des parties s'ajoutent (add) : le minimum, le maximum et
// les moyennes restent exacts, le p95 et la moyenne tronquée deviennent la moyenne pondérée de ceux des parties.
type latencies struct {
	n                              int
	phases                         [6]phaseSum // dans l'ordre de model.TimedPhases
	px                             phaseSum    // la connexion des requêtes passées par un proxy
	pxUnknown                      bool        // un cumul ancien ne la connaît pas
	total, p95, trim, lo, hi, size *float64
	redirected                     int
	redirectMs, pathMs             float64 // sommes sur les mesures redirigées
	unscoped                       int     // mesures dont le périmètre n'a pas été enregistré
	from, to                       time.Time
}

func (l *latencies) add(o latencies) {
	l.pxUnknown = l.pxUnknown || o.pxUnknown
	if o.n == 0 {
		return
	}
	l.total, l.size = weighted(l.total, l.n, o.total, o.n), weighted(l.size, l.n, o.size, o.n)
	l.p95, l.trim = weighted(l.p95, l.n, o.p95, o.n), weighted(l.trim, l.n, o.trim, o.n)
	l.lo, l.hi = lower(l.lo, o.lo), higher(l.hi, o.hi)
	for i, p := range o.phases {
		l.phases[i].ms, l.phases[i].n = l.phases[i].ms+p.ms, l.phases[i].n+p.n
	}
	l.px.ms, l.px.n = l.px.ms+o.px.ms, l.px.n+o.px.n
	l.redirected, l.redirectMs, l.pathMs = l.redirected+o.redirected, l.redirectMs+o.redirectMs, l.pathMs+o.pathMs
	l.unscoped += o.unscoped
	if l.n == 0 || o.from.Before(l.from) {
		l.from = o.from
	}
	if l.n == 0 || o.to.After(l.to) {
		l.to = o.to
	}
	l.n += o.n
}

// fill écrit les durées dans les statistiques d'une URL. La moyenne d'une phase porte sur les mesures où elle a eu lieu.
func (l latencies) fill(st *model.Stats) {
	mean := func(sum float64, n int) *float64 {
		if n == 0 {
			return nil
		}
		v := sum / float64(n)
		return &v
	}
	st.LatencyChecks, st.UnscopedChecks, st.RedirectedChecks = l.n, l.unscoped, l.redirected
	st.AvgTotalMs, st.P95TotalMs, st.TrimMeanMs, st.AvgSizeBytes = l.total, l.p95, l.trim, l.size
	st.MinTotalMs, st.MaxTotalMs = l.lo, l.hi
	for i, avg := range []**float64{&st.AvgDNSMs, &st.AvgConnectMs, &st.AvgProxyMs, &st.AvgTLSMs, &st.AvgTTFBMs, &st.AvgDownload} {
		p := l.phases[i]
		if *avg = mean(p.ms, p.n); p.n > 0 && p.n < l.n {
			if st.PhaseChecks == nil {
				st.PhaseChecks = map[string]int{}
			}
			st.PhaseChecks[model.TimedPhases[i].String()] = p.n
		}
	}
	if !l.pxUnknown {
		st.PxConnect, st.PxChecks = mean(l.px.ms, l.n), l.px.n
	}
	st.AvgRedirectMs, st.AvgPathMs = mean(l.redirectMs, l.redirected), mean(l.pathMs, l.redirected)
	st.AvgFinalMs = mean(l.pathMs-l.redirectMs, l.redirected)
	if l.n > 0 {
		from, to := l.from.UTC(), l.to.UTC()
		st.LatencyFrom, st.LatencyTo = &from, &to
	}
}

// latencies : les requêtes réussies d'une part de cumul.
func (p keptPart) latencies() latencies {
	c := p.OK
	if c == nil || c.N == 0 {
		return latencies{}
	}
	l := latencies{n: c.N, total: c.AvgTotalMs, p95: c.P95TotalMs, trim: c.TrimMeanMs, lo: c.MinTotalMs, hi: c.MaxTotalMs, size: c.AvgSize,
		redirected: c.Redirected, redirectMs: c.RedirectMs, pathMs: c.PathMs, from: p.from, to: p.to}
	for i, avg := range []*float64{c.AvgDNSMs, c.AvgConnect, c.AvgProxyMs, c.AvgTLSMs, c.AvgTTFBMs, c.AvgDownload} {
		if avg != nil {
			l.phases[i] = phaseSum{*avg * float64(c.N), c.Runs[i]}
		}
	}
	if c.PxConnect != nil {
		l.px = phaseSum{*c.PxConnect * float64(c.N), c.Runs[6]}
	}
	if p.Class == model.ClassUnknown {
		l.unscoped = c.N
	}
	return l
}

// onlyRan vide les phases qui n'ont eu lieu dans aucune mesure : leur moyenne serait un 0 que personne n'a mesuré.
func onlyRan(ran model.PhaseSet, dns, connect, proxy, tls, ttfb, download **float64) {
	for i, avg := range []**float64{dns, connect, proxy, tls, ttfb, download} {
		if ran&model.PhaseBit(model.TimedPhases[i]) == 0 {
			*avg = nil
		}
	}
}
