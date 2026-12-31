package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"monitoring/internal/model"
)

// ErrInvalid signale une donnée refusée : erreur du client.
var ErrInvalid = errors.New("donnée invalide")

type querier interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// upsertDomain : le domaine de ce nom dans cet espace (0 : les domaines du site). Un domaine d'espace est privé à sa création.
func upsertDomain(ctx context.Context, q querier, name string, space model.ID) (model.ID, error) {
	var id model.ID
	var sp any
	if space != 0 {
		sp = int64(space)
	}
	// DO UPDATE (no-op) pour que RETURNING renvoie l'id même si le domaine existe.
	err := q.QueryRowContext(ctx, `INSERT INTO domains(name, space_id, is_public) VALUES($1, $2, $2::bigint IS NULL)
		ON CONFLICT ((COALESCE(space_id, 0)), name) DO UPDATE SET name = EXCLUDED.name RETURNING id`, name, sp).Scan(&id)
	return id, err
}

const deleteOrphanDomains = `DELETE FROM domains d WHERE NOT EXISTS (SELECT 1 FROM monitors m WHERE m.domain_id = d.id)`

// ---------- monitors ----------

func (s *Store) GetMonitor(ctx context.Context, id model.ID) (model.Monitor, error) {
	m, err := scanMonitor(s.DB.QueryRowContext(ctx, `SELECT `+monitorCols+monitorFrom+` WHERE m.id=$1`, id))
	if err != nil {
		return m, err
	}
	one := []model.Monitor{m}
	err = s.attachPlanned(ctx, one)
	return one[0], err
}

// ListMonitors liste les monitors (domainID 0 = tous, enabled nil = tous).
func (s *Store) ListMonitors(ctx context.Context, domainID model.ID, enabled *bool) ([]model.Monitor, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+monitorCols+monitorFrom+`
		WHERE ($1::bigint = 0 OR m.domain_id = $1) AND ($2::boolean IS NULL OR m.enabled = $2)
		ORDER BY d.name, m.id`, domainID, enabled)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Monitor{}
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.Read[m.DomainID] {
			continue
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.attachPlanned(ctx, out)
}

