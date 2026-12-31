package main

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Mails d'alerte. Toutes les 30 s, les incidents de panne ouverts ou fermés depuis le passage précédent partent en
// un seul mail par abonné, regroupés par domaine : trois URL d'un domaine tombées ensemble font un mail, pas trois.
// Les lenteurs n'envoient rien. L'état « traité » est gardé dans la table incidents : un serveur SMTP indisponible
// retarde les mails sans les perdre (nouvel essai de plus en plus espacé, jusqu'à 15 min).
const (
	notifyEvery = 30 * time.Second
	// Panne générale : au moins massDomains domaines tombés en même temps, et au moins la moitié des domaines suivis.
	// C'est alors presque toujours le réseau de la surveillance, pas les sites : le mail le dit.
	massDomains = 5
)

// notifyLoop relit les réglages d'envoi à chaque tour : un changement fait dans l'administration s'applique sans
// relancer le checker. env : les réglages du .env, utilisés tant que rien n'est enregistré dans l'administration.
//
// Les trois envois (abonnés, groupes, comptes) ont chacun leur attente après une erreur : un souci propre à l'un ne retarde
// pas les deux autres.
func notifyLoop(ctx context.Context, store *db.Store, env mail.Config) {
	t := time.NewTicker(notifyEvery)
	defer t.Stop()
	type sender struct {
		name, task     string // task : le nom de la tâche pour l'autosurveillance (catégorie fermée)
		send           func(context.Context, *db.Store, mail.Config) error
		skip, failures int
	}
	senders := []*sender{{name: "abonnés", task: "subscribers", send: notifyOnce}, {name: "groupes", task: "groups", send: notifyGroups},
		{name: "comptes", task: "accounts", send: notifyAccounts}}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cfg, _, err := store.MailConfig(ctx, env)
		if err != nil {
			slog.Error("mails d'alerte : réglages d'envoi illisibles", "event", "notify.config_failed", "err", err)
			continue
		}
		for _, sd := range senders {
			if sd.skip > 0 {
				sd.skip--
				continue
			}
			done := tel.task("mail_"+sd.task, notifyEvery)
			err := sd.send(ctx, store, cfg)
			done(err)
			tel.channelPass("mail", err)
			if err != nil {
				sd.failures++
				sd.skip = min(1<<min(sd.failures-1, 5), 30) - 1 // attente : 30 s, 1 min, 2 min, 4 min, 8 min, puis 15 min
				slog.Error("mails d'alerte", "event", "notify.pass_failed", "channel_type", "mail", "task", sd.task, "err", err,
					"attempt", sd.failures, "next_in_s", int((time.Duration(sd.skip+1) * notifyEvery).Seconds()))
				continue
			}
			sd.failures = 0
		}
		waiting := 0
		for _, sd := range senders {
			if sd.failures > 0 {
				waiting++
			}
		}
		tel.channelWaiting("mail", waiting, time.Time{})
	}
}

