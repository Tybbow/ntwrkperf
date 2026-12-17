package telemetry

import "time"

// Slots suit le planning d'une URL sans le changer : un créneau tous les Interval à partir de la première mesure, comme le
// time.Ticker du planificateur. Quand une mesure dure plus que l'intervalle, le Ticker ne garde qu'un top en attente et
// perd les autres : compter les tops reçus rendrait ces pertes invisibles. Ici, chaque démarrage se rattache au créneau
// dont l'échéance est la plus récente ; les créneaux sautés depuis le précédent sont manqués.
//
// Les durées viennent de l'horloge monotone (les time.Time de time.Now la portent) : un changement de l'heure système ne
// crée ni retard ni créneau manqué.
type Slots struct {
	first    time.Time
	interval time.Duration
	next     int64 // le prochain créneau attendu
}

// NewSlots : le premier créneau commence à first.
func NewSlots(first time.Time, interval time.Duration) *Slots {
	if interval <= 0 {
		interval = time.Second
	}
	return &Slots{first: first, interval: interval}
}

// Begin : une mesure démarre à now. late : son retard sur l'échéance de son créneau ; missed : les créneaux sautés depuis la
// mesure précédente (jamais démarrés). Un démarrage en avance (le premier, ou un top arrivé tôt) prend le créneau attendu.
func (s *Slots) Begin(now time.Time) (late time.Duration, missed int64) {
	k := int64(now.Sub(s.first) / s.interval)
	if k < s.next {
		k = s.next
	}
	missed = k - s.next
	s.next = k + 1
	late = now.Sub(s.first.Add(time.Duration(k) * s.interval))
	if late < 0 {
		late = 0
	}
	return late, missed
}
