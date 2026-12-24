package db

// Opérations SQL des requêtes HTTP et des tâches de fond, au niveau TRACE : verbe, table connue, durée, lignes et SQLSTATE.
// Jamais le texte d'une requête ni ses paramètres. Les mesures (run_id) ont leurs propres étapes (voir InsertCheck) et ne
// sont pas détaillées ici : le volume doublerait.

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"monitoring/internal/logging"
)

var (
	knownTables = map[string]bool{}
	tableRef    = regexp.MustCompile(`(?i)\b(?:from|into|update|join|table)\s+([a-z_][a-z0-9_]*)`)
	sqlVerb     = regexp.MustCompile(`(?i)\b(select|insert|update|delete|create|drop|alter|lock|set|commit|rollback|begin|with)\b`)
)

func init() {
	for _, m := range regexp.MustCompile(`(?i)CREATE (?:TABLE|VIEW)(?: IF NOT EXISTS)? ([a-z_0-9]+)`).FindAllStringSubmatch(schema, -1) {
		knownTables[strings.ToLower(m[1])] = true
	}
}

// operation : le verbe d'une requête et sa première table connue. Rien d'autre du texte n'est gardé.
func operation(query string) (op, table string) {
	op = strings.ToLower(sqlVerb.FindString(query))
	if op == "with" { // le verbe utile d'un WITH est celui de la requête principale ou de sa première écriture
		low := strings.ToLower(query)
		op = "select"
		for _, v := range []string{"insert", "update", "delete"} {
			if strings.Contains(low, v+" ") {
				op = v
				break
			}
		}
	}
	for _, m := range tableRef.FindAllStringSubmatch(query, -1) {
		name := strings.ToLower(m[1])
		if strings.HasPrefix(name, "checks_") && partitionName.MatchString(name) {
			name = "checks"
		}
		if knownTables[name] {
			return op, name
		}
	}
	return op, ""
}

type queryTracer struct{}

type queryKey struct{}

type queryStart struct {
	at        time.Time
	op, table string
}

func (queryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	o := logging.OpFrom(ctx)
	if o == nil || o.Key() == "run_id" || !logging.Tracing() {
		return ctx
	}
	op, table := operation(d.SQL)
	return context.WithValue(ctx, queryKey{}, queryStart{time.Now(), op, table})
}

func (queryTracer) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	q, ok := ctx.Value(queryKey{}).(queryStart)
	if !ok {
		return
	}
	args := []any{"op", q.op, "table", q.table, "duration_ms", time.Since(q.at)}
	if d.Err != nil {
		logging.Trace(ctx, logging.ServiceDB, "db.query_failed", "Opération PostgreSQL en échec", append(args, "err", d.Err)...)
		return
	}
	logging.Trace(ctx, logging.ServiceDB, "db.query", "Opération PostgreSQL terminée", append(args, "rows", d.CommandTag.RowsAffected())...)
}