// notifyOnce traite les incidents et les alertes de certificat en attente. Une erreur signifie « rien n'est parti,
// réessayer plus tard ».
func notifyOnce(ctx context.Context, store *db.Store, cfg mail.Config) error {
	notices, err := store.PendingNotices(ctx)
	if err != nil {
		return err
	}
	certs, err := store.PendingCertAlerts(ctx)
	if err != nil || (len(notices) == 0 && len(certs) == 0) {
		return err
	}
	var silent, muted, all []model.ID // traités sans mail ; tus pour maintenance ; tous
	var opens, resolves []db.Notice
	for _, n := range notices {
		all = append(all, n.IncidentID)
		switch {
		case n.Muted:
			muted = append(muted, n.IncidentID)
			slog.Info("alerte tue : URL en maintenance planifiée", "event", "window.notification_suppressed", "incident_id", n.IncidentID, "monitor_id", n.MonitorID, "channel_type", "mail")
		case n.Kind == "down" && !n.AlertDown, n.Kind == "slow" && !n.AlertSlow: // alertes de ce genre désactivées sur l'URL
			silent = append(silent, n.IncidentID)
		case n.OpenPending && n.ResolvedAt != nil: // ouverte et refermée entre deux passages : rien à annoncer
			silent = append(silent, n.IncidentID)
		case n.OpenPending:
			opens = append(opens, n)
		case n.ResolvePending:
			resolves = append(resolves, n)
		}
	}
	certIDs := make([]model.ID, len(certs))
	for i, c := range certs {
		certIDs[i] = c.ID
	}
	certs = dedupeCerts(certs)
	// Un travail à faire : le passage a son identifiant, et chaque incident sa décision.
	ctx = logging.WithOp(ctx, logging.NewOp("job_id", "task", "mail_subscribers"))
	if logging.Tracing() {
		logging.Trace(ctx, "", "notify.started", "Préparation des mails aux abonnés", "count", len(all), "certificates", len(certs))
		for _, n := range notices {
			switch {
			case n.Kind == "down" && !n.AlertDown, n.Kind == "slow" && !n.AlertSlow:
				logging.Trace(ctx, "", "notify.skipped", "Incident sans mail", "incident_id", n.IncidentID, "monitor_id", n.MonitorID, "reason", "alerts_disabled")
			case n.OpenPending && n.ResolvedAt != nil:
				logging.Trace(ctx, "", "notify.skipped", "Incident sans mail", "incident_id", n.IncidentID, "monitor_id", n.MonitorID, "reason", "resolved_before_send")
			}
		}
	}
	if err := store.MarkNotified(ctx, silent); err != nil {
		return err
	}
	if err := store.MarkMuted(ctx, muted); err != nil {
		return err
	}
	if len(opens) == 0 && len(resolves) == 0 && len(certs) == 0 {
		return nil
	}
	if !cfg.Configured() { // envoi désactivé : on ne garde rien en attente (pas d'avalanche le jour où il sera configuré)
		logging.Debug(ctx, "", "notify.disabled", "Aucun serveur d'envoi réglé : les alertes ne partent pas par mail",
			"reason", "mail_not_configured", "incident_ids", idList(noticeIDs(append(slices.Clone(opens), resolves...))), "certificates", len(certs))
		if err := store.MarkCertNotified(ctx, certIDs); err != nil {
			return err
		}
		return store.MarkNotified(ctx, all)
	}

	subs, err := store.ConfirmedSubscribers(ctx)
	if err != nil {
		return err
	}
	done, err := store.SubscriberDeliveries(ctx) // reçus lors d'un passage précédent resté incomplet
	if err != nil {
		return err
	}
	active, err := store.ActiveDomains(ctx)
	if err != nil {
		return err
	}
	down, ids := downDomains(opens)
	mass := len(down) >= massDomains && 2*len(down) >= active
	last, err := store.RecentChecks(ctx, ids, 1)
	if err != nil {
		return err
	}

	sent, failed, retry := 0, 0, false
	var lastErr error
	var delivered []db.Delivery
	noticeID := func(n db.Notice) model.ID { return n.IncidentID }
	certID := func(c db.CertNotice) model.ID { return c.ID }
	for _, sub := range subs {
		o := notDelivered(done, sub.ID, db.DeliveryOpen, forSubscriber(sub, opens), noticeID)
		r := notDelivered(done, sub.ID, db.DeliveryResolve, forSubscriber(sub, resolves), noticeID)
		c := notDelivered(done, sub.ID, db.DeliveryCert, certsForSubscriber(sub, certs), certID)
		if len(o) == 0 && len(r) == 0 && len(c) == 0 {
			logging.Trace(ctx, "", "notify.skipped", "Rien de nouveau pour cet abonné", "subscriber_id", sub.ID, "reason", "not_subscribed_or_delivered")
			continue
		}
		// Les droits se relisent ici, juste avant l'envoi : un abonnement n'est pas une permission, et elle a pu être retirée.
		rights, err := store.SubscriberRights(ctx, sub.Email)
		if err != nil { // sans connaître ses droits, rien ne part : on réessaie au passage suivant
			failed, retry, lastErr = failed+1, true, err
			continue
		}
		o, heldO := allowed(o, func(n db.Notice) bool { return rights.Domain(sub, n.DomainID) })
		r, heldR := allowed(r, func(n db.Notice) bool { return rights.Domain(sub, n.DomainID) })
		c, heldC := allowed(c, func(x db.CertNotice) bool { return rights.Domain(sub, x.DomainID) })
		if len(heldO)+len(heldR)+len(heldC) > 0 {
			logging.Info(ctx, "", "notify.withheld", "alerte retenue : l'adresse n'a pas le droit de suivre ce domaine", "subscriber_id", sub.ID,
				"reason", "not_authorized", "incident_ids", idList(noticeIDs(append(slices.Clone(heldO), heldR...))), "certificates", len(heldC))
			// Retenue n'est pas retardée : elle ne partira pas plus tard, même si le droit revient.
			delivered = deliveries(delivered, sub.ID, db.DeliveryOpen, heldO, noticeID)
			delivered = deliveries(delivered, sub.ID, db.DeliveryResolve, heldR, noticeID)
			delivered = deliveries(delivered, sub.ID, db.DeliveryCert, heldC, certID)
		}
		if len(o) == 0 && len(r) == 0 && len(c) == 0 {
			continue
		}
		delivery := []any{"delivery_id", logging.NewID(), "subscriber_id", sub.ID, "channel_type", "mail",
			"incident_ids", idList(noticeIDs(append(slices.Clone(o), r...))), "certificates", len(c)}
		logging.Trace(ctx, "", "notify.delivery_started", "Envoi d'un mail d'alerte", delivery...)
		sc := cfg
		sc.Lang = i18n.Pick(sub.Language, cfg.Lang) // la langue choisie à l'abonnement, sinon celle du site
		// Le nombre de domaines en panne sur tout le site ne se dit qu'à qui voit tout le site.
		msg := composeAlert(sc, rights.Visible(sub), o, r, c, last, mass && rights.Everything(sub), len(down), active)
		start := time.Now()
		if err := cfg.Send(ctx, msg); err != nil {
			failed++
			lastErr = err
			retry = retry || !mail.Permanent(err)
			decision := "retry"
			if mail.Permanent(err) {
				decision = "abandoned"
			}
			logging.Error(ctx, "", "notify.delivery_failed", "mail d'alerte non envoyé",
				append(delivery, "err", err, "decision", decision, "duration_ms", time.Since(start))...)
			if !mail.Permanent(err) {
				continue
			}
			// Adresse refusée : rien à reprendre pour elle, elle est notée comme les envois réussis.
		} else {
			sent++
			logging.Debug(ctx, "", "notify.delivery_accepted", "Mail accepté par le serveur d'envoi",
				append(delivery, "outcome", "accepted", "duration_ms", time.Since(start))...)
		}
		delivered = deliveries(delivered, sub.ID, db.DeliveryOpen, o, noticeID)
		delivered = deliveries(delivered, sub.ID, db.DeliveryResolve, r, noticeID)
		delivered = deliveries(delivered, sub.ID, db.DeliveryCert, c, certID)
	}
	logging.Info(ctx, "", "notify.mails", "mails d'alerte", "opened", len(opens), "resolved", len(resolves), "certificates", len(certs),
		"sent", sent, "failed", failed, "incident_ids", idList(noticeIDs(append(slices.Clone(opens), resolves...))))
	// Un envoi a échoué pour une raison passagère (serveur injoignable, saturé…) : ceux qui ont reçu le mail sont notés, la
	// reprise n'enverra qu'aux autres. Un événement de plus de 24 h n'est plus retenté. Une adresse refusée (erreur
	// définitive) n'est pas retentée.
	if retry {
		if err := store.RecordSubscriberDeliveries(ctx, delivered); err != nil {
			return err
		}
		if err := store.MarkNotified(ctx, expiredNotices(notices, time.Now())); err != nil {
			return err
		}
		return lastErr
	}
	if err := store.MarkCertNotified(ctx, certIDs); err != nil {
		return err
	}
	return store.MarkNotified(ctx, all)
}

