package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"monitoring/internal/logging"
)

// Partitions de la table checks : une par jour (UTC), nommée checks_AAAAMMJJ.
//
// Lire une période ne touche que les partitions de ses jours (24 h : 2 partitions, 30 jours : 31), et la purge supprime
// un jour entier d'un coup (DROP) au lieu de supprimer des millions de lignes une à une (DELETE puis VACUUM).
// Une partition est créée à la demande quand une mesure arrive pour un jour qui n'en a pas (InsertCheck), et par avance
// pour les jours qui viennent (EnsurePartitions, chaque heure).

const advisoryPartitions = 727275 // verrou : l'API et le checker peuvent créer la même partition en même temps

var partitionName = regexp.MustCompile(`^checks_([0-9]{4})([0-9]{2})([0-9]{2})$`)

func partitionFor(day time.Time) (name string, from, to time.Time) {
	from = day.UTC().Truncate(24 * time.Hour)
	return "checks_" + from.Format("20060102"), from, from.Add(24 * time.Hour)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// createPartition crée (si besoin) la partition du jour. Le nom vient d'une date : rien de ce qui est saisi n'entre dans la requête.
func createPartition(ctx context.Context, q execer, day time.Time) error {
	name, from, to := partitionFor(day)
	_, err := q.ExecContext(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF checks
		FOR VALUES FROM ('%s') TO ('%s')
		WITH (autovacuum_vacuum_insert_scale_factor = 0.02, autovacuum_analyze_scale_factor = 0.02)`,
		name, from.Format("2006-01-02 15:04:05+00"), to.Format("2006-01-02 15:04:05+00")))
	return err
}

// EnsurePartition crée la partition du jour de `at`, sans erreur si elle existe déjà.
func (s *Store) EnsurePartition(ctx context.Context, at time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryPartitions); err != nil {
		return err
	}
	if err := createPartition(ctx, tx, at); err != nil {
		return err
	}
	return tx.Commit()
}

// EnsurePartitions crée les partitions d'aujourd'hui et des `ahead` jours suivants : une mesure n'attend jamais la création.
func (s *Store) EnsurePartitions(ctx context.Context, ahead int) error {
	now := time.Now().UTC()
	for i := 0; i <= ahead; i++ {
		if err := s.EnsurePartition(ctx, now.AddDate(0, 0, i)); err != nil {
			return err
		}
	}
	return nil
}

// noPartition : PostgreSQL refuse une ligne dont le jour n'a pas de partition (check_violation).
func noPartition(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23514"
}

type partition struct {
	Name string
	Day  time.Time // début du jour (UTC)
	Rows int64     // estimation de PostgreSQL
}

// partitions liste les partitions journalières de checks, de la plus ancienne à la plus récente.
func (s *Store) partitions(ctx context.Context) ([]partition, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.relname, GREATEST(c.reltuples, 0)::bigint FROM pg_inherits i
		JOIN pg_class c ON c.oid = i.inhrelid WHERE i.inhparent = 'checks'::regclass ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []partition
	for rows.Next() {
		var p partition
		if err := rows.Scan(&p.Name, &p.Rows); err != nil {
			return nil, err
		}
		m := partitionName.FindStringSubmatch(p.Name)
		if m == nil {
			continue // pas une de nos partitions : on n'y touche pas
		}
		p.Day, err = time.Parse("20060102", m[1]+m[2]+m[3])
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PurgeChecks supprime les mesures plus anciennes que `olderThan` : les partitions entièrement plus vieilles sont
// supprimées d'un coup, puis les lignes plus vieilles de la partition qui contient la limite. Les pages gardées des
// requêtes en échec, qui vivaient autant que leur mesure, partent avec. Retourne le nombre de mesures supprimées
// (une estimation pour les partitions supprimées).
func (s *Store) PurgeChecks(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoff := time.Now().Add(-olderThan)
	parts, err := s.partitions(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, p := range parts {
		if p.Day.Add(24 * time.Hour).After(cutoff) {
			continue
		}
		if err := s.dropPartition(ctx, p.Name); err != nil {
			return n, fmt.Errorf("suppression de %s : %w", p.Name, err)
		}
		logging.Trace(ctx, logging.ServiceDB, "purge.partition_dropped", "Partition de mesures supprimée", "table", p.Name, "rows", p.Rows)
		n += p.Rows
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM checks WHERE checked_at < $1`, cutoff)
	if err != nil {
		return n, err
	}
	c, _ := res.RowsAffected()
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM check_traces WHERE checked_at < $1`, cutoff); err != nil {
		return n + c, err
	}
	return n + c, nil
}

// dropPartition supprime une partition. Le verrou est limité à 10 s : si une longue lecture (un export) la retient, la
// suppression est refusée et reprendra à la purge suivante, au lieu de bloquer toutes les lectures derrière elle.
func (s *Store) dropPartition(ctx context.Context, name string) error {
	if !partitionName.MatchString(name) {
		return fmt.Errorf("%q n'est pas une partition de mesures", name)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '10s'`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE `+name); err != nil {
		return err
	}
	return tx.Commit()
}

// migrateChecks convertit la table checks des versions précédentes (une table ordinaire) en table partitionnée par jour,
// en une seule transaction : en cas d'échec, rien ne change. La table est verrouillée pendant la copie (les mesures qui
// arrivent attendent) ; les identifiants des mesures sont conservés. Sans effet si la table est déjà partitionnée.
func migrateChecks(ctx context.Context, conn *sql.Conn) error {
	var kind string
	if err := conn.QueryRowContext(ctx, `SELECT relkind::text FROM pg_class WHERE oid = 'checks'::regclass`).Scan(&kind); err != nil {
		return err
	}
	if kind != "r" {
		return nil
	}
	started := time.Now()
	slog.With("service", "bdd").Info("migration de la table checks en table partitionnée par jour (quelques minutes si la base est grosse)",
		"event", "db.migration.started", "table", "checks")
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	steps := []string{
		`LOCK TABLE checks IN ACCESS EXCLUSIVE MODE`,
		// Une clé étrangère vers une table partitionnée doit viser la clé complète (id, checked_at) : on la retire, les pages
		// gardées sont nettoyées par date (PurgeChecks) et à la suppression d'une URL (DeleteMonitor).
		`ALTER TABLE check_traces DROP CONSTRAINT IF EXISTS check_traces_check_id_fkey`,
		`ALTER TABLE checks RENAME TO checks_old`,
		`ALTER INDEX IF EXISTS checks_pkey RENAME TO checks_old_pkey`,
		`ALTER INDEX IF EXISTS idx_checks_monitor_time RENAME TO idx_checks_old_monitor_time`,
		`ALTER INDEX IF EXISTS idx_checks_time RENAME TO idx_checks_old_time`,
		`CREATE TABLE checks (LIKE checks_old INCLUDING DEFAULTS) PARTITION BY RANGE (checked_at)`,
		`ALTER TABLE checks ALTER COLUMN id SET DEFAULT nextval('checks_seq')`,
		`ALTER TABLE checks ADD PRIMARY KEY (id, checked_at)`,
		`ALTER TABLE checks ADD FOREIGN KEY (monitor_id) REFERENCES monitors(id) ON DELETE CASCADE`,
		`CREATE INDEX idx_checks_monitor_time ON checks(monitor_id, checked_at DESC) INCLUDE (success, total_ms)`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s : %w", q, err)
		}
	}
	// Une partition par jour où il y a des mesures, et celles des prochains jours.
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT (checked_at AT TIME ZONE 'UTC')::date FROM checks_old`)
	if err != nil {
		return err
	}
	days := []time.Time{}
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			rows.Close()
			return err
		}
		days = append(days, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := 0; i <= 2; i++ {
		days = append(days, now.AddDate(0, 0, i))
	}
	for _, d := range days {
		if err := createPartition(ctx, tx, d); err != nil {
			return fmt.Errorf("partition du %s : %w", d.Format("2006-01-02"), err)
		}
	}
	// Les identifiants continuent là où la séquence de l'ancienne table s'était arrêtée (jamais de réutilisation).
	var seq string
	if err := tx.QueryRowContext(ctx, `SELECT pg_get_serial_sequence('checks_old', 'id')`).Scan(&seq); err != nil {
		return err
	}
	var last int64
	var called bool
	if err := tx.QueryRowContext(ctx, `SELECT last_value, is_called FROM `+seq).Scan(&last, &called); err != nil {
		return err
	}
	for _, q := range []string{
		`INSERT INTO checks SELECT * FROM checks_old`,
		`DROP TABLE checks_old`,
	} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return fmt.Errorf("%s : %w", q, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `SELECT setval('checks_seq', $1, $2)`, last, called); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	slog.With("service", "bdd").Info("table checks partitionnée", "event", "db.migration.completed", "table", "checks",
		"days", len(days), "duration_ms", time.Since(started))
	return nil
}

// ensureInitialPartitions crée les partitions d'aujourd'hui et des deux jours suivants (démarrage, installation neuve).
func ensureInitialPartitions(ctx context.Context, conn *sql.Conn) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, advisoryPartitions); err != nil {
		return err
	}
	now := time.Now().UTC()
	for i := 0; i <= 2; i++ {
		if err := createPartition(ctx, tx, now.AddDate(0, 0, i)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// PartitionSpan : le nombre de partitions journalières de checks et le dernier jour couvert (UTC), pour l'autosurveillance :
// une mesure n'a pas de place si le jour courant n'a pas sa partition.
func (s *Store) PartitionSpan(ctx context.Context) (count int, last *time.Time, err error) {
	ps, err := s.partitions(ctx)
	if err != nil || len(ps) == 0 {
		return 0, nil, err
	}
	d := ps[len(ps)-1].Day
	return len(ps), &d, nil
}
