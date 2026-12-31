package main

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Connecteurs de tickets (Jira, ServiceNow) : un ticket par incident, ouvert quand l'incident s'ouvre et mis à jour quand il se
// résout. Contrairement aux messages des autres connecteurs, rien n'est regroupé : chaque incident, d'URL ou de groupe, a le sien.
//
// La référence du ticket est notée AVANT de noter la livraison : si la suite échoue, la reprise retrouve le ticket au lieu d'en
// créer un second. Une fermeture qui échoue après le commentaire (workflow différent, champ obligatoire) n'est pas retentée :
// le ticket reste ouvert, et l'erreur est affichée sur le connecteur.

// ticketAPI : l'ouverture et la résolution d'un ticket (celles du paquet channel, remplacées dans les tests).
type ticketAPI struct {
	open    func(ctx context.Context, kind string, cfg channel.Config, d channel.TicketData) (channel.Ticket, error)
	resolve func(ctx context.Context, kind string, cfg channel.Config, t channel.Ticket, d channel.TicketData) error
}

var realTickets = ticketAPI{open: channel.OpenTicket, resolve: channel.ResolveTicket}

// deliverTickets fait à un connecteur de tickets ce qu'il n'a pas encore reçu. Une erreur veut dire « réessayer plus tard ».
func deliverTickets(ctx context.Context, store *db.Store, cfg mail.Config, job db.ChannelJob, api ticketAPI) error {
	if job.ConfigErr != nil {
		err := errors.New("configuration illisible : SECRETS_KEY absente ou différente de celle d'origine")
		_ = store.SetChannelResult(ctx, job.ID, err)
		return err
	}
	notices, err := store.ChannelNotices(ctx, job.Channel)
	if err != nil {
		return err
	}
	groups, err := store.ChannelGroupNotices(ctx, job.Channel)
	if err != nil || (len(notices) == 0 && len(groups) == 0) {
		return err
	}
	var partial error // une fermeture refusée : notée sur le connecteur, sans rien retenter
	created, closed := 0, 0
	step := func(err error) error { // une erreur partielle n'arrête rien
		var pe *channel.PartialError
		if errors.As(err, &pe) {
			partial = err
			return nil
		}
		return err
	}

	// Incidents d'URL.
	ids := make([]model.ID, 0, len(notices))
	for _, n := range notices {
		ids = append(ids, n.MonitorID)
	}
	last, err := store.RecentChecks(ctx, ids, 1)
	if err != nil {
		return err
	}
	for _, n := range notices {
		switch {
		case n.Muted || n.OpenPending && n.ResolvedAt != nil: // maintenance planifiée, ou ouvert et refermé avant d'avoir été annoncé
			if err := store.RecordDeliveries(ctx, job.ID, []model.ID{n.IncidentID}, []model.ID{n.IncidentID}); err != nil {
				return err
			}
		case n.OpenPending:
			d := channel.TicketData{Title: ticketTitle(cfg.Lang, n.Kind, n.MonitorName, n.Domain), Text: alertBody(cfg, []db.Notice{n}, nil, nil, last, false, 0, 0)}
			if cfg.PublicURL != "" {
				d.Link = cfg.Link("/monitors/" + n.MonitorID.String())
			}
			if err := openTicket(ctx, store, job, api, db.TicketURL, n.IncidentID, d); err != nil {
				return err
			}
			created++
			logging.Info(ctx, "", "notify.ticket_opened", "ticket ouvert", "incident_id", n.IncidentID, "monitor_id", n.MonitorID)
			if err := store.RecordDeliveries(ctx, job.ID, []model.ID{n.IncidentID}, nil); err != nil {
				return err
			}
		case n.ResolvePending:
			d := channel.TicketData{Text: alertBody(cfg, nil, []db.Notice{n}, nil, last, false, 0, 0), KeepOpen: n.ClosedReason != ""}
			if err := step(resolveTicket(ctx, store, job, api, db.TicketURL, n.IncidentID, d)); err != nil {
				return err
			}
			closed++
			logging.Info(ctx, "", "notify.ticket_resolved", ticketDone(n.ClosedReason), "incident_id", n.IncidentID, "monitor_id", n.MonitorID)
			if err := store.RecordDeliveries(ctx, job.ID, nil, []model.ID{n.IncidentID}); err != nil {
				return err
			}
		}
	}

	// Incidents de groupe.
	for _, n := range groups {
		switch {
		case n.Kind == "down" && !n.AlertDown, n.Kind == "slow" && !n.AlertSlow, n.OpenPending && n.ResolvedAt != nil:
			if err := store.RecordGroupDeliveries(ctx, job.ID, []model.ID{n.IncidentID}, []model.ID{n.IncidentID}); err != nil {
				return err
			}
		case n.OpenPending:
			head := map[string]string{"down": "g.down.head", "slow": "g.slow.head"}[n.Kind]
			d := channel.TicketData{Title: i18n.T(cfg.Lang, head, n.Group), Text: groupAlertBody(cfg, []db.GroupNotice{n}, nil)}
			if cfg.PublicURL != "" {
				d.Link = cfg.Link("/domaines?groupe=" + n.GroupID.String())
			}
			if err := openTicket(ctx, store, job, api, db.TicketGroup, n.IncidentID, d); err != nil {
				return err
			}
			created++
			logging.Info(ctx, "", "notify.ticket_opened", "ticket ouvert", "incident_id", n.IncidentID, "group_id", n.GroupID)
			if err := store.RecordGroupDeliveries(ctx, job.ID, []model.ID{n.IncidentID}, nil); err != nil {
				return err
			}
		case n.ResolvePending:
			d := channel.TicketData{Text: groupAlertBody(cfg, nil, []db.GroupNotice{n}), KeepOpen: n.ClosedReason != ""}
			if err := step(resolveTicket(ctx, store, job, api, db.TicketGroup, n.IncidentID, d)); err != nil {
				return err
			}
			closed++
			logging.Info(ctx, "", "notify.ticket_resolved", ticketDone(n.ClosedReason), "incident_id", n.IncidentID, "group_id", n.GroupID)
			if err := store.RecordGroupDeliveries(ctx, job.ID, nil, []model.ID{n.IncidentID}); err != nil {
				return err
			}
		}
	}
	if created+closed > 0 {
		_ = store.SetChannelResult(ctx, job.ID, partial) // nil : le dernier envoi a réussi
		logging.Info(ctx, "", "notify.tickets", "connecteur de tickets", "created", created, "closed", closed)
	}
	return nil
}

