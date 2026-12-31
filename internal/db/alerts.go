package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"monitoring/internal/mail"

	"monitoring/internal/model"
)

// Alertes de lenteur et de certificat : réglages communs (app_settings), temps habituel de chaque URL, et alertes
// d'expiration de certificat.

const settingAlerts = "alerts"

// AlertGlobals lit les réglages d'alerte communs ; ceux qui n'ont jamais été enregistrés ont leur valeur d'origine.
func (s *Store) AlertGlobals(ctx context.Context) (model.AlertGlobals, error) {
	g := model.DefaultAlertGlobals()
	raw, found, err := s.Setting(ctx, settingAlerts)
	if err != nil || !found {
		return g, err
	}
	return g, json.Unmarshal([]byte(raw), &g)
}

// ValidAlertGlobals vérifie des réglages d'alerte communs.
func ValidAlertGlobals(g model.AlertGlobals) error {
	switch {
	case g.CertWarnDays < 1 || g.CertWarnDays > 365:
		return invalid("certificat orange : entre 1 et 365 jours")
	case g.CertCritDays < 1 || g.CertCritDays > 365:
		return invalid("certificat rouge : entre 1 et 365 jours")
	case g.CertCritDays >= g.CertWarnDays:
		return invalid("le seuil rouge doit être plus proche de la fin que le seuil orange")
	case g.BaselineFactor < 1 || g.BaselineFactor > 20:
		return invalid("sensibilité : entre 1 et 20")
	case g.BaselineFloorMs < 0 || g.BaselineFloorMs > 600000:
		return invalid("écart minimal : entre 0 et 600 000 ms")
	case g.DomainWarnDays < 1 || g.DomainWarnDays > 365:
		return invalid("nom de domaine orange : entre 1 et 365 jours")
	case g.DomainCritDays < 1 || g.DomainCritDays > 365:
		return invalid("nom de domaine rouge : entre 1 et 365 jours")
	case g.DomainCritDays >= g.DomainWarnDays:
		return invalid("le seuil rouge d'un nom de domaine doit être plus proche de la fin que le seuil orange")
	}
	targets := NetworkTargets(g.NetworkTargets)
	if len(targets) > 5 {
		return invalid("réseau : 5 adresses au plus")
	}
	for _, t := range targets {
		if err := ValidNetworkTarget(t); err != nil {
			return err
		}
	}
	if _, err := SystemEmails(g.SystemEmail); err != nil {
		return err
	}
	return nil
}

// NetworkTargets lit la liste du réglage (adresses séparées par des virgules, des points-virgules ou des espaces).
func NetworkTargets(list string) []string {
	return strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' })
}

// ValidNetworkTarget vérifie une adresse « hôte:port » du garde-fou réseau.
func ValidNetworkTarget(t string) error {
	host, port, err := net.SplitHostPort(t)
	if err != nil || host == "" || len(host) > 253 || strings.ContainsAny(host, " /\\@") {
		return invalid("réseau : « " + cut(t, 60) + " » n'est pas de la forme hôte:port")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return invalid("réseau : le port de « " + cut(t, 60) + " » doit être entre 1 et 65535")
	}
	return nil
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// SystemEmails lit la liste d'adresses du réglage (séparées par des virgules ou des espaces), 5 au plus.
func SystemEmails(list string) ([]string, error) {
	var out []string
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' }) {
		a, err := mail.NormalizeAddress(f)
		if err != nil {
			return nil, invalid("adresse « " + cut(f, 60) + " » invalide")
		}
		out = append(out, a)
	}
	if len(out) > 5 {
		return nil, invalid("alertes du système : 5 adresses au plus")
	}
	return out, nil
}

// SetAlertGlobals enregistre les réglages d'alerte communs.
func (s *Store) SetAlertGlobals(ctx context.Context, g model.AlertGlobals) error {
	if err := ValidAlertGlobals(g); err != nil {
		return err
	}
	raw, _ := json.Marshal(g)
	return s.SetSetting(ctx, settingAlerts, string(raw))
}

// ResetAlertGlobals revient aux valeurs d'origine.
func (s *Store) ResetAlertGlobals(ctx context.Context) error {
	return s.DeleteSetting(ctx, settingAlerts)
}

