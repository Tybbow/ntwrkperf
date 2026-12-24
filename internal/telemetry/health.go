package telemetry

import (
	"sort"
	"time"
)

// Santé de la plateforme : l'état de chaque composant, calculé à partir de ce qui est publié (battement du checker, état de
// l'API, échantillons). Pure : aucune lecture ici, l'appelant fournit les entrées et l'heure (testable à horloge fixe).
//
// États : normal, degraded (dégradé), stopped (arrêté), unknown (inconnu : rien ne permet de conclure, par exemple la base est
// injoignable et le battement illisible : le checker n'est pas pour autant déclaré arrêté), stale (données périmées : le
// dernier état publié est trop vieux pour décrire le présent, sans l'être assez pour conclure à un arrêt).

const (
	StateNormal   = "normal"
	StateDegraded = "degraded"
	StateStopped  = "stopped"
	StateUnknown  = "unknown"
	StateStale    = "stale"
)

// Le battement du checker : sa fréquence et les deux seuils qui en découlent. Source unique : le checker bat à BeatEvery
// (cmd/checker/network.go), le watchdog de l'API (cmd/api/watchdog.go), le bandeau des pages (httpapi, overview) et la santé
// de la plateforme jugent avec BeatStale et BeatStopped. La page « Version et état » de l'administration reprend BeatStopped
// en dur (180 000 ms) : à changer avec lui.
const (
	BeatEvery   = 15 * time.Second
	BeatStale   = 3 * BeatEvery   // trois battements manqués : données périmées, pas encore un arrêt
	BeatStopped = 3 * time.Minute // sans battement depuis plus longtemps, le checker est arrêté (seuil historique)
)

// Seuils (justification dans ADMIN.md, « Santé de la plateforme ») :
const (
	MinEligible    = 10               // en deçà, une couverture ne veut rien dire
	CoverageLow    = 0.90             // part des créneaux persistés en deçà de laquelle la collecte est dégradée
	LateMin        = 10 * time.Second // retard p95 toléré au démarrage d'une mesure, au moins
	DBSlowPing     = 500 * time.Millisecond
	WriteSlow      = time.Second      // écriture d'un résultat, p95
	PoolWaitSlow   = time.Second      // attente cumulée d'une connexion libre dans la fenêtre
	ChannelStuck   = 15 * time.Minute // un canal en échec depuis plus longtemps : les alertes n'arrivent plus
	APIErrorRatio  = 0.05             // part de réponses 5xx, sur 20 requêtes au moins
	TaskGrace      = 15 * time.Minute // marge au-delà de deux rythmes d'une tâche avant de la dire en retard
	WindowMin      = 4 * time.Minute  // écart minimal entre deux états pour calculer une fenêtre (échantillons de 5 min)
	windowMinCount = 20
)

// Component : l'état d'un composant et sa raison (un code, traduit par l'interface), avec des valeurs pour la phrase et une
// piste de vérification (un code aussi).
type Component struct {
	ID     string         `json:"id"`
	State  string         `json:"state"`
	Reason string         `json:"reason,omitempty"`
	Params map[string]any `json:"params,omitempty"`
	Hint   string         `json:"hint,omitempty"`
	AgeSec *float64       `json:"age_seconds,omitempty"` // âge des données sur lesquelles l'état repose
}

// CheckerWindow : ce que le checker a fait entre deux états publiés de la même génération.
type CheckerWindow struct {
	From, To  time.Time
	Slots     SlotCounts
	Results   map[string]uint64
	Lateness  HistSnap
	Write     HistSnap
	PoolWait  float64 // ms d'attente d'une connexion libre
	SinceBoot bool    // pas d'état assez ancien de cette génération : la fenêtre part du démarrage
}

// Coverage : la part des créneaux finis (hors mesures en cours) dont le résultat est en base. nil sans créneau.
func (w CheckerWindow) Coverage() *float64 {
	done := int64(w.Slots.Eligible) - w.Slots.InFlight
	if done <= 0 {
		return nil
	}
	v := float64(w.Slots.Persisted) / float64(done)
	if v > 1 {
		v = 1
	}
	return &v
}

