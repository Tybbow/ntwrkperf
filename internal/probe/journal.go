package probe

// Journal : les étapes d'une mesure écrites dans les journaux (niveau TRACE), et le résultat de la cible en un mot. Partagé
// par le checker et par les contrôles manuels de l'API.

import (
	"context"
	"strings"
	"sync"

	"monitoring/internal/logging"
	"monitoring/internal/model"
)

// journalBuffer : les étapes qu'une mesure peut avoir d'avance sur leur écriture. Au-delà, elles sont comptées et perdues.
const journalBuffer = 128

// Journal branche la sonde sur les journaux de l'opération du contexte, au niveau TRACE seulement. Les étapes sont écrites
// par une goroutine à part : aucune écriture n'allonge la mesure. La fonction retournée attend que toutes soient écrites ;
// elle s'appelle une fois, après la mesure.
func Journal(ctx context.Context) (context.Context, func()) {
	if !logging.Tracing() {
		return ctx, func() {}
	}
	op := logging.OpFrom(ctx)
	var (
		mu     sync.Mutex
		closed bool // le transport peut encore rappeler après la fin de la mesure (connexion abandonnée)
		lost   int
	)
	ch := make(chan Event, journalBuffer)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range ch {
			op.Log(ctx, e.At, logging.SlogLevelTrace, "", e.Name, e.Msg, e.Args...)
		}
	}()
	octx := WithObserver(ctx, func(e Event) {
		mu.Lock()
		defer mu.Unlock()
		if closed {
			return
		}
		select {
		case ch <- e:
		default:
			lost++
		}
	})
	return octx, func() {
		mu.Lock()
		closed = true
		close(ch)
		n := lost
		mu.Unlock()
		<-done
		if n > 0 {
			logging.Warn(ctx, "", "log.lines_lost", "étapes de la mesure non écrites : la séquence est incomplète", "lost", n)
		}
	}
}

// TargetResult : ce qu'une mesure dit de la cible. Le code interne 0 (aucune réponse) n'est pas un code HTTP.
func TargetResult(m model.Monitor, c model.Check) string {
	switch {
	case c.Maintenance:
		return "maintenance"
	case c.Success:
		return "success"
	case c.StatusCode == 0:
		return "no_response"
	case strings.HasPrefix(c.Error, "lecture du body"):
		return "interrupted"
	case !m.ExpectedStatus.Match(c.StatusCode):
		return "unexpected_status"
	}
	return "check_failed"
}