// SetAlerts règle en une fois les alertes de plusieurs URL : down (pannes) et slow (lenteurs), nil = inchangé.
// L'heure de modification change : le checker relit les URL touchées. Les URL des espaces gardent leurs réglages : ils décident des mails
// de leurs membres. Retourne le nombre d'URL modifiées et le nombre d'URL d'espace laissées telles quelles.
func (s *Store) SetAlerts(ctx context.Context, ids []model.ID, down, slow *bool) (updated, ignored int64, err error) {
	if len(ids) == 0 || (down == nil && slow == nil) {
		return 0, 0, nil
	}
	err = s.DB.QueryRowContext(ctx, `WITH asked AS (
			SELECT m.id, d.space_id IS NOT NULL AS in_space FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.id = ANY($1)
		), changed AS (
			UPDATE monitors SET alert_enabled = COALESCE($2, alert_enabled), alert_slow = COALESCE($3, alert_slow), updated_at = now()
			WHERE id IN (SELECT id FROM asked WHERE NOT in_space)
			AND (($2::boolean IS NOT NULL AND alert_enabled IS DISTINCT FROM $2) OR ($3::boolean IS NOT NULL AND alert_slow IS DISTINCT FROM $3))
			RETURNING 1
		)
		SELECT (SELECT count(*) FROM changed), (SELECT count(*) FROM asked WHERE in_space)`, ids, down, slow).Scan(&updated, &ignored)
	return updated, ignored, err
}

// ---------- temps habituel ----------

const (
	baselineWindow     = 7 * 24 * time.Hour
	baselineLearning   = 24 * time.Hour // avant, la référence n'alerte pas
	baselineMinSamples = 30
)

// RefreshBaselines recalcule le temps habituel (médiane et p95 des requêtes réussies, hors maintenance, des 7 derniers
// jours) des URL actives qui alertent sur les lenteurs, ou dont un groupe en alerte. Une lecture dans l'index (monitor_id, checked_at) par URL.
// Seules comptent les mesures comparables à ce que l'URL mesure aujourd'hui : un changement de périmètre fait recommencer l'apprentissage.
func (s *Store) RefreshBaselines(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO monitor_baselines (monitor_id, computed_at, first_at, samples, p50_ms, p95_ms, scope)
		SELECT c.monitor_id, now(), min(c.checked_at), count(*),
		       percentile_cont(0.5) WITHIN GROUP (ORDER BY c.total_ms),
		       percentile_cont(0.95) WITHIN GROUP (ORDER BY c.total_ms), MIN(`+scopeSQL+`)
		FROM checks c JOIN monitors m ON m.id = c.monitor_id AND m.enabled
			AND (m.alert_slow OR EXISTS (SELECT 1 FROM domain_group_all_members gm JOIN domain_groups g ON g.id = gm.group_id AND g.alert_slow
			                             WHERE gm.domain_id = m.domain_id))
		WHERE `+okSQL("c.")+` AND c.checked_at > now() - make_interval(secs => $1) AND `+comparableSQL+`
		GROUP BY c.monitor_id
		ON CONFLICT (monitor_id) DO UPDATE SET computed_at = EXCLUDED.computed_at, first_at = EXCLUDED.first_at,
			samples = EXCLUDED.samples, p50_ms = EXCLUDED.p50_ms, p95_ms = EXCLUDED.p95_ms, scope = EXCLUDED.scope`, baselineWindow.Seconds())
	return err
}

func readyBaseline(b model.Baseline, now time.Time) model.Baseline {
	b.Ready = b.Samples >= baselineMinSamples && now.Sub(b.FirstAt) >= baselineLearning
	return b
}

// baselineFrom : les temps habituels qui valent encore. Un calcul fait avec un autre périmètre que celui de l'URL ne juge plus rien ; un
// calcul antérieur à cet enregistrement vaut tant qu'elle n'en a pas changé.
var baselineFrom = ` FROM monitor_baselines b JOIN monitors m ON m.id = b.monitor_id AND (m.scope_origin IS NULL OR b.scope = ` + scopeSQL + `)`

// Baselines : le temps habituel de chaque URL qui en a un.
func (s *Store) Baselines(ctx context.Context) (map[model.ID]model.Baseline, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT b.monitor_id, b.samples, b.p50_ms, b.p95_ms, b.first_at, b.computed_at`+baselineFrom)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID]model.Baseline{}
	now := time.Now()
	for rows.Next() {
		var id model.ID
		var b model.Baseline
		if err := rows.Scan(&id, &b.Samples, &b.P50Ms, &b.P95Ms, &b.FirstAt, &b.ComputedAt); err != nil {
			return nil, err
		}
		out[id] = readyBaseline(b, now)
	}
	return out, rows.Err()
}

