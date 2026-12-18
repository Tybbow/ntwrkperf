package main

import (
	"context"
	"log/slog"
	"time"

	"monitoring/internal/channel"
	"monitoring/internal/db"
	"monitoring/internal/i18n"
	"monitoring/internal/mail"
	"monitoring/internal/telemetry"
)

// Surveillance du checker : le checker écrit un battement toutes les 15 s (db.Heartbeat). Un checker arrêté ne peut pas
// dire qu'il l'est : c'est l'API, un autre processus, qui s'en aperçoit et prévient, une fois à l'arrêt et une fois au
// retour. Elle prévient les adresses de Paramètres > Notifications > Alertes (« alertes du système ») et les connecteurs
// qui suivent tous les domaines.

const (
	watchEvery = 30 * time.Second
	staleAfter = telemetry.BeatStopped // un battement plus vieux : le checker est arrêté

	// Une interruption du réseau du checker n'est annoncée qu'après 2 minutes : une coupure de quelques secondes ne
	// vaut pas deux messages.
	netAlertAfter = 2 * time.Minute
)

// outbox : ce que la surveillance sait envoyer (remplacé dans les tests).
type outbox struct {
	mail    func(ctx context.Context, cfg mail.Config, m mail.Message) error
	channel func(ctx context.Context, kind string, cfg channel.Config, m channel.Message) error
}

func realOutbox() outbox {
	return outbox{
		mail:    func(ctx context.Context, cfg mail.Config, m mail.Message) error { return cfg.Send(ctx, m) },
		channel: channel.Send,
	}
}

func watchLoop(ctx context.Context, store *db.Store, env mail.Config, platform func(context.Context, time.Time) telemetry.HealthInput) {
	started := time.Now()
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	out := realOutbox()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := watchOnce(ctx, store, env, started, time.Now(), out); err != nil {
			slog.Error("surveillance du checker", "err", err)
		}
		// Après le démarrage de l'API seulement (même délai que pour le checker) : les états publiés ont le temps d'arriver.
		if now := time.Now(); now.Sub(started) > staleAfter {
			if err := watchPlatform(ctx, store, env, out, platform(ctx, now), now); err != nil {
				slog.Error("santé de la plateforme", "err", err)
			}
		}
	}
}

// watchOnce compare le dernier battement à l'heure. L'API qui vient de démarrer attend aussi 3 minutes : après un
// redémarrage de toute l'installation, le checker n'a pas encore eu le temps de battre.
func watchOnce(ctx context.Context, store *db.Store, env mail.Config, started, now time.Time, out outbox) error {
	hb, err := store.LastHeartbeat(ctx)
	if err != nil || hb == nil {
		return err // jamais démarré : rien à surveiller
	}
	w, err := store.Watch(ctx)
	if err != nil {
		return err
	}
	stale := now.Sub(hb.At) > staleAfter && now.Sub(started) > staleAfter
	switch {
	case stale && w.DownSince.IsZero():
		slog.Error("le checker ne répond plus", "dernier battement", hb.At.Format(time.RFC3339))
		// L'état est noté même si l'envoi échoue : on ne prévient pas toutes les 30 s.
		w.DownSince = hb.At
		if err := store.SetWatch(ctx, w); err != nil {
			return err
		}
		title, text, status := checkerMessage(true, hb.At, now, locationOf(ctx, store, env), langOf(ctx, store, env))
		sendSystem(ctx, store, env, out, title, text, status, now)
	case !stale && !w.DownSince.IsZero() && now.Sub(hb.At) <= staleAfter:
		slog.Info("le checker a repris", "arrêté depuis", w.DownSince.Format(time.RFC3339))
		since := w.DownSince
		w.DownSince = time.Time{}
		if err := store.SetWatch(ctx, w); err != nil {
			return err
		}
		title, text, status := checkerMessage(false, since, now, locationOf(ctx, store, env), langOf(ctx, store, env))
		sendSystem(ctx, store, env, out, title, text, status, now)
	}
	if now.Sub(hb.At) > staleAfter {
		return nil // un battement périmé ne dit rien de l'état actuel du réseau du checker
	}
	return watchNetwork(ctx, store, env, out, hb, now)
}

