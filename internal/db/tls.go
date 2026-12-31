package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"monitoring/internal/model"
)

// Inspections TLS (tables tls_reports et tls_changes, voir schema.sql).

// TLSState : ce que le checker sait d'une inspection, pour décider de la refaire.
type TLSState struct {
	CheckedAt time.Time
	LeafSHA   string
	Failed    bool // la dernière inspection a échoué
}

// TLSStates : l'état de toutes les inspections.
func (s *Store) TLSStates(ctx context.Context) (map[model.TLSKey]TLSState, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT host, port, target_ip, checked_at, leaf_sha256, last_error <> '' FROM tls_reports`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.TLSKey]TLSState{}
	for rows.Next() {
		var k model.TLSKey
		var st TLSState
		if err := rows.Scan(&k.Host, &k.Port, &k.TargetIP, &st.CheckedAt, &st.LeafSHA, &st.Failed); err != nil {
			return nil, err
		}
		out[k] = st
	}
	return out, rows.Err()
}

// SaveTLSReport enregistre une inspection. Réussie, elle remplace le rapport ; en échec, seule l'erreur est notée et le dernier
// rapport réussi reste. Quand le certificat servi n'a plus la même empreinte, le changement est noté et renvoyé.
func (s *Store) SaveTLSReport(ctx context.Context, k model.TLSKey, r model.TLSReport) (*model.TLSChange, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var oldSHA string
	var oldRaw []byte
	err = tx.QueryRowContext(ctx, `SELECT leaf_sha256, report FROM tls_reports WHERE host = $1 AND port = $2 AND target_ip = $3 FOR UPDATE`,
		k.Host, k.Port, k.TargetIP).Scan(&oldSHA, &oldRaw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if r.Error != "" || len(r.Chain) == 0 {
		msg := r.Error
		if msg == "" {
			msg = "aucun certificat reçu"
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO tls_reports (host, port, target_ip, checked_at, last_error) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (host, port, target_ip) DO UPDATE SET checked_at = EXCLUDED.checked_at, last_error = EXCLUDED.last_error`,
			k.Host, k.Port, k.TargetIP, r.CheckedAt, msg)
		if err != nil {
			return nil, err
		}
		return nil, tx.Commit()
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	leaf := r.Chain[0]
	if _, err := tx.ExecContext(ctx, `INSERT INTO tls_reports (host, port, target_ip, checked_at, report, leaf_sha256, last_error)
			VALUES ($1, $2, $3, $4, $5, $6, '')
		ON CONFLICT (host, port, target_ip) DO UPDATE SET checked_at = EXCLUDED.checked_at, report = EXCLUDED.report,
			leaf_sha256 = EXCLUDED.leaf_sha256, last_error = ''`,
		k.Host, k.Port, k.TargetIP, r.CheckedAt, raw, leaf.SHA256); err != nil {
		return nil, err
	}
	var change *model.TLSChange
	if oldSHA != "" && oldSHA != leaf.SHA256 {
		na := leaf.NotAfter
		change = &model.TLSChange{ChangedAt: r.CheckedAt, OldSHA256: oldSHA, NewSHA256: leaf.SHA256, NewIssuer: leaf.IssuerName(), NewNotAfter: &na}
		var old model.TLSReport
		if json.Unmarshal(oldRaw, &old) == nil && len(old.Chain) > 0 {
			ona := old.Chain[0].NotAfter
			change.OldIssuer, change.OldNotAfter = old.Chain[0].IssuerName(), &ona
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tls_changes (host, port, target_ip, changed_at, old_sha256, new_sha256,
				old_issuer, new_issuer, old_not_after, new_not_after) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			k.Host, k.Port, k.TargetIP, change.ChangedAt, change.OldSHA256, change.NewSHA256, change.OldIssuer, change.NewIssuer,
			change.OldNotAfter, change.NewNotAfter); err != nil {
			return nil, err
		}
	}
	return change, tx.Commit()
}

