package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/model"
)

// Canaux d'alerte : voir la table channels. La configuration (adresse, jetons) est chiffrée avec SECRETS_KEY, comme les
// identifiants de connexion des URL.

// ChannelInput : création ou modification. À la modification, voir MergedConfig pour les champs laissés vides dans Config.
type ChannelInput struct {
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Enabled    bool           `json:"enabled"`
	AllDomains bool           `json:"all_domains"`
	DomainIDs  []model.ID     `json:"domain_ids"`
	GroupIDs   []model.ID     `json:"group_ids"`
	Config     channel.Config `json:"config"`
}

func (in *ChannelInput) clean() error {
	in.Name, in.Kind = strings.TrimSpace(in.Name), strings.TrimSpace(in.Kind)
	switch {
	case in.Name == "":
		return invalid("le nom du canal est obligatoire")
	case len(in.Name) > 80:
		return invalid("nom trop long (80 caractères au plus)")
	case !validKind(in.Kind):
		return invalid("type inconnu (webhook, slack, discord, teams, telegram, ntfy, jira ou servicenow)")
	case !in.AllDomains && len(in.DomainIDs) == 0 && len(in.GroupIDs) == 0:
		return invalid("choisissez au moins un domaine ou un groupe, ou tous les domaines")
	}
	if in.AllDomains {
		in.DomainIDs, in.GroupIDs = nil, nil
	}
	return nil
}

func validKind(k string) bool {
	for _, x := range channel.Kinds {
		if x == k {
			return true
		}
	}
	return false
}

func (s *Store) sealConfig(c channel.Config) ([]byte, error) {
	raw, _ := json.Marshal(c)
	b, err := s.Secrets.Seal(raw)
	if err != nil {
		return nil, invalid(err.Error())
	}
	return b, nil
}

// ChannelConfig lit et déchiffre la configuration d'un canal.
func (s *Store) ChannelConfig(ctx context.Context, id model.ID) (kind string, cfg channel.Config, err error) {
	var sealed []byte
	if err = s.DB.QueryRowContext(ctx, `SELECT kind, config FROM channels WHERE id = $1`, id).Scan(&kind, &sealed); err != nil {
		return "", cfg, err
	}
	cfg, err = s.openConfig(sealed)
	return kind, cfg, err
}

func (s *Store) openConfig(sealed []byte) (cfg channel.Config, err error) {
	raw, err := s.Secrets.Open(sealed)
	if err != nil {
		return cfg, err
	}
	return cfg, json.Unmarshal(raw, &cfg)
}

const channelCols = `id, name, kind, enabled, all_domains, hint, last_attempt_at, last_sent_at, last_error, created_at`

func scanChannel(sc interface{ Scan(...any) error }) (model.Channel, error) {
	var c model.Channel
	var attempt, sent sql.NullTime
	err := sc.Scan(&c.ID, &c.Name, &c.Kind, &c.Enabled, &c.AllDomains, &c.Hint, &attempt, &sent, &c.LastError, &c.CreatedAt)
	if attempt.Valid {
		c.LastAttemptAt = &attempt.Time
	}
	if sent.Valid {
		c.LastSentAt = &sent.Time
	}
	c.Domains = []model.DomainRef{}
	c.Groups = []model.GroupRef{}
	return c, err
}

// ListChannels : tous les canaux, avec leurs domaines.
func (s *Store) ListChannels(ctx context.Context) ([]model.Channel, error) {
	return s.channels(ctx, ``)
}

func (s *Store) GetChannel(ctx context.Context, id model.ID) (model.Channel, error) {
	list, err := s.channels(ctx, `WHERE id = $1`, id)
	if err != nil {
		return model.Channel{}, err
	}
	if len(list) == 0 {
		return model.Channel{}, sql.ErrNoRows
	}
	return list[0], nil
}

