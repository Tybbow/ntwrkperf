package main

import (
	"context"

	"log/slog"
	"slices"
	"strings"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/httpapi"
	"monitoring/internal/i18n"
	"monitoring/internal/mail"
	"monitoring/internal/telemetry"
)

// Autosurveillance côté API : un échantillon de l'état de l'API toutes les 5 minutes, et les alertes internes.
//
// Une alerte interne regroupe tous les symptômes (collecte, base, tâches de fond, envois, API) en un seul épisode : il s'ouvre
// quand un composant est dégradé ou arrêté depuis platformMinDuration, et se ferme après deux évaluations normales de suite
// (une minute : hystérésis, pas de message à chaque oscillation). Un message au plus à l'ouverture et un à la fermeture, en
// mode « notify » seulement ; par défaut (« observe »), l'épisode n'est que noté dans la chronologie et les journaux. Le checker
// arrêté et son réseau interrompu gardent leurs propres messages (watchdog.go) : ils ne sont pas comptés ici, ni l'état
// « inconnu » (rien ne prouve une panne).

const (
	platformSampleEvery = 5 * time.Minute
	platformMinDuration = 5 * time.Minute
	platformOKToClose   = 2
)

// platformLoop garde un échantillon de l'API toutes les 5 minutes (le ménage est fait par le checker, et ici une fois par heure
// au cas où il serait arrêté).
func platformLoop(ctx context.Context, store *db.Store, api *httpapi.Server) {
	p := api.Process()
	ev := []db.PlatformEvent{{At: p.Started, Component: "api", Gen: p.Gen, Kind: "process_start"}}
	t := time.NewTicker(platformSampleEvery)
	defer t.Stop()
	for n := 0; ; n++ {
		wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		if len(ev) > 0 && store.AddPlatformEvents(wctx, ev) == nil {
			ev = nil
		}
		snap := api.Telemetry()
		err := store.SavePlatformSample(wctx, "api", snap.Gen, snap.At, snap)
		api.CountSample(err)
		if n%12 == 11 {
			_ = store.PurgePlatform(wctx, time.Now())
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			slog.Warn("télémétrie de l'API : échantillon non enregistré", "event", "telemetry.sample_failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// platformSymptoms : les composants à alerter, « collection:coverage_low » par exemple, triés.
func platformSymptoms(list []telemetry.Component) []string {
	var out []string
	for _, c := range list {
		if c.ID == "checker" {
			continue
		}
		if c.State == telemetry.StateDegraded || c.State == telemetry.StateStopped {
			out = append(out, c.ID+":"+c.Reason)
		}
	}
	slices.Sort(out)
	return out
}

// watchPlatform : une évaluation (toutes les 30 s, avec la surveillance du checker). Retourne l'état à garder.
func watchPlatform(ctx context.Context, store *db.Store, env mail.Config, out outbox, in telemetry.HealthInput, now time.Time) error {
	if !in.DBReachable {
		return nil // rien ne peut être noté ni relu : la base elle-même demande une surveillance externe (voir ADMIN.md)
	}
	mode, err := store.PlatformAlertMode(ctx)
	if err != nil {
		return err
	}
	w, err := store.Watch(ctx)
	if err != nil {
		return err
	}
	if mode == httpapi.AlertModeOff {
		if !w.PlatformSince.IsZero() {
			w.PlatformSince, w.PlatformOpen, w.PlatformNotified, w.PlatformOK, w.PlatformReasons = time.Time{}, false, false, 0, nil
			return store.SetWatch(ctx, w)
		}
		return nil
	}
	symptoms := platformSymptoms(telemetry.Evaluate(in))
	before := w
	switch {
	case len(symptoms) > 0:
		if w.PlatformSince.IsZero() {
			w.PlatformSince = now.UTC()
		}
		w.PlatformOK = 0
		if !w.PlatformOpen && now.Sub(w.PlatformSince) >= platformMinDuration {
			w.PlatformOpen, w.PlatformReasons = true, symptoms
			slog.Warn("plateforme dégradée", "event", "platform.degraded", "symptoms", strings.ReplaceAll(strings.Join(symptoms, "+"), ":", "_"))
			addEvent(ctx, store, now, "platform_degraded", map[string]any{"symptoms": symptoms})
			if mode == httpapi.AlertModeNotify {
				w.PlatformNotified = true // une seule tentative par épisode : un canal en panne ne relance pas d'envois en boucle
				lang := langOf(ctx, store, env)
				title, text := platformMessage(true, w.PlatformSince, now, symptoms, locationOf(ctx, store, env), lang)
				ok := sendSystem(ctx, store, env, out, title, text, "platform_degraded", now)
				addEvent(ctx, store, now, "platform_notified", map[string]any{"delivered": ok})
			}
		} else if w.PlatformOpen && !slices.Equal(w.PlatformReasons, symptoms) {
			w.PlatformReasons = symptoms // d'autres symptômes, même épisode : noté, pas de nouveau message
		}
	case w.PlatformOpen:
		w.PlatformOK++
		if w.PlatformOK >= platformOKToClose {
			slog.Info("plateforme rétablie", "event", "platform.recovered", "since", w.PlatformSince)
			addEvent(ctx, store, now, "platform_recovered", map[string]any{"minutes": int(now.Sub(w.PlatformSince).Minutes())})
			if w.PlatformNotified && mode == httpapi.AlertModeNotify {
				title, text := platformMessage(false, w.PlatformSince, now, nil, locationOf(ctx, store, env), langOf(ctx, store, env))
				sendSystem(ctx, store, env, out, title, text, "resolved", now)
			}
			w.PlatformSince, w.PlatformOpen, w.PlatformNotified, w.PlatformOK, w.PlatformReasons = time.Time{}, false, false, 0, nil
		}
	default:
		w.PlatformSince, w.PlatformOK = time.Time{}, 0 // un symptôme trop court pour être noté
	}
	if w.PlatformSince.Equal(before.PlatformSince) && w.PlatformOpen == before.PlatformOpen && w.PlatformOK == before.PlatformOK &&
		w.PlatformNotified == before.PlatformNotified && slices.Equal(w.PlatformReasons, before.PlatformReasons) {
		return nil
	}
	return store.SetWatch(ctx, w)
}

func addEvent(ctx context.Context, store *db.Store, now time.Time, kind string, detail map[string]any) {
	if err := store.AddPlatformEvents(ctx, []db.PlatformEvent{{At: now.UTC(), Component: "platform", Kind: kind, Detail: detail}}); err != nil {
		slog.Warn("chronologie de la plateforme", "event", "platform.history_failed", "err", err)
	}
}

// platformMessage : le texte d'un épisode (symptômes en codes : composant:raison, détaillés dans l'administration).
func platformMessage(degraded bool, since, now time.Time, symptoms []string, loc *time.Location, lang string) (title, text string) {
	at := stamp(lang, since, loc)
	if degraded {
		return i18n.T(lang, "sys.platform.title"), i18n.T(lang, "sys.platform.body", at, strings.Join(symptoms, "\n- "))
	}
	mins := int(now.Sub(since).Round(time.Minute) / time.Minute)
	return i18n.T(lang, "sys.platformBack.title"), i18n.T(lang, "sys.platformBack.body", at, mins)
}
