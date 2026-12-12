package db

import (
	"context"
	"time"

	"monitoring/internal/model"
)

// Expiration des noms de domaine : la date de fin est lue chaque jour dans l'annuaire RDAP (voir internal/rdap), puis
// comparée aux seuils orange et rouge (Paramètres > Notifications > Alertes). L'alerte suit le même circuit que celle du
// certificat : table cert_alerts (kind = domain), mails et canaux.

// Statuts d'une lecture (domains.expiry_status).
const (
	ExpiryOK          = ""
	ExpiryNoDate      = "nodate"
	ExpiryUnsupported = "unsupported"
	ExpiryError       = "error"
)

// DomainDue : un domaine dont la date de fin est à relire.
type DomainDue struct {
	ID   model.ID
	Name string
}

// DomainsDueForExpiry : au plus `limit` domaines surveillés dont la date n'a pas été lue depuis un jour (une heure après
// une erreur, une semaine quand le registre ne publie rien), les plus anciens d'abord.
func (s *Store) DomainsDueForExpiry(ctx context.Context, limit int) ([]DomainDue, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, d.name FROM domains d
		WHERE d.space_id IS NULL AND EXISTS (SELECT 1 FROM monitors m WHERE m.domain_id = d.id AND m.enabled)
		  AND (d.expiry_checked_at IS NULL OR d.expiry_checked_at < now() - CASE d.expiry_status
			WHEN 'error' THEN interval '1 hour' WHEN '' THEN interval '1 day' ELSE interval '7 days' END)
		ORDER BY d.expiry_checked_at NULLS FIRST, d.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DomainDue
	for rows.Next() {
		var d DomainDue
		if err := rows.Scan(&d.ID, &d.Name); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// SetDomainExpiry range le résultat d'une lecture. Après une erreur, la date connue est gardée : un registre en panne ne
// l'efface pas.
func (s *Store) SetDomainExpiry(ctx context.Context, id model.ID, expires *time.Time, status string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE domains SET expiry_checked_at = now(), expiry_status = $3,
		expires_at = CASE WHEN $3 = 'error' THEN expires_at ELSE $2 END WHERE id = $1`, id, expires, status)
	return err
}

// AddDomainExpiryAlerts note les alertes des domaines sous un seuil : une par domaine, par date de fin et par niveau,
// pour les domaines qui ont une URL active dont les alertes de panne sont activées. Retourne le nombre d'alertes nouvelles.
func (s *Store) AddDomainExpiryAlerts(ctx context.Context, g model.AlertGlobals) (int64, error) {
	if !g.DomainAlerts {
		return 0, nil
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO cert_alerts (kind, domain_id, not_after, level)
		SELECT 'domain', d.id, d.expires_at,
			CASE WHEN d.expires_at <= now() + $1 * interval '1 day' THEN 'crit' ELSE 'warn' END
		FROM domains d
		WHERE d.space_id IS NULL AND d.expires_at IS NOT NULL AND d.expires_at <= now() + $2 * interval '1 day'
		  AND d.expires_at > now() - interval '30 days'
		  AND EXISTS (SELECT 1 FROM monitors m WHERE m.domain_id = d.id AND m.enabled AND m.alert_enabled)
		ON CONFLICT DO NOTHING`, g.DomainCritDays, g.DomainWarnDays)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
