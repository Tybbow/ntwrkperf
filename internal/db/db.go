// Package db gère la connexion PostgreSQL (partagé checker/API).
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed schema.sql
var schema string

// Open se connecte à PostgreSQL (avec quelques tentatives, le temps que le
// conteneur démarre) puis crée le schéma s'il n'existe pas.
func Open(dsn string) (*sql.DB, error) {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.Tracer = queryTracer{}
	d := stdlib.OpenDB(*cfg)
	d.SetMaxOpenConns(10)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for {
		if err = d.PingContext(ctx); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			d.Close()
			return nil, fmt.Errorf("connexion à la base: %w", err)
		case <-time.After(time.Second):
		}
	}
	// Le schéma a son propre délai : la première mise à niveau d'une ancienne base copie toute la table des mesures (plusieurs
	// minutes si elle est grosse), et l'autre service attend la fin sur le verrou. 30 s l'annuleraient à chaque démarrage.
	schemaCtx, cancelSchema := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancelSchema()
	if err := initSchema(schemaCtx, d); err != nil {
		d.Close()
		return nil, fmt.Errorf("schéma: %w", err)
	}
	return d, nil
}

// initSchema est protégé par un verrou : le checker et l'API peuvent démarrer
// en même temps sans se marcher dessus.
func initSchema(ctx context.Context, d *sql.DB) error {
	conn, err := d.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock(727274)`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(727274)`)
	if _, err = conn.ExecContext(ctx, schema); err != nil {
		return err
	}
	if err := migrateChecks(ctx, conn); err != nil {
		return fmt.Errorf("partitionnement de la table checks: %w", err)
	}
	return ensureInitialPartitions(ctx, conn)
}
