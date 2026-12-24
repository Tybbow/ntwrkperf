package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/logging"
	"monitoring/internal/rdap"
)

// Expiration des noms de domaine : toutes les 10 minutes, quelques domaines dont la date de fin n'a pas été lue depuis un
// jour sont interrogés dans l'annuaire du registre (RDAP), puis les alertes sous les seuils sont notées. Seul le nom du
// domaine part vers ce service, et seulement si l'alerte est activée (Paramètres > Notifications > Alertes).
const (
	expiryEvery = 10 * time.Minute
	expiryBatch = 5 // domaines lus par passage : 720 par jour, sans jamais bloquer le checker
)

func expiryLoop(ctx context.Context, store *db.Store, client *rdap.Client) {
	// Un peu après le démarrage : pas de concurrence avec le lancement des mesures.
	select {
	case <-time.After(time.Minute):
	case <-ctx.Done():
		return
	}
	t := time.NewTicker(expiryEvery)
	defer t.Stop()
	for {
		done := tel.pass("expiry", expiryEvery)
		expiryOnce(ctx, store, client)
		done()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func expiryOnce(ctx context.Context, store *db.Store, client *rdap.Client) {
	g, err := store.AlertGlobals(ctx)
	if err != nil {
		slog.Error("réglages d'alerte", "event", "config.alerts_failed", "err", err)
		return
	}
	if !g.DomainAlerts {
		return
	}
	due, err := store.DomainsDueForExpiry(ctx, expiryBatch)
	if err != nil {
		slog.Error("domaines à relire", "event", "expiry.read_failed", "err", err)
		return
	}
	if len(due) > 0 {
		ctx = logging.WithOp(ctx, logging.NewOp("job_id", "task", "domain_expiry"))
		logging.Trace(ctx, "", "expiry.started", "Lecture des dates de fin des noms de domaine", "count", len(due))
	}
	for _, d := range due {
		start := time.Now()
		exp, err := client.Lookup(ctx, d.Name)
		logging.Trace(ctx, "", "expiry.lookup", "Annuaire interrogé", "domain_id", d.ID, "duration_ms", time.Since(start), "err", err)
		var date *time.Time
		status := db.ExpiryOK
		switch {
		case err == nil:
			date = &exp
		case errors.Is(err, rdap.ErrNoExpiry):
			status = db.ExpiryNoDate
		case errors.Is(err, rdap.ErrUnsupported):
			status = db.ExpiryUnsupported
		default:
			status = db.ExpiryError
			logging.Warn(ctx, "", "expiry.lookup_failed", "date de fin du domaine illisible", "domain_id", d.ID, "err", err)
		}
		if err := store.SetDomainExpiry(ctx, d.ID, date, status); err != nil {
			logging.Error(ctx, "", "expiry.save_failed", "date de fin du domaine", "domain_id", d.ID, "err", err)
			return
		}
		if status == db.ExpiryError { // le registre ou le réseau est en panne : inutile d'insister avec les suivants
			break
		}
	}
	n, err := store.AddDomainExpiryAlerts(ctx, g)
	if err != nil {
		logging.Error(ctx, "", "expiry.alert_failed", "alertes de nom de domaine", "err", err)
		return
	}
	if n > 0 {
		logging.Warn(ctx, "", "expiry.alerts", "nom de domaine bientôt expiré", "alerts", n)
	}
}
