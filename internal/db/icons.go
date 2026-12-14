package db

import (
	"context"
	"time"

	"monitoring/internal/model"
)

// Icônes des domaines (favicons). L'image est dans domain_icons, à part de domains : les listes de domaines n'y touchent pas.

// IconInfo : ce qu'on sait de l'icône d'un domaine, sans l'image (voir IconImage).
type IconInfo struct {
	URL     string // adresse de l'image, trouvée sur le site ou saisie
	Manual  bool   // saisie à la main : jamais remplacée par la recherche automatique
	Version int64  // 0 = pas d'image ; sinon change avec l'image
}

// IconInfos retourne l'icône de chaque domaine demandé (absent de la table : pas de recherche faite).
func (s *Store) IconInfos(ctx context.Context, domainIDs []model.ID) (map[model.ID]IconInfo, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT domain_id, url, manual,
		CASE WHEN data IS NULL THEN 0 ELSE extract(epoch FROM updated_at)::bigint END
		FROM domain_icons WHERE domain_id = ANY($1)`, domainIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[model.ID]IconInfo{}
	for rows.Next() {
		var (
			id model.ID
			i  IconInfo
		)
		if err := rows.Scan(&id, &i.URL, &i.Manual, &i.Version); err != nil {
			return nil, err
		}
		out[id] = i
	}
	return out, rows.Err()
}

// IconImage lit l'image d'un domaine ; sql.ErrNoRows (introuvable) s'il n'en a pas.
func (s *Store) IconImage(ctx context.Context, domainID model.ID) (data []byte, contentType string, updated time.Time, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT data, content_type, updated_at FROM domain_icons
		WHERE domain_id = $1 AND data IS NOT NULL`, domainID).Scan(&data, &contentType, &updated)
	return
}

// SaveIcon enregistre l'icône d'un domaine. Une icône trouvée automatiquement ne remplace jamais une icône saisie à la main.
// La date de changement (qui versionne l'adresse servie) ne bouge que si l'image change : le cache des navigateurs reste valide.
func (s *Store) SaveIcon(ctx context.Context, domainID model.ID, ic model.Icon, manual bool) error {
	_, err := s.DB.ExecContext(ctx, saveIconSQL, domainID, ic.URL, manual, ic.ContentType, ic.Data)
	return err
}

// saveIconSQL : $1 domaine, $2 adresse, $3 saisie à la main, $4 type, $5 image.
const saveIconSQL = `INSERT INTO domain_icons (domain_id, url, manual, content_type, data)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (domain_id) DO UPDATE SET url = EXCLUDED.url, manual = EXCLUDED.manual,
			content_type = EXCLUDED.content_type, data = EXCLUDED.data, checked_at = now(),
			updated_at = CASE WHEN domain_icons.data IS DISTINCT FROM EXCLUDED.data THEN now() ELSE domain_icons.updated_at END
		WHERE NOT domain_icons.manual OR EXCLUDED.manual`

// IconNotFound note qu'une recherche n'a rien trouvé. L'ancienne icône éventuelle est gardée : un site momentanément
// injoignable ne doit pas faire perdre l'icône déjà connue.
func (s *Store) IconNotFound(ctx context.Context, domainID model.ID) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO domain_icons (domain_id) VALUES ($1)
		ON CONFLICT (domain_id) DO UPDATE SET checked_at = now()`, domainID)
	return err
}

// ClearIcon oublie l'icône d'un domaine (saisie à la main ou trouvée) : la prochaine recherche repart de zéro.
func (s *Store) ClearIcon(ctx context.Context, domainID model.ID) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM domain_icons WHERE domain_id = $1`, domainID)
	return err
}

// NeedsIcon dit si la recherche automatique doit tourner pour ce domaine : aucune recherche faite, ou rien trouvé.
func (s *Store) NeedsIcon(ctx context.Context, domainID model.ID) (bool, error) {
	var has bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM domain_icons WHERE domain_id = $1 AND (manual OR data IS NOT NULL))
		OR EXISTS (SELECT 1 FROM domains WHERE id = $1 AND space_id IS NOT NULL)`,
		domainID).Scan(&has)
	return !has, err
}

// HasNoIcon : le domaine n'a encore aucune icône (trouvée ou saisie), qu'il soit du site ou d'un espace.
func (s *Store) HasNoIcon(ctx context.Context, domainID model.ID) (bool, error) {
	var has bool
	err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM domain_icons WHERE domain_id = $1 AND (manual OR data IS NOT NULL))`, domainID).Scan(&has)
	return !has, err
}

// IconTarget : un domaine dont l'icône est à (re)chercher, avec l'URL d'une de ses pages.
type IconTarget struct {
	DomainID model.ID
	PageURL  string
}

// Délais de renouvellement des icônes trouvées automatiquement.
const (
	iconRefreshFound   = "7 days" // le site a une icône : on la relit chaque semaine, au cas où il l'aurait changée
	iconRefreshMissing = "1 day"  // pas d'icône trouvée : on réessaie chaque jour (site momentanément injoignable…)
)

// IconsToRefresh retourne les domaines à traiter : jamais cherchés, ou dont la dernière recherche est assez ancienne.
// Les icônes saisies à la main ne sont jamais relues. Les domaines jamais cherchés passent en premier.
func (s *Store) IconsToRefresh(ctx context.Context, limit int) ([]IconTarget, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT d.id, m.url
		FROM domains d
		JOIN LATERAL (SELECT url FROM monitors WHERE domain_id = d.id ORDER BY enabled DESC, id LIMIT 1) m ON true
		LEFT JOIN domain_icons i ON i.domain_id = d.id
		WHERE d.space_id IS NULL AND (i.domain_id IS NULL
		   OR (NOT i.manual AND i.checked_at < now() - CASE WHEN i.data IS NULL THEN interval '`+iconRefreshMissing+`' ELSE interval '`+iconRefreshFound+`' END))
		ORDER BY i.checked_at NULLS FIRST, d.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IconTarget
	for rows.Next() {
		var t IconTarget
		if err := rows.Scan(&t.DomainID, &t.PageURL); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