// downDomains : les domaines en panne parmi les ouvertures (les lenteurs ne comptent pas pour une panne générale) et
// les URL concernées (pour leurs dernières mesures).
func downDomains(opens []db.Notice) (map[model.ID]bool, []model.ID) {
	down := map[model.ID]bool{}
	ids := make([]model.ID, 0, len(opens))
	for _, n := range opens {
		if n.Kind == "down" {
			down[n.DomainID] = true
		}
		ids = append(ids, n.MonitorID)
	}
	return down, ids
}

// notDelivered : les événements que cet abonné n'a pas encore reçus (voir db.SubscriberDeliveries).
func notDelivered[T any](done map[db.Delivery]bool, sub model.ID, kind string, items []T, id func(T) model.ID) []T {
	if len(done) == 0 {
		return items
	}
	var out []T
	for _, x := range items {
		if !done[db.Delivery{Subscriber: sub, Kind: kind, Ref: id(x)}] {
			out = append(out, x)
		}
	}
	return out
}

// allowed sépare ce que l'abonné a le droit de recevoir de ce qui est retenu.
func allowed[T any](items []T, right func(T) bool) (mine, held []T) {
	for _, x := range items {
		if right(x) {
			mine = append(mine, x)
		} else {
			held = append(held, x)
		}
	}
	return mine, held
}