// WindowOf : la fenêtre entre prev et cur. prev nil, d'une autre génération ou trop récent : depuis le démarrage de cur.
func WindowOf(cur CheckerSnapshot, prev *CheckerSnapshot) CheckerWindow {
	w := CheckerWindow{From: cur.Started, To: cur.At, Slots: cur.Slots, Results: cur.Results, Lateness: cur.Lateness, Write: cur.Write,
		PoolWait: cur.DB.WaitMs, SinceBoot: true}
	if prev == nil || prev.Gen != cur.Gen || cur.At.Sub(prev.At) < WindowMin {
		return w
	}
	w.From, w.SinceBoot = prev.At, false
	p, c := prev.Slots, cur.Slots
	w.Slots = SlotCounts{Eligible: Delta(c.Eligible, p.Eligible), Missed: Delta(c.Missed, p.Missed), Suspended: Delta(c.Suspended, p.Suspended), Started: Delta(c.Started, p.Started),
		InFlight: c.InFlight, Persisted: Delta(c.Persisted, p.Persisted), IgnoredNetwork: Delta(c.IgnoredNetwork, p.IgnoredNetwork),
		WriteFailed: Delta(c.WriteFailed, p.WriteFailed), CancelledReconfig: Delta(c.CancelledReconfig, p.CancelledReconfig),
		CancelledShutdown: Delta(c.CancelledShutdown, p.CancelledShutdown)}
	w.Results = map[string]uint64{}
	for k, v := range cur.Results {
		w.Results[k] = Delta(v, prev.Results[k])
	}
	w.Lateness, w.Write = cur.Lateness.Sub(prev.Lateness), cur.Write.Sub(prev.Write)
	w.PoolWait = max(0, cur.DB.WaitMs-prev.DB.WaitMs)
	return w
}

// Delta : ce qu'un compteur a gagné entre deux états de la même génération. Jamais négatif : un compteur qui recule vient
// d'un redémarrage, et l'écart est alors inconnu (0), pas une perte.
func Delta(cur, prev uint64) uint64 {
	if cur < prev {
		return 0
	}
	return cur - prev
}

// HealthInput : ce que l'appelant a pu lire.
type HealthInput struct {
	Now         time.Time
	DBReachable bool             // l'API a pu lire la base
	PingMs      *float64         // aller-retour vers PostgreSQL vu de l'API
	BeatAt      *time.Time       // dernier battement du checker (nil : jamais, ou illisible)
	Checker     *CheckerSnapshot // l'état porté par ce battement (nil : checker d'avant la 2.4.1)
	CheckerPrev *CheckerSnapshot // un état plus ancien (échantillon d'il y a 4 à 10 minutes)
	API         APISnapshot
	APIPrev     *APISnapshot
	Partitions  int        // partitions journalières de checks
	LastDay     *time.Time // dernier jour couvert par une partition
}

// Evaluate : l'état de chaque composant, dans l'ordre d'affichage.
func Evaluate(in HealthInput) []Component {
	checker := evalChecker(in)
	return []Component{checker, evalCollection(in, checker), evalDatabase(in), evalTasks(in, checker), evalNotifications(in, checker), evalAPI(in)}
}

func age(now, t time.Time) *float64 {
	v := now.Sub(t).Seconds()
	return &v
}

func evalChecker(in HealthInput) Component {
	c := Component{ID: "checker"}
	switch {
	case !in.DBReachable:
		c.State, c.Reason, c.Hint = StateUnknown, "db_unreachable", "check_db"
	case in.BeatAt == nil:
		c.State, c.Reason, c.Hint = StateUnknown, "never_started", "start_checker"
	default:
		c.AgeSec = age(in.Now, *in.BeatAt)
		a := in.Now.Sub(*in.BeatAt)
		switch {
		case a > BeatStopped:
			c.State, c.Reason, c.Hint = StateStopped, "no_heartbeat", "checker_logs"
			c.Params = map[string]any{"minutes": int(a.Minutes())}
		case a > BeatStale:
			c.State, c.Reason, c.Hint = StateStale, "late_heartbeat", "checker_load"
			c.Params = map[string]any{"seconds": int(a.Seconds())}
		case in.Checker == nil:
			c.State, c.Reason = StateNormal, "old_checker"
		case in.Checker.Network.Down:
			c.State, c.Reason, c.Hint = StateDegraded, "network_down", "checker_network"
		default:
			c.State = StateNormal
		}
	}
	return c
}

