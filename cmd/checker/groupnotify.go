package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Annonces des incidents de groupe, par mail et par canal. Même principe que les incidents d'URL (notify.go, channels.go) :
// ce qui a déjà été annoncé est noté, un envoi qui échoue est retenté sans jamais doubler un message.

// groupNotices sépare ce qu'il faut annoncer : les ouvertures, les fermetures, et ce qui ne dit plus rien (alertes de ce
// type coupées sur le groupe, ou incident ouvert puis refermé avant d'avoir été annoncé).
func groupNotices(ns []db.GroupNotice) (opens, resolves []db.GroupNotice, silent []model.ID) {
	for _, n := range ns {
		switch {
		case n.Kind == "down" && !n.AlertDown, n.Kind == "slow" && !n.AlertSlow:
			silent = append(silent, n.IncidentID)
		case n.OpenPending && n.ResolvedAt != nil:
			silent = append(silent, n.IncidentID)
		case n.OpenPending:
			opens = append(opens, n)
		case n.ResolvePending:
			resolves = append(resolves, n)
		}
	}
	return opens, resolves, silent
}

func groupIDs(ns []db.GroupNotice) []model.ID {
	out := make([]model.ID, len(ns))
	for i, n := range ns {
		out[i] = n.IncidentID
	}
	return out
}

// groupAlertBody : le texte d'une annonce de groupe, commun aux mails et aux canaux.
func groupAlertBody(cfg mail.Config, opens, resolves []db.GroupNotice) string {
	now := time.Now().In(cfg.Location)
	lang := cfg.Lang
	var b strings.Builder
	detail := func(n db.GroupNotice) {
		if cfg.PublicURL != "" {
			b.WriteString("  " + i18n.T(lang, "detail", cfg.Link("/domaines?groupe="+n.GroupID.String())) + "\n")
		}
	}
	for _, n := range opens {
		if n.Kind == "slow" {
			fmt.Fprintf(&b, "%s\n\n  %s\n  %s\n", i18n.T(lang, "g.slow.head", n.Group), n.Detail,
				i18n.T(lang, "g.slow.since", clock(lang, n.StartedAt, now, cfg.Location)))
		} else {
			fmt.Fprintf(&b, "%s\n\n  %s\n  %s\n", i18n.T(lang, "g.down.head", n.Group), n.Detail,
				i18n.T(lang, "g.down.since", clock(lang, n.StartedAt, now, cfg.Location)))
		}
		detail(n)
		b.WriteString("\n")
	}
	for _, n := range resolves {
		if n.ResolvedAt == nil {
			continue
		}
		if n.ClosedReason != "" {
			fmt.Fprintf(&b, "%s\n\n  %s\n", i18n.T(lang, "g.slowCut.head", n.Group),
				i18n.T(lang, "g.slowCut.line", clock(lang, *n.ResolvedAt, now, cfg.Location), clock(lang, n.StartedAt, now, cfg.Location)))
		} else if n.Kind == "slow" {
			fmt.Fprintf(&b, "%s\n\n  %s\n", i18n.T(lang, "g.slowOk.head", n.Group),
				i18n.T(lang, "slowOk.line", clock(lang, *n.ResolvedAt, now, cfg.Location), duration(lang, n.ResolvedAt.Sub(n.StartedAt)),
					clock(lang, n.StartedAt, now, cfg.Location)))
		} else {
			fmt.Fprintf(&b, "%s\n\n  %s\n", i18n.T(lang, "g.restored.head", n.Group),
				i18n.T(lang, "g.restored.line", clock(lang, *n.ResolvedAt, now, cfg.Location), duration(lang, n.ResolvedAt.Sub(n.StartedAt)),
					clock(lang, n.StartedAt, now, cfg.Location)))
		}
		detail(n)
		b.WriteString("\n")
	}
	return b.String()
}

