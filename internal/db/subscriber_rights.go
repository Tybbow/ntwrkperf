package db

import (
	"context"
	"slices"

	"monitoring/internal/model"
)

// Les droits des abonnés aux alertes par mail. Un abonnement n'est pas une permission : ce qu'une adresse peut suivre se relit
// juste avant chaque envoi, d'après les droits du moment. Rien n'est enregistré, donc rien n'est à remettre à jour quand un droit
// change : un abonnement qui n'est plus permis est suspendu, et il reprend si le droit revient.
//
//   - Hors mode privé, les domaines du site, ceux des espaces rendus publics et les groupes se suivent sans compte. Le domaine
//     privé d'un espace se suit par ses membres.
//   - En mode privé, une adresse suit ce que voit le compte actif qui la porte. Une adresse sans compte ne suit rien.
//   - En tous modes s'y ajoute ce qu'un administrateur a autorisé pour cette adresse (granted, all_granted).

// SubscriberRights : ce que des adresses ont le droit de suivre, à l'instant de la lecture.
type SubscriberRights struct {
	private  bool
	open     map[model.ID]bool    // les domaines que tout le monde voit hors mode privé
	accounts map[string]Perimeter // par adresse : ce que voit le compte actif qui la porte
}

// SubscriberRights lit les droits de ces adresses, ou de tous les abonnés si aucune n'est donnée.
func (s *Store) SubscriberRights(ctx context.Context, emails ...string) (SubscriberRights, error) {
	r := SubscriberRights{accounts: map[string]Perimeter{}}
	var err error
	if r.private, err = s.Private(ctx); err != nil {
		return r, err
	}
	everyone := newPerimeter()
	if err := s.openDomains(ctx, &everyone); err != nil {
		return r, err
	}
	r.open = everyone.Read
	rows, err := s.DB.QueryContext(ctx, `SELECT u.id, u.email, EXISTS (SELECT 1 FROM user_group_members m
			JOIN user_groups g ON g.id = m.user_group_id AND g.is_admin WHERE m.user_id = u.id)
		FROM users u JOIN subscribers s ON s.email = u.email
		WHERE `+activeUser+` AND ($1::text[] IS NULL OR u.email = ANY($1))`, emails)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	limited := map[model.ID]Perimeter{}
	admins := map[model.ID]string{}
	for rows.Next() {
		var id model.ID
		var email string
		var admin bool
		if err := rows.Scan(&id, &email, &admin); err != nil {
			return r, err
		}
		if admin {
			admins[id] = email
			continue
		}
		p := newPerimeter()
		limited[id], r.accounts[email] = p, p
	}
	if err := rows.Err(); err != nil {
		return r, err
	}
	// Un administrateur suit ce qu'il voit : les domaines du site, et d'un espace ce que ses propres droits lui ouvrent.
	if len(admins) > 0 {
		base, err := s.AdminPerimeter(ctx, nil, r.private)
		if err != nil {
			return r, err
		}
		for id, email := range admins {
			p := base.clone()
			limited[id], r.accounts[email] = p, p
		}
	}
	if len(limited) == 0 {
		return r, nil
	}
	return r, s.accountDomains(ctx, limited)
}

// seesDomain et seesGroup : ce que l'adresse voit par elle-même, sans autorisation d'un administrateur.
func (r SubscriberRights) seesDomain(email string, id model.ID) bool {
	p := r.accounts[email]
	return p.Read[id] || !r.private && r.open[id]
}

func (r SubscriberRights) seesGroup(email string, id model.ID) bool {
	p := r.accounts[email]
	return p.GroupsAll || p.Groups[id] || !r.private
}

// Everything : l'adresse a-t-elle le droit de suivre tout le site ?
func (r SubscriberRights) Everything(sub model.Subscriber) bool {
	return !r.private || r.accounts[sub.Email].Admin || sub.AllDomains && sub.AllGranted
}

// Domain : l'abonné a-t-il le droit de recevoir les alertes de ce domaine, qu'il suit ?
func (r SubscriberRights) Domain(sub model.Subscriber, id model.ID) bool {
	return r.seesDomain(sub.Email, id) || sub.AllDomains && sub.AllGranted ||
		slices.ContainsFunc(sub.Domains, func(d model.DomainRef) bool { return d.ID == id && d.Granted })
}

// Group : l'abonné a-t-il le droit de recevoir les incidents de ce groupe ? within est le groupe et ses parents. Un abonnement
// suspendu n'ouvre rien : seul compte un groupe suivi que l'adresse a le droit de suivre.
func (r SubscriberRights) Group(sub model.Subscriber, id model.ID, within []model.ID) bool {
	if sub.AllDomains && (sub.AllGranted || r.seesGroup(sub.Email, id)) {
		return true
	}
	return slices.ContainsFunc(sub.Groups, func(g model.GroupRef) bool {
		return slices.Contains(within, g.ID) && (g.Granted || r.seesGroup(sub.Email, g.ID))
	})
}

