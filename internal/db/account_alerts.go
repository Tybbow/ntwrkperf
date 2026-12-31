package db

import (
	"context"
	"time"

	"monitoring/internal/i18n"
	"monitoring/internal/model"
)

// Alertes par mail d'un compte (Mon compte > « Recevoir les alertes »). Un compte reçoit les pannes et les lenteurs, puis les retours à la
// normale, des URL de ses espaces et des domaines des groupes de domaines ouverts à ses groupes d'utilisateurs, selon les cases Panne et
// Lenteur de chaque URL. Les alertes du site (abonnés, connecteurs) ne couvrent jamais les URL d'un espace : voir space_id.

// AlertPrefs : ce qu'un compte reçoit par mail, et dans quelle langue.
type AlertPrefs struct {
	Enabled  bool   `json:"enabled"`  // alertes par mail activées
	URLs     bool   `json:"urls"`     // pannes et lenteurs des URL
	Certs    bool   `json:"certs"`    // certificats
	Names    bool   `json:"names"`    // noms de domaine
	Groups   bool   `json:"groups"`   // alertes des groupes de domaines
	Public   bool   `json:"public"`   // aussi tout ce qui est public (hors mode privé), pas seulement son périmètre
	Language string `json:"language"` // langue des mails ("" : celle du site)
}

// AlertUser : un compte qui reçoit des alertes.
type AlertUser struct {
	ID    model.ID
	Email string
	AlertPrefs
}

// SetAlertPrefs enregistre les préférences d'alertes d'un compte. À l'activation, les incidents déjà ouverts ne sont pas annoncés.
func (s *Store) SetAlertPrefs(ctx context.Context, uid model.ID, p AlertPrefs) error {
	if p.Language != "" && !i18n.Valid(p.Language) {
		return invalid("Langue inconnue.")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET alert_mail_since = CASE WHEN $2 AND NOT alert_mail THEN now() ELSE alert_mail_since END,
		alert_public_since = CASE WHEN $8 AND NOT alert_public THEN now() ELSE alert_public_since END,
		alert_mail = $2, alert_urls = $3, alert_certs = $4, alert_names = $5, alert_groups = $6, language = $7, alert_public = $8 WHERE id = $1`,
		uid, p.Enabled, p.URLs, p.Certs, p.Names, p.Groups, p.Language, p.Public)
	return err
}

// GetAlertPrefs : les préférences d'alertes d'un compte.
func (s *Store) GetAlertPrefs(ctx context.Context, uid model.ID) (p AlertPrefs, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT alert_mail, alert_urls, alert_certs, alert_names, alert_groups, language, alert_public FROM users WHERE id = $1`, uid).
		Scan(&p.Enabled, &p.URLs, &p.Certs, &p.Names, &p.Groups, &p.Language, &p.Public)
	return
}

