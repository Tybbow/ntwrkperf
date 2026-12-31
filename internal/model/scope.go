package model

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Périmètre d'une mesure : ce que couvrent ses durées quand l'URL demande une redirection. Deux mesures ne se comparent, et ne
// s'additionnent dans une moyenne ou un percentile, que si leurs durées couvrent la même chose. Les règles sont ici ; leur version
// SQL est dans db/populations.go, et un test compare les deux.

// Scope : le périmètre appliqué à une mesure (colonne checks.scope).
type Scope int16

const (
	ScopeUnknown Scope = iota // mesure antérieure à cet enregistrement : le périmètre n'est pas connu et ne se devine pas
	ScopePath                 // parcours complet, redirections comprises
	ScopeFinal                // dernière requête du parcours uniquement
	ScopeFirst                // première réponse : l'URL ne suit pas les redirections
)

var scopeNames = [...]string{"", "path", "final", "first_response"}

// String : l'identifiant d'un périmètre dans l'API et les exports ; vide s'il n'est pas connu.
func (s Scope) String() string {
	if s >= 0 && int(s) < len(scopeNames) {
		return scopeNames[s]
	}
	return ""
}

// MarshalText et UnmarshalText : le même identifiant dans le JSON.
func (s Scope) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s *Scope) UnmarshalText(b []byte) error {
	i := slices.Index(scopeNames[:], string(b))
	if i < 0 {
		return fmt.Errorf("périmètre %q inconnu", b)
	}
	*s = Scope(i)
	return nil
}

// Réglage d'une URL (monitors.measure_scope) : il ne sert que si elle suit les redirections.
const (
	MeasurePath  = "path"
	MeasureFinal = "final"
)

// ValidMeasureScope : une valeur acceptée pour le réglage.
func ValidMeasureScope(v string) bool { return v == MeasurePath || v == MeasureFinal }

// ScopeOf : le périmètre que donnent ces deux réglages.
func ScopeOf(follow bool, measure string) Scope {
	switch {
	case !follow:
		return ScopeFirst
	case measure == MeasureFinal:
		return ScopeFinal
	}
	return ScopePath
}

// Scope : le périmètre que cette URL applique à ses prochaines mesures.
func (m Monitor) Scope() Scope { return ScopeOf(m.FollowRedirects, m.MeasureScope) }

// ScopeClass : à quelles mesures une mesure se compare. Les classes se combinent en masque.
type ScopeClass int16

const (
	ClassDirect  ScopeClass = 1 << iota // aucune redirection demandée : la même durée dans tous les périmètres
	ClassPath                           // redirections suivies, durées du parcours complet
	ClassFinal                          // redirections suivies, durées de la dernière requête
	ClassFirst                          // redirection demandée et non suivie : durées de la réponse qui la demande
	ClassUnknown                        // mesure antérieure à l'enregistrement du périmètre

	AllClasses = ClassDirect | ClassPath | ClassFinal | ClassFirst | ClassUnknown
)

// Class : la classe d'une mesure.
func (c Check) Class() ScopeClass {
	if c.Scope == ScopeUnknown || c.Redirects == nil {
		return ClassUnknown
	}
	r, _ := c.Phases()
	if *c.Redirects == 0 && !r.RedirectIgnored {
		return ClassDirect
	}
	return 1 << c.Scope
}

// Comparable : les classes qui se comparent aux mesures du périmètre s. origin est le périmètre réglé avant le premier changement, ou
// ScopeUnknown si l'URL n'en a jamais changé : toutes ses mesures se comparent alors. Les mesures antérieures à l'enregistrement du
// périmètre, faites avec ce premier réglage pour autant qu'on le sache, ne se comparent qu'à lui.
func (s Scope) Comparable(origin Scope) ScopeClass {
	if origin == ScopeUnknown {
		return AllClasses
	}
	keep := ClassDirect | 1<<s
	if origin == s {
		keep |= ClassUnknown
	}
	return keep
}

// Comparable : les durées de cette mesure couvrent-elles ce que l'URL mesure aujourd'hui ? Les seuils et le temps habituel ne
// jugent que ces mesures.
func (m Monitor) Comparable(c Check) bool {
	return c.Class()&m.Scope().Comparable(m.ScopeOrigin) != 0
}

// ScopeChange : une URL a changé de périmètre. At est sa première mesure avec le nouveau.
type ScopeChange struct {
	At   time.Time `json:"at"`
	From string    `json:"from"`
	To   string    `json:"to"`
}

// PathTimes : la durée du parcours complet et celle de la dernière requête, quel que soit le périmètre appliqué. ok est faux si le
// périmètre n'a pas été enregistré.
func (c Check) PathTimes() (path, final float64, ok bool) {
	if c.Scope == ScopeUnknown || c.Redirects == nil {
		return 0, 0, false
	}
	redirect := 0.0
	if c.RedirectMs != nil {
		redirect = *c.RedirectMs
	}
	if c.Scope == ScopeFinal {
		return round3(c.TotalMs + redirect), c.TotalMs, true
	}
	return c.TotalMs, round3(c.TotalMs - redirect), true
}

// round3 : à la microseconde, la précision des durées enregistrées ; sans cela, 100 - 60,1 s'écrit 39,900000000000006.
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