// groupSubject : « Panne : groupe Production », « lenteur : groupes A, B », « rétabli : groupe Production »…
func groupSubject(lang string, opens, resolves []db.GroupNotice) string {
	label := func(ns []db.GroupNotice) string {
		names := make([]string, 0, len(ns))
		for _, n := range ns {
			if !slices.Contains(names, n.Group) {
				names = append(names, n.Group)
			}
		}
		if len(names) == 1 {
			return i18n.T(lang, "g.label1", names[0])
		}
		return i18n.T(lang, "g.labelN", strings.Join(names, ", "))
	}
	kinds := func(ns []db.GroupNotice, kind string, cut bool) []db.GroupNotice {
		var out []db.GroupNotice
		for _, n := range ns {
			if n.Kind == kind && (n.ClosedReason != "") == cut {
				out = append(out, n)
			}
		}
		return out
	}
	var parts []string
	add := func(prefix string, ns []db.GroupNotice) {
		if len(ns) == 0 {
			return
		}
		if len(parts) > 0 {
			prefix = lowerFirst(lang, prefix)
		}
		parts = append(parts, i18n.T(lang, "head", prefix, label(ns)))
	}
	add(i18n.T(lang, "label.down"), kinds(opens, "down", false))
	add(i18n.T(lang, "label.slow"), kinds(opens, "slow", false))
	add(i18n.T(lang, "label.restored"), kinds(resolves, "down", false))
	add(i18n.T(lang, "label.slowOk"), kinds(resolves, "slow", false))
	add(i18n.T(lang, "label.slowCut"), kinds(resolves, "slow", true))
	return strings.Join(parts, " - ")
}

// forSubscriberGroups : les annonces que reçoit cet abonné : tous les groupes s'il suit tous les domaines, sinon ses groupes et
// leurs sous-groupes.
func forSubscriberGroups(sub model.Subscriber, ns []db.GroupNotice) []db.GroupNotice {
	if sub.AllDomains {
		return ns
	}
	var out []db.GroupNotice
	for _, n := range ns {
		if slices.ContainsFunc(sub.Groups, func(g model.GroupRef) bool { return slices.Contains(n.Within, g.ID) }) { // son groupe ou un parent
			out = append(out, n)
		}
	}
	return out
}