// AlertUsers : les comptes actifs qui ont activé leurs alertes.
func (s *Store) AlertUsers(ctx context.Context) ([]AlertUser, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, email, alert_urls, alert_certs, alert_names, alert_groups, language, alert_public FROM users WHERE alert_mail AND
		(password_hash IS NOT NULL OR EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = users.id)) ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AlertUser
	for rows.Next() {
		u := AlertUser{AlertPrefs: AlertPrefs{Enabled: true}}
		if err := rows.Scan(&u.ID, &u.Email, &u.URLs, &u.Certs, &u.Names, &u.Groups, &u.Language, &u.Public); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// accountWindow : au-delà, un incident n'est plus annoncé à un compte qui n'a pas pu le recevoir (il serait périmé).
const accountWindow = 24 * time.Hour

// AccountNotices : les ouvertures et fermetures d'incidents que ce compte n'a pas encore reçues.
func (s *Store) AccountNotices(ctx context.Context, uid model.ID) ([]Notice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, m.id, m.name, m.url, d.id, d.name, i.kind, i.started_at, i.resolved_at,
			i.closed_reason, i.last_error, m.failure_threshold,
			NOT EXISTS (SELECT 1 FROM user_incident_deliveries x WHERE x.user_id = $1 AND x.incident_id = i.id AND x.event = 'open'),
			i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM user_incident_deliveries x WHERE x.user_id = $1 AND x.incident_id = i.id AND x.event = 'resolve'),
			EXISTS (SELECT 1 FROM maintenance_occurrences o WHERE o.monitor_id = m.id AND o.status = 'planned' AND o.starts_at <= now()
			AND COALESCE(o.ended_at, o.ends_at) > now() AND `+notSuspended+`)
		FROM users u, incidents i JOIN monitors m ON m.id = i.monitor_id JOIN domains d ON d.id = m.domain_id
		WHERE u.id = $1 AND u.alert_mail AND i.started_at >= COALESCE(u.alert_mail_since, now()) AND i.started_at > $2
		  AND NOT EXISTS (SELECT 1 FROM user_groups sg WHERE sg.id = d.space_id AND (sg.suspended_at IS NOT NULL OR i.started_at < sg.resumed_at))
		  AND ((i.kind = 'down' AND m.alert_enabled) OR (i.kind = 'slow' AND m.alert_slow))
		  AND (d.id IN `+userDomains+` OR (u.alert_public AND i.started_at >= COALESCE(u.alert_public_since, now()) AND `+publicDomain+`))
		  AND (NOT EXISTS (SELECT 1 FROM user_incident_deliveries x WHERE x.user_id = $1 AND x.incident_id = i.id AND x.event = 'open')
		       OR (i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM user_incident_deliveries x WHERE x.user_id = $1 AND x.incident_id = i.id AND x.event = 'resolve')))
		ORDER BY d.name, m.name, i.id`, uid, time.Now().Add(-accountWindow))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notice
	for rows.Next() {
		var n Notice
		if err := rows.Scan(&n.IncidentID, &n.MonitorID, &n.MonitorName, &n.URL, &n.DomainID, &n.Domain, &n.Kind,
			&n.StartedAt, &n.ResolvedAt, &n.ClosedReason, safeError{&n.LastError}, &n.FailureThreshold, &n.OpenPending, &n.ResolvePending, &n.Muted); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// RecordAccountDeliveries note ce qu'un compte a reçu : l'ouverture des incidents opens, la fermeture des incidents resolves.
func (s *Store) RecordAccountDeliveries(ctx context.Context, uid model.ID, opens, resolves []model.ID) error {
	for event, ids := range map[string][]model.ID{"open": opens, "resolve": resolves} {
		if len(ids) == 0 {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO user_incident_deliveries (user_id, incident_id, event)
			SELECT $1, i, $3 FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, uid, ids, event); err != nil {
			return err
		}
	}
	return nil
}

// userDomains : les domaines des espaces d'un compte et des groupes ouverts à ses groupes d'utilisateurs (sous-requête, $1 : le compte).
const userDomains = `(SELECT d2.id FROM domains d2 JOIN user_group_members um ON um.user_group_id = d2.space_id WHERE um.user_id = $1
	UNION SELECT d.id FROM domain_group_all_members dgm JOIN domains d ON d.id = dgm.domain_id AND ` + openDomain + `
	JOIN user_group_access a ON a.group_id = dgm.group_id JOIN user_group_members um ON um.user_group_id = a.user_group_id WHERE um.user_id = $1)`

// publicSite : le site n'est pas en mode privé (sous-requête). Hors mode privé, tout ce qui est public se lit sans compte.
const publicSite = `NOT EXISTS (SELECT 1 FROM app_settings ps WHERE ps.key = 'private' AND ps.value = 'true')`

// publicDomain : le domaine d (alias d) se lit sans compte.
const publicDomain = openDomain + ` AND ` + publicSite

// AccountCerts : les alertes de certificat (names faux) ou de nom de domaine (names vrai) que ce compte n'a pas encore reçues.
func (s *Store) AccountCerts(ctx context.Context, uid model.ID, names bool) ([]CertNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+certCols+`, users u
		WHERE u.id = $1 AND u.alert_mail AND (a.kind = 'domain') = $3 AND a.created_at >= COALESCE(u.alert_mail_since, now()) AND a.created_at > $2
		  AND NOT `+suspendedDomain+`
		  AND (d.id IN `+userDomains+` OR (u.alert_public AND a.created_at >= COALESCE(u.alert_public_since, now()) AND `+publicDomain+`))
		  AND NOT EXISTS (SELECT 1 FROM user_cert_deliveries x WHERE x.user_id = $1 AND x.cert_alert_id = a.id)
		ORDER BY d.name, m.name, a.id`, uid, time.Now().Add(-certWindow), names)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCerts(rows)
}

// RecordAccountCerts note les alertes de certificat ou de nom de domaine qu'un compte a reçues.
func (s *Store) RecordAccountCerts(ctx context.Context, uid model.ID, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO user_cert_deliveries (user_id, cert_alert_id)
		SELECT $1, i FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, uid, ids)
	return err
}

// AccountGroupNotices : les ouvertures et fermetures d'incidents de groupe, pour les groupes de domaines ouverts à ses groupes.
func (s *Store) AccountGroupNotices(ctx context.Context, uid model.ID) ([]GroupNotice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.group_id, g.name, i.kind, i.started_at, i.resolved_at, i.closed_reason, i.detail,
			NOT EXISTS (SELECT 1 FROM user_group_deliveries x WHERE x.user_id = $1 AND x.group_incident_id = i.id AND x.event = 'open'),
			i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM user_group_deliveries x WHERE x.user_id = $1 AND x.group_incident_id = i.id AND x.event = 'resolve'),
			g.alert_down, g.alert_slow, `+groupPath+`
		FROM users u, group_incidents i JOIN domain_groups g ON g.id = i.group_id
		WHERE u.id = $1 AND u.alert_mail AND ((i.kind = 'down' AND g.alert_down) OR (i.kind = 'slow' AND g.alert_slow))
		  AND i.started_at >= COALESCE(u.alert_mail_since, now()) AND i.started_at > $2
		  AND i.closed_reason <> '`+model.ClosedSuspended+`'
		  AND (g.id IN (SELECT t.group_id FROM domain_group_tree t JOIN user_group_access a ON a.group_id = t.ancestor_id
		                JOIN user_group_members um ON um.user_group_id = a.user_group_id WHERE um.user_id = $1)
		       OR (u.alert_public AND i.started_at >= COALESCE(u.alert_public_since, now()) AND `+publicSite+`))
		  AND (NOT EXISTS (SELECT 1 FROM user_group_deliveries x WHERE x.user_id = $1 AND x.group_incident_id = i.id AND x.event = 'open')
		       OR (i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM user_group_deliveries x WHERE x.user_id = $1 AND x.group_incident_id = i.id AND x.event = 'resolve')))
		ORDER BY lower(g.name), i.id`, uid, time.Now().Add(-accountWindow))
	if err != nil {
		return nil, err
	}
	return scanGroupNotices(rows)
}

// RecordAccountGroupDeliveries note les incidents de groupe qu'un compte a reçus.
func (s *Store) RecordAccountGroupDeliveries(ctx context.Context, uid model.ID, opens, resolves []model.ID) error {
	for event, ids := range map[string][]model.ID{"open": opens, "resolve": resolves} {
		if len(ids) == 0 {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO user_group_deliveries (user_id, group_incident_id, event)
			SELECT $1, i, $3 FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, uid, ids, event); err != nil {
			return err
		}
	}
	return nil
}
