package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"monitoring/internal/logging"
	"monitoring/internal/model"
	"monitoring/internal/secrets"
)

type Store struct {
	DB      *sql.DB
	Secrets *secrets.Box // chiffre les identifiants ; nil = SECRETS_KEY absente
}

func NewStore(d *sql.DB) *Store { return &Store{DB: d} }

const monitorCols = `m.id, m.domain_id, d.name, m.name, m.url, m.method, m.headers, m.body,
	m.interval_seconds, m.timeout_seconds, m.expected_status, m.expected_body, m.max_body_bytes,
	m.follow_redirects, m.enabled, m.alert_enabled, m.failure_threshold,
	m.max_dns_ms, m.max_connect_ms, m.max_tls_ms, m.max_ttfb_ms, m.max_download_ms, m.max_total_ms,
	m.created_at, m.updated_at, m.is_home,
	m.body_type, m.browser_headers, m.target_ip, m.ip_version, m.insecure_tls, m.credential_id,
	m.body_not_contains, m.body_regex, m.json_checks, m.expected_headers, m.trace_all,
	m.alert_slow, m.maintenance_word, COALESCE(d.space_id, 0), m.measure_scope, COALESCE(m.scope_origin, 0),
	` + suspendedDomain

const monitorFrom = ` FROM monitors m JOIN domains d ON d.id = m.domain_id`

func scanMonitor(sc interface{ Scan(...any) error }) (model.Monitor, error) {
	var (
		m       model.Monitor
		headers []byte
	)
	err := sc.Scan(&m.ID, &m.DomainID, &m.Domain, &m.Name, &m.URL, &m.Method, &headers, &m.Body,
		&m.IntervalSeconds, &m.TimeoutSeconds, &m.ExpectedStatus, &m.ExpectedBody, &m.MaxBodyBytes,
		&m.FollowRedirects, &m.Enabled, &m.AlertEnabled, &m.FailureThreshold,
		&m.MaxDNSMs, &m.MaxConnectMs, &m.MaxTLSMs, &m.MaxTTFBMs, &m.MaxDownloadMs, &m.MaxTotalMs,
		&m.CreatedAt, &m.UpdatedAt, &m.IsHome,
		&m.BodyType, &m.BrowserHeaders, &m.TargetIP, &m.IPVersion, &m.InsecureTLS, &m.CredentialID,
		&m.BodyNotContains, &m.BodyRegex, &m.JSONChecks, &m.ExpectedHeaders, &m.TraceAll,
		&m.AlertSlow, &m.MaintenanceWord, &m.SpaceID, &m.MeasureScope, &m.ScopeOrigin, &m.Suspended)
	if err != nil {
		return m, err
	}
	m.Headers = map[string]string{}
	_ = json.Unmarshal(headers, &m.Headers)
	return m, nil
}

