package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"monitoring/internal/i18n"
	"monitoring/internal/model"
)

// Réglages de l'application et statistiques de l'espace d'administration.

const (
	settingPresentation = "presentation"
	settingPrivate      = "private"
	settingLanguage     = "language"
)

// Language : la langue par défaut du site (fr, en, de, es ou pt) ; le français tant qu'aucune n'est choisie.
func (s *Store) Language(ctx context.Context) (string, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, settingLanguage).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return i18n.Default, nil
	}
	return i18n.Pick(v, ""), err
}

// SetLanguage règle la langue par défaut du site (code d'une langue gérée).
func (s *Store) SetLanguage(ctx context.Context, code string) error {
	if !i18n.Valid(code) {
		return errors.New("langue inconnue")
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, settingLanguage, code)
	return err
}

// Presentation : la page d'accueil est-elle la page de présentation (mode public) ? Faux par défaut (mode interne).
func (s *Store) Presentation(ctx context.Context) (bool, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, settingPresentation).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return v == "true", err
}

// SetPresentation active ou désactive la page de présentation. Refusé en mode privé, qui n'en a pas.
func (s *Store) SetPresentation(ctx context.Context, on bool) error {
	return s.SetSiteMode(ctx, nil, &on)
}

// Private : le site est-il en mode privé (connexion obligatoire, chacun ne voit que son périmètre) ? Faux par défaut.
func (s *Store) Private(ctx context.Context) (bool, error) {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, settingPrivate).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return v == "true", err
}

// SetPrivate active ou désactive le mode privé. Le mode privé n'a pas de page de présentation.
func (s *Store) SetPrivate(ctx context.Context, on bool) error {
	return s.SetSiteMode(ctx, &on, nil)
}

// SetSiteMode change le mode privé et la page de présentation (nil : inchangé) d'un bloc, sous verrou : le mode privé n'a
// jamais de page de présentation, même face à deux changements simultanés ou à une panne entre deux écritures.
func (s *Store) SetSiteMode(ctx context.Context, private, presentation *bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(727276)`); err != nil {
		return err
	}
	isPrivate := false
	if private != nil {
		isPrivate = *private
	} else {
		var v string
		err := tx.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = $1`, settingPrivate).Scan(&v)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		isPrivate = v == "true"
	}
	if isPrivate && presentation != nil && *presentation {
		return invalid("le mode privé n'a pas de page de présentation")
	}
	set := func(key string, on bool) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO app_settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`, key, strconv.FormatBool(on))
		return err
	}
	if private != nil {
		if err := set(settingPrivate, *private); err != nil {
			return err
		}
	}
	switch {
	case isPrivate:
		err = set(settingPresentation, false)
	case presentation != nil:
		err = set(settingPresentation, *presentation)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// estimatedChecks : nombre de mesures d'après les statistiques de PostgreSQL (instantané, même sur des millions de
// lignes) ; jamais inférieur au nombre réel des dernières 24 h, pour une base trop récente pour avoir des statistiques.
func (s *Store) estimatedChecks(ctx context.Context, last24h int64) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(sum(GREATEST(c.reltuples, 0)), 0)::bigint
		FROM pg_partition_tree('checks') t JOIN pg_class c ON c.oid = t.relid WHERE t.isleaf`).Scan(&n)
	if last24h > n {
		n = last24h
	}
	return n, err
}