// GetBaseline : le temps habituel d'une URL, nil s'il n'est pas encore calculé.
func (s *Store) GetBaseline(ctx context.Context, id model.ID) (*model.Baseline, error) {
	var b model.Baseline
	err := s.DB.QueryRowContext(ctx, `SELECT b.samples, b.p50_ms, b.p95_ms, b.first_at, b.computed_at`+baselineFrom+`
		WHERE b.monitor_id = $1`, id).Scan(&b.Samples, &b.P50Ms, &b.P95Ms, &b.FirstAt, &b.ComputedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	b = readyBaseline(b, time.Now())
	return &b, nil
}

// ---------- certificats ----------

// CertNotice : une alerte d'expiration de certificat à annoncer.
type CertNotice struct {
	ID          model.ID
	MonitorID   model.ID
	MonitorName string
	URL         string
	DomainID    model.ID
	Domain      string
	NotAfter    time.Time
	Level       string // warn (orange), crit (rouge) ou changed (le certificat a changé d'autorité)
	Kind        string // certificate (une URL) ou domain (le nom de domaine, sans URL)
	Detail      string // changed : « ancienne autorité → nouvelle »
	Host        string // les hôtes du domaine qui présentent ce certificat ("" : alerte notée avant qu'ils soient retenus)
}

const certWindow = 24 * time.Hour // une alerte plus vieille n'est plus annoncée

// sameCertAlert (sous-requête) : une URL du domaine d.domain_id porte déjà l'alerte de ce certificat ($2 : sa fin, $3 : le niveau).
const sameCertAlert = `SELECT 1 FROM cert_alerts a JOIN monitors x ON x.id = a.monitor_id
	WHERE x.domain_id = d.domain_id AND a.kind = 'certificate' AND a.not_after = $2 AND a.level = $3`

// AddCertAlerts note que ce certificat est sous un seuil : une alerte par domaine dont une URL qui alerte le rencontre, toutes en même
// temps pour qu'elles partent ensemble. Un domaine qui a déjà la sienne n'en reçoit pas d'autre. Renvoie les domaines concernés, et le
// nombre d'alertes nouvelles.
func (s *Store) AddCertAlerts(ctx context.Context, c model.DestCert, level string) (domains []model.ID, added int, err error) {
	rows, err := s.DB.QueryContext(ctx, `WITH d AS (
			SELECT m.domain_id, (array_agg(m.id ORDER BY c.step, m.id))[1] AS monitor_id,
				string_agg(DISTINCT CASE WHEN c.port = '443' THEN c.host WHEN c.host LIKE '%:%' THEN '[' || c.host || ']:' || c.port
					ELSE c.host || ':' || c.port END, ', ') AS host
			FROM monitor_certs c JOIN monitors m ON m.id = c.monitor_id
			WHERE c.sha256 = $1 AND m.enabled AND m.alert_enabled GROUP BY m.domain_id),
		added AS (INSERT INTO cert_alerts (monitor_id, not_after, level, host)
			SELECT d.monitor_id, $2, $3, d.host FROM d WHERE NOT EXISTS (`+sameCertAlert+`)
			ON CONFLICT DO NOTHING RETURNING id)
		SELECT d.domain_id, (SELECT count(*) FROM added) FROM d`, c.SHA256, c.NotAfter, level)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id model.ID
		if err := rows.Scan(&id, &added); err != nil {
			return nil, 0, err
		}
		domains = append(domains, id)
	}
	return domains, added, rows.Err()
}

