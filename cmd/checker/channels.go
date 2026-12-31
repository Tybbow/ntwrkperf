package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/mail"
	"monitoring/internal/model"
)

// Alertes vers les canaux (webhook, Slack, Discord, Teams, Telegram, ntfy). Toutes les 30 s, chaque canal actif reçoit
// ce qui lui manque : un seul message par passage, regroupé par domaine comme le mail. Ce que chaque canal a déjà reçu
// est noté par canal (channel_deliveries) : un canal en panne est retenté sans jamais recevoir deux fois le même message,
// et sans retarder les autres ni les mails.
const channelEvery = 30 * time.Second

// sender : l'envoi d'un message (channel.Send, remplacé dans les tests).
type sender func(ctx context.Context, kind string, cfg channel.Config, msg channel.Message) error

// retry : l'attente d'un canal qui vient d'échouer (30 s, 1 min, 2 min, 4 min, 8 min, puis 15 min).
type retry struct {
	failures int
	next     time.Time
	since    time.Time // premier échec de la série (autosurveillance : âge du plus ancien envoi en attente)
	kind     string
}

// channelLoop : cfg ne sert qu'à écrire les messages (adresse de l'interface, fuseau) ; relue à chaque tour.
func channelLoop(ctx context.Context, store *db.Store, env mail.Config) {
	t := time.NewTicker(channelEvery)
	defer t.Stop()
	wait := map[model.ID]*retry{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		cfg, _, err := store.MailConfig(ctx, env)
		if err != nil {
			slog.Error("réglages d'envoi des mails", "event", "notify.config_failed", "err", err)
			cfg = env
		}
		channelsOnce(ctx, store, cfg, channel.Send, wait)
	}
}

func channelsOnce(ctx context.Context, store *db.Store, cfg mail.Config, send sender, wait map[model.ID]*retry) {
	done := tel.task("channels", channelEvery)
	jobs, err := store.EnabledChannels(ctx)
	done(err)
	if err != nil {
		slog.Error("lecture des canaux d'alerte", "event", "notify.channels_failed", "err", err)
		return
	}
	now := time.Now()
	defer reportWaiting(wait)
	for _, job := range jobs {
		if w := wait[job.ID]; w != nil && now.Before(w.next) {
			continue
		}
		var err error
		// Chaque canal a son identifiant de passage ; ses lignes ne sont écrites que s'il a quelque chose à envoyer.
		jctx := logging.WithOp(ctx, logging.NewOp("job_id", "channel_id", job.ID, "channel_type", job.Kind))
		if channel.IsTicket(job.Kind) { // un ticket par incident, au lieu d'un message regroupé
			err = deliverTickets(jctx, store, cfg, job, realTickets)
		} else {
			err = deliver(jctx, store, cfg, job, send)
			if gerr := deliverGroups(jctx, store, cfg, job, send); err == nil {
				err = gerr
			}
		}
		tel.channelPass(job.Kind, err)
		if err != nil {
			w := wait[job.ID]
			if w == nil {
				w = &retry{since: now, kind: job.Kind}
				wait[job.ID] = w
			}
			w.failures++
			w.next = now.Add(channelEvery * time.Duration(min(1<<min(w.failures-1, 5), 30)))
			logging.Error(jctx, "", "notify.delivery_failed", "canal d'alerte", "err", err, "attempt", w.failures, "next_try", w.next,
				"decision", "retry")
			continue
		}
		delete(wait, job.ID)
	}
}

// reportWaiting : par type de canal, combien attendent un nouvel essai et depuis quand le plus ancien échoue.
func reportWaiting(wait map[model.ID]*retry) {
	type agg struct {
		n      int
		oldest time.Time
	}
	by := map[string]*agg{}
	for _, w := range wait {
		a := by[w.kind]
		if a == nil {
			a = &agg{}
			by[w.kind] = a
		}
		a.n++
		if a.oldest.IsZero() || w.since.Before(a.oldest) {
			a.oldest = w.since
		}
	}
	tel.mu.Lock()
	kinds := make([]string, 0, len(tel.channels))
	for k := range tel.channels {
		kinds = append(kinds, k)
	}
	tel.mu.Unlock()
	for _, k := range kinds { // un type qui n'attend plus repasse à zéro
		if k != "mail" && by[k] == nil {
			tel.channelWaiting(k, 0, time.Time{})
		}
	}
	for k, a := range by {
		tel.channelWaiting(k, a.n, a.oldest)
	}
}