func (s *Store) channels(ctx context.Context, where string, args ...any) ([]model.Channel, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+channelCols+` FROM channels `+where+` ORDER BY lower(name)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Channel{}
	pos := map[model.ID]int{}
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		pos[c.ID] = len(out)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	ds, err := s.DB.QueryContext(ctx, `SELECT cd.channel_id, d.id, d.name FROM channel_domains cd
		JOIN domains d ON d.id = cd.domain_id ORDER BY d.name`)
	if err != nil {
		return nil, err
	}
	defer ds.Close()
	for ds.Next() {
		var cid model.ID
		var d model.DomainRef
		if err := ds.Scan(&cid, &d.ID, &d.Name); err != nil {
			return nil, err
		}
		if i, ok := pos[cid]; ok {
			out[i].Domains = append(out[i].Domains, d)
		}
	}
	if err := ds.Err(); err != nil {
		return nil, err
	}
	gs, err := s.DB.QueryContext(ctx, `SELECT cg.channel_id, g.id, g.name FROM channel_groups cg
		JOIN domain_groups g ON g.id = cg.group_id ORDER BY lower(g.name)`)
	if err != nil {
		return nil, err
	}
	defer gs.Close()
	for gs.Next() {
		var cid model.ID
		var g model.GroupRef
		if err := gs.Scan(&cid, &g.ID, &g.Name); err != nil {
			return nil, err
		}
		if i, ok := pos[cid]; ok {
			out[i].Groups = append(out[i].Groups, g)
		}
	}
	return out, gs.Err()
}

func channelNameTaken(err error) error {
	if err != nil && strings.Contains(err.Error(), "channels_name_key") {
		return invalid("un canal porte déjà ce nom")
	}
	return err
}

func unknownDomain(err error) error {
	if err != nil && strings.Contains(err.Error(), "channel_domains_domain_id_fkey") {
		return invalid("domaine inconnu")
	}
	return err
}

func unknownGroup(err error) error {
	if err != nil && strings.Contains(err.Error(), "channel_groups_group_id_fkey") {
		return invalid("groupe inconnu")
	}
	return err
}

func setGroups(ctx context.Context, tx *sql.Tx, id model.ID, ids []model.ID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM channel_groups WHERE channel_id = $1`, id); err != nil {
		return err
	}
	for _, g := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel_groups (channel_id, group_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, g); err != nil {
			return unknownGroup(err)
		}
	}
	return nil
}

func setDomains(ctx context.Context, tx *sql.Tx, id model.ID, ids []model.ID) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM channel_domains WHERE channel_id = $1`, id); err != nil {
		return err
	}
	for _, d := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel_domains (channel_id, domain_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, id, d); err != nil {
			return unknownDomain(err)
		}
	}
	return nil
}

// CreateChannel enregistre un canal. SECRETS_KEY est nécessaire : sans elle, rien ne peut être chiffré.
func (s *Store) CreateChannel(ctx context.Context, in ChannelInput) (model.Channel, error) {
	if err := in.clean(); err != nil {
		return model.Channel{}, err
	}
	if err := in.Config.Clean(in.Kind); err != nil {
		return model.Channel{}, invalid(err.Error())
	}
	sealed, err := s.sealConfig(in.Config)
	if err != nil {
		return model.Channel{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Channel{}, err
	}
	defer tx.Rollback()
	var id model.ID
	err = tx.QueryRowContext(ctx, `INSERT INTO channels (name, kind, config, hint, enabled, all_domains)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, in.Name, in.Kind, sealed, in.Config.Hint(in.Kind), in.Enabled, in.AllDomains).Scan(&id)
	if err != nil {
		return model.Channel{}, channelNameTaken(err)
	}
	if err := setDomains(ctx, tx, id, in.DomainIDs); err != nil {
		return model.Channel{}, err
	}
	if err := setGroups(ctx, tx, id, in.GroupIDs); err != nil {
		return model.Channel{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Channel{}, err
	}
	return s.GetChannel(ctx, id)
}

// MergedConfig : la configuration saisie, complétée par celle d'un canal enregistré (channel.Config.Merge : un champ laissé vide garde sa
// valeur, un identifiant seulement pour la même destination). Une configuration enregistrée illisible ne complète rien : elle est à
// saisir en entier.
func (s *Store) MergedConfig(ctx context.Context, id model.ID, kind string, in channel.Config) (channel.Config, error) {
	stored, err := s.channelKind(ctx, id)
	if err != nil {
		return in, err
	}
	if stored != kind {
		return in, invalid("le type d'un canal ne se change pas : créez-en un autre")
	}
	_, cur, err := s.ChannelConfig(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return in, err
		}
		if full := in; full.Clean(kind) == nil {
			return in, nil
		}
		return in, invalid("la configuration enregistrée est illisible (" + err.Error() + ") : saisissez-la de nouveau, en entier")
	}
	cfg, err := in.Merge(kind, cur)
	if err != nil {
		return in, invalid(err.Error())
	}
	return cfg, nil
}

func (s *Store) channelKind(ctx context.Context, id model.ID) (kind string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT kind FROM channels WHERE id = $1`, id).Scan(&kind)
	return kind, err
}

// UpdateChannel modifie un canal (voir MergedConfig pour les champs laissés vides) ; le type ne change pas.
func (s *Store) UpdateChannel(ctx context.Context, id model.ID, in ChannelInput) (model.Channel, error) {
	if err := in.clean(); err != nil {
		return model.Channel{}, err
	}
	cfg, err := s.MergedConfig(ctx, id, in.Kind, in.Config)
	if err != nil {
		return model.Channel{}, err
	}
	if err := cfg.Clean(in.Kind); err != nil {
		return model.Channel{}, invalid(err.Error())
	}
	sealed, err := s.sealConfig(cfg)
	if err != nil {
		return model.Channel{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return model.Channel{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE channels SET name=$2, config=$3, hint=$4, enabled=$5, all_domains=$6 WHERE id=$1`,
		id, in.Name, sealed, cfg.Hint(in.Kind), in.Enabled, in.AllDomains)
	if err != nil {
		return model.Channel{}, channelNameTaken(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return model.Channel{}, sql.ErrNoRows
	}
	if err := setDomains(ctx, tx, id, in.DomainIDs); err != nil {
		return model.Channel{}, err
	}
	if err := setGroups(ctx, tx, id, in.GroupIDs); err != nil {
		return model.Channel{}, err
	}
	if err := tx.Commit(); err != nil {
		return model.Channel{}, err
	}
	return s.GetChannel(ctx, id)
}