func evalCollection(in HealthInput, checker Component) Component {
	c := Component{ID: "collection", AgeSec: checker.AgeSec}
	if checker.State != StateNormal && checker.State != StateDegraded || in.Checker == nil {
		c.State, c.Reason = StateUnknown, "checker_state"
		if checker.State == StateStale {
			c.State = StateStale
		}
		return c
	}
	s := in.Checker
	if s.Monitors == 0 {
		c.State, c.Reason = StateNormal, "nothing_expected"
		return c
	}
	w := WindowOf(*s, in.CheckerPrev)
	span := w.To.Sub(w.From)
	fastest := time.Duration(max(s.Fastest, 1)) * time.Second
	c.State = StateNormal
	degrade := func(reason, hint string, params map[string]any) {
		if c.State == StateNormal { // la première raison trouvée est la plus grave (ordre des tests ci-dessous)
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, reason, hint, params
		}
	}
	// Battement présent mais rien n'est mesuré : le planificateur est bloqué (ou plus aucune URL ne démarre).
	if span >= 2*fastest+time.Minute && w.Slots.Started == 0 {
		degrade("no_slots", "checker_blocked", map[string]any{"minutes": int(span.Minutes())})
	}
	if w.Slots.WriteFailed > 0 {
		degrade("write_failed", "check_db", map[string]any{"count": w.Slots.WriteFailed})
	}
	if cov := w.Coverage(); cov != nil && w.Slots.Eligible >= MinEligible && *cov < CoverageLow {
		degrade("coverage_low", "coverage", map[string]any{"pct": *cov * 100, "missed": w.Slots.Missed,
			"ignored": w.Slots.IgnoredNetwork, "write_failed": w.Slots.WriteFailed})
	}
	if p95 := w.Lateness.Quantile(0.95); p95 != nil {
		limit := max(LateMin, fastest/2)
		if *p95 > float64(limit.Milliseconds()) {
			degrade("late", "checker_load", map[string]any{"p95_ms": *p95, "limit_ms": limit.Milliseconds()})
		}
	}
	if s.LastWrite != nil && in.Now.Sub(*s.LastWrite) > 2*fastest+time.Minute && in.Now.Sub(s.Started) > 2*fastest+time.Minute &&
		!s.Network.Down {
		degrade("no_recent_write", "checker_blocked", map[string]any{"minutes": int(in.Now.Sub(*s.LastWrite).Minutes())})
	}
	return c
}

func evalDatabase(in HealthInput) Component {
	c := Component{ID: "database", State: StateNormal}
	if !in.DBReachable {
		c.State, c.Reason, c.Hint = StateStopped, "unreachable", "check_db"
		return c
	}
	switch {
	case in.PingMs != nil && *in.PingMs > float64(DBSlowPing.Milliseconds()):
		c.State, c.Reason, c.Hint, c.Params = StateDegraded, "slow_ping", "db_load", map[string]any{"ms": *in.PingMs}
	case in.LastDay != nil && in.LastDay.Before(in.Now.UTC().Truncate(24*time.Hour)):
		c.State, c.Reason, c.Hint = StateDegraded, "no_partition_today", "partitions"
	}
	if c.State == StateNormal && in.Checker != nil {
		w := WindowOf(*in.Checker, in.CheckerPrev)
		if p95 := w.Write.Quantile(0.95); p95 != nil && *p95 > float64(WriteSlow.Milliseconds()) {
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "slow_writes", "db_load", map[string]any{"p95_ms": *p95}
		} else if w.PoolWait > float64(PoolWaitSlow.Milliseconds()) {
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "pool_wait", "db_pool", map[string]any{"ms": w.PoolWait}
		}
	}
	return c
}