// deliveries ajoute à list les envois de ces événements à cet abonné.
func deliveries[T any](list []db.Delivery, sub model.ID, kind string, items []T, id func(T) model.ID) []db.Delivery {
	for _, x := range items {
		list = append(list, db.Delivery{Subscriber: sub, Kind: kind, Ref: id(x)})
	}
	return list
}

// expiredNotices : les incidents dont l'événement en attente (ouverture ou fermeture) date de plus de 24 h.
func expiredNotices(notices []db.Notice, now time.Time) []model.ID {
	var out []model.ID
	for _, n := range notices {
		at := n.StartedAt
		if n.ResolvePending && n.ResolvedAt != nil {
			at = *n.ResolvedAt
		}
		if now.Sub(at) > 24*time.Hour {
			out = append(out, n.IncidentID)
		}
	}
	return out
}

func forSubscriber(sub model.Subscriber, notices []db.Notice) []db.Notice {
	if sub.AllDomains {
		return notices
	}
	var out []db.Notice
	for _, n := range notices {
		if slices.ContainsFunc(sub.Domains, func(d model.DomainRef) bool { return d.ID == n.DomainID }) {
			out = append(out, n)
		}
	}
	return out
}

func certsForSubscriber(sub model.Subscriber, certs []db.CertNotice) []db.CertNotice {
	if sub.AllDomains {
		return certs
	}
	var out []db.CertNotice
	for _, c := range certs {
		if slices.ContainsFunc(sub.Domains, func(d model.DomainRef) bool { return d.ID == c.DomainID }) {
			out = append(out, c)
		}
	}
	return out
}

// composeAlert écrit le mail d'un abonné : pannes, lenteurs, certificats, retours à la normale puis suivis interrompus, par domaine.
func composeAlert(cfg mail.Config, sub model.Subscriber, opens, resolves []db.Notice, certs []db.CertNotice,
	last map[model.ID][]model.Check, mass bool, downDomains, active int) mail.Message {
	lang := cfg.Lang
	var b strings.Builder
	b.WriteString(alertBody(cfg, opens, resolves, certs, last, mass, downDomains, active))
	b.WriteString("-- \n")
	if sub.AllDomains {
		b.WriteString(i18n.T(lang, "subscribed.all") + "\n")
	} else {
		var names []string
		for _, d := range sub.Domains {
			if !d.Space { // les alertes du site n'en disent rien : le citer laisserait croire le contraire
				names = append(names, d.Name)
			}
		}
		b.WriteString(i18n.T(lang, "subscribed.some", strings.Join(names, ", ")) + "\n")
	}
	msg := mail.Message{To: sub.Email, Subject: alertSubject(lang, opens, resolves, certs, mass, downDomains), Body: b.String()}
	if cfg.PublicURL != "" {
		msg.Unsubscribe = cfg.Link("/abonnement?jeton=" + sub.Token)
		b.WriteString(i18n.T(lang, "manage", msg.Unsubscribe) + "\n")
		msg.Body = b.String()
	}
	return msg
}

