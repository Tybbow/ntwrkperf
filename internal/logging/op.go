package logging

// Corrélation : chaque exécution (run_id), chaque tâche de fond (job_id) et chaque requête (request_id) porte un identifiant
// opaque, repris sur toutes ses lignes avec un numéro d'ordre (seq). Un trou dans les numéros signale des lignes perdues
// ou filtrées par le niveau.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"sync/atomic"
	"time"
)

// NewID : un identifiant opaque de 16 caractères.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:]) // ne retourne jamais d'erreur (voir crypto/rand)
	return hex.EncodeToString(b[:])
}

// Op : une opération corrélée. Un *Op nil écrit ses lignes sans identifiant : le code appelant n'a rien à vérifier.
type Op struct {
	key, id string
	base    []any
	seq     atomic.Int64
}

// NewOp crée une opération : key vaut run_id, job_id ou request_id ; base sont les champs repris sur chaque ligne.
func NewOp(key string, base ...any) *Op { return &Op{key: key, id: NewID(), base: base} }

// NewOpID : NewOp avec un identifiant déjà connu (request_id transmis par le serveur web).
func NewOpID(key, id string, base ...any) *Op { return &Op{key: key, id: id, base: base} }

// Key : run_id, job_id ou request_id ; vide pour nil.
func (o *Op) Key() string {
	if o == nil {
		return ""
	}
	return o.key
}

// ID : l'identifiant de l'opération, vide pour nil.
func (o *Op) ID() string {
	if o == nil {
		return ""
	}
	return o.id
}

type opKey struct{}

// WithOp range l'opération dans le contexte.
func WithOp(ctx context.Context, o *Op) context.Context { return context.WithValue(ctx, opKey{}, o) }

// OpFrom : l'opération du contexte, ou nil.
func OpFrom(ctx context.Context) *Op {
	o, _ := ctx.Value(opKey{}).(*Op)
	return o
}

// Tracing : le niveau TRACE est-il actif ? À vérifier avant tout calcul qui ne sert qu'au détail.
func Tracing() bool { return slog.Default().Enabled(context.Background(), SlogLevelTrace) }

// Log écrit un événement daté de at (zéro : maintenant). service vide : celui du processus. args : des paires clé, valeur.
func (o *Op) Log(ctx context.Context, at time.Time, level slog.Level, service, event, msg string, args ...any) {
	h := slog.Default().Handler()
	if !h.Enabled(ctx, level) {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	r := slog.NewRecord(at, level, msg, 0)
	if service != "" {
		r.Add("service", service)
	}
	r.Add("event", event)
	if o != nil {
		r.Add(o.key, o.id)
		r.Add(o.base...)
		r.Add("seq", o.seq.Add(1))
	}
	r.Add(args...)
	_ = h.Handle(ctx, r)
}

// Trace, Debug, Info, Warn, Error : un événement de l'opération du contexte.
func Trace(ctx context.Context, service, event, msg string, args ...any) {
	OpFrom(ctx).Log(ctx, time.Time{}, SlogLevelTrace, service, event, msg, args...)
}

func Debug(ctx context.Context, service, event, msg string, args ...any) {
	OpFrom(ctx).Log(ctx, time.Time{}, slog.LevelDebug, service, event, msg, args...)
}

func Info(ctx context.Context, service, event, msg string, args ...any) {
	OpFrom(ctx).Log(ctx, time.Time{}, slog.LevelInfo, service, event, msg, args...)
}

func Warn(ctx context.Context, service, event, msg string, args ...any) {
	OpFrom(ctx).Log(ctx, time.Time{}, slog.LevelWarn, service, event, msg, args...)
}

func Error(ctx context.Context, service, event, msg string, args ...any) {
	OpFrom(ctx).Log(ctx, time.Time{}, slog.LevelError, service, event, msg, args...)
}