// deliver envoie à un canal ce qu'il n'a pas encore reçu. Une erreur veut dire « rien n'a été noté, réessayer ».
func deliver(ctx context.Context, store *db.Store, cfg mail.Config, job db.ChannelJob, send sender) error {
	if job.ConfigErr != nil {
		err := errors.New("configuration illisible : SECRETS_KEY absente ou différente de celle d'origine")
		_ = store.SetChannelResult(ctx, job.ID, err)
		return err
	}
	notices, err := store.ChannelNotices(ctx, job.Channel)
	if err != nil {
		return err
	}
	certs, err := store.ChannelCertNotices(ctx, job.Channel)
	if err != nil || (len(notices) == 0 && len(certs) == 0) {
		return err
	}
	var opens, resolves []db.Notice
	var silent []model.ID // ouverte et refermée avant d'avoir été annoncée : rien à dire
	for _, n := range notices {
		switch {
		case n.Muted: // maintenance planifiée : noté comme reçu, ni maintenant ni après
			silent = append(silent, n.IncidentID)
			logging.Info(ctx, "", "window.notification_suppressed", "alerte tue : URL en maintenance planifiée", "incident_id", n.IncidentID, "monitor_id", n.MonitorID)
		case n.OpenPending && n.ResolvedAt != nil:
			silent = append(silent, n.IncidentID)
		case n.OpenPending:
			opens = append(opens, n)
		case n.ResolvePending:
			resolves = append(resolves, n)
		}
	}
	if err := store.RecordDeliveries(ctx, job.ID, silent, silent); err != nil {
		return err
	}
	if len(opens) == 0 && len(resolves) == 0 && len(certs) == 0 {
		return nil
	}
	certIDs := make([]model.ID, len(certs))
	for i, c := range certs {
		certIDs[i] = c.ID
	}
	certs = dedupeCerts(certs)

	active, err := store.ActiveDomains(ctx)
	if err != nil {
		return err
	}
	down, ids := downDomains(opens)
	last, err := store.RecentChecks(ctx, ids, 1)
	if err != nil {
		return err
	}
	mass := len(down) >= massDomains && 2*len(down) >= active
	msg := composeChannel(cfg, opens, resolves, certs, last, mass, len(down), active)

	delivery := []any{"delivery_id", logging.NewID(), "incident_ids", idList(noticeIDs(append(slices.Clone(opens), resolves...))),
		"certificates", len(certs)}
	logging.Trace(ctx, "", "notify.delivery_started", "Envoi vers un canal d'alerte", delivery...)
	start := time.Now()
	sendErr := send(ctx, job.Kind, job.Config, msg)
	_ = store.SetChannelResult(ctx, job.ID, sendErr)
	if sendErr != nil {
		return sendErr
	}
	logging.Info(ctx, "", "notify.delivery_accepted", "canal d'alerte", append(delivery, "outcome", "accepted",
		"opened", len(opens), "resolved", len(resolves), "duration_ms", time.Since(start))...)
	if err := store.RecordCertDeliveries(ctx, job.ID, certIDs); err != nil {
		return err
	}
	return store.RecordDeliveries(ctx, job.ID, noticeIDs(opens), noticeIDs(resolves))
}

func noticeIDs(ns []db.Notice) []model.ID {
	out := make([]model.ID, len(ns))
	for i, n := range ns {
		out[i] = n.IncidentID
	}
	return out
}

// composeChannel écrit le message d'un canal : le même texte que le mail, et le détail structuré pour les webhooks.
func composeChannel(cfg mail.Config, opens, resolves []db.Notice, certs []db.CertNotice, last map[model.ID][]model.Check,
	mass bool, downDomains, active int) channel.Message {
	msg := channel.Message{
		Status: "resolved", Title: alertSubject(cfg.Lang, opens, resolves, certs, mass, downDomains), Mass: mass, SentAt: time.Now().UTC(),
		Text: strings.TrimSpace(alertBody(cfg, opens, resolves, certs, last, mass, downDomains, active)),
	}
	link := func(id model.ID) string {
		if cfg.PublicURL == "" {
			return ""
		}
		return cfg.Link("/monitors/" + id.String())
	}
	// Le statut du message est le plus grave de ce qu'il annonce : panne, lenteur, certificat, suivi interrompu, puis retour à la normale.
	rank := map[string]int{"resolved": 0, "closed": 1, "certificate": 2, "domain": 2, "slow": 3, "down": 4}
	raise := func(status string) {
		if rank[status] > rank[msg.Status] {
			msg.Status = status
		}
	}
	for _, n := range opens {
		var c *model.Check
		if cs := last[n.MonitorID]; len(cs) > 0 {
			c = &cs[0]
		}
		event, cause := "down", causeOf(cfg.Lang, n, c)
		if n.Kind == "slow" {
			event, cause = "slow", slowCause(cfg.Lang, n.LastError)
		}
		raise(event)
		a := channel.Alert{Event: event, Domain: n.Domain, MonitorID: n.MonitorID.String(), Name: n.MonitorName,
			URL: n.URL, Cause: cause, StartedAt: n.StartedAt, Link: link(n.MonitorID)}
		if event == "down" && c != nil {
			a.FailedPhase, a.FailedStep = c.FailedPhase, c.FailedStep
		}
		msg.Alerts = append(msg.Alerts, a)
	}
	for _, c := range certs {
		exp := c.NotAfter
		if c.Kind == "domain" { // un nom de domaine n'a pas d'URL
			raise("domain")
			msg.Alerts = append(msg.Alerts, channel.Alert{Event: "domain", Domain: c.Domain, ExpiresAt: &exp, Level: c.Level, StartedAt: time.Now().UTC()})
			continue
		}
		raise("certificate")
		msg.Alerts = append(msg.Alerts, channel.Alert{Event: "certificate", Domain: c.Domain, MonitorID: c.MonitorID.String(), Name: c.MonitorName,
			URL: c.URL, Host: c.Host, ExpiresAt: &exp, Level: c.Level, Cause: c.Detail, StartedAt: time.Now().UTC(), Link: link(c.MonitorID)})
	}
	for _, n := range resolves {
		event := "resolved"
		if n.Kind == "slow" {
			event = "slow_resolved"
		}
		if n.ClosedReason != "" {
			event = "slow_closed"
			raise("closed")
		}
		msg.Alerts = append(msg.Alerts, channel.Alert{Event: event, Domain: n.Domain, MonitorID: n.MonitorID.String(), Name: n.MonitorName,
			URL: n.URL, StartedAt: n.StartedAt, ResolvedAt: n.ResolvedAt, ClosedReason: n.ClosedReason, Link: link(n.MonitorID)})
	}
	if len(msg.Alerts) > 0 {
		msg.Link = msg.Alerts[0].Link
	}
	return msg
}
