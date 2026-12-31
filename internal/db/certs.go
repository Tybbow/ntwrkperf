package db

import (
	"context"
	"encoding/json"
	"time"

	"monitoring/internal/model"
)

// Certificats des destinations https que rencontrent les mesures (table monitor_certs, voir schema.sql) : une ligne par destination,
// pas une par mesure.

// CertKept : une destination que les contrôles d'une URL n'ont plus rencontrée depuis ce temps est oubliée. Un site qui redirige
// tantôt vers un hôte, tantôt vers un autre garde ainsi les deux.
const CertKept = 24 * time.Hour

// SaveCerts retient les certificats rencontrés par une mesure de m et oublie les destinations trop anciennes. Rien n'est retenu si l'URL
// a été modifiée depuis que m a été lue : ces certificats sont peut-être ceux de son ancienne adresse.
func (s *Store) SaveCerts(ctx context.Context, m model.Monitor, certs []model.DestCert, at time.Time) error {
	if len(certs) > 0 {
		raw, err := json.Marshal(certs)
		if err != nil {
			return err
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO monitor_certs (monitor_id, host, port, step, issuer, not_after, sha256, refused, seen_at)
			SELECT m.id, c.host, c.port, c.step, c.issuer, c.not_after, c.sha256, COALESCE(c.refused, false), $3
			FROM monitors m, jsonb_to_recordset($4::jsonb)
				AS c(host text, port text, step smallint, issuer text, not_after timestamptz, sha256 text, refused boolean)
			WHERE m.id = $1 AND m.updated_at = $2
			ON CONFLICT (monitor_id, host, port) DO UPDATE SET step = EXCLUDED.step, issuer = EXCLUDED.issuer,
				not_after = EXCLUDED.not_after, sha256 = EXCLUDED.sha256, refused = EXCLUDED.refused, seen_at = EXCLUDED.seen_at`,
			m.ID, m.UpdatedAt, at, raw); err != nil {
			return err
		}
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM monitor_certs WHERE monitor_id = $1 AND seen_at < $2`, m.ID, at.Add(-CertKept))
	return err
}

// MonitorCerts : les destinations https de ces URL, dans l'ordre de leur parcours.
func (s *Store) MonitorCerts(ctx context.Context, ids []model.ID) (map[model.ID][]model.DestCert, error) {
	return s.destCerts(ctx, `SELECT monitor_id, step, host, port, issuer, not_after, sha256, refused, seen_at FROM monitor_certs
		WHERE monitor_id = ANY($1) ORDER BY monitor_id, step, host, port`, ids)
}

// NearestCerts : pour chacune de ces URL, le certificat qui prend fin le premier parmi ses destinations https. Refused vaut pour
// toutes : vrai si l'une d'elles a présenté un certificat refusé.
func (s *Store) NearestCerts(ctx context.Context, ids []model.ID) (map[model.ID]model.DestCert, error) {
	all, err := s.destCerts(ctx, `SELECT DISTINCT ON (monitor_id) monitor_id, step, host, port, issuer, not_after, sha256,
			bool_or(refused) OVER (PARTITION BY monitor_id), seen_at
		FROM monitor_certs WHERE monitor_id = ANY($1) ORDER BY monitor_id, not_after, step`, ids)
	out := make(map[model.ID]model.DestCert, len(all))
	for id, l := range all {
		out[id] = l[0]
	}
	return out, err
}

func (s *Store) destCerts(ctx context.Context, query string, ids []model.ID) (map[model.ID][]model.DestCert, error) {
	rows, err := s.DB.QueryContext(ctx, query, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID][]model.DestCert{}
	for rows.Next() {
		var id model.ID
		var c model.DestCert
		if err := rows.Scan(&id, &c.Step, &c.Host, &c.Port, &c.Issuer, &c.NotAfter, &c.SHA256, &c.Refused, &c.SeenAt); err != nil {
			return nil, err
		}
		out[id] = append(out[id], c)
	}
	return out, rows.Err()
}