// notifyGroups envoie par mail les ouvertures et fermetures d'incidents de groupe. Une erreur signifie « rien n'est parti,
// réessayer plus tard ».
func notifyGroups(ctx context.Context, store *db.Store, cfg mail.Config) error {
	notices, err := store.PendingGroupNotices(ctx)
	if err != nil || len(notices) == 0 {
		return err
	}
	opens, resolves, silent := groupNotices(notices)
	if err := store.MarkGroupNotified(ctx, silent); err != nil {
		return err
	}
	if len(opens) == 0 && len(resolves) == 0 {
		return nil
	}
	ctx = logging.WithOp(ctx, logging.NewOp("job_id", "task", "mail_groups"))
	logging.Trace(ctx, "", "notify.started", "Préparation des mails de groupe", "count", len(opens)+len(resolves),
		"incident_ids", idList(groupIDs(append(slices.Clone(opens), resolves...))))
	if !cfg.Configured() { // envoi désactivé : rien ne reste en attente (pas d'avalanche le jour où il sera configuré)
		return store.MarkGroupNotified(ctx, groupIDs(append(slices.Clone(opens), resolves...)))
	}
	subs, err := store.ConfirmedSubscribers(ctx)
	if err != nil {
		return err
	}
	done, err := store.SubscriberDeliveries(ctx) // reçus lors d'un passage précédent resté incomplet
	if err != nil {
		return err
	}
	sent, failed, retry := 0, 0, false
	var lastErr error
	var delivered []db.Delivery
	groupID := func(n db.GroupNotice) model.ID { return n.IncidentID }
	for _, sub := range subs {
		o := notDelivered(done, sub.ID, db.DeliveryGroupOpen, forSubscriberGroups(sub, opens), groupID)
		r := notDelivered(done, sub.ID, db.DeliveryGroupResolve, forSubscriberGroups(sub, resolves), groupID)
		if len(o) == 0 && len(r) == 0 {
			continue
		}
		// Même règle que les incidents d'URL (notifyOnce) : les droits se relisent juste avant l'envoi.
		rights, err := store.SubscriberRights(ctx, sub.Email)
		if err != nil {
			failed, retry, lastErr = failed+1, true, err
			continue
		}
		may := func(n db.GroupNotice) bool { return rights.Group(sub, n.GroupID, n.Within) }
		o, heldO := allowed(o, may)
		r, heldR := allowed(r, may)
		if len(heldO)+len(heldR) > 0 {
			logging.Info(ctx, "", "notify.withheld", "alerte de groupe retenue : l'adresse n'a pas le droit de suivre ce groupe", "subscriber_id", sub.ID,
				"reason", "not_authorized", "incident_ids", idList(groupIDs(append(slices.Clone(heldO), heldR...))))
			delivered = deliveries(delivered, sub.ID, db.DeliveryGroupOpen, heldO, groupID)
			delivered = deliveries(delivered, sub.ID, db.DeliveryGroupResolve, heldR, groupID)
		}
		if len(o) == 0 && len(r) == 0 {
			continue
		}
		sub := rights.Visible(sub) // ses mails ne nomment que les groupes qu'il a le droit de suivre
		sc := cfg
		sc.Lang = i18n.Pick(sub.Language, cfg.Lang) // la langue choisie à l'abonnement, sinon celle du site
		var b strings.Builder
		b.WriteString(groupAlertBody(sc, o, r))
		b.WriteString("-- \n")
		if sub.AllDomains {
			b.WriteString(i18n.T(sc.Lang, "subscribed.all") + "\n")
		} else {
			names := make([]string, len(sub.Groups))
			for i, g := range sub.Groups {
				names[i] = g.Name
			}
			b.WriteString(i18n.T(sc.Lang, "subscribed.groups", strings.Join(names, ", ")) + "\n")
		}
		msg := mail.Message{To: sub.Email, Subject: groupSubject(sc.Lang, o, r)}
		if cfg.PublicURL != "" {
			msg.Unsubscribe = cfg.Link("/abonnement?jeton=" + sub.Token)
			b.WriteString(i18n.T(sc.Lang, "manage", msg.Unsubscribe) + "\n")
		}
		msg.Body = b.String()
		delivery := []any{"delivery_id", logging.NewID(), "subscriber_id", sub.ID, "channel_type", "mail",
			"incident_ids", idList(groupIDs(append(slices.Clone(o), r...)))}
		logging.Trace(ctx, "", "notify.delivery_started", "Envoi d'un mail d'alerte de groupe", delivery...)
		start := time.Now()
		if err := cfg.Send(ctx, msg); err != nil {
			failed++
			lastErr = err
			retry = retry || !mail.Permanent(err)
			logging.Error(ctx, "", "notify.delivery_failed", "mail d'alerte de groupe non envoyé",
				append(delivery, "err", err, "duration_ms", time.Since(start))...)
			if !mail.Permanent(err) {
				continue
			}
			// Adresse refusée : rien à reprendre pour elle, elle est notée comme les envois réussis.
		} else {
			sent++
			logging.Debug(ctx, "", "notify.delivery_accepted", "Mail accepté par le serveur d'envoi",
				append(delivery, "outcome", "accepted", "duration_ms", time.Since(start))...)
		}
		delivered = deliveries(delivered, sub.ID, db.DeliveryGroupOpen, o, groupID)
		delivered = deliveries(delivered, sub.ID, db.DeliveryGroupResolve, r, groupID)
	}
	logging.Info(ctx, "", "notify.group_mails", "mails d'alerte de groupe", "opened", len(opens), "resolved", len(resolves),
		"sent", sent, "failed", failed, "incident_ids", idList(groupIDs(append(slices.Clone(opens), resolves...))))
	// Même règle que les mails d'URL : après un échec passager, ceux qui ont reçu sont notés et la reprise n'envoie qu'aux
	// autres, pendant 24 h au plus.
	if retry {
		if err := store.RecordSubscriberDeliveries(ctx, delivered); err != nil {
			return err
		}
		var expired []model.ID
		for _, n := range append(slices.Clone(opens), resolves...) {
			at := n.StartedAt
			if n.ResolvedAt != nil {
				at = *n.ResolvedAt
			}
			if time.Since(at) > 24*time.Hour {
				expired = append(expired, n.IncidentID)
			}
		}
		if err := store.MarkGroupNotified(ctx, expired); err != nil {
			return err
		}
		return lastErr
	}
	return store.MarkGroupNotified(ctx, groupIDs(append(slices.Clone(opens), resolves...)))
}