// Mark rend l'abonné avec l'état de chacun de ses abonnements : ce que lit l'administration.
func (r SubscriberRights) Mark(sub model.Subscriber) model.Subscriber {
	sub.Domains, sub.Groups = slices.Clone(sub.Domains), slices.Clone(sub.Groups)
	_, sub.Account = r.accounts[sub.Email]
	entry := func(sees, granted bool) (suspended bool) {
		sub.Suspended = sub.Suspended || !sees && !granted
		sub.Authorized = sub.Authorized || !sees && granted
		return !sees && !granted
	}
	for i, d := range sub.Domains {
		sub.Domains[i].Suspended = entry(r.seesDomain(sub.Email, d.ID), d.Granted)
	}
	for i, g := range sub.Groups {
		sub.Groups[i].Suspended = entry(r.seesGroup(sub.Email, g.ID), g.Granted)
	}
	if sub.AllDomains && entry(!r.private || r.accounts[sub.Email].Admin, sub.AllGranted) {
		_, sub.AllLimited = r.accounts[sub.Email]
		sub.AllSuspended = !sub.AllLimited
	}
	return sub
}

// Visible rend l'abonné sans le nom de ce qu'il n'a pas, ou plus, le droit de suivre : ce que citent ses mails et la page de ses
// alertes. Suspended dit qu'il en manque.
func (r SubscriberRights) Visible(sub model.Subscriber) model.Subscriber {
	sub = r.Mark(sub)
	sub.Domains = slices.DeleteFunc(sub.Domains, func(d model.DomainRef) bool { return d.Suspended })
	sub.Groups = slices.DeleteFunc(sub.Groups, func(g model.GroupRef) bool { return g.Suspended })
	return sub
}

// MarkedSubscribers : tous les abonnés, chacun avec l'état de ses abonnements.
func (s *Store) MarkedSubscribers(ctx context.Context) ([]model.Subscriber, error) {
	list, err := s.ListSubscribers(ctx)
	if err != nil {
		return nil, err
	}
	rights, err := s.SubscriberRights(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i] = rights.Mark(list[i])
	}
	return list, nil
}

// SubscriptionTarget : ce que vise un abonnement : un domaine, un groupe ou tous les domaines.
type SubscriptionTarget struct {
	DomainID, GroupID model.ID
	All               bool
}

// GrantSubscription enregistre l'autorisation d'un administrateur pour cet abonnement, si l'adresse n'a pas ce droit par
// elle-même en mode privé. resumed dit que l'abonnement était suspendu et qu'il ne l'est plus.
//
// Le mode privé sert de mesure même hors mode privé : l'abonnement qu'un administrateur a posé pour une adresse sans compte
// continue le jour où le site devient privé. Un compte qui voit déjà la cible n'a pas besoin d'autorisation : son abonnement suit
// ses droits.
func (s *Store) GrantSubscription(ctx context.Context, sub model.Subscriber, t SubscriptionTarget) (resumed bool, err error) {
	r, err := s.SubscriberRights(ctx, sub.Email)
	if err != nil {
		return false, err
	}
	var q string
	args := []any{sub.ID}
	sees := func() bool { return r.seesDomain(sub.Email, t.DomainID) }
	switch {
	case t.All:
		sees = func() bool { return !r.private || r.accounts[sub.Email].Admin }
		q = `UPDATE subscribers SET all_granted = true WHERE id = $1 AND NOT all_granted`
	case t.GroupID != 0:
		sees = func() bool { return r.seesGroup(sub.Email, t.GroupID) }
		q, args = `UPDATE subscriber_groups SET granted = true WHERE subscriber_id = $1 AND group_id = $2 AND NOT granted`, append(args, t.GroupID)
	default:
		q, args = `UPDATE subscriptions SET granted = true WHERE subscriber_id = $1 AND domain_id = $2 AND NOT granted`, append(args, t.DomainID)
	}
	before := sees()
	if r.private = true; sees() {
		return false, nil
	}
	res, err := s.DB.ExecContext(ctx, q, args...)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0 && !before, nil
}

// AuthorizeSubscriber régularise un abonné : on autorise ses abonnements suspendus, ou on retire les autorisations données à son
// adresse. n compte les abonnements changés. L'abonné est rendu avec ses droits (sql.ErrNoRows s'il n'existe pas).
func (s *Store) AuthorizeSubscriber(ctx context.Context, id model.ID, on bool) (sub model.Subscriber, n int, err error) {
	if sub, err = s.subscriberByID(ctx, id); err != nil {
		return sub, 0, err
	}
	rights, err := s.SubscriberRights(ctx, sub.Email)
	if err != nil {
		return sub, 0, err
	}
	marked := rights.Mark(sub)
	domains, groups := []int64{}, []int64{}
	for _, d := range marked.Domains {
		if on && d.Suspended || !on && d.Granted {
			domains = append(domains, int64(d.ID))
		}
	}
	for _, g := range marked.Groups {
		if on && g.Suspended || !on && g.Granted {
			groups = append(groups, int64(g.ID))
		}
	}
	all := on && (marked.AllLimited || marked.AllSuspended) || !on && marked.AllGranted
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return sub, 0, err
	}
	defer tx.Rollback()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE subscriptions SET granted = $2 WHERE subscriber_id = $1 AND domain_id = ANY($3)`, []any{id, on, domains}},
		{`UPDATE subscriber_groups SET granted = $2 WHERE subscriber_id = $1 AND group_id = ANY($3)`, []any{id, on, groups}},
		{`UPDATE subscribers SET all_granted = $2 WHERE id = $1 AND $3`, []any{id, on, all}},
	} {
		res, err := tx.ExecContext(ctx, q.sql, q.args...)
		if err != nil {
			return sub, 0, err
		}
		k, _ := res.RowsAffected()
		n += int(k)
	}
	if err := tx.Commit(); err != nil {
		return sub, 0, err
	}
	if sub, err = s.subscriberByID(ctx, id); err != nil {
		return sub, n, err
	}
	return rights.Mark(sub), n, nil
}
