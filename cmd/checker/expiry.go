package main

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"monitoring/internal/db"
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
		slog.Error("réglages d'alerte", "err", err)
		return
	}
	if !g.DomainAlerts {
		return
	}
	due, err := store.DomainsDueForExpiry(ctx, expiryBatch)
	if err != nil {
		slog.Error("domaines à relire", "err", err)
		return
	}
	for _, d := range due {
		exp, err := client.Lookup(ctx, d.Name)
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
			slog.Warn("date de fin du domaine illisible", "domaine", d.Name, "err", err)
		}
		if err := store.SetDomainExpiry(ctx, d.ID, date, status); err != nil {
			slog.Error("date de fin du domaine", "domaine", d.Name, "err", err)
			return
		}
		if status == db.ExpiryError { // le registre ou le réseau est en panne : inutile d'insister avec les suivants
			break
		}
	}
	n, err := store.AddDomainExpiryAlerts(ctx, g)
	if err != nil {
		slog.Error("alertes de nom de domaine", "err", err)
		return
	}
	if n > 0 {
		slog.Warn("nom de domaine bientôt expiré", "alertes", n)
	}
}