// alertBody : le texte d'une alerte, commun aux mails et aux canaux (Slack, Telegram…) : pannes, lenteurs, certificats, retours à la
// normale puis suivis interrompus, regroupés par domaine.
func alertBody(cfg mail.Config, opens, resolves []db.Notice, certs []db.CertNotice, last map[model.ID][]model.Check,
	mass bool, downDomains, active int) string {
	now := time.Now().In(cfg.Location)
	lang := cfg.Lang
	var b strings.Builder
	if mass {
		b.WriteString(i18n.T(lang, "mass.head", downDomains, active) + "\n")
		b.WriteString(i18n.T(lang, "mass.why") + "\n\n")
	}
	detail := func(id model.ID) {
		if cfg.PublicURL != "" {
			b.WriteString("  " + i18n.T(lang, "detail", cfg.Link("/monitors/"+id.String())) + "\n")
		}
	}
	lastCheck := func(n db.Notice) *model.Check {
		if cs := last[n.MonitorID]; len(cs) > 0 {
			return &cs[0]
		}
		return nil
	}
	downs, slows := splitKind(opens)
	downRes, slowRes := splitKind(resolves)
	slowRes, slowCut := splitClosed(slowRes)

	for _, g := range byDomain(downs) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.down"), g[0].Domain) + "\n")
		for _, n := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", n.MonitorName, n.URL)
			b.WriteString("  " + i18n.T(lang, "down.since", clock(lang, n.StartedAt, now, cfg.Location),
				i18n.N(lang, "n.failures", max(1, n.FailureThreshold))) + "\n")
			c := lastCheck(n)
			if cause := causeOf(lang, n, c); cause != "" {
				b.WriteString("  " + i18n.T(lang, "cause", cause) + "\n")
			}
			if c != nil {
				if m := measures(lang, *c); m != "" {
					b.WriteString("  " + i18n.T(lang, "measures", m) + "\n")
				}
			}
			detail(n.MonitorID)
		}
		b.WriteString("\n")
	}
	for _, g := range byDomain(slows) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.slow"), g[0].Domain) + "\n")
		for _, n := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", n.MonitorName, n.URL)
			b.WriteString("  " + i18n.T(lang, "slow.since", clock(lang, n.StartedAt, now, cfg.Location),
				i18n.N(lang, "n.measures", max(1, n.FailureThreshold))) + "\n")
			if n.LastError != "" {
				b.WriteString("  " + i18n.T(lang, "cause", slowCause(lang, n.LastError)) + "\n")
			}
			if c := lastCheck(n); c != nil {
				if m := measures(lang, *c); m != "" {
					b.WriteString("  " + i18n.T(lang, "measures", m) + "\n")
				}
			}
			detail(n.MonitorID)
		}
		b.WriteString("\n")
	}
	certsOnly, names := splitExpiry(certs)
	for _, g := range certsByDomain(certsOnly) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.cert"), g[0].Domain) + "\n")
		for _, c := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", c.MonitorName, c.URL)
			if c.Host != "" {
				b.WriteString("  " + i18n.T(lang, "cert.hosts", c.Host) + "\n")
			}
			fmt.Fprintf(&b, "  %s\n", certLine(lang, c, now))
			detail(c.MonitorID)
		}
		b.WriteString("\n")
	}
	for _, c := range names {
		fmt.Fprintf(&b, "%s\n  %s\n\n", i18n.T(lang, "head", i18n.T(lang, "label.name"), c.Domain), certLine(lang, c, now))
	}
	for _, g := range byDomain(downRes) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.restored"), g[0].Domain) + "\n")
		for _, n := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", n.MonitorName, n.URL)
			if n.ResolvedAt != nil {
				b.WriteString("  " + i18n.T(lang, "restored.line", clock(lang, *n.ResolvedAt, now, cfg.Location),
					duration(lang, n.ResolvedAt.Sub(n.StartedAt)), clock(lang, n.StartedAt, now, cfg.Location)) + "\n")
			}
			detail(n.MonitorID)
		}
		b.WriteString("\n")
	}
	for _, g := range byDomain(slowRes) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.slowOk"), g[0].Domain) + "\n")
		for _, n := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", n.MonitorName, n.URL)
			if n.ResolvedAt != nil {
				b.WriteString("  " + i18n.T(lang, "slowOk.line", clock(lang, *n.ResolvedAt, now, cfg.Location),
					duration(lang, n.ResolvedAt.Sub(n.StartedAt)), clock(lang, n.StartedAt, now, cfg.Location)) + "\n")
			}
			detail(n.MonitorID)
		}
		b.WriteString("\n")
	}
	for _, g := range byDomain(slowCut) {
		b.WriteString(i18n.T(lang, "head", i18n.T(lang, "label.slowCut"), g[0].Domain) + "\n")
		for _, n := range g {
			fmt.Fprintf(&b, "\n  %s\n  %s\n", n.MonitorName, n.URL)
			if n.ResolvedAt != nil {
				b.WriteString("  " + i18n.T(lang, "slowCut.line", clock(lang, *n.ResolvedAt, now, cfg.Location), clock(lang, n.StartedAt, now, cfg.Location)) + "\n")
			}
			detail(n.MonitorID)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// dedupeCerts garde une alerte par certificat (l'URL et la date de fin) ou par nom de domaine, la plus urgente : un certificat tombé
// en orange puis en rouge entre deux passages ne fait qu'une ligne. Deux certificats d'un même parcours en font deux.
func dedupeCerts(cs []db.CertNotice) []db.CertNotice {
	type key struct {
		kind string
		id   model.ID
		end  int64
	}
	best := map[key]int{}
	var out []db.CertNotice
	for _, c := range cs {
		k := key{c.Kind, c.MonitorID, c.NotAfter.Unix()}
		if c.Level == "changed" { // un changement d'autorité ne remplace pas une alerte d'expiration, ni l'inverse
			k.kind = "changed"
		}
		if c.Kind == "domain" {
			k.id, k.end = c.DomainID, 0
		}
		i, seen := best[k]
		switch {
		case !seen:
			best[k] = len(out)
			out = append(out, c)
		case c.Level == "crit" || out[i].Level != "crit":
			out[i] = c
		}
	}
	return out
}

// splitExpiry sépare les alertes de certificat de celles de nom de domaine.
func splitExpiry(cs []db.CertNotice) (certs, names []db.CertNotice) {
	for _, c := range cs {
		if c.Kind == "domain" {
			names = append(names, c)
		} else {
			certs = append(certs, c)
		}
	}
	return certs, names
}

// splitKind sépare les pannes des lenteurs.
func splitKind(ns []db.Notice) (downs, slows []db.Notice) {
	for _, n := range ns {
		if n.Kind == "slow" {
			slows = append(slows, n)
		} else {
			downs = append(downs, n)
		}
	}
	return downs, slows
}

// splitClosed sépare les retours à la normale des suivis arrêtés sans qu'il y en ait un (voir model.Incident.ClosedReason).
func splitClosed(ns []db.Notice) (back, cut []db.Notice) {
	for _, n := range ns {
		if n.ClosedReason != "" {
			cut = append(cut, n)
		} else {
			back = append(back, n)
		}
	}
	return back, cut
}

// certByDomain regroupe les alertes de certificat par domaine (elles arrivent triées par domaine).
func certsByDomain(cs []db.CertNotice) [][]db.CertNotice {
	var out [][]db.CertNotice
	for _, c := range cs {
		if len(out) > 0 && out[len(out)-1][0].DomainID == c.DomainID {
			out[len(out)-1] = append(out[len(out)-1], c)
			continue
		}
		out = append(out, []db.CertNotice{c})
	}
	return out
}

// certLine : « Expire le 12/01/2027, dans 5 jours : urgent » (rouge) ou « : à renouveler » (orange), « A expiré le 10/01/2027 : urgent ».
func certLine(lang string, c db.CertNotice, now time.Time) string {
	if c.Level == "changed" { // « A changé d'autorité : Let's Encrypt → Sectigo. Le nouveau expire le 12/01/2027. »
		return i18n.T(lang, "cert.changed", c.Detail, dateOf(lang, c.NotAfter.In(now.Location())))
	}
	days := int(math.Ceil(c.NotAfter.Sub(now).Hours() / 24))
	if days <= 0 {
		return i18n.T(lang, "cert.expired", dateOf(lang, c.NotAfter.In(now.Location())))
	}
	left := i18n.T(lang, "cert.in", i18n.N(lang, "n.days.in", days))
	verdict := i18n.T(lang, "cert.renew")
	if c.Level == "crit" {
		verdict = i18n.T(lang, "cert.urgent")
	}
	return i18n.T(lang, "cert.line", dateOf(lang, c.NotAfter.In(now.Location())), left, verdict)
}

// dateOf : la date du jour d'un certificat, dans l'ordre de la langue (12/01/2027, 01/12/2027 en anglais, 12.01.2027 en allemand).
func dateOf(lang string, t time.Time) string {
	switch i18n.Normalize(lang) {
	case "en":
		return t.Format("2006-01-02")
	case "de":
		return t.Format("02.01.2006")
	}
	return t.Format("02/01/2006")
}

// causeOf : la dernière erreur de l'incident, et où la dernière requête s'est arrêtée.
func causeOf(lang string, n db.Notice, c *model.Check) string {
	cause := n.LastError
	if c != nil {
		if at := stoppedAt(lang, *c); at != "" {
			cause += ", " + at
		}
	}
	return cause
}

// stoppedAt : la phase où la requête s'est arrêtée, telle que le moteur de mesure l'a relevée, et son étape après une redirection :
// « phase DNS, étape 2 ». Une redirection non suivie est déjà nommée par l'erreur : seule son étape s'ajoute. Vide : une réponse a été
// lue jusqu'au bout, ou la mesure ne le dit pas.
func stoppedAt(lang string, c model.Check) string {
	p, step := c.Failed()
	var at []string
	switch {
	case p == model.PhaseNone:
		return ""
	case p.Timed():
		at = append(at, i18n.T(lang, "at.phase", phaseName(lang, p.String())))
	case p != model.PhaseRedirect:
		at = append(at, i18n.T(lang, "at."+p.String()))
	}
	if step > 1 {
		at = append(at, i18n.T(lang, "at.step", step))
	}
	return strings.Join(at, ", ")
}

func alertSubject(lang string, opens, resolves []db.Notice, certs []db.CertNotice, mass bool, downDomains int) string {
	if mass {
		return i18n.T(lang, "mass.subject", downDomains)
	}
	downs, slows := splitKind(opens)
	downRes, slowRes := splitKind(resolves)
	slowRes, slowCut := splitClosed(slowRes)
	var parts []string
	add := func(label, what string) {
		if what == "" {
			return
		}
		if len(parts) > 0 {
			label = lowerFirst(lang, label)
		}
		parts = append(parts, i18n.T(lang, "head", label, what))
	}
	if len(downs) > 0 {
		add(i18n.T(lang, "label.down"), domainsLabel(lang, downs))
	}
	if len(slows) > 0 {
		add(i18n.T(lang, "label.slow"), domainsLabel(lang, slows))
	}
	certsOnly, names := splitExpiry(certs)
	if len(certsOnly) > 0 {
		add(i18n.T(lang, "label.cert"), certsLabel(lang, certsOnly))
	}
	if len(names) > 0 {
		add(i18n.T(lang, "label.name"), certsLabel(lang, names))
	}
	if len(downRes) > 0 {
		add(i18n.T(lang, "label.restored"), domainsLabel(lang, downRes))
	}
	if len(slowRes) > 0 {
		add(i18n.T(lang, "label.slowOk"), domainsLabel(lang, slowRes))
	}
	if len(slowCut) > 0 {
		add(i18n.T(lang, "label.slowCut"), domainsLabel(lang, slowCut))
	}
	return strings.Join(parts, " - ")
}

// certsLabel : les domaines dont un certificat expire, comme domainsLabel.
func certsLabel(lang string, cs []db.CertNotice) string {
	ns := make([]db.Notice, len(cs))
	for i, c := range cs {
		ns[i] = db.Notice{DomainID: c.DomainID, Domain: c.Domain}
	}
	return domainsLabel(lang, ns)
}

// lowerFirst met la première lettre en minuscule dans les langues où les mots ordinaires n'ont pas de majuscule (pas l'allemand,
// dont les noms en portent une).
func lowerFirst(lang, s string) string {
	if s == "" || i18n.Normalize(lang) == "de" {
		return s
	}
	r := []rune(s)
	return strings.ToLower(string(r[0])) + string(r[1:])
}

// domainsLabel : « example.com », « example.com (2 URL) » ou « 3 domaines (a.com, b.com, c.com) ».
func domainsLabel(lang string, ns []db.Notice) string {
	g := byDomain(ns)
	if len(g) == 1 {
		if len(g[0]) > 1 {
			return i18n.T(lang, "domain.urls", g[0][0].Domain, len(g[0]))
		}
		return g[0][0].Domain
	}
	names := make([]string, 0, 3)
	for i, x := range g {
		if i == 3 {
			names = append(names, "…")
			break
		}
		names = append(names, x[0].Domain)
	}
	return i18n.T(lang, "domains.list", len(g), strings.Join(names, ", "))
}

// byDomain regroupe les incidents par domaine (ils arrivent triés par domaine).
func byDomain(ns []db.Notice) [][]db.Notice {
	var out [][]db.Notice
	for _, n := range ns {
		if len(out) > 0 && out[len(out)-1][0].DomainID == n.DomainID {
			out[len(out)-1] = append(out[len(out)-1], n)
			continue
		}
		out = append(out, []db.Notice{n})
	}
	return out
}

// measures : la durée de chaque phase qui a eu lieu, « DNS 12 ms, TCP 25 ms, TLS 10,0 s ». Une mesure qui ne dit pas lesquelles donne
// celles qui ont une durée.
func measures(lang string, c model.Check) string {
	r, known := c.Phases()
	var parts []string
	for _, p := range model.TimedPhases {
		v := c.PhaseMs(p)
		if known && (!r.Ran(p) || r.State(p) == model.StateUnavailable) || !known && v == 0 {
			continue
		}
		parts = append(parts, phaseName(lang, p.String())+" "+fmtMs(lang, v))
	}
	return strings.Join(parts, ", ")
}

func fmtMs(lang string, v float64) string {
	if v < 0.5 { // mesurée, mais plus courte que ce que le texte peut dire
		return "< 1 ms"
	}
	if v < 1000 {
		return fmt.Sprintf("%.0f ms", v)
	}
	s := fmt.Sprintf("%.1f s", v/1000)
	if i18n.Normalize(lang) == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

// clock : « 14:02 » aujourd'hui, « 28/11 14:02 » un autre jour.
func clock(lang string, t, now time.Time, loc *time.Location) string {
	t = t.In(loc)
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	switch i18n.Normalize(lang) {
	case "en":
		return t.Format("01/02 15:04")
	case "de":
		return t.Format("02.01. 15:04")
	}
	return t.Format("02/01 15:04")
}

// duration : « 45 s », « 12 min », « 2 h 05 », « 3 j 4 h ».
func duration(lang string, d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", max(s, 0))
	case s < 3600:
		return fmt.Sprintf("%d min", s/60)
	case s < 86400:
		return fmt.Sprintf("%d h %02d", s/3600, s%3600/60)
	default:
		return fmt.Sprintf("%d %s %d h", s/86400, dayUnit(lang), s%86400/3600)
	}
}

// dayUnit : l'abréviation du jour dans « 3 j 4 h ».
func dayUnit(lang string) string {
	switch i18n.Normalize(lang) {
	case "en", "es", "pt":
		return "d"
	case "de":
		return "T"
	}
	return "j"
}

// phaseName : le nom d'une phase dans la langue du texte. Seul « Téléchargement » se traduit, les autres sont des sigles.
func phaseName(lang, p string) string {
	if p == "download" {
		return i18n.T(lang, "phase.download")
	}
	return phaseNames[p]
}

// storedNames : les noms de phases à traduire dans un texte enregistré, avec ceux qu'écrivaient les versions précédentes (« Connexion »
// et « Download »).
var storedNames = map[string]string{
	"Connexion": "phase.connect", connectAndProxy: "phase.connectProxy", "Download": "phase.download", phaseNames["download"]: "phase.download",
}

var (
	slowUsual = regexp.MustCompile(`^Plus lent que d'habitude : (.+) au lieu de (.+) en général$`)
	slowOver  = regexp.MustCompile(`^Au-delà du seuil : ([^()]+?)(?: \(le total est aussi plus lent que d'habitude : (.+) au lieu de (.+)\))?$`)
)

// slowCause réécrit dans la langue du texte la cause d'une lenteur, que le checker enregistre en français
// (« Plus lent que d'habitude : 1,2 s au lieu de 300 ms en général »). Un texte d'une autre forme reste tel quel.
func slowCause(lang, s string) string {
	num := func(v string) string { return localNum(lang, v) }
	if m := slowUsual.FindStringSubmatch(s); m != nil {
		return i18n.T(lang, "slow.usual", num(m[1]), num(m[2]))
	}
	if m := slowOver.FindStringSubmatch(s); m != nil {
		names := strings.Split(m[1], ", ")
		for i, n := range names {
			if key, ok := storedNames[n]; ok {
				names[i] = i18n.T(lang, key)
			}
		}
		out := i18n.T(lang, "slow.over", strings.Join(names, ", "))
		if m[2] != "" {
			out += " " + i18n.T(lang, "slow.overTotal", num(m[2]), num(m[3]))
		}
		return out
	}
	return s
}

// localNum : « 1,2 s » écrit avec la virgule du français devient « 1.2 s » en anglais ; les autres durées ne bougent pas.
func localNum(lang, v string) string {
	if i18n.Normalize(lang) == "en" {
		return strings.Replace(v, ",", ".", 1)
	}
	return v
}
