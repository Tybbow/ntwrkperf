package telemetry

import (
	"database/sql"
	"time"
)

// SlotCounts : le parcours des créneaux depuis le démarrage du checker (compteurs, remis à zéro au démarrage).
//
//	Eligible = Missed + Started
//	Started  = InFlight + Persisted + IgnoredNetwork + WriteFailed + CancelledReconfig + CancelledShutdown
//
// Un 503 enregistré est un créneau persisté (le contrôle a eu lieu) : les échecs HTTP sont dans Results, pas ici.
type SlotCounts struct {
	Eligible          uint64 `json:"eligible"`           // créneaux échus d'une URL active (hors pause)
	Missed            uint64 `json:"missed"`             // jamais démarrés : la mesure précédente débordait sur eux
	Suspended         uint64 `json:"suspended"`          // suspendus par une maintenance planifiée : pas attendus (hors Eligible)
	Started           uint64 `json:"started"`            // mesures démarrées
	InFlight          int64  `json:"in_flight"`          // démarrées, pas encore finies (jauge)
	Persisted         uint64 `json:"persisted"`          // résultat écrit en base
	IgnoredNetwork    uint64 `json:"ignored_network"`    // échec écarté : le réseau du checker était interrompu
	WriteFailed       uint64 `json:"write_failed"`       // résultat perdu : l'écriture en base a échoué
	CancelledReconfig uint64 `json:"cancelled_reconfig"` // abandonnée : l'URL a été modifiée, mise en pause ou supprimée
	CancelledShutdown uint64 `json:"cancelled_shutdown"` // abandonnée : arrêt du checker
}

// Reconciled : les deux égalités tiennent-elles ? (Lues ensemble, à un instant : une mesure en vol compte dans InFlight.)
func (c SlotCounts) Reconciled() bool {
	if c.Eligible != c.Missed+c.Started || c.InFlight < 0 {
		return false
	}
	return c.Started == uint64(c.InFlight)+c.Persisted+c.IgnoredNetwork+c.WriteFailed+c.CancelledReconfig+c.CancelledShutdown
}

// Results : les catégories bornées des résultats persistés. Jamais l'URL, l'adresse ni le message d'erreur.
var ResultCategories = []string{"ok", "maintenance", "http", "timeout", "dns", "connect", "tls", "proxy", "other"}

// TaskState : une tâche de fond (cumuls, purges, envois…). Every : son rythme prévu, pour juger d'un retard.
//
// ErrorsTracked : la tâche dit-elle ses erreurs ? Sinon (icônes, échéances, inspections TLS, qui notent leurs erreurs dans
// les journaux, URL par URL) seuls ses passages sont comptés : Failures et LastSuccess restent vides, et non « zéro échec ».
type TaskState struct {
	Every         float64    `json:"every_seconds"`
	ErrorsTracked bool       `json:"errors_tracked"`
	Runs          uint64     `json:"runs"`
	Failures      uint64     `json:"failures"`
	Running       bool       `json:"running"`
	LastStart     *time.Time `json:"last_start"`
	LastEnd       *time.Time `json:"last_end"`
	LastSuccess   *time.Time `json:"last_success"`
	LastFailure   *time.Time `json:"last_failure"`
	LastDuration  *float64   `json:"last_duration_ms"`
}

// NetState : le garde-fou « panne de mon réseau » et les bascules DNS.
type NetState struct {
	Enabled      bool       `json:"enabled"`
	Known        bool       `json:"known"` // les adresses de test ont répondu au moins une fois : le garde-fou est actif
	Down         bool       `json:"down"`
	Since        *time.Time `json:"since"`
	Transitions  uint64     `json:"transitions"` // passages de « en marche » à « interrompu » et retour
	LastRecovery *time.Time `json:"last_recovery"`
	DNSFallbacks uint64     `json:"dns_fallbacks"` // résolutions faites par un serveur DNS de secours
}