// ListEnabledMonitors retourne les monitors actifs (utilisé par le checker).
func (s *Store) ListEnabledMonitors(ctx context.Context) ([]model.Monitor, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+monitorCols+monitorFrom+` WHERE m.enabled AND NOT `+suspendedDomain+` ORDER BY m.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, s.attachPlanned(ctx, out)
}

// DomainOf extrait le nom de domaine (hôte, sans port ni « www. » au début) d'une URL :
// www.exemple.fr et exemple.fr vont dans le même domaine. L'URL surveillée, elle, ne change pas.
func DomainOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", &url.Error{Op: "parse", URL: rawURL, Err: errString("schéma http ou https requis")}
	}
	h := strings.ToLower(u.Hostname())
	if h == "" {
		return "", &url.Error{Op: "parse", URL: rawURL, Err: errString("hôte manquant")}
	}
	if rest, ok := strings.CutPrefix(h, "www."); ok && strings.Contains(rest, ".") {
		h = rest
	}
	return h, nil
}

// canonicalURL met une URL sous une forme comparable : schéma et hôte en minuscules, chemin « / » par défaut, sans ancre.
func canonicalURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}
	u.Scheme, u.Host, u.Fragment = strings.ToLower(u.Scheme), strings.ToLower(u.Host), ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

// FindOtherHome : un autre monitor du même domaine (dans le même espace : deux espaces qui surveillent le même site ont
// chacun leur domaine) est-il déjà la page d'accueil ?
func (s *Store) FindOtherHome(ctx context.Context, m *model.Monitor) (id model.ID, name string, found bool, err error) {
	domain, err := DomainOf(m.URL)
	if err != nil {
		return 0, "", false, err
	}
	err = s.DB.QueryRowContext(ctx, `SELECT mo.id, mo.name FROM monitors mo JOIN domains d ON d.id = mo.domain_id
		WHERE d.name = $1 AND mo.is_home AND mo.id <> $2 AND COALESCE(d.space_id, 0) = $3`, domain, m.ID, m.SpaceID).Scan(&id, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	return id, name, err == nil, err
}

// DuplicateError : un autre monitor surveille déjà la même URL avec la même méthode, le même corps, la même IP imposée et
// dans le même espace.
type DuplicateError struct {
	ID   model.ID
	Name string
}

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("Cette URL est déjà surveillée : « %s » (n° %s)", e.Name, e.ID)
}

// ErrMonitorChanged : l'URL a été modifiée (ou supprimée) entre sa lecture et son enregistrement (voir UpdateMonitor).
var ErrMonitorChanged = errors.New("cette URL vient d'être modifiée ailleurs : rechargez-la avant d'enregistrer")

// FindDuplicate cherche un autre monitor qui surveille déjà la même URL avec la même méthode, le même corps et la même IP imposée
// (la même URL sur deux IP différentes est permise : c'est le but).
// m.ID est ignoré (cas d'une modification). CreateMonitor et UpdateMonitor refont ce contrôle sous le verrou du domaine.
func (s *Store) FindDuplicate(ctx context.Context, m *model.Monitor) (id model.ID, name string, found bool, err error) {
	return findDuplicate(ctx, s.DB, m)
}

func findDuplicate(ctx context.Context, q querier, m *model.Monitor) (id model.ID, name string, found bool, err error) {
	domain, err := DomainOf(m.URL)
	if err != nil {
		return 0, "", false, err
	}
	rows, err := q.QueryContext(ctx, `SELECT mo.id, mo.name, mo.url FROM monitors mo JOIN domains d ON d.id = mo.domain_id
		WHERE d.name = $1 AND mo.method = $2 AND mo.body = $3 AND mo.id <> $4
		AND mo.target_ip = $5 AND mo.ip_version = $6 AND COALESCE(d.space_id, 0) = $7`, domain, m.Method, m.Body, m.ID, m.TargetIP, m.IPVersion, m.SpaceID)
	if err != nil {
		return 0, "", false, err
	}
	defer rows.Close()
	want := canonicalURL(m.URL)
	for rows.Next() {
		var other string
		if err := rows.Scan(&id, &name, &other); err != nil {
			return 0, "", false, err
		}
		if canonicalURL(other) == want {
			return id, name, true, nil
		}
	}
	return 0, "", false, rows.Err()
}

// rejectDuplicateTx : le contrôle des doublons dans la transaction d'écriture, après upsertDomain qui verrouille la ligne
// du domaine : deux ajouts simultanés de la même URL passent l'un après l'autre, le second voit le premier.
func rejectDuplicateTx(ctx context.Context, tx *sql.Tx, m *model.Monitor) error {
	id, name, found, err := findDuplicate(ctx, tx, m)
	if err != nil {
		return err
	}
	if found {
		return &DuplicateError{ID: id, Name: name}
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

// CreateMonitor insère un monitor ; le domaine est créé automatiquement
// à partir de l'URL s'il n'existe pas. Une URL déjà surveillée renvoie une *DuplicateError.
func (s *Store) CreateMonitor(ctx context.Context, m *model.Monitor) error {
	return s.CreateMonitorWith(ctx, m, NewMonitorExtras{})
}

// NewMonitorExtras : ce qui accompagne l'ajout d'une URL, écrit dans la même transaction : une erreur n'en laisse rien,
// et l'URL n'existe pas à moitié (créée, mais sans ses groupes) quand la réponse dit « erreur ».
type NewMonitorExtras struct {
	MaxURLs  int         // URL d'espace : plafond de l'espace, compté sous son verrou (0 : aucun)
	Public   *bool       // URL d'espace : le domaine est visible de tous
	GroupIDs []model.ID  // groupes que le domaine rejoint
	Icon     *model.Icon // icône saisie à la main
}

// CreateMonitorWith : CreateMonitor, avec ce qui accompagne l'ajout. Deux ajouts simultanés dans un espace ne dépassent pas
// son plafond.
func (s *Store) CreateMonitorWith(ctx context.Context, m *model.Monitor, x NewMonitorExtras) error {
	maxURLs := x.MaxURLs
	domain, err := DomainOf(m.URL)
	if err != nil {
		return err
	}
	if m.Method == "" {
		m.Method = "GET"
	}
	if m.IntervalSeconds == 0 {
		m.IntervalSeconds = 300
	}
	if m.FailureThreshold == 0 {
		m.FailureThreshold = 3
	}
	if m.TimeoutSeconds == 0 {
		m.TimeoutSeconds = 10
	}
	if m.MaxBodyBytes == 0 {
		m.MaxBodyBytes = 10 << 20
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

	if m.SpaceID != 0 && maxURLs > 0 {
		var n int
		if _, err := tx.ExecContext(ctx, `SELECT 1 FROM user_groups WHERE id = $1 FOR UPDATE`, m.SpaceID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitors mo JOIN domains d ON d.id = mo.domain_id
			WHERE d.space_id = $1`, m.SpaceID).Scan(&n); err != nil {
			return err
		}
		if n >= maxURLs {
			return invalid(fmt.Sprintf("Cet espace a atteint son plafond de %d URL.", maxURLs))
		}
	}
	if m.DomainID, err = upsertDomain(ctx, tx, domain, m.SpaceID); err != nil {
		return err
	}
	m.Domain = domain
	if err := rejectDuplicateTx(ctx, tx, m); err != nil {
		return err
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO monitors
		(domain_id,name,url,method,headers,body,interval_seconds,timeout_seconds,expected_status,expected_body,
		 max_body_bytes,follow_redirects,enabled,alert_enabled,failure_threshold,
		 max_dns_ms,max_connect_ms,max_tls_ms,max_ttfb_ms,max_download_ms,max_total_ms,is_home,
		 body_type,browser_headers,target_ip,ip_version,insecure_tls,credential_id,
		 body_not_contains,body_regex,json_checks,expected_headers,trace_all,alert_slow,maintenance_word,measure_scope)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,
		       $23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34,$35,$36)
		RETURNING id, created_at, updated_at`,
		m.DomainID, m.Name, m.URL, m.Method, headers, m.Body, m.IntervalSeconds, m.TimeoutSeconds,
		m.ExpectedStatus, m.ExpectedBody, m.MaxBodyBytes, m.FollowRedirects, m.Enabled,
		m.AlertEnabled, m.FailureThreshold,
		m.MaxDNSMs, m.MaxConnectMs, m.MaxTLSMs, m.MaxTTFBMs, m.MaxDownloadMs, m.MaxTotalMs, m.IsHome,
		m.BodyType, m.BrowserHeaders, m.TargetIP, m.IPVersion, m.InsecureTLS, m.CredentialID,
		m.BodyNotContains, m.BodyRegex, m.JSONChecks, m.ExpectedHeaders, m.TraceAll,
		m.AlertSlow, m.MaintenanceWord, m.MeasureScope).Scan(&m.ID, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return err
	}
	if m.SpaceID != 0 && x.Public != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE domains SET is_public = $2 WHERE id = $1`, m.DomainID, *x.Public); err != nil {
			return err
		}
	}
	if len(x.GroupIDs) > 0 {
		list := make([]int64, len(x.GroupIDs))
		for i, id := range x.GroupIDs {
			list[i] = int64(id)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO domain_group_members (group_id, domain_id)
			SELECT g, $2 FROM unnest($1::bigint[]) AS g ON CONFLICT DO NOTHING`, list, m.DomainID); err != nil {
			return err
		}
	}
	if x.Icon != nil {
		if _, err := tx.ExecContext(ctx, saveIconSQL, m.DomainID, x.Icon.URL, true, x.Icon.ContentType, x.Icon.Data); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// InsertCheck enregistre le résultat d'un check. Si son jour n'a pas encore de partition (jour passé, ou première mesure
// du jour avant que la création par avance ne l'ait faite), elle est créée puis l'insertion est refaite.
//
// Journaux : l'écriture de la mesure et le recalcul d'un cumul en retard sont deux opérations séparées (autocommit) : un
// recalcul en échec ne dit rien de la mesure, déjà enregistrée.
func (s *Store) InsertCheck(ctx context.Context, c *model.Check) error {
	start := time.Now()
	mid := []any{"table", "checks"}
	if logging.OpFrom(ctx).Key() != "run_id" { // une exécution porte déjà monitor_id
		mid = append(mid, "monitor_id", c.MonitorID)
	}
	logging.Trace(ctx, logging.ServiceDB, "db.check.started", "Enregistrement de la mesure dans PostgreSQL", mid...)
	attempt := 1
	err := s.insertCheck(ctx, c)
	if noPartition(err) {
		logging.Info(ctx, logging.ServiceDB, "db.partition.missing", "partition du jour absente : création puis nouvelle tentative",
			append(mid, "err", err, "attempt", attempt)...)
		if err = s.EnsurePartition(ctx, c.CheckedAt); err == nil {
			attempt++
			err = s.insertCheck(ctx, c)
		}
	}
	if err != nil {
		logging.Error(ctx, logging.ServiceDB, "db.check.failed", "écriture de la mesure en échec",
			append(mid, "err", err, "raw_write", WriteOutcome(err), "attempt", attempt, "db_write_ms", time.Since(start))...)
		return err
	}
	logging.Trace(ctx, logging.ServiceDB, "db.check.completed", "Mesure enregistrée",
		append(mid, "check_id", c.ID, "rows", 1, "raw_write", "confirmed", "attempt", attempt, "db_write_ms", time.Since(start))...)
	return s.refreshLate(ctx, c.MonitorID, c.CheckedAt)
}

// WriteOutcome : ce qu'on sait d'une écriture en erreur. « failed » : PostgreSQL l'a refusée, ou rien n'a été envoyé.
// « unknown » : la réponse manque (délai, connexion coupée), l'écriture a pu être validée.
func WriteOutcome(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) || pgconn.SafeToRetry(err) {
		return "failed"
	}
	return "unknown"
}

// lateMargin : une mesure écrite plus de ce temps après la fin de son heure (ou de son jour) est « en retard » : son cumul a
// peut-être déjà été calculé, ou l'est en ce moment (un cumul attend rollupDelay après la fin de sa tranche). Une mesure à
// l'heure s'écrit au plus 5 min 5 s après son départ : seules celles qui touchent la fin d'une heure avec un long délai, ou une
// horloge décalée, passent ce seuil.
const lateMargin = rollupDelay / 2

// lateTranches : les tranches (heure, jour) dont une mesure faite à `at` et écrite à `now` arrive en retard.
func lateTranches(at, now time.Time) (daily []bool, starts []time.Time) {
	for _, d := range []bool{false, true} {
		step := time.Hour
		if d {
			step = 24 * time.Hour
		}
		if t := at.Truncate(step); !t.Add(step).After(now.Add(-lateMargin)) {
			daily, starts = append(daily, d), append(starts, t)
		}
	}
	return daily, starts
}

// refreshLate : une mesure en retard refait tout de suite le cumul de son heure et de son jour quand il est déjà publié. C'est
// un raccourci, sans plus : sa marque (voir insertCheck) garde les séries sur les mesures brutes jusqu'au calcul suivant des
// cumuls, qui refait la tranche quoi qu'il arrive ici (cumul encore en cours de publication, erreur). Ses erreurs sont donc
// ignorées : la mesure, elle, est enregistrée.
func (s *Store) refreshLate(ctx context.Context, monitorID model.ID, at time.Time) error {
	daily, starts := lateTranches(at, time.Now())
	for i, t := range starts {
		table, step := hourlyTable, time.Hour
		if daily[i] {
			table, step = dailyTable, 24*time.Hour
		}
		var done bool // le dernier cumul fait a dépassé cette tranche : elle est déjà cumulée
		err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+` WHERE t >= $1)`, t).Scan(&done)
		if err == nil {
			if !done {
				continue
			}
			err = s.rollupRange(ctx, table, step, t, t.Add(step), false, []model.ID{monitorID})
		}
		if err != nil {
			logging.Warn(ctx, logging.ServiceDB, "db.rollup_late.failed",
				"mesure enregistrée, mais son cumul en retard n'a pas pu être recalculé : la maintenance le refera",
				"raw_write", "confirmed", "rollup", "failed", "resolution", resolution(step), "from_utc", t, "err", err)
		}
	}
	return nil
}

// insertCheck écrit la mesure. Dans la même requête, la première mesure faite avec un nouveau périmètre date ce changement
// (monitor_scopes), et une mesure en retard marque ses tranches à refaire (rollup_dirty) : la marque existe dès que la mesure est visible.
func (s *Store) insertCheck(ctx context.Context, c *model.Check) error {
	const insert = `WITH c AS (INSERT INTO checks
			(monitor_id,checked_at,success,status_code,error,dns_ms,connect_ms,tls_ms,ttfb_ms,download_ms,total_ms,size_bytes,tls_expiry,ip,dns_server,maintenance,proxy_ms,via_proxy,planned_id,
			 redirects,scope,phases,redirect_ms)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,NULLIF($19::bigint,0),$20,NULLIF($21::smallint,0),$22,$23) RETURNING id),
		p AS (UPDATE monitor_scopes SET applied_at = $2 WHERE monitor_id = $1 AND applied_at IS NULL AND scope = $21::smallint)`
	args := []any{c.MonitorID, c.CheckedAt, c.Success, c.StatusCode, c.Error,
		c.DNSMs, c.ConnectMs, c.TLSMs, c.TTFBMs, c.DownloadMs, c.TotalMs, c.SizeBytes, c.TLSExpiry, c.IP, c.DNSServer, c.Maintenance, c.ProxyMs, c.ViaProxy, c.PlannedID,
		c.Redirects, c.Scope, c.PhaseSet, c.RedirectMs}
	daily, starts := lateTranches(c.CheckedAt, time.Now())
	if len(starts) == 0 {
		return s.DB.QueryRowContext(ctx, insert+` SELECT id FROM c`, args...).Scan(&c.ID)
	}
	return s.DB.QueryRowContext(ctx, insert+`, d AS (
			INSERT INTO rollup_dirty (monitor_id, daily, t) SELECT $1, x.daily, x.t FROM unnest($24::boolean[], $25::timestamptz[]) AS x(daily, t)
			ON CONFLICT (monitor_id, daily, t) DO UPDATE SET gen = rollup_dirty.gen + 1)
		SELECT id FROM c`, append(args, daily, starts)...).Scan(&c.ID)
}