// MonitorTLS : l'inspection de l'hôte d'une URL (report nil si elle n'a jamais réussi), l'erreur de la dernière si elle a
// échoué, et les derniers changements de certificat, du plus récent au plus ancien.
type MonitorTLS struct {
	Report    *model.TLSReport  `json:"report"`
	LastError string            `json:"last_error,omitempty"`
	CheckedAt *time.Time        `json:"checked_at"`
	Changes   []model.TLSChange `json:"changes"`
}

const tlsChangesShown = 10

func (s *Store) MonitorTLS(ctx context.Context, m model.Monitor) (MonitorTLS, error) {
	out := MonitorTLS{Changes: []model.TLSChange{}}
	k, ok := model.TLSKeyOf(m)
	if !ok {
		return out, nil
	}
	var raw []byte
	var at time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT checked_at, report, last_error FROM tls_reports WHERE host = $1 AND port = $2 AND target_ip = $3`,
		k.Host, k.Port, k.TargetIP).Scan(&at, &raw, safeError{&out.LastError})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return out, nil
	case err != nil:
		return out, err
	}
	out.CheckedAt = &at
	if len(raw) > 0 {
		var r model.TLSReport
		if err := json.Unmarshal(raw, &r); err != nil {
			return out, err
		}
		out.Report = &r
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT changed_at, old_sha256, new_sha256, old_issuer, new_issuer, old_not_after, new_not_after
		FROM tls_changes WHERE host = $1 AND port = $2 AND target_ip = $3 ORDER BY changed_at DESC, id DESC LIMIT $4`,
		k.Host, k.Port, k.TargetIP, tlsChangesShown)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var c model.TLSChange
		if err := rows.Scan(&c.ChangedAt, &c.OldSHA256, &c.NewSHA256, &c.OldIssuer, &c.NewIssuer, &c.OldNotAfter, &c.NewNotAfter); err != nil {
			return out, err
		}
		out.Changes = append(out.Changes, c)
	}
	return out, rows.Err()
}

// TLSSummaries : le résumé de chaque inspection réussie.
func (s *Store) TLSSummaries(ctx context.Context) (map[model.TLSKey]model.TLSSummary, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT host, port, target_ip, report->'findings', (report->'chain'->0->>'not_after')::timestamptz
		FROM tls_reports WHERE report IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.TLSKey]model.TLSSummary{}
	for rows.Next() {
		var k model.TLSKey
		var raw []byte
		var na sql.NullTime
		if err := rows.Scan(&k.Host, &k.Port, &k.TargetIP, &raw, &na); err != nil {
			return nil, err
		}
		var fs []model.Finding
		_ = json.Unmarshal(raw, &fs)
		sum := model.TLSSummary{Hosts: 1}
		if na.Valid {
			t := na.Time
			sum.NotAfter = &t
		}
		for _, f := range fs {
			switch f.Level {
			case "crit":
				sum.Worst, sum.Findings = "crit", sum.Findings+1
			case "warn":
				if sum.Worst == "" {
					sum.Worst = "warn"
				}
				sum.Findings++
			}
		}
		out[k] = sum
	}
	return out, rows.Err()
}

// PurgeTLS : les inspections qu'aucune URL ne refait depuis 30 jours, et les changements de plus d'un an.
func (s *Store) PurgeTLS(ctx context.Context) error {
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM tls_reports WHERE checked_at < now() - interval '30 days'`); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM tls_changes WHERE changed_at < now() - interval '1 year'`)
	return err
}

// AddCertChangeAlert note que le certificat de host a changé d'autorité (level changed) : une fois par domaine et par nouveau
// certificat.
func (s *Store) AddCertChangeAlert(ctx context.Context, monitorID model.ID, host string, notAfter time.Time, detail string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO cert_alerts (monitor_id, not_after, level, detail, host)
		SELECT d.id, $2, $3, $4, $5 FROM monitors d WHERE d.id = $1 AND NOT EXISTS (`+sameCertAlert+`)
		ON CONFLICT DO NOTHING`, monitorID, notAfter, "changed", detail, host)
	return err
}