// UpdateMonitor remplace tous les champs modifiables d'un monitor. m.UpdatedAt est la date de modification lue avec le
// monitor : si elle a changé depuis (une autre écriture est passée entre-temps), rien n'est écrit et l'erreur est
// ErrMonitorChanged. Une URL déjà surveillée renvoie une *DuplicateError.
func (s *Store) UpdateMonitor(ctx context.Context, m *model.Monitor) error {
	domain, err := DomainOf(m.URL)
	if err != nil {
		return err
	}
	if m.MeasureScope == "" {
		m.MeasureScope = model.MeasurePath
	}
	headers := []byte("{}")
	if m.Headers != nil {
		headers, _ = json.Marshal(m.Headers)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	former := m.DomainID
	if m.DomainID, err = upsertDomain(ctx, tx, domain, m.SpaceID); err != nil {
		return err
	}
	m.Domain = domain
	if err := rejectDuplicateTx(ctx, tx, m); err != nil {
		return err
	}
	if m.DomainID != former {
		if err := leaveCertAlerts(ctx, tx, m.ID); err != nil {
			return err
		}
	}
	// Une autre adresse, une autre IP ou d'autres redirections : les certificats relevés jusqu'ici ne sont plus les siens.
	if _, err := tx.ExecContext(ctx, `DELETE FROM monitor_certs c USING monitors o WHERE c.monitor_id = $1 AND o.id = $1
		AND (o.url, o.target_ip, o.follow_redirects) IS DISTINCT FROM ($2, $3, $4)`, m.ID, m.URL, m.TargetIP, m.FollowRedirects); err != nil {
		return err
	}
	// Dans SET, m.… est l'ancienne valeur : scope_origin retient le périmètre d'avant son premier changement.
	err = tx.QueryRowContext(ctx, `UPDATE monitors m SET
		domain_id=$2, name=$3, url=$4, method=$5, headers=$6, body=$7, interval_seconds=$8,
		timeout_seconds=$9, expected_status=$10, expected_body=$11, max_body_bytes=$12,
		follow_redirects=$13, enabled=$14, alert_enabled=$15, failure_threshold=$16,
		max_dns_ms=$17, max_connect_ms=$18, max_tls_ms=$19, max_ttfb_ms=$20,
		max_download_ms=$21, max_total_ms=$22, is_home=$23,
		body_type=$24, browser_headers=$25, target_ip=$26, ip_version=$27, insecure_tls=$28, credential_id=$29,
		body_not_contains=$30, body_regex=$31, json_checks=$32, expected_headers=$33, trace_all=$34, alert_slow=$35, maintenance_word=$36,
		measure_scope=$38, scope_origin=COALESCE(m.scope_origin, NULLIF(`+scopeSQL+`, $39::int)),
		updated_at=clock_timestamp()
		WHERE id=$1 AND updated_at=$37 RETURNING updated_at, COALESCE(scope_origin, 0)`,
		m.ID, m.DomainID, m.Name, m.URL, m.Method, headers, m.Body, m.IntervalSeconds,
		m.TimeoutSeconds, m.ExpectedStatus, m.ExpectedBody, m.MaxBodyBytes,
		m.FollowRedirects, m.Enabled, m.AlertEnabled, m.FailureThreshold,
		m.MaxDNSMs, m.MaxConnectMs, m.MaxTLSMs, m.MaxTTFBMs, m.MaxDownloadMs, m.MaxTotalMs, m.IsHome,
		m.BodyType, m.BrowserHeaders, m.TargetIP, m.IPVersion, m.InsecureTLS, m.CredentialID,
		m.BodyNotContains, m.BodyRegex, m.JSONChecks, m.ExpectedHeaders, m.TraceAll,
		m.AlertSlow, m.MaintenanceWord, m.UpdatedAt, m.MeasureScope, m.Scope()).Scan(&m.UpdatedAt, &m.ScopeOrigin)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMonitorChanged // modifié entre-temps, ou supprimé
	}
	if err != nil {
		return err
	}
	if m.ScopeOrigin != model.ScopeUnknown {
		if err := saveScope(ctx, tx, m.ID, m.Scope()); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, deleteOrphanDomains); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteMonitor(ctx context.Context, id model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Les pages gardées n'ont plus de clé étrangère vers les mesures (table partitionnée) : on les retire ici.
	if _, err := tx.ExecContext(ctx, `DELETE FROM check_traces WHERE check_id IN (SELECT id FROM checks WHERE monitor_id = $1)`, id); err != nil {
		return err
	}
	if err := leaveCertAlerts(ctx, tx, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM monitors WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if _, err := tx.ExecContext(ctx, deleteOrphanDomains); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteDomain supprime un domaine, toutes ses URL et leurs mesures, d'un bloc : jamais à moitié. sql.ErrNoRows s'il n'existe pas.
func (s *Store) DeleteDomain(ctx context.Context, id model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM check_traces WHERE check_id IN
		(SELECT c.id FROM checks c JOIN monitors m ON m.id = c.monitor_id WHERE m.domain_id = $1)`, id); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM domains WHERE id = $1`, id) // les URL et leurs mesures suivent (ON DELETE CASCADE)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

// ---------- checks ----------

// checkCols : les colonnes d'une mesure, dans l'ordre de scanCheck. La table s'appelle c.
const checkCols = `c.id, c.monitor_id, c.checked_at, c.success, c.status_code, c.error, c.dns_ms, c.connect_ms,
	c.tls_ms, c.ttfb_ms, c.download_ms, c.total_ms, c.size_bytes, c.tls_expiry, c.ip, c.dns_server, c.maintenance, c.proxy_ms, c.via_proxy,
	COALESCE(c.planned_id, 0), c.redirects, COALESCE(c.scope, 0), c.phases, c.redirect_ms`

func scanCheck(sc interface{ Scan(...any) error }) (model.Check, error) {
	var c model.Check
	err := sc.Scan(&c.ID, &c.MonitorID, &c.CheckedAt, &c.Success, &c.StatusCode, safeError{&c.Error}, &c.DNSMs,
		&c.ConnectMs, &c.TLSMs, &c.TTFBMs, &c.DownloadMs, &c.TotalMs, &c.SizeBytes, &c.TLSExpiry, &c.IP, &c.DNSServer, &c.Maintenance, &c.ProxyMs, &c.ViaProxy, &c.PlannedID,
		&c.Redirects, &c.Scope, &c.PhaseSet, &c.RedirectMs)
	c.Describe()
	return c, err
}

// ListChecks : from inclusif, to et before exclusifs, du plus récent au plus ancien. Pagination : before et beforeID sont
// la date et l'identifiant du dernier reçu ; la page suivante reprend juste après lui, même si d'autres mesures ont la
// même date (sans beforeID, before est une simple borne exclusive).
//
// Les bornes absentes ne figurent pas dans la requête. Écrites en « ($2 IS NULL OR checked_at >= $2) », elles empêchent
// PostgreSQL d'écarter les partitions hors période une fois le plan mis en cache : il parcourt alors tous les jours.
func (s *Store) ListChecks(ctx context.Context, monitorID model.ID, from, to, before *time.Time, beforeID model.ID, limit int) ([]model.Check, error) {
	q := `SELECT ` + checkCols + ` FROM checks c WHERE monitor_id=$1`
	args := []any{monitorID}
	for _, b := range []struct {
		t  *time.Time
		op string
	}{{from, ">="}, {to, "<"}} {
		if b.t != nil {
			args = append(args, *b.t)
			q += fmt.Sprintf(" AND checked_at %s $%d", b.op, len(args))
		}
	}
	switch {
	case before != nil && beforeID != 0:
		args = append(args, *before, beforeID)
		q += fmt.Sprintf(" AND checked_at <= $%d AND (checked_at < $%d OR id < $%d)", len(args)-1, len(args)-1, len(args))
	case before != nil:
		args = append(args, *before)
		q += fmt.Sprintf(" AND checked_at < $%d", len(args))
	}
	args = append(args, limit)
	rows, err := s.DB.QueryContext(ctx, q+fmt.Sprintf(" ORDER BY checked_at DESC, id DESC LIMIT $%d", len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Check{}
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MonitorStats agrège les checks de [from, to[. La partie de la période qui n'a plus de mesures brutes se lit dans les
// cumuls (voir rollupStats) : la disponibilité, le minimum et le maximum restent exacts, les moyennes sont pondérées,
// le p95 et la moyenne tronquée approchés, et il n'y a plus de médiane ni de p99.
//
// Les durées ne portent que sur les mesures comparables au périmètre en vigueur à la fin de la période (voir scopes.go).
func (s *Store) MonitorStats(ctx context.Context, monitorID model.ID, from, to time.Time) (model.Stats, error) {
	st := model.Stats{Since: from, Until: to}
	plan, err := s.planTiers(ctx, ByMonitor, []model.ID{monitorID}, from, to, true, true)
	if err != nil {
		return st, err
	}
	logs, err := s.scopeLogs(ctx, ByMonitor, []model.ID{monitorID}, to)
	if err != nil {
		return st, err
	}
	scopes := logs[monitorID]
	scope := scopes.before(to)
	keep := scope.Comparable(scopes.origin)
	st.Coverage, st.ScopeChanges = plan.coverage(from, to), scopes.within(from, to)
	l, times, err := s.rawStats(ctx, &st, monitorID, plan.raw, to, keep)
	if err != nil {
		return st, err
	}
	if plan.raw.After(from) {
		rolled, err := s.rollupStats(ctx, &st, monitorID, from, plan, keep)
		if err != nil {
			return st, err
		}
		l.add(rolled)
	}
	if !st.Estimated { // une médiane ne se retrouve pas depuis des cumuls
		st.P50TotalMs, st.P99TotalMs = percentileCont(times, 0.5), percentileCont(times, 0.99)
	}
	if st.Checks > 0 {
		u := 100 * float64(st.Successes) / float64(st.Checks)
		st.UptimePct = &u
	}
	l.fill(&st)
	if l.n > l.unscoped {
		st.MeasureScope = scope.String()
	}
	st.FillShares()
	return st, nil
}

// rawStats lit les mesures brutes de [from, to[ : leurs comptes vont dans st, leurs durées sont rendues, avec celles des requêtes
// retenues, triées. Une ligne par classe et par état des phases (il y en a peu) : le choix des classes et des phases se fait ici,
// avec les règles du modèle.
//
// La médiane, les p95 et p99 et la moyenne tronquée (sans floor(5 %) des plus lentes) se calculent ici sur les durées, que
// la base envoie sans les trier : une seule lecture des mesures, sans tri en base.
func (s *Store) rawStats(ctx context.Context, st *model.Stats, monitorID model.ID, from, to time.Time, keep model.ScopeClass) (latencies, []float64, error) {
	var l latencies
	var times []float64
	var total, size float64
	ok := ` FILTER (WHERE ` + okSQL("") + `)`
	rows, err := s.DB.QueryContext(ctx, `SELECT `+classSQL("")+`, phases,
		COUNT(*), COUNT(*) FILTER (WHERE `+availableSQL("")+`), COUNT(*) FILTER (WHERE `+maintenanceSQL+`), COUNT(*)`+ok+`,
		SUM(dns_ms)`+ok+`, SUM(connect_ms)`+ok+`, SUM(proxy_ms)`+ok+`, SUM(tls_ms)`+ok+`, SUM(ttfb_ms)`+ok+`, SUM(download_ms)`+ok+`,
		SUM(total_ms)`+ok+`, MIN(total_ms)`+ok+`, MAX(total_ms)`+ok+`, SUM(size_bytes)`+ok+`,
		SUM(CASE WHEN via_proxy THEN connect_ms ELSE 0 END)`+ok+`, COUNT(*) FILTER (WHERE via_proxy AND `+okSQL("")+`),
		SUM(redirect_ms)`+ok+`, MIN(checked_at)`+ok+`, MAX(checked_at)`+ok+`, array_agg(total_ms)`+ok+`
		FROM checks WHERE monitor_id=$1 AND checked_at >= $2 AND checked_at < $3 GROUP BY 1, 2`, monitorID, from, to)
	if err != nil {
		return l, nil, err
	}
	defer rows.Close()
	types := pgtype.NewMap()
	for rows.Next() {
		var (
			class                            model.ScopeClass
			phases                           *model.PhaseSet
			checks, available, maint, n      int
			viaProxy                         int
			ms                               [6]sql.NullFloat64
			sum, lo, hi, bytes, px, redirect sql.NullFloat64
			first, last                      sql.NullTime
			part                             []float64
		)
		if err := rows.Scan(&class, &phases, &checks, &available, &maint, &n, &ms[0], &ms[1], &ms[2], &ms[3], &ms[4], &ms[5],
			&sum, &lo, &hi, &bytes, &px, &viaProxy, &redirect, &first, &last, types.SQLScanner(&part)); err != nil {
			return l, nil, err
		}
		st.Checks, st.Successes, st.Maintenance = st.Checks+checks, st.Successes+available, st.Maintenance+maint
		if n == 0 {
			continue
		}
		if class&keep == 0 {
			st.ExcludedChecks += n
			continue
		}
		p := latencies{n: n, lo: &lo.Float64, hi: &hi.Float64, px: phaseSum{ms: px.Float64}, from: first.Time, to: last.Time}
		states, known := model.Check{PhaseSet: phases}.Phases()
		for i, ph := range model.TimedPhases {
			if !known || states.Ran(ph) && states.State(ph) != model.StateUnavailable {
				p.phases[i] = phaseSum{ms[i].Float64, n}
			}
		}
		if known && states.Ran(model.PhaseConnect) {
			p.px.n = viaProxy
		}
		switch class {
		case model.ClassUnknown:
			p.unscoped = n
		case model.ClassPath:
			p.redirected, p.redirectMs, p.pathMs = n, redirect.Float64, sum.Float64
		case model.ClassFinal:
			p.redirected, p.redirectMs, p.pathMs = n, redirect.Float64, sum.Float64+redirect.Float64
		}
		l.add(p)
		total, size, times = total+sum.Float64, size+bytes.Float64, append(times, part...)
	}
	if err := rows.Err(); err != nil || l.n == 0 {
		return l, nil, err
	}
	slices.Sort(times)
	mean, bytes := total/float64(l.n), size/float64(l.n)
	l.total, l.size, l.p95, l.trim = &mean, &bytes, percentileCont(times, 0.95), trimmedMean(times)
	return l, times, nil
}

// okCol : la valeur d'une colonne de cumul pour les requêtes réussies (ok_*). Un cumul d'avant la version 2 (v = 1) ne l'a
// pas : sa valeur sur toutes les requêtes mesurées sert d'approximation. okWeight : le nombre de requêtes qu'elle représente.
func okCol(col string) string {
	return `CASE WHEN r.v >= 2 THEN r.ok_` + col + ` ELSE r.` + col + ` END`
}

// Depuis la version 4, un cumul écarte la maintenance de ses durées : la page de maintenance répond vite (souvent 200), elle
// ne dit rien de la vitesse du site. Un cumul plus ancien (v = 2 ou 3) la garde, tant que ses mesures brutes sont purgées.
const okWeight = `CASE WHEN r.v >= 4 THEN r.successes - r.maintenance WHEN r.v >= 2 THEN r.successes ELSE r.measured END`

// rollupStats lit les cumuls de [from, plan.raw[ : leurs comptes s'ajoutent à st, leurs durées sont rendues. Comme pour les mesures
// brutes, elles ne portent que sur les requêtes réussies (colonnes ok_* des cumuls) des classes à garder : la ligne entière si elles y
// sont toutes, ses parts sinon.
func (s *Store) rollupStats(ctx context.Context, st *model.Stats, monitorID model.ID, from time.Time, plan tierPlan, keep model.ScopeClass) (latencies, error) {
	const cols = `v, checks, successes, measured, avg_dns_ms, avg_connect_ms, avg_proxy_ms, avg_tls_ms, avg_ttfb_ms, avg_download_ms,
		avg_total_ms, p95_total_ms, trim_mean_ms, min_total_ms, max_total_ms, avg_size_bytes, ok_avg_dns_ms, ok_avg_connect_ms,
		ok_avg_proxy_ms, ok_avg_tls_ms, ok_avg_ttfb_ms, ok_avg_download_ms, ok_avg_total_ms, ok_p95_total_ms, ok_trim_mean_ms,
		ok_min_total_ms, ok_max_total_ms, ok_avg_size_bytes, maintenance, ok_px_connect_ms, planned, planned_fail, planned_maint,
		classes, ran, ok_runs, ok_redirected, ok_redirect_ms, ok_path_ms, parts`
	unknown := fmt.Sprint(int(model.ClassUnknown))
	fits := `COALESCE(r.classes, ` + unknown + `) & ~$5::int = 0`
	sum := func(expr string) string { return `COALESCE(SUM(` + expr + `) FILTER (WHERE ` + fits + `), 0)` }
	avg := func(col string) string {
		return `SUM(` + okCol(col) + ` * ` + okWeight + `) FILTER (WHERE ` + fits + `) / NULLIF(SUM(` + okWeight + `) FILTER (WHERE ` + fits + ` AND ` + okCol(col) + ` IS NOT NULL), 0)`
	}
	// Combien de requêtes réussies ont eu cette phase : toutes ou aucune selon ran, sauf si ok_runs dit combien.
	runs := func(i int) string {
		return fmt.Sprintf(`COALESCE(r.ok_runs[%d], CASE WHEN COALESCE(r.ran, %d) & %d <> 0 THEN `+okWeight+` ELSE 0 END)`,
			i+1, allPhases, model.PhaseBit(model.TimedPhases[i]))
	}
	q := `SELECT COALESCE(SUM(checks), 0), COALESCE(SUM(successes + COALESCE(planned_fail, 0)), 0),
			COALESCE(SUM(maintenance + COALESCE(planned, 0) - COALESCE(planned_maint, 0)), 0), COALESCE(bool_or(maintenance IS NULL), false),
			COALESCE(SUM(` + okWeight + `), 0), ` + sum(okWeight) + `, COALESCE(bool_or(v < 3), false), ` + sum(`ok_px_connect_ms * `+okWeight) + `,
			` + sum(`COALESCE(r.ok_runs[7], CASE WHEN `+onlyProxySQL("r.")+` THEN `+okWeight+` ELSE 0 END)`) + `,
			` + avg("avg_total_ms") + `, ` + avg("p95_total_ms") + `, ` + avg("trim_mean_ms") + `, ` + avg("avg_size_bytes") + `,
			MIN(` + okCol("min_total_ms") + `) FILTER (WHERE ` + fits + `), MAX(` + okCol("max_total_ms") + `) FILTER (WHERE ` + fits + `),
			` + sum(`r.ok_redirected`) + `, ` + sum(`r.ok_redirect_ms * r.ok_redirected`) + `, ` + sum(`r.ok_path_ms * r.ok_redirected`) + `,
			` + sum(`CASE WHEN COALESCE(r.classes, `+unknown+`) = `+unknown+` THEN `+okWeight+` WHEN r.classes & `+unknown+` <> 0 THEN
				(SELECT SUM((p->'ok'->>'n')::int) FROM jsonb_array_elements(r.parts) p WHERE (p->>'class')::int = `+unknown+`) ELSE 0 END`) + `,
			MIN(r.t) FILTER (WHERE ` + fits + ` AND ` + okWeight + ` > 0), MAX(r.t + r.unit) FILTER (WHERE ` + fits + ` AND ` + okWeight + ` > 0),
			jsonb_agg(jsonb_build_object('keep', $5::int, 'from', r.t, 'to', r.t + r.unit, 'parts', r.parts)) FILTER (WHERE NOT ` + fits + ` AND r.parts IS NOT NULL)`
	for i, col := range []string{"avg_dns_ms", "avg_connect_ms", "avg_proxy_ms", "avg_tls_ms", "avg_ttfb_ms", "avg_download_ms"} {
		q += `, ` + sum(okCol(col)+` * `+okWeight) + `, ` + sum(`CASE WHEN `+okCol(col)+` IS NULL THEN 0 ELSE `+runs(i)+` END`)
	}
	var (
		l                            latencies
		checks, successes, maint, ok int
		maintUnknown                 bool
		first, last                  sql.NullTime
		parts                        []byte
	)
	dst := []any{&checks, &successes, &maint, &maintUnknown, &ok, &l.n, &l.pxUnknown, &l.px.ms, &l.px.n, &l.total, &l.p95, &l.trim, &l.size,
		&l.lo, &l.hi, &l.redirected, &l.redirectMs, &l.pathMs, &l.unscoped, &first, &last, &parts}
	for i := range l.phases {
		dst = append(dst, &l.phases[i].ms, &l.phases[i].n)
	}
	err := s.DB.QueryRowContext(ctx, q+` FROM (SELECT t, interval '1 day' AS unit, `+cols+` FROM checks_daily WHERE monitor_id = $1 AND t >= $2 AND t < $3
			UNION ALL SELECT t, interval '1 hour', `+cols+` FROM checks_hourly WHERE monitor_id = $1 AND t >= $3 AND t < $4) r`,
		monitorID, from, plan.hourly, plan.raw, int(keep)).Scan(dst...)
	if err != nil || checks == 0 {
		return latencies{}, err
	}
	l.from, l.to = first.Time, last.Time
	kept, err := keptParts(parts)
	if err != nil {
		return l, err
	}
	for _, p := range kept {
		l.add(p.latencies())
	}
	st.Estimated = true
	st.Checks, st.Successes, st.Maintenance = st.Checks+checks, st.Successes+successes, st.Maintenance+maint
	st.MaintenanceUnknown = maintUnknown
	st.ExcludedChecks += ok - l.n
	return l, nil
}

// ---------- domains ----------

// uptimeCTE calcule la disponibilité 24 h de chaque URL (mu), puis de chaque domaine (dm) :
// home = moyenne des URL dont le chemin est « / » (la page d'accueil), urls = moyenne de toutes les URL.
// Chaque URL pèse autant, quelle que soit sa fréquence.
var uptimeCTE = `WITH mu AS (
		SELECT m.domain_id, m.is_home AS home,
			100.0 * COUNT(*) FILTER (WHERE ` + availableSQL("ch.") + `) / COUNT(*) AS uptime
		FROM checks ch JOIN monitors m ON m.id = ch.monitor_id
		WHERE ch.checked_at > now() - interval '24 hours'
		GROUP BY m.id),
	dm AS (
		SELECT domain_id, AVG(uptime) FILTER (WHERE home) AS home, AVG(uptime) AS urls
		FROM mu GROUP BY domain_id)`

// hasHomeSQL : une page du domaine est marquée comme page d'accueil.
const hasHomeSQL = `EXISTS (SELECT 1 FROM monitors mh WHERE mh.domain_id = d.id AND mh.is_home)`

// ListDomains retourne les domaines avec leurs agrégats SQL (id 0 = tous).
// Disponibilité du site = celle de sa page d'accueil ; sans page d'accueil surveillée, moyenne des URL.
// Les états (Status, Counts, TLSExpiry) sont complétés par l'API à partir des monitors.
func (s *Store) ListDomains(ctx context.Context, id model.ID) ([]model.DomainSummary, error) {
	var ids []model.ID // nil : tous
	if id != 0 {
		ids = []model.ID{id}
	}
	logs, err := s.scopeLogs(ctx, ByDomain, ids, time.Now())
	if err != nil {
		return nil, err
	}
	scopes, args := spansOf(logs, onePeriod), []any{id}
	scopeJoin := scopes.join("ch.monitor_id", "ch.checked_at", &args)
	rows, err := s.DB.QueryContext(ctx, uptimeCTE+`
		SELECT d.id, d.name, d.created_at,
		(SELECT COUNT(*) FROM monitors m WHERE m.domain_id = d.id),
		(SELECT COUNT(*) FROM incidents i JOIN monitors mi ON mi.id = i.monitor_id
			WHERE mi.domain_id = d.id AND i.resolved_at IS NULL),
		CASE WHEN `+hasHomeSQL+` THEN dm.home ELSE dm.urls END,
		CASE WHEN `+hasHomeSQL+` THEN 'home' ELSE 'urls' END,
		dm.urls, c.p95,
		CASE WHEN ic.data IS NULL THEN 0 ELSE extract(epoch FROM ic.updated_at)::bigint END,
		d.expires_at, COALESCE(d.space_id, 0), d.is_public
		FROM domains d
		LEFT JOIN dm ON dm.domain_id = d.id
		LEFT JOIN domain_icons ic ON ic.domain_id = d.id
		LEFT JOIN LATERAL (
			SELECT percentile_cont(0.95) WITHIN GROUP (ORDER BY ch.total_ms) FILTER (WHERE `+okSQL("ch.")+` AND `+scopes.kept("ch.")+`) AS p95
			FROM checks ch JOIN monitors mc ON mc.id = ch.monitor_id`+scopeJoin+`
			WHERE mc.domain_id = d.id AND ch.checked_at > now() - interval '24 hours') c ON true
		WHERE ($1::bigint = 0 OR d.id = $1)
		ORDER BY d.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.DomainSummary{}
	for rows.Next() {
		var d model.DomainSummary
		if err := rows.Scan(&d.ID, &d.Name, &d.CreatedAt, &d.Monitors, &d.OpenIncidents,
			&d.Uptime24h, &d.UptimeSource, &d.UptimeURLs24h, &d.P95Total24h, &d.IconV, &d.DomainExpiry, &d.SpaceID, &d.Public); err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.Read[d.ID] {
			continue // hors du périmètre du compte
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// DomainName : un domaine, sans rien de calculé.
type DomainName struct {
	ID   model.ID
	Name string
}

// DomainNames : les domaines (id 0 = tous) du périmètre du contexte, par nom, comme ListDomains mais sans ses calculs sur
// 24 h : de quoi savoir quels domaines lire, ou si un domaine existe et se voit.
func (s *Store) DomainNames(ctx context.Context, id model.ID) ([]DomainName, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name FROM domains WHERE ($1::bigint = 0 OR id = $1) ORDER BY name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DomainName{}
	for rows.Next() {
		var d DomainName
		if err := rows.Scan(&d.ID, &d.Name); err != nil {
			return nil, err
		}
		if p, ok := perimeterOf(ctx); ok && !p.Read[d.ID] {
			continue // hors du périmètre du compte
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDomain(ctx context.Context, id model.ID) (model.DomainSummary, error) {
	ds, err := s.ListDomains(ctx, id)
	if err != nil {
		return model.DomainSummary{}, err
	}
	if len(ds) == 0 {
		return model.DomainSummary{}, sql.ErrNoRows
	}
	return ds[0], nil
}

// ---------- incidents ----------

// ListIncidents : status "open", "resolved" ou "" (tous) ; 0 = pas de filtre.
// since et until (facultatifs) : incidents actifs pendant [since, until[, c'est-à-dire commencés avant until
// et encore ouverts ou résolus après since.
func (s *Store) ListIncidents(ctx context.Context, status string, monitorID, domainID model.ID, since, until *time.Time, limit int) ([]model.Incident, error) {
	p, limited := perimeterOf(ctx)
	ids := []int64{}
	for d := range p.Read {
		ids = append(ids, int64(d))
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.monitor_id, m.name, m.url, d.name, d.id,
		i.started_at, i.resolved_at, i.last_error, i.kind, i.closed_reason
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id JOIN domains d ON d.id = m.domain_id
		WHERE ($1::text = '' OR ($1 = 'open' AND i.resolved_at IS NULL) OR ($1 = 'resolved' AND i.resolved_at IS NOT NULL))
		AND ($2::bigint = 0 OR i.monitor_id = $2) AND ($3::bigint = 0 OR m.domain_id = $3)
		AND ($5::timestamptz IS NULL OR i.resolved_at IS NULL OR i.resolved_at >= $5)
		AND ($6::timestamptz IS NULL OR i.started_at < $6)
		AND (NOT $7 OR m.domain_id = ANY($8))
		ORDER BY i.started_at DESC LIMIT $4`, status, monitorID, domainID, limit, since, until, limited, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Incident{}
	for rows.Next() {
		var i model.Incident
		if err := rows.Scan(&i.ID, &i.MonitorID, &i.MonitorName, &i.URL, &i.Domain, &i.DomainID,
			&i.StartedAt, &i.ResolvedAt, safeError{&i.LastError}, &i.Kind, &i.ClosedReason); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// ---------- alertes ----------

func (s *Store) GetAlert(ctx context.Context, monitorID model.ID) (model.AlertSettings, error) {
	var a model.AlertSettings
	err := s.DB.QueryRowContext(ctx, `SELECT alert_enabled, alert_slow, failure_threshold, max_dns_ms, max_connect_ms,
		max_tls_ms, max_ttfb_ms, max_download_ms, max_total_ms FROM monitors WHERE id=$1`, monitorID).Scan(
		&a.AlertEnabled, &a.AlertSlow, &a.FailureThreshold, &a.MaxDNSMs, &a.MaxConnectMs, &a.MaxTLSMs,
		&a.MaxTTFBMs, &a.MaxDownloadMs, &a.MaxTotalMs)
	return a, err
}

// SetAlert remplace les réglages d'alerte d'un monitor.
func (s *Store) SetAlert(ctx context.Context, monitorID model.ID, a model.AlertSettings) error {
	// bump updated_at : le checker relit ainsi la configuration.
	res, err := s.DB.ExecContext(ctx, `UPDATE monitors SET alert_enabled=$2, failure_threshold=$3,
		max_dns_ms=$4, max_connect_ms=$5, max_tls_ms=$6, max_ttfb_ms=$7, max_download_ms=$8,
		max_total_ms=$9, alert_slow=$10, updated_at=now() WHERE id=$1`, monitorID, a.AlertEnabled, a.FailureThreshold,
		a.MaxDNSMs, a.MaxConnectMs, a.MaxTLSMs, a.MaxTTFBMs, a.MaxDownloadMs, a.MaxTotalMs, a.AlertSlow)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- vue d'ensemble ----------

// OverviewCounts retourne le nombre de domaines, d'incidents ouverts et la disponibilité 24 h :
// moyenne des disponibilités des sites (chaque domaine pèse autant).
func (s *Store) OverviewCounts(ctx context.Context) (domains, openIncidents int, uptime24h *float64, err error) {
	// Avec un périmètre dans le contexte, seuls ses domaines comptent (une liste vide ne compte rien).
	p, limited := perimeterOf(ctx)
	ids := []int64{}
	for d := range p.Read {
		ids = append(ids, int64(d))
	}
	all := !limited
	err = s.DB.QueryRowContext(ctx, uptimeCTE+`
		SELECT
		(SELECT COUNT(*) FROM domains WHERE $1 OR id = ANY($2)),
		(SELECT COUNT(*) FROM incidents i JOIN monitors mi ON mi.id = i.monitor_id WHERE i.resolved_at IS NULL AND ($1 OR mi.domain_id = ANY($2))),
		(SELECT AVG(CASE WHEN `+hasHomeSQL+` THEN dm.home ELSE dm.urls END) FROM domains d JOIN dm ON dm.domain_id = d.id WHERE $1 OR d.id = ANY($2))`,
		all, ids).Scan(&domains, &openIncidents, &uptime24h)
	return
}

// EachCheck appelle fn pour chaque check de [from, to[, du plus ancien au plus récent.
// Les lignes sont lues au fil de l'eau : aucune limite, et peu de mémoire quelle que soit la période.
func (s *Store) EachCheck(ctx context.Context, monitorID model.ID, from, to time.Time, fn func(model.Check) error) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+checkCols+` FROM checks c
		WHERE monitor_id=$1 AND checked_at >= $2 AND checked_at < $3 ORDER BY checked_at`, monitorID, from, to)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return err
		}
		if err := fn(c); err != nil {
			return err
		}
	}
	return rows.Err()
}
