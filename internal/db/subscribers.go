package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"monitoring/internal/model"
)

// Subscription : résultat d'une inscription.
type Subscription struct {
	Subscriber model.Subscriber // avec son jeton
	Domain     string           // nom du domaine suivi ("" pour tous les domaines)
	Created    bool             // adresse nouvelle
	Added      bool             // abonnement nouveau (faux : il existait déjà)
	InvitedAt  time.Time        // dernier mail de confirmation
}

// Subscribe inscrit une adresse (créée au besoin, non confirmée) à un domaine, ou à tous si all est vrai
// (sql.ErrNoRows si le domaine n'existe pas).
func (s *Store) Subscribe(ctx context.Context, email string, domainID model.ID, all bool, token string) (Subscription, error) {
	return s.subscribe(ctx, email, token, func(tx *sql.Tx, out *Subscription) (sql.Result, error) {
		sub := &out.Subscriber
		if all {
			res, err := tx.ExecContext(ctx, `UPDATE subscribers SET all_domains = true WHERE id = $1 AND NOT all_domains`, sub.ID)
			sub.AllDomains = true
			return res, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT name FROM domains WHERE id = $1`, domainID).Scan(&out.Domain); err != nil {
			return nil, err // sql.ErrNoRows : inconnu
		}
		return tx.ExecContext(ctx, `INSERT INTO subscriptions(subscriber_id, domain_id) VALUES($1, $2)
			ON CONFLICT DO NOTHING`, sub.ID, domainID)
	})
}

// SubscribeGroup inscrit une adresse aux incidents d'un groupe (sql.ErrNoRows si le groupe n'existe pas). Subscription.Domain
// porte alors le nom du groupe.
func (s *Store) SubscribeGroup(ctx context.Context, email string, groupID model.ID, token string) (Subscription, error) {
	return s.subscribe(ctx, email, token, func(tx *sql.Tx, out *Subscription) (sql.Result, error) {
		if err := tx.QueryRowContext(ctx, `SELECT name FROM domain_groups WHERE id = $1`, groupID).Scan(&out.Domain); err != nil {
			return nil, err
		}
		return tx.ExecContext(ctx, `INSERT INTO subscriber_groups(subscriber_id, group_id) VALUES($1, $2)
			ON CONFLICT DO NOTHING`, out.Subscriber.ID, groupID)
	})
}

// subscribe crée l'abonné au besoin, puis ajoute l'abonnement que décrit add.
func (s *Store) subscribe(ctx context.Context, email, token string, add func(*sql.Tx, *Subscription) (sql.Result, error)) (out Subscription, err error) {
	sub := &out.Subscriber
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var confirmed sql.NullTime
	err = tx.QueryRowContext(ctx, `INSERT INTO subscribers(email, token) VALUES($1, $2)
		ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
		RETURNING id, email, token, all_domains, confirmed_at, invited_at, created_at, xmax = 0`, email, token).
		Scan(&sub.ID, &sub.Email, &sub.Token, &sub.AllDomains, &confirmed, &out.InvitedAt, &sub.CreatedAt, &out.Created)
	if err != nil {
		return out, err
	}
	sub.Confirmed = confirmed.Valid
	res, err := add(tx, &out)
	if err != nil {
		return out, err
	}
	n, _ := res.RowsAffected()
	out.Added = n > 0
	return out, tx.Commit()
}

// SetSubscriberLanguage change la langue des mails d'un abonné ("" : celle du site), à partir du jeton de ses liens.
func (s *Store) SetSubscriberLanguage(ctx context.Context, token, lang string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE subscribers SET language = $2 WHERE token = $1`, token, lang)
	return rowsOrNotFound(res, err)
}

// DefaultSubscriberLanguage donne une langue à un abonné qui n'en a pas encore (la page où il s'abonne) : celle qu'il a
// déjà choisie n'est jamais écrasée.
func (s *Store) DefaultSubscriberLanguage(ctx context.Context, id model.ID, lang string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE subscribers SET language = $2 WHERE id = $1 AND language = ''`, id, lang)
	return err
}

// MarkInvited note l'envoi d'un mail de confirmation.
func (s *Store) MarkInvited(ctx context.Context, id model.ID) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE subscribers SET invited_at = now() WHERE id = $1`, id)
	return err
}

// SubscriberByToken retrouve un abonné par le jeton de ses liens, avec ses domaines (sql.ErrNoRows si inconnu).
func (s *Store) SubscriberByToken(ctx context.Context, token string) (model.Subscriber, error) {
	return s.oneSubscriber(ctx, `WHERE s.token = $1`, token)
}

func (s *Store) subscriberByID(ctx context.Context, id model.ID) (model.Subscriber, error) {
	return s.oneSubscriber(ctx, `WHERE s.id = $1`, id)
}

func (s *Store) oneSubscriber(ctx context.Context, where string, arg any) (model.Subscriber, error) {
	list, err := s.subscribers(ctx, where, arg)
	if err != nil {
		return model.Subscriber{}, err
	}
	if len(list) == 0 {
		return model.Subscriber{}, sql.ErrNoRows
	}
	return list[0], nil
}

// ConfirmSubscriber active les alertes d'un abonné (sans effet s'il l'était déjà).
func (s *Store) ConfirmSubscriber(ctx context.Context, token string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE subscribers SET confirmed_at = COALESCE(confirmed_at, now()) WHERE token = $1`, token)
	return rowsOrNotFound(res, err)
}

// Unsubscribe retire un domaine des alertes d'un abonné ; domainID 0 supprime l'abonné et tous ses abonnements.
// Un abonné qui ne suit plus rien est supprimé.
func (s *Store) Unsubscribe(ctx context.Context, token string, domainID model.ID) error {
	if domainID == 0 {
		res, err := s.DB.ExecContext(ctx, `DELETE FROM subscribers WHERE token = $1`, token)
		return rowsOrNotFound(res, err)
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM subscriptions sc USING subscribers s
		WHERE sc.subscriber_id = s.id AND s.token = $1 AND sc.domain_id = $2`, token, domainID)
	if err := rowsOrNotFound(res, err); err != nil {
		return err
	}
	return s.dropIdle(ctx, token)
}