// SiteInfo : les compteurs publics de la page de présentation, et le mode.
func (s *Store) SiteInfo(ctx context.Context) (model.SiteInfo, error) {
	var in model.SiteInfo
	var err error
	if in.Presentation, err = s.Presentation(ctx); err != nil {
		return in, err
	}
	if in.Language, err = s.Language(ctx); err != nil {
		return in, err
	}
	if in.Private, err = s.Private(ctx); err != nil {
		return in, err
	}
	if in.Views, in.DefaultView, err = s.Views(ctx); err != nil {
		return in, err
	}
	if in.Dependencies, err = s.Dependencies(ctx); err != nil {
		return in, err
	}
	var last24h int64
	// Domaines et URL visibles de tous (ceux du site, et ceux des espaces rendus publics) : la page de présentation ne dit rien
	// des espaces privés. Le nombre de mesures reste celui de tout le service.
	if err = s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM domains WHERE space_id IS NULL OR is_public),
		(SELECT COUNT(*) FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE d.space_id IS NULL OR d.is_public),
		(SELECT COUNT(*) FROM checks WHERE checked_at > now() - interval '24 hours')`).Scan(&in.Domains, &in.Monitors, &last24h); err != nil {
		return in, err
	}
	in.Checks, err = s.estimatedChecks(ctx, last24h)
	return in, err
}

// AdminStats : les chiffres du tableau de bord de l'administration.
func (s *Store) AdminStats(ctx context.Context) (model.AdminStats, error) {
	var a model.AdminStats
	var err error
	if a.Presentation, err = s.Presentation(ctx); err != nil {
		return a, err
	}
	if err = s.DB.QueryRowContext(ctx, `SELECT
		(SELECT COUNT(*) FROM domains),
		(SELECT COUNT(*) FROM monitors),
		(SELECT COUNT(*) FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.enabled AND NOT `+suspendedDomain+`),
		(SELECT MIN(m.interval_seconds) FROM monitors m JOIN domains d ON d.id = m.domain_id WHERE m.enabled AND NOT `+suspendedDomain+`),
		(SELECT COUNT(*) FROM checks WHERE checked_at > now() - interval '24 hours'),
		(SELECT MAX(checked_at) FROM checks WHERE checked_at > now() - interval '24 hours'),
		(SELECT COUNT(*) FROM incidents WHERE resolved_at IS NULL),
		(SELECT COUNT(*) FROM incidents WHERE resolved_at IS NULL AND kind = 'down'),
		(SELECT COUNT(*) FROM incidents WHERE resolved_at IS NULL AND kind = 'slow'),
		(SELECT COUNT(*) FROM incidents WHERE started_at > now() - interval '24 hours'),
		(SELECT COUNT(*) FROM subscribers),
		(SELECT COUNT(*) FROM subscribers WHERE confirmed_at IS NOT NULL),
		pg_database_size(current_database())`).
		Scan(&a.Domains, &a.Monitors.Total, &a.Monitors.Active, &a.FastestInterval, &a.Checks.Last24h, &a.LastCheckAt,
			&a.Incidents.Open, &a.Incidents.OpenDown, &a.Incidents.OpenSlow, &a.Incidents.Last24h,
			&a.Subscribers.Total, &a.Subscribers.Confirmed, &a.DatabaseBytes); err != nil {
		return a, err
	}
	a.Monitors.Paused = a.Monitors.Total - a.Monitors.Active
	a.Subscribers.Pending = a.Subscribers.Total - a.Subscribers.Confirmed
	a.Checks.Total, err = s.estimatedChecks(ctx, a.Checks.Last24h)
	return a, err
}

// TableSize : ce qu'occupe une table (index et données stockées à part comprises).
type TableSize struct {
	Name       string `json:"name"`
	Rows       int64  `json:"rows"` // estimation de PostgreSQL, ou nombre exact pour une petite table
	Bytes      int64  `json:"bytes"`
	Partitions int    `json:"partitions"` // pour une table partitionnée (les mesures) : le nombre de partitions
}

// TableSizes : la taille de chaque table de la base, de la plus grosse à la plus petite. Une table partitionnée compte
// pour une seule ligne (la somme de ses partitions).
func (s *Store) TableSizes(ctx context.Context) ([]TableSize, error) {
	// pg_partition_tree ne dit rien d'une table ordinaire : elle est comptée par elle-même.
	rows, err := s.DB.QueryContext(ctx, `SELECT c.relname,
			COALESCE(sum(pg_total_relation_size(m.relid)), 0)::bigint,
			COALESCE(sum(GREATEST(l.reltuples, 0)), 0)::bigint,
			count(*) FILTER (WHERE m.is_part)::int
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		CROSS JOIN LATERAL (
			SELECT c.oid AS relid, false AS is_part WHERE c.relkind <> 'p'
			UNION ALL SELECT t.relid, true FROM pg_partition_tree(c.oid) t WHERE t.isleaf
		) m
		JOIN pg_class l ON l.oid = m.relid
		WHERE n.nspname = current_schema() AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		GROUP BY c.relname ORDER BY 2 DESC, 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableSize
	for rows.Next() {
		var t TableSize
		if err := rows.Scan(&t.Name, &t.Bytes, &t.Rows, &t.Partitions); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Une petite table n'a souvent pas encore de statistiques : on la compte pour de vrai.
	for i := range out {
		if out[i].Bytes < 64<<20 {
			if err := s.DB.QueryRowContext(ctx, `SELECT count(*) FROM `+pgIdent(out[i].Name)).Scan(&out[i].Rows); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// pgIdent met un nom de table entre guillemets (il vient du catalogue de PostgreSQL, jamais d'une saisie).
func pgIdent(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// Affichages proposés (Paramètres > Site > Affichages), gardés dans app_settings sous la clé « views ».
const settingViews = "views"

type viewsSetting struct {
	Enabled []string `json:"enabled"`
	Default string   `json:"default"`
}

// Views : les affichages proposés et celui par défaut. Rien d'enregistré : tous, la liste par défaut. Un affichage inconnu
// (retiré d'une version) est ignoré.
func (s *Store) Views(ctx context.Context) ([]string, string, error) {
	raw, found, err := s.Setting(ctx, settingViews)
	if err != nil || !found {
		return slices.Clone(model.AllViews), "liste", err
	}
	var v viewsSetting
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return slices.Clone(model.AllViews), "liste", nil
	}
	enabled := []string{}
	for _, name := range model.AllViews { // dans l'ordre des boutons
		if slices.Contains(v.Enabled, name) {
			enabled = append(enabled, name)
		}
	}
	if len(enabled) == 0 {
		enabled = slices.Clone(model.AllViews)
	}
	if !slices.Contains(enabled, v.Default) {
		v.Default = enabled[0]
	}
	return enabled, v.Default, nil
}

// SetViews enregistre les affichages proposés : au moins un, connus, et celui par défaut parmi eux.
func (s *Store) SetViews(ctx context.Context, enabled []string, def string) error {
	if len(enabled) == 0 {
		return invalid("il faut garder au moins un affichage")
	}
	for _, v := range enabled {
		if !slices.Contains(model.AllViews, v) {
			return invalid("affichage inconnu : " + v + " (" + strings.Join(model.AllViews, ", ") + ")")
		}
	}
	if !slices.Contains(enabled, def) {
		return invalid("l'affichage par défaut doit être l'un des affichages proposés")
	}
	raw, err := json.Marshal(viewsSetting{Enabled: enabled, Default: def})
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, settingViews, string(raw))
}

// HiddenViews : les affichages qu'un compte a masqués pour lui.
func (s *Store) HiddenViews(ctx context.Context, uid model.ID) ([]string, error) {
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT array_to_string(hidden_views, ',') FROM users WHERE id = $1`, uid).Scan(&raw)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, v := range strings.Split(raw, ",") {
		if slices.Contains(model.AllViews, v) {
			out = append(out, v)
		}
	}
	return out, nil
}

// SetHiddenViews enregistre les affichages qu'un compte masque (des affichages connus ; la page garde toujours au moins un de
// ceux que le site propose, même s'il les masque tous).
func (s *Store) SetHiddenViews(ctx context.Context, uid model.ID, views []string) error {
	clean := []string{}
	for _, v := range views {
		if !slices.Contains(model.AllViews, v) {
			return invalid("affichage inconnu : " + v + " (" + strings.Join(model.AllViews, ", ") + ")")
		}
		if !slices.Contains(clean, v) {
			clean = append(clean, v)
		}
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET hidden_views = string_to_array($2, ',') WHERE id = $1`, uid, strings.Join(clean, ","))
	return err
}

// ResetHiddenViews : tous les comptes revoient tous les affichages proposés (Paramètres > Site public > Affichages).
func (s *Store) ResetHiddenViews(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE users SET hidden_views = '{}' WHERE hidden_views <> '{}'`)
	return err
}
