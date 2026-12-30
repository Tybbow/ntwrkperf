package db

import (
	"database/sql"

	"monitoring/internal/redact"
)

// safeError lit une colonne d'erreur en retirant ce qui peut porter un secret. Les messages enregistrés depuis cette règle sont
// déjà nettoyés par la sonde ; ceux d'avant le sont ici, sans réécrire la base. Toute lecture d'une erreur de mesure, d'incident
// ou d'inspection passe par ce type.
type safeError struct{ dst *string }

func (e safeError) Scan(v any) error {
	var s sql.NullString
	if err := s.Scan(v); err != nil {
		return err
	}
	*e.dst = redact.Error(s.String)
	return nil
}