// watchNetwork annonce l'interruption du réseau du checker (le garde-fou ignore alors ses mesures en échec, voir
// cmd/checker/network.go) puis son retour, qui dit combien de temps elle a duré. L'annonce de l'interruption est refaite
// à chaque passage tant qu'aucun envoi n'a réussi : un mail ou un connecteur qui passe par Internet peut échouer pendant
// la coupure, et le message de retour est alors le premier que l'on reçoit.
func watchNetwork(ctx context.Context, store *db.Store, env mail.Config, out outbox, hb *db.Heartbeat, now time.Time) error {
	w, err := store.Watch(ctx)
	if err != nil {
		return err
	}
	loc, lang := locationOf(ctx, store, env), langOf(ctx, store, env)
	switch {
	case hb.NetworkDownSince != nil && now.Sub(*hb.NetworkDownSince) >= netAlertAfter && !w.NetNotified:
		title, text, status := networkMessage(true, *hb.NetworkDownSince, now, loc, lang)
		slog.Warn("le réseau du checker est interrompu", "depuis", hb.NetworkDownSince.Format(time.RFC3339))
		w.NetDownSince = *hb.NetworkDownSince
		w.NetNotified = sendSystem(ctx, store, env, out, title, text, status, now)
		return store.SetWatch(ctx, w)
	case hb.NetworkDownSince == nil && w.NetNotified:
		title, text, status := networkMessage(false, w.NetDownSince, now, loc, lang)
		slog.Info("le réseau du checker est rétabli", "interrompu depuis", w.NetDownSince.Format(time.RFC3339))
		sendSystem(ctx, store, env, out, title, text, status, now)
		w.NetDownSince, w.NetNotified = time.Time{}, false
		return store.SetWatch(ctx, w)
	case hb.NetworkDownSince == nil && !w.NetDownSince.IsZero():
		w.NetDownSince = time.Time{} // une coupure trop courte pour être annoncée
		return store.SetWatch(ctx, w)
	}
	return nil
}

// locationOf : le fuseau des heures écrites dans les messages.
func locationOf(ctx context.Context, store *db.Store, env mail.Config) *time.Location {
	cfg, _, err := store.MailConfig(ctx, env)
	if err != nil || cfg.Location == nil {
		return time.UTC
	}
	return cfg.Location
}

// langOf : la langue des messages du système, celle du site.
func langOf(ctx context.Context, store *db.Store, env mail.Config) string {
	cfg, _, _ := store.MailConfig(ctx, env)
	return i18n.Pick(cfg.Lang, "")
}

// sendSystem envoie un message du système aux adresses réglées et aux connecteurs qui suivent tous les domaines.
// Retourne vrai si au moins un envoi a réussi, ou s'il n'y avait personne à prévenir (rien ne sert de réessayer).
func sendSystem(ctx context.Context, store *db.Store, env mail.Config, out outbox, title, text, status string, now time.Time) bool {
	cfg, _, err := store.MailConfig(ctx, env)
	if err != nil {
		slog.Error("réglages d'envoi des mails", "err", err)
		cfg = env
	}
	g, err := store.AlertGlobals(ctx)
	if err != nil {
		slog.Error("réglages d'alerte", "err", err)
		return false
	}
	attempted, delivered := 0, 0
	emails, _ := db.SystemEmails(g.SystemEmail)
	if cfg.Configured() {
		for _, to := range emails {
			attempted++
			if err := out.mail(ctx, cfg, mail.Message{To: to, Subject: title, Body: text}); err != nil {
				slog.Error("mail du système", "err", err)
			} else {
				delivered++
			}
		}
	} else if len(emails) > 0 {
		slog.Warn("alerte du système non envoyée par mail : aucun serveur SMTP réglé")
	}
	jobs, err := store.EnabledChannels(ctx)
	if err != nil {
		slog.Error("lecture des connecteurs", "err", err)
		return delivered > 0
	}
	for _, j := range jobs {
		if !j.AllDomains || j.ConfigErr != nil {
			continue
		}
		msg := channel.Message{Status: status, Title: title, Text: text, SentAt: now.UTC()}
		if cfg.PublicURL != "" {
			msg.Link = cfg.Link("/")
		}
		attempted++
		if err := out.channel(ctx, j.Kind, j.Config, msg); err != nil {
			slog.Error("connecteur du système", "canal", j.Name, "err", err)
		} else {
			delivered++
		}
	}
	return attempted == 0 || delivered > 0
}

// stamp : la date et l'heure d'un message, dans l'ordre de la langue.
func stamp(lang string, t time.Time, loc *time.Location) string {
	t = t.In(loc)
	switch i18n.Normalize(lang) {
	case "en":
		return t.Format("2006-01-02 15:04")
	case "de":
		return t.Format("02.01.2006 15:04")
	}
	return t.Format("02/01/2006 15:04")
}

// checkerMessage : le texte du mail et des connecteurs. Le statut est « checker_down » ou « resolved ».
func checkerMessage(down bool, since, now time.Time, loc *time.Location, lang string) (title, text, status string) {
	at := stamp(lang, since, loc)
	mins := int(now.Sub(since).Round(time.Minute) / time.Minute)
	if down {
		return i18n.T(lang, "sys.stopped.title"), i18n.T(lang, "sys.stopped.body", at, mins), "checker_down"
	}
	return i18n.T(lang, "sys.resumed.title"), i18n.T(lang, "sys.resumed.body", at, mins), "resolved"
}

// networkMessage : l'interruption du réseau du checker, puis son retour. Le statut est « network_down » ou « resolved ».
func networkMessage(down bool, since, now time.Time, loc *time.Location, lang string) (title, text, status string) {
	at := stamp(lang, since, loc)
	mins := int(now.Sub(since).Round(time.Minute) / time.Minute)
	if down {
		return i18n.T(lang, "sys.net.title"), i18n.T(lang, "sys.net.body", at), "network_down"
	}
	return i18n.T(lang, "sys.netBack.title"), i18n.T(lang, "sys.netBack.body", at, mins), "resolved"
}
