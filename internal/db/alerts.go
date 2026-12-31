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
// L'heure de modification change : le checker relit les URL touchées. Retourne le nombre d'URL modifiées.
func (s *Store) SetAlerts(ctx context.Context, ids []model.ID, down, slow *bool) (int64, error) {
	if len(ids) == 0 || (down == nil && slow == nil) {
		return 0, nil
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE monitors SET alert_enabled = COALESCE($2, alert_enabled),
		alert_slow = COALESCE($3, alert_slow), updated_at = now() WHERE id = ANY($1)
		AND (($2::boolean IS NOT NULL AND alert_enabled IS DISTINCT FROM $2) OR ($3::boolean IS NOT NULL AND alert_slow IS DISTINCT FROM $3))`,
		ids, down, slow)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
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
}

const certWindow = 24 * time.Hour // une alerte plus vieille n'est plus annoncée

// AddCertAlert note qu'un certificat est sous un seuil ; sans effet s'il l'est déjà (même URL, même fin, même niveau).
func (s *Store) AddCertAlert(ctx context.Context, monitorID model.ID, notAfter time.Time, level string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO cert_alerts (monitor_id, not_after, level) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, monitorID, notAfter, level)
	return err
}

const certCols = `a.id, COALESCE(m.id, 0), COALESCE(m.name, ''), COALESCE(m.url, ''), d.id, d.name, a.not_after, a.level, a.kind, a.detail
	FROM cert_alerts a LEFT JOIN monitors m ON m.id = a.monitor_id JOIN domains d ON d.id = COALESCE(m.domain_id, a.domain_id)`

func scanCerts(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
}) ([]CertNotice, error) {
	var out []CertNotice
	for rows.Next() {
		var n CertNotice
		if err := rows.Scan(&n.ID, &n.MonitorID, &n.MonitorName, &n.URL, &n.DomainID, &n.Domain, &n.NotAfter, &n.Level, &n.Kind, &n.Detail); err != nil {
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

// PurgeCertAlerts supprime les alertes de certificat anciennes.
func (s *Store) PurgeCertAlerts(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM cert_alerts WHERE created_at < now() - interval '90 days'`)
	return err
}