// evalTasks : une tâche suivie en échec (dernier passage raté), en retard (rien de réussi depuis deux rythmes et une marge)
// ou bloquée (en cours depuis deux rythmes et une marge).
func evalTasks(in HealthInput, checker Component) Component {
	c := Component{ID: "tasks", State: StateNormal, AgeSec: checker.AgeSec}
	if in.Checker == nil || checker.State == StateStopped || checker.State == StateUnknown {
		c.State, c.Reason = StateUnknown, "checker_state"
		return c
	}
	names := make([]string, 0, len(in.Checker.Tasks))
	for k := range in.Checker.Tasks {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		t := in.Checker.Tasks[name]
		limit := 2*time.Duration(t.Every*float64(time.Second)) + TaskGrace
		switch {
		case t.Running && t.LastStart != nil && in.Now.Sub(*t.LastStart) > limit:
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "task_stuck", "task_logs", map[string]any{"task": name}
		case t.ErrorsTracked && t.LastFailure != nil && (t.LastSuccess == nil || t.LastFailure.After(*t.LastSuccess)):
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "task_failed", "task_logs", map[string]any{"task": name}
		case t.ErrorsTracked && t.LastSuccess != nil && in.Now.Sub(*t.LastSuccess) > limit:
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "task_late", "task_logs", map[string]any{"task": name}
		default:
			continue
		}
		return c
	}
	return c
}

func evalNotifications(in HealthInput, checker Component) Component {
	c := Component{ID: "notifications", State: StateNormal, AgeSec: checker.AgeSec}
	if in.Checker == nil || checker.State == StateStopped || checker.State == StateUnknown {
		c.State, c.Reason = StateUnknown, "checker_state"
		return c
	}
	kinds := make([]string, 0, len(in.Checker.Channels))
	for k := range in.Checker.Channels {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		ch := in.Checker.Channels[k]
		if ch.Waiting == 0 {
			continue
		}
		if ch.OldestWaiting == nil || in.Now.Sub(*ch.OldestWaiting) > ChannelStuck {
			c.State, c.Reason, c.Hint, c.Params = StateDegraded, "channel_failing", "channel_settings", map[string]any{"kind": k, "waiting": ch.Waiting}
			return c
		}
	}
	return c
}

func evalAPI(in HealthInput) Component {
	c := Component{ID: "api", State: StateNormal}
	var count, server, timeouts uint64
	for _, r := range in.API.Routes {
		count, server, timeouts = count+r.Count, server+r.Server, timeouts+r.Timeouts
	}
	if p := in.APIPrev; p != nil && p.Gen == in.API.Gen && in.API.At.Sub(p.At) >= WindowMin {
		for _, r := range p.Routes {
			count, server, timeouts = Delta(count, r.Count), Delta(server, r.Server), Delta(timeouts, r.Timeouts)
		}
	}
	switch {
	case count >= windowMinCount && float64(server)/float64(count) > APIErrorRatio:
		c.State, c.Reason, c.Hint, c.Params = StateDegraded, "errors", "api_logs", map[string]any{"errors": server, "count": count}
	case timeouts > 0:
		c.State, c.Reason, c.Hint, c.Params = StateDegraded, "timeouts", "api_logs", map[string]any{"count": timeouts}
	}
	return c
}

// Worst : l'état le plus grave d'une liste (pour l'alerte groupée). Inconnu et périmé passent avant normal, après dégradé.
func Worst(list []Component) string {
	rank := map[string]int{StateStopped: 4, StateDegraded: 3, StateStale: 2, StateUnknown: 1, StateNormal: 0}
	w := StateNormal
	for _, c := range list {
		if rank[c.State] > rank[w] {
			w = c.State
		}
	}
	return w
}