// UnsubscribeGroup retire un groupe des alertes d'un abonné.
func (s *Store) UnsubscribeGroup(ctx context.Context, token string, groupID model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM subscriber_groups sg USING subscribers s
		WHERE sg.subscriber_id = s.id AND s.token = $1 AND sg.group_id = $2`, token, groupID)
	if err := rowsOrNotFound(res, err); err != nil {
		return err
	}
	return s.dropIdle(ctx, token)
}

// dropIdle supprime l'abonné qui ne suit plus rien (ni tous les domaines, ni un domaine, ni un groupe).
func (s *Store) dropIdle(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM subscribers s WHERE s.token = $1 AND NOT s.all_domains
		AND NOT EXISTS (SELECT 1 FROM subscriptions sc WHERE sc.subscriber_id = s.id)
		AND NOT EXISTS (SELECT 1 FROM subscriber_groups sg WHERE sg.subscriber_id = s.id)`, token)
	return err
}

// ListSubscribers : tous les abonnés, confirmés ou non, par adresse.
func (s *Store) ListSubscribers(ctx context.Context) ([]model.Subscriber, error) {
	return s.subscribers(ctx, ``)
}

// ConfirmedSubscribers : les abonnés qui reçoivent les alertes (avec leur jeton, pour les liens des mails).
func (s *Store) ConfirmedSubscribers(ctx context.Context) ([]model.Subscriber, error) {
	return s.subscribers(ctx, `WHERE s.confirmed_at IS NOT NULL`)
}