// leaveCertAlerts : l'URL id quitte son domaine (elle est supprimée, ou prend une adresse d'un autre). Ses alertes de certificat, elles,
// appartiennent au domaine : chacune passe à une autre de ses URL qui rencontre le même certificat, sans quoi elle repartirait. S'il
// n'y en a pas, elle disparaît avec l'URL.
func leaveCertAlerts(ctx context.Context, tx *sql.Tx, id model.ID) error {
	_, err := tx.ExecContext(ctx, `WITH heir AS (
			SELECT DISTINCT ON (a.id) a.id, x.id AS monitor_id FROM cert_alerts a JOIN monitors m ON m.id = a.monitor_id
			JOIN monitors x ON x.domain_id = m.domain_id AND x.id <> m.id
			JOIN monitor_certs c ON c.monitor_id = x.id AND c.not_after = a.not_after
			WHERE m.id = $1 AND NOT EXISTS (SELECT 1 FROM cert_alerts y
				WHERE y.monitor_id = x.id AND y.not_after = a.not_after AND y.level = a.level)
			ORDER BY a.id, x.id),
		kept AS (UPDATE cert_alerts a SET monitor_id = h.monitor_id FROM heir h WHERE a.id = h.id RETURNING a.id)
		DELETE FROM cert_alerts WHERE monitor_id = $1 AND id NOT IN (SELECT id FROM kept)`, id)
	return err
}

const certCols = `a.id, COALESCE(m.id, 0), COALESCE(m.name, ''), COALESCE(m.url, ''), d.id, d.name, a.not_after, a.level, a.kind, a.detail, a.host
	FROM cert_alerts a LEFT JOIN monitors m ON m.id = a.monitor_id JOIN domains d ON d.id = COALESCE(m.domain_id, a.domain_id)`

func scanCerts(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]CertNotice, error) {
	var out []CertNotice
	for rows.Next() {
		var n CertNotice
		if err := rows.Scan(&n.ID, &n.MonitorID, &n.MonitorName, &n.URL, &n.DomainID, &n.Domain, &n.NotAfter, &n.Level, &n.Kind, &n.Detail, &n.Host); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// PendingCertAlerts : les alertes de certificat que les mails n'ont pas encore annoncées.
func (s *Store) PendingCertAlerts(ctx context.Context) ([]CertNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+certCols+` WHERE d.space_id IS NULL AND a.notified_at IS NULL AND a.created_at > $1
		ORDER BY d.name, m.name, a.id`, time.Now().Add(-certWindow))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCerts(rows)
}

// MarkCertNotified marque ces alertes comme annoncées par mail.
func (s *Store) MarkCertNotified(ctx context.Context, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE cert_alerts SET notified_at = now() WHERE id = ANY($1) AND notified_at IS NULL`, ids)
	if err != nil {
		return err
	}
	return s.forgetDeliveries(ctx, []string{DeliveryCert}, ids)
}

// ChannelCertNotices : les alertes de certificat que ce canal n'a pas encore reçues (domaines qu'il suit seulement,
// alertes nées après sa création).
func (s *Store) ChannelCertNotices(ctx context.Context, ch model.Channel) ([]CertNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+certCols+`
		WHERE d.space_id IS NULL AND a.created_at >= $2 AND a.created_at > $3
		  AND ($4 OR d.id IN (SELECT domain_id FROM channel_domains WHERE channel_id = $1))
		  AND NOT EXISTS (SELECT 1 FROM channel_cert_deliveries x WHERE x.channel_id = $1 AND x.cert_alert_id = a.id)
		ORDER BY d.name, m.name, a.id`, ch.ID, ch.CreatedAt, time.Now().Add(-certWindow), ch.AllDomains)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCerts(rows)
}

// RecordCertDeliveries note les alertes de certificat qu'un canal a reçues.
func (s *Store) RecordCertDeliveries(ctx context.Context, channelID model.ID, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO channel_cert_deliveries (channel_id, cert_alert_id)
		SELECT $1, i FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, channelID, ids)
	return err
}

// PurgeCertAlerts supprime les alertes de certificat anciennes. Celle d'un certificat encore en service reste, sans quoi elle
// repartirait : le seuil orange peut dépasser 90 jours.
func (s *Store) PurgeCertAlerts(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM cert_alerts WHERE created_at < now() - interval '90 days' AND not_after < now()`)
	return err
}