func (s *Store) DeleteChannel(ctx context.Context, id model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM channels WHERE id = $1`, id)
	return rowsOrNotFound(res, err)
}

// SetChannelResult note le résultat du dernier envoi (message d'alerte ou test) : l'administration l'affiche.
func (s *Store) SetChannelResult(ctx context.Context, id model.ID, sendErr error) error {
	if sendErr == nil {
		_, err := s.DB.ExecContext(ctx, `UPDATE channels SET last_attempt_at = now(), last_sent_at = now(), last_error = '' WHERE id = $1`, id)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE channels SET last_attempt_at = now(), last_error = $2 WHERE id = $1`, id, sendErr.Error())
	return err
}

// ChannelJob : un canal prêt à envoyer. ConfigErr est renseignée quand la configuration est illisible (SECRETS_KEY
// absente ou changée) : ce canal échoue, les autres continuent.
type ChannelJob struct {
	model.Channel
	Config    channel.Config
	ConfigErr error
}

// EnabledChannels : les canaux actifs, configuration déchiffrée.
func (s *Store) EnabledChannels(ctx context.Context) ([]ChannelJob, error) {
	list, err := s.channels(ctx, `WHERE enabled`)
	if err != nil {
		return nil, err
	}
	out := make([]ChannelJob, 0, len(list))
	for _, c := range list {
		job := ChannelJob{Channel: c}
		_, job.Config, job.ConfigErr = s.ChannelConfig(ctx, c.ID)
		out = append(out, job)
	}
	return out, nil
}

// channelWindow : au-delà, un incident n'est plus annoncé à un canal qui n'a pas pu le recevoir (il serait périmé).
const channelWindow = 24 * time.Hour

// ChannelNotices : les ouvertures et fermetures d'incidents (pannes, et lenteurs des URL qui en alertent) que ce canal n'a pas encore reçues. Seuls comptent
// les incidents nés après la création du canal, et ceux des domaines qu'il suit.
func (s *Store) ChannelNotices(ctx context.Context, ch model.Channel) ([]Notice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, m.id, m.name, m.url, d.id, d.name, i.kind, i.started_at, i.resolved_at,
			i.closed_reason, i.last_error, m.failure_threshold,
			NOT EXISTS (SELECT 1 FROM channel_deliveries x WHERE x.channel_id = $1 AND x.incident_id = i.id AND x.event = 'open'),
			i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM channel_deliveries x WHERE x.channel_id = $1 AND x.incident_id = i.id AND x.event = 'resolve'),
			EXISTS (SELECT 1 FROM maintenance_occurrences o WHERE o.monitor_id = m.id AND o.status = 'planned' AND o.starts_at <= now()
			AND COALESCE(o.ended_at, o.ends_at) > now() AND `+notSuspended+`)
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id JOIN domains d ON d.id = m.domain_id
		WHERE ((i.kind = 'down' AND m.alert_enabled) OR (i.kind = 'slow' AND m.alert_slow)) AND i.started_at >= $2 AND i.started_at > $3 AND d.space_id IS NULL
		  AND ($4 OR d.id IN (SELECT domain_id FROM channel_domains WHERE channel_id = $1))
		  AND (NOT EXISTS (SELECT 1 FROM channel_deliveries x WHERE x.channel_id = $1 AND x.incident_id = i.id AND x.event = 'open')
		       OR (i.resolved_at IS NOT NULL AND NOT EXISTS (SELECT 1 FROM channel_deliveries x WHERE x.channel_id = $1 AND x.incident_id = i.id AND x.event = 'resolve')))
		ORDER BY d.name, m.name, i.id`, ch.ID, ch.CreatedAt, time.Now().Add(-channelWindow), ch.AllDomains)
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

// RecordDeliveries note ce qu'un canal a reçu : l'ouverture des incidents opens, la fermeture des incidents resolves.
func (s *Store) RecordDeliveries(ctx context.Context, channelID model.ID, opens, resolves []model.ID) error {
	for event, ids := range map[string][]model.ID{"open": opens, "resolve": resolves} {
		if len(ids) == 0 {
			continue
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO channel_deliveries (channel_id, incident_id, event)
			SELECT $1, i, $3 FROM unnest($2::bigint[]) AS i ON CONFLICT DO NOTHING`, channelID, ids, event); err != nil {
			return err
		}
	}
	return nil
}
