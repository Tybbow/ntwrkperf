package model

import (
	"time"

	"monitoring/internal/maintenance"
)

// Modes d'une plage de maintenance planifiée.
const (
	ModeObserve = "observe" // les contrôles continuent, les alertes de l'URL sont suspendues
	ModeSuspend = "suspend" // aucune requête n'est envoyée
)

// PlannedNow : la maintenance planifiée en cours d'une URL, telle que tout le monde la voit (ni nom ni commentaire).
type PlannedNow struct {
	OccurrenceID ID        `json:"-"`
	Mode         string    `json:"mode"`    // suspend l'emporte quand plusieurs plages se recouvrent
	EndsAt       time.Time `json:"ends_at"` // la plus tardive des plages en cours
}

// MaintenanceSeries : une programmation, ponctuelle ou récurrente. Note est interne.
type MaintenanceSeries struct {
	ID          ID               `json:"id"`
	MonitorID   ID               `json:"monitor_id"`
	Name        string           `json:"name"`
	Note        string           `json:"note"`
	Mode        string           `json:"mode"`
	Timezone    string           `json:"timezone"`
	Rule        maintenance.Rule `json:"rule"`
	EndsBefore  *time.Time       `json:"ends_before,omitempty"` // série coupée ou annulée
	SuspendedAt *time.Time       `json:"suspended_at,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	RequestKey  string           `json:"-"`
}

// Statuts d'une occurrence.
const (
	OccurrencePlanned   = "planned"
	OccurrenceSkipped   = "skipped"
	OccurrenceCancelled = "cancelled"
)

// Occurrence : une plage précise. OriginalStart l'identifie dans sa série, même déplacée. EndedAt : fin anticipée.
type Occurrence struct {
	ID            ID         `json:"-"`
	SeriesID      ID         `json:"series_id"`
	MonitorID     ID         `json:"-"`
	OriginalStart time.Time  `json:"original_start"`
	StartsAt      time.Time  `json:"starts_at"`
	EndsAt        time.Time  `json:"ends_at"`
	EndedAt       *time.Time `json:"ended_at,omitempty"`
	Mode          string     `json:"mode"`
	Name          string     `json:"name"`
	Note          string     `json:"note"`
	Status        string     `json:"status"`
	// Mesures faites pendant la plage, et celles qui ont échoué (rempli pour l'historique).
	Checks   int `json:"checks"`
	Failures int `json:"failures"`
}

// End : la fin effective.
func (o Occurrence) End() time.Time {
	if o.EndedAt != nil {
		return *o.EndedAt
	}
	return o.EndsAt
}

// ActiveAt : la plage est en cours à cet instant ([début, fin[).
func (o Occurrence) ActiveAt(t time.Time) bool {
	return o.Status == OccurrencePlanned && !t.Before(o.StartsAt) && t.Before(o.End())
}

// PlannedAt : la maintenance en cours à l'instant t parmi les occurrences d'une URL, ou nil.
func PlannedAt(list []Occurrence, t time.Time) *PlannedNow {
	var out *PlannedNow
	for _, o := range list {
		if !o.ActiveAt(t) {
			continue
		}
		if out == nil {
			out = &PlannedNow{OccurrenceID: o.ID, Mode: o.Mode, EndsAt: o.End()}
			continue
		}
		if o.Mode == ModeSuspend && out.Mode != ModeSuspend {
			out.OccurrenceID, out.Mode = o.ID, o.Mode
		}
		if o.End().After(out.EndsAt) {
			out.EndsAt = o.End()
		}
	}
	return out
}

// PlannedInterval : une plage en cours ou passée d'une URL, pour les barres d'historique.
type PlannedInterval struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"` // fin effective (exclue) ; la fin prévue si elle est en cours
	Mode string    `json:"mode"`
}