func (s *Store) DeleteSubscriber(ctx context.Context, id model.ID) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM subscribers WHERE id = $1`, id)
	return rowsOrNotFound(res, err)
}

func (s *Store) subscribers(ctx context.Context, where string, args ...any) ([]model.Subscriber, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT s.id, s.email, s.token, s.all_domains, s.all_granted, s.confirmed_at IS NOT NULL, s.created_at, s.language,
			COALESCE((SELECT json_agg(json_build_object('id', d.id, 'name', d.name, 'granted', sc.granted, 'space', d.space_id IS NOT NULL) ORDER BY d.name)
				FROM subscriptions sc JOIN domains d ON d.id = sc.domain_id WHERE sc.subscriber_id = s.id), '[]'),
			COALESCE((SELECT json_agg(json_build_object('id', g.id, 'name', g.name, 'granted', sg.granted) ORDER BY lower(g.name))
				FROM subscriber_groups sg JOIN domain_groups g ON g.id = sg.group_id WHERE sg.subscriber_id = s.id), '[]')
		FROM subscribers s
		`+where+`
		ORDER BY s.email`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Subscriber{}
	for rows.Next() {
		var sub model.Subscriber
		var domains, groups []byte
		if err := rows.Scan(&sub.ID, &sub.Email, &sub.Token, &sub.AllDomains, &sub.AllGranted, &sub.Confirmed, &sub.CreatedAt, &sub.Language,
			&domains, &groups); err != nil {
			return nil, err
		}
		// La base livre l'identifiant en nombre ; le texte de model.ID n'existe qu'à la sortie de l'API.
		var raw, rawGroups []struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			Granted bool   `json:"granted"`
			Space   bool   `json:"space"`
		}
		if err := json.Unmarshal(domains, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(groups, &rawGroups); err != nil {
			return nil, err
		}
		sub.Domains = make([]model.DomainRef, len(raw))
		for i, d := range raw {
			sub.Domains[i] = model.DomainRef{ID: model.ID(d.ID), Name: d.Name, Granted: d.Granted, Space: d.Space}
		}
		sub.Groups = make([]model.GroupRef, len(rawGroups))
		for i, g := range rawGroups {
			sub.Groups[i] = model.GroupRef{ID: model.ID(g.ID), Name: g.Name, Granted: g.Granted}
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func rowsOrNotFound(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- mails d'alerte ----------

// Notice : ouverture ou fermeture d'un incident qui attend son mail.
type Notice struct {
	IncidentID       model.ID
	MonitorID        model.ID
	MonitorName      string
	URL              string
	DomainID         model.ID
	Domain           string
	Kind             string // down ou slow
	StartedAt        time.Time
	ResolvedAt       *time.Time
	ClosedReason     string // voir model.Incident.ClosedReason
	LastError        string
	FailureThreshold int
	OpenPending      bool // ouverture pas encore traitée
	ResolvePending   bool // fermeture pas encore traitée
	AlertDown        bool // l'URL alerte sur les pannes
	AlertSlow        bool // l'URL alerte sur les lenteurs
	Muted            bool // l'URL est en maintenance planifiée au moment de l'envoi
}

// PendingNotices : les incidents dont l'ouverture ou la fermeture n'a pas encore été traitée par les mails.
func (s *Store) PendingNotices(ctx context.Context) ([]Notice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, m.id, m.name, m.url, d.id, d.name, i.kind, i.started_at, i.resolved_at,
			i.closed_reason, i.last_error, m.failure_threshold, i.opened_notified_at IS NULL, i.resolved_at IS NOT NULL AND i.resolved_notified_at IS NULL,
			m.alert_enabled, m.alert_slow, EXISTS (SELECT 1 FROM maintenance_occurrences o WHERE o.monitor_id = m.id AND o.status = 'planned' AND o.starts_at <= now()
			AND COALESCE(o.ended_at, o.ends_at) > now() AND `+notSuspended+`)
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id JOIN domains d ON d.id = m.domain_id
		WHERE (i.opened_notified_at IS NULL OR (i.resolved_at IS NOT NULL AND i.resolved_notified_at IS NULL)) AND d.space_id IS NULL
		ORDER BY d.name, m.name, i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Notice
	for rows.Next() {
		var n Notice
		if err := rows.Scan(&n.IncidentID, &n.MonitorID, &n.MonitorName, &n.URL, &n.DomainID, &n.Domain, &n.Kind,
			&n.StartedAt, &n.ResolvedAt, &n.ClosedReason, safeError{&n.LastError}, &n.FailureThreshold, &n.OpenPending, &n.ResolvePending,
			&n.AlertDown, &n.AlertSlow, &n.Muted); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// MarkMuted marque l'ouverture et la fermeture des incidents comme traitées, sans envoi : ni l'alerte ni le rétablissement
// d'un incident tu pendant une maintenance ne partiront après elle.
func (s *Store) MarkMuted(ctx context.Context, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE incidents SET opened_notified_at = COALESCE(opened_notified_at, now()),
		resolved_notified_at = COALESCE(resolved_notified_at, now()) WHERE id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	return s.forgetDeliveries(ctx, []string{DeliveryOpen, DeliveryResolve}, ids)
}

// MarkNotified marque comme traitées l'ouverture (et la fermeture, si l'incident est clos) des incidents donnés.
func (s *Store) MarkNotified(ctx context.Context, ids []model.ID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE incidents SET opened_notified_at = COALESCE(opened_notified_at, now()),
		resolved_notified_at = CASE WHEN resolved_at IS NOT NULL THEN COALESCE(resolved_notified_at, now()) END
		WHERE id = ANY($1)`, ids)
	if err != nil {
		return err
	}
	return s.forgetDeliveries(ctx, []string{DeliveryOpen, DeliveryResolve}, ids)
}

// ActiveDomains : nombre de domaines ayant au moins une URL active avec alertes (pour reconnaître une panne générale).
func (s *Store) ActiveDomains(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(DISTINCT domain_id) FROM monitors WHERE enabled AND alert_enabled`).Scan(&n)
	return n, err
}

// AccountSubscriptions : les abonnements par mail d'un compte, ceux de son adresse. found est faux sans abonné à cette adresse.
func (s *Store) AccountSubscriptions(ctx context.Context, email string) (domains, groups []model.ID, all, found bool, err error) {
	var id model.ID
	err = s.DB.QueryRowContext(ctx, `SELECT id, all_domains FROM subscribers WHERE email = $1`, email).Scan(&id, &all)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, false, false, nil
	}
	if err != nil {
		return nil, nil, false, false, err
	}
	collect := func(q string) ([]model.ID, error) {
		rows, err := s.DB.QueryContext(ctx, q, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []model.ID{}
		for rows.Next() {
			var x model.ID
			if err := rows.Scan(&x); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		return out, rows.Err()
	}
	if domains, err = collect(`SELECT domain_id FROM subscriptions WHERE subscriber_id = $1 ORDER BY domain_id`); err != nil {
		return nil, nil, false, false, err
	}
	if groups, err = collect(`SELECT group_id FROM subscriber_groups WHERE subscriber_id = $1 ORDER BY group_id`); err != nil {
		return nil, nil, false, false, err
	}
	return domains, groups, all, true, nil
}

// ErrSpaceAlerts : un abonnement par adresse à un domaine d'espace n'enverrait jamais rien.
var ErrSpaceAlerts = errors.New("les alertes de ce domaine ne se suivent pas par abonnement : elles se règlent dans « Mon compte » (Alertes par e-mail)")

// SetAccountSubscriptions remplace les abonnements d'un compte parmi ce qu'il peut voir (visibleDomains, visibleGroups) : les
// domaines et groupes choisis sont suivis, les autres de ce périmètre ne le sont plus, et un abonnement à ce qu'il ne voit pas
// (posé par l'adresse seule, ou par l'administrateur) n'est pas touché. L'adresse d'un compte est vérifiée : l'abonné est
// confirmé d'emblée. Sans plus aucun abonnement, l'abonné disparaît.
func (s *Store) SetAccountSubscriptions(ctx context.Context, email, token, lang string, chosenDomains, chosenGroups, visibleDomains, visibleGroups []model.ID) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ints := func(ids []model.ID) []int64 {
		out := make([]int64, len(ids))
		for i, id := range ids {
			out[i] = int64(id)
		}
		return out
	}
	var id model.ID
	if err = tx.QueryRowContext(ctx, `INSERT INTO subscribers(email, token, confirmed_at, language) VALUES($1, $2, now(), $3)
		ON CONFLICT (email) DO UPDATE SET confirmed_at = COALESCE(subscribers.confirmed_at, now()) RETURNING id`, email, token, lang).Scan(&id); err != nil {
		return err
	}
	// Les alertes du site ne couvrent pas les espaces : aucun nouvel abonnement à l'un de leurs domaines. Ceux d'avant restent.
	var useless bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM domains d WHERE d.id = ANY($2) AND d.space_id IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.subscriber_id = $1 AND s.domain_id = d.id))`,
		id, ints(chosenDomains)).Scan(&useless); err != nil {
		return err
	}
	if useless {
		return ErrSpaceAlerts
	}
	for _, q := range []struct {
		del, ins        string
		chosen, visible []model.ID
	}{
		{`DELETE FROM subscriptions WHERE subscriber_id = $1 AND domain_id = ANY($3) AND domain_id <> ALL($2)`,
			`INSERT INTO subscriptions(subscriber_id, domain_id) SELECT $1, d.id FROM domains d WHERE d.id = ANY($2) ON CONFLICT DO NOTHING`, chosenDomains, visibleDomains},
		{`DELETE FROM subscriber_groups WHERE subscriber_id = $1 AND group_id = ANY($3) AND group_id <> ALL($2)`,
			`INSERT INTO subscriber_groups(subscriber_id, group_id) SELECT $1, g.id FROM domain_groups g WHERE g.id = ANY($2) ON CONFLICT DO NOTHING`, chosenGroups, visibleGroups},
	} {
		if _, err = tx.ExecContext(ctx, q.del, id, ints(q.chosen), ints(q.visible)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, q.ins, id, ints(q.chosen)); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM subscribers s WHERE s.id = $1 AND NOT s.all_domains
		AND NOT EXISTS (SELECT 1 FROM subscriptions sc WHERE sc.subscriber_id = s.id)
		AND NOT EXISTS (SELECT 1 FROM subscriber_groups sg WHERE sg.subscriber_id = s.id)`, id); err != nil {
		return err
	}
	return tx.Commit()
}
