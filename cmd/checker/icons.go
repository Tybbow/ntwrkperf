package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"monitoring/internal/db"
	"monitoring/internal/favicon"
	"monitoring/internal/logging"
)

// Icônes des domaines (vue « Favicons »). L'API cherche celle d'un nouveau domaine dès l'ajout de l'URL ; le checker
// rattrape les domaines qui n'en ont pas (base existante, site injoignable à l'ajout) et renouvelle les icônes trouvées
// automatiquement : voir db.IconsToRefresh pour les délais. Les icônes saisies à la main ne sont jamais touchées.

const (
	iconEvery   = time.Hour
	iconBatch   = 100 // domaines traités à chaque passage
	iconWorkers = 4   // sites interrogés en parallèle
	iconTimeout = 40 * time.Second
)

// iconLoop tourne à part des checks (les sites lents ne les retardent pas) jusqu'à l'arrêt du checker.
func iconLoop(ctx context.Context, store *db.Store) {
	t := time.NewTicker(iconEvery)
	defer t.Stop()
	for {
		done := tel.pass("icons", iconEvery)
		refreshIcons(ctx, store)
		done()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func refreshIcons(ctx context.Context, store *db.Store) {
	targets, err := store.IconsToRefresh(ctx, iconBatch)
	if err != nil {
		slog.Error("icônes à renouveler", "event", "icons.read_failed", "err", err)
		return
	}
	if len(targets) > 0 {
		ctx = logging.WithOp(ctx, logging.NewOp("job_id", "task", "icons"))
		logging.Trace(ctx, "", "icons.started", "Recherche des icônes", "count", len(targets))
	}
	var (
		wg      sync.WaitGroup
		slots   = make(chan struct{}, iconWorkers)
		mu      sync.Mutex
		found   int
		missing int
	)
	for _, t := range targets {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return
		}
		wg.Add(1)
		go func(t db.IconTarget) {
			defer wg.Done()
			defer func() { <-slots }()
			c, cancel := context.WithTimeout(ctx, iconTimeout)
			defer cancel()
			ic, err := favicon.Refresh(c, store, t.DomainID, t.PageURL)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err != nil:
				logging.Error(ctx, "", "icons.failed", "icône du domaine", "domain_id", t.DomainID, "err", err)
			case ic != nil:
				found++
			default:
				missing++
			}
		}(t)
	}
	wg.Wait()
	if len(targets) > 0 && ctx.Err() == nil {
		logging.Info(ctx, "", "icons.completed", "icônes des domaines", "searched", len(targets), "found", found, "missing", missing)
	}
}