// deliverGroups envoie à un canal les incidents de groupe qu'il n'a pas encore reçus, dans un message à part.
func deliverGroups(ctx context.Context, store *db.Store, cfg mail.Config, job db.ChannelJob, send sender) error {
	if job.ConfigErr != nil {
		return job.ConfigErr
	}
	notices, err := store.ChannelGroupNotices(ctx, job.Channel)
	if err != nil || len(notices) == 0 {
		return err
	}
	opens, resolves, silent := groupNotices(notices)
	if err := store.RecordGroupDeliveries(ctx, job.ID, silent, silent); err != nil {
		return err
	}
	if len(opens) == 0 && len(resolves) == 0 {
		return nil
	}
	msg := composeGroupChannel(cfg, opens, resolves)
	delivery := []any{"delivery_id", logging.NewID(), "incident_ids", idList(groupIDs(append(slices.Clone(opens), resolves...)))}
	logging.Trace(ctx, "", "notify.delivery_started", "Envoi vers un canal d'alerte", delivery...)
	sendErr := send(ctx, job.Kind, job.Config, msg)
	_ = store.SetChannelResult(ctx, job.ID, sendErr)
	if sendErr != nil {
		return sendErr
	}
	logging.Info(ctx, "", "notify.delivery_accepted", "canal d'alerte de groupe", append(delivery, "outcome", "accepted",
		"opened", len(opens), "resolved", len(resolves))...)
	return store.RecordGroupDeliveries(ctx, job.ID, groupIDs(opens), groupIDs(resolves))
}

// composeGroupChannel écrit le message d'un canal pour des incidents de groupe : le même texte que le mail, et le détail
// structuré pour les webhooks.
func composeGroupChannel(cfg mail.Config, opens, resolves []db.GroupNotice) channel.Message {
	msg := channel.Message{
		Status: "resolved", Title: groupSubject(cfg.Lang, opens, resolves), SentAt: time.Now().UTC(),
		Text: strings.TrimSpace(groupAlertBody(cfg, opens, resolves)),
	}
	link := func(n db.GroupNotice) string {
		if cfg.PublicURL == "" {
			return ""
		}
		return cfg.Link("/domaines?groupe=" + n.GroupID.String())
	}
	rank := map[string]int{"resolved": 0, "closed": 1, "slow": 2, "down": 3}
	for _, n := range opens {
		if rank[n.Kind] > rank[msg.Status] {
			msg.Status = n.Kind
		}
		msg.Alerts = append(msg.Alerts, channel.Alert{Event: "group_" + n.Kind, Name: n.Group, Cause: n.Detail, StartedAt: n.StartedAt, Link: link(n)})
	}
	for _, n := range resolves {
		event := "group_resolved"
		if n.Kind == "slow" {
			event = "group_slow_resolved"
		}
		if n.ClosedReason != "" {
			event = "group_slow_closed"
			if rank["closed"] > rank[msg.Status] {
				msg.Status = "closed"
			}
		}
		msg.Alerts = append(msg.Alerts, channel.Alert{Event: event, Name: n.Group, Cause: n.Detail, StartedAt: n.StartedAt, ResolvedAt: n.ResolvedAt,
			ClosedReason: n.ClosedReason, Link: link(n)})
	}
	if len(msg.Alerts) > 0 {
		msg.Link = msg.Alerts[0].Link
	}
	return msg
}