// ticketDone : le message du journal quand un incident se ferme.
func ticketDone(closedReason string) string {
	if closedReason != "" {
		return "ticket commenté et laissé ouvert : aucun retour à la normale constaté"
	}
	return "ticket résolu"
}

func ticketTitle(lang, kind, name, domain string) string {
	word := i18n.T(lang, "label.down")
	if kind == "slow" {
		word = i18n.T(lang, "label.slow")
	}
	return i18n.T(lang, "head", word, fmt.Sprintf("%s (%s)", name, domain))
}

// unsavedTickets : les tickets créés chez le fournisseur dont la référence n'a pas pu être notée en base (base momentanément
// indisponible). La reprise les note au lieu d'en créer un second. Clé : ticketKey. Une réponse perdue en route (le fournisseur a
// créé le ticket mais n'a rien répondu) n'est pas couverte : il faudrait le chercher chez lui.
var unsavedTickets sync.Map

func ticketKey(channelID model.ID, scope string, incident model.ID) string {
	return fmt.Sprintf("%d/%s/%d", channelID, scope, incident)
}

// openTicket crée le ticket d'un incident, sauf s'il existe déjà (reprise après un échec).
func openTicket(ctx context.Context, store *db.Store, job db.ChannelJob, api ticketAPI, scope string, incident model.ID, d channel.TicketData) error {
	if _, found, err := store.GetTicket(ctx, job.ID, scope, incident); err != nil || found {
		return err
	}
	key := ticketKey(job.ID, scope, incident)
	if t, ok := unsavedTickets.Load(key); ok { // déjà créé au passage précédent : il reste à le noter
		if err := store.SaveTicket(ctx, job.ID, scope, incident, t.(channel.Ticket)); err != nil {
			return err
		}
		unsavedTickets.Delete(key)
		return nil
	}
	t, err := api.open(ctx, job.Kind, job.Config, d)
	if err != nil {
		_ = store.SetChannelResult(ctx, job.ID, err)
		return err
	}
	if err := store.SaveTicket(ctx, job.ID, scope, incident, t); err != nil {
		unsavedTickets.Store(key, t)
		return err
	}
	return nil
}

// resolveTicket annonce la résolution sur le ticket de l'incident. Sans ticket (l'incident est né avant le connecteur, ou
// sa création n'a jamais réussi), il n'y a rien à mettre à jour.
func resolveTicket(ctx context.Context, store *db.Store, job db.ChannelJob, api ticketAPI, scope string, incident model.ID, d channel.TicketData) error {
	t, found, err := store.GetTicket(ctx, job.ID, scope, incident)
	if err != nil || !found {
		return err
	}
	if err := api.resolve(ctx, job.Kind, job.Config, t, d); err != nil {
		_ = store.SetChannelResult(ctx, job.ID, err) // aussi pour une fermeture refusée : l'administration le voit
		return err
	}
	return nil
}
