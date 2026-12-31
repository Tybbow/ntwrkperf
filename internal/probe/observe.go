package probe

// Suivi d'une mesure, événement par événement (niveau TRACE des journaux). L'observateur est appelé depuis les callbacks de la
// requête, donc au milieu des chronométrages : il ne doit ni bloquer ni écrire sur disque (voir cmd/checker/journal.go).
// Sans observateur, rien n'est calculé et la mesure est inchangée. Aucun événement ne porte d'adresse, d'URL, d'en-tête ni de
// contenu : seulement des durées, des codes et des comptes.

import (
	"context"
	"net"
	"time"
)

// Event : un événement. Args : des paires clé, valeur, avec les noms de champs des journaux.
type Event struct {
	At   time.Time
	Name string
	Msg  string
	Args []any
}

type observerKey struct{}

// WithObserver : les mesures faites avec ce contexte disent leurs événements à f, qui ne doit pas bloquer.
func WithObserver(ctx context.Context, f func(Event)) context.Context {
	return context.WithValue(ctx, observerKey{}, f)
}

// emitFunc transmet un événement à l'observateur du contexte, s'il y en a un.
type emitFunc func(name, msg string, args ...any)

func observer(ctx context.Context) (emitFunc, bool) {
	f, _ := ctx.Value(observerKey{}).(func(Event))
	if f == nil {
		return func(string, string, ...any) {}, false
	}
	return func(name, msg string, args ...any) { f(Event{At: time.Now(), Name: name, Msg: msg, Args: args}) }, true
}

// family : ipv4 ou ipv6, d'après une adresse « hôte:port » qui n'est pas gardée.
func family(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	switch {
	case ip == nil:
		return ""
	case ip.To4() != nil:
		return "ipv4"
	}
	return "ipv6"
}