// ChannelState : un type de canal d'envoi (mail, slack, webhook, jira…). Les canaux d'un même type sont additionnés : le nom
// d'un canal ne sort pas d'ici.
type ChannelState struct {
	Sent          uint64     `json:"sent"`           // passages réussis (un passage peut porter plusieurs messages)
	Failed        uint64     `json:"failed"`         // passages en échec (chacun sera retenté)
	Waiting       int        `json:"waiting"`        // canaux de ce type en attente d'un nouvel essai
	OldestWaiting *time.Time `json:"oldest_waiting"` // premier échec du canal qui attend depuis le plus longtemps
}

// DBPool : le réservoir de connexions à PostgreSQL du processus (database/sql).
type DBPool struct {
	MaxOpen   int     `json:"max_open"` // 0 : sans limite
	Open      int     `json:"open"`
	InUse     int     `json:"in_use"`
	Idle      int     `json:"idle"`
	WaitCount int64   `json:"wait_count"` // demandes qui ont dû attendre une connexion libre
	WaitMs    float64 `json:"wait_ms"`    // temps cumulé de ces attentes
}

// PoolOf lit le réservoir.
func PoolOf(db *sql.DB) DBPool {
	s := db.Stats()
	return DBPool{MaxOpen: s.MaxOpenConnections, Open: s.OpenConnections, InUse: s.InUse, Idle: s.Idle,
		WaitCount: s.WaitCount, WaitMs: float64(s.WaitDuration) / float64(time.Millisecond)}
}

// SelfCounts : ce que la télémétrie elle-même a perdu (une panne de la base l'empêche de publier).
type SelfCounts struct {
	BeatsFailed   uint64 `json:"beats_failed"`
	SamplesSaved  uint64 `json:"samples_saved"`
	SamplesFailed uint64 `json:"samples_failed"`
	EventsDropped uint64 `json:"events_dropped"` // événements perdus (file pleine ou écriture impossible)
}

// CheckerSnapshot : l'état du checker, publié avec chaque battement (15 s) et gardé en échantillon (5 min).
type CheckerSnapshot struct {
	Process
	At        time.Time               `json:"at"`
	Monitors  int                     `json:"monitors"` // URL actives suivies par le planificateur
	Fastest   int                     `json:"fastest_interval_seconds"`
	Slots     SlotCounts              `json:"slots"`
	Results   map[string]uint64       `json:"results"`
	Lateness  HistSnap                `json:"lateness"`       // retard au démarrage, ms
	Probe     HistSnap                `json:"probe_duration"` // durée d'une mesure, ms
	Write     HistSnap                `json:"write_latency"`  // écriture d'un résultat, ms
	LastWrite *time.Time              `json:"last_write"`     // dernier résultat écrit
	LastSync  *time.Time              `json:"last_sync"`      // dernière relecture réussie des URL
	SyncFails uint64                  `json:"sync_failures"`
	Tasks     map[string]TaskState    `json:"tasks"`
	Network   NetState                `json:"network"`
	Channels  map[string]ChannelState `json:"channels"`
	DB        DBPool                  `json:"db"`
	Resources Resources               `json:"resources"`
	Self      SelfCounts              `json:"self"`
}

// RouteStats : un groupe de routes de l'API. Le groupe est le premier segment du chemin, pris dans une liste fermée.
type RouteStats struct {
	Count     uint64  `json:"count"`
	Client    uint64  `json:"client_errors"` // 4xx
	Server    uint64  `json:"server_errors"` // 5xx
	Timeouts  uint64  `json:"timeouts"`      // délai dépassé (contexte de la requête expiré ou 504)
	SumMs     float64 `json:"sum_ms"`
	MaxMs     float64 `json:"max_ms"`
	SlowCount uint64  `json:"slow"` // plus d'une seconde
}

// APISnapshot : l'état de l'API, publié en échantillon (5 min) et lu en direct par l'administration.
type APISnapshot struct {
	Process
	At        time.Time             `json:"at"`
	Routes    map[string]RouteStats `json:"routes"`
	Latency   HistSnap              `json:"latency"` // toutes routes confondues, ms
	Manual    uint64                `json:"manual_polls"`
	Probes    uint64                `json:"manual_probes"`
	DB        DBPool                `json:"db"`
	Resources Resources             `json:"resources"`
	Self      SelfCounts            `json:"self"`
}
