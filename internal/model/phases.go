package model

// Phases d'une mesure : lesquelles ont eu lieu, dans quel état, et où la requête s'est arrêtée. Ce fichier est le seul à connaître
// l'encodage de la colonne checks.phases ; les requêtes SQL prennent leurs masques ici (voir db/populations.go).
//
// L'état vient du moteur de mesure, d'après les événements de l'étape concernée. Rien d'autre ne le déduit d'une durée : une phase
// de 0 ms a pu être mesurée, et une phase qui a une durée a pu échouer.

// Phase : une phase chronométrée d'une requête, dans leur ordre, ou un endroit où une requête s'arrête hors de ces phases.
type Phase uint8

const (
	PhaseNone     Phase = iota // la réponse a été lue jusqu'au bout
	PhaseDNS                   // résolution du nom
	PhaseConnect               // connexion TCP, au serveur ou au proxy
	PhaseProxy                 // négociation TLS avec le proxy, s'il est en https, et réponse à la demande CONNECT
	PhaseTLS                   // négociation TLS avec le serveur
	PhaseTTFB                  // de la fin de l'envoi au premier octet reçu
	PhaseDownload              // du premier octet à la fin de la lecture
	PhaseSetup                 // avant toute phase : adresse, en-tête ou identifiant inutilisable
	PhaseSend                  // pendant l'envoi de la requête, connexion établie
	PhaseRedirect              // réponse reçue, mais la redirection qu'elle demande n'a pas été suivie
)

// TimedPhases : les six phases chronométrées, dans l'ordre.
var TimedPhases = []Phase{PhaseDNS, PhaseConnect, PhaseProxy, PhaseTLS, PhaseTTFB, PhaseDownload}

var phaseNames = [...]string{"", "dns", "connect", "proxy", "tls", "ttfb", "download", "setup", "send", "redirect"}

// String : l'identifiant d'une phase dans l'API, les exports et les journaux.
func (p Phase) String() string {
	if int(p) < len(phaseNames) {
		return phaseNames[p]
	}
	return ""
}

// Title : le nom d'une phase chronométrée dans un texte français (résumé en ligne de commande, cause d'un incident).
func (p Phase) Title() string {
	return map[Phase]string{PhaseDNS: "DNS", PhaseConnect: "TCP", PhaseProxy: "Proxy", PhaseTLS: "TLS", PhaseTTFB: "TTFB", PhaseDownload: "Téléchargement"}[p]
}

// Timed : la phase est chronométrée (elle a une durée dans la mesure).
func (p Phase) Timed() bool { return p >= PhaseDNS && p <= PhaseDownload }

// PhaseState : l'état d'une phase.
type PhaseState string

const (
	StateMeasured    PhaseState = "measured"    // commencée et finie ; sa durée peut valoir 0 une fois arrondie
	StateSkipped     PhaseState = "skipped"     // n'a pas eu lieu : pas de durée, et surtout pas 0
	StateInterrupted PhaseState = "interrupted" // le délai maximum l'a coupée : sa durée est le temps écoulé
	StateFailed      PhaseState = "failed"      // terminée par une erreur : sa durée est le temps écoulé jusque-là
	StateUnavailable PhaseState = "unavailable" // a eu lieu, mais sa durée n'a pas pu être relevée en entier
)

// PhaseReport : les phases d'une mesure. Avec plusieurs étapes dans le périmètre, une phase a eu lieu si elle a eu lieu dans au
// moins une étape. Celle où la dernière étape s'est arrêtée est en échec ou interrompue, même si elle a réussi dans une étape
// précédente : sa durée est alors la somme des deux.
type PhaseReport struct {
	Executed        [6]bool // par phase chronométrée, dans l'ordre de TimedPhases
	Stop            Phase   // où la requête s'est arrêtée ; PhaseNone : réponse lue jusqu'au bout
	Interrupted     bool    // arrêtée par le délai maximum, et non par une erreur
	TTFBUnavailable bool    // la réponse d'une étape a commencé avant la fin de l'envoi de la requête
	RedirectIgnored bool    // la réponse demandait une redirection que l'URL ne suit pas
}

// Run note qu'une phase a eu lieu.
func (r *PhaseReport) Run(p Phase) {
	if p.Timed() {
		r.Executed[p-1] = true
	}
}

// Ran : la phase a eu lieu.
func (r PhaseReport) Ran(p Phase) bool { return p.Timed() && r.Executed[p-1] }

// State : l'état d'une phase chronométrée.
func (r PhaseReport) State(p Phase) PhaseState {
	switch {
	case r.Stop == p && r.Interrupted:
		return StateInterrupted
	case r.Stop == p:
		return StateFailed
	case p == PhaseTTFB && r.TTFBUnavailable:
		return StateUnavailable
	case r.Ran(p):
		return StateMeasured
	}
	return StateSkipped
}

// Valid : la combinaison peut se produire. Une phase qui a arrêté la requête a eu lieu. Une réponse lue, une redirection refusée ou
// ignorée et un TTFB indisponible supposent qu'un premier octet est arrivé, donc que le téléchargement a commencé. Le délai maximum
// coupe une phase ou un envoi, jamais le refus d'une redirection.
func (r PhaseReport) Valid() bool {
	received := r.Ran(PhaseDownload)
	switch {
	case r.Stop > PhaseRedirect,
		(r.Stop == PhaseNone || r.Stop == PhaseRedirect) && r.Interrupted,
		r.Stop.Timed() && !r.Ran(r.Stop),
		(r.Stop == PhaseNone || r.Stop == PhaseRedirect || r.TTFBUnavailable) && !received,
		r.RedirectIgnored && (!received || r.Stop != PhaseNone && r.Stop != PhaseDownload):
		return false
	}
	return true
}

// PhaseSet : un PhaseReport dans la colonne checks.phases (SMALLINT).
//
//	bits 0 à 5   la phase a eu lieu : DNS, connexion, proxy, TLS, TTFB, téléchargement
//	bits 6 à 9   où la requête s'est arrêtée (valeur de Phase ; 0 : nulle part)
//	bit  10      arrêt sur une erreur
//	bit  11      arrêt sur le délai maximum
//	bit  12      TTFB indisponible
//	bit  13      redirection reçue et non suivie, comme réglé
//	bit  14      libre, toujours 0
//	bit  15      signe, toujours 0
//
// NULL en base : mesure faite avant cet enregistrement. L'état de ses phases est inconnu et ne se devine pas de ses durées.
// Une valeur qui n'est pas la forme d'une combinaison valide se lit aussi comme inconnue. Un ajout futur prend le bit 14, ou une
// valeur d'arrêt de 10 à 15, sans changer le sens des autres.
type PhaseSet int16

const (
	stopShift = 6
	stopMask  = 0xf << stopShift

	bitFailed      PhaseSet = 1 << 10
	bitInterrupted PhaseSet = 1 << 11
	bitTTFBUnknown PhaseSet = 1 << 12
	bitIgnored     PhaseSet = 1 << 13
)

// PhaseBit : le masque « cette phase a eu lieu », pour le SQL.
func PhaseBit(p Phase) PhaseSet {
	if !p.Timed() {
		return 0
	}
	return 1 << (p - 1)
}

// TTFBUnavailableBit, RedirectIgnoredBit : les masques de ces deux états, pour le SQL.
const (
	TTFBUnavailableBit = bitTTFBUnknown
	RedirectIgnoredBit = bitIgnored
)

// Encode : la valeur à enregistrer. ok est faux pour une combinaison impossible, qui ne s'enregistre pas.
func (r PhaseReport) Encode() (set PhaseSet, ok bool) {
	if !r.Valid() {
		return 0, false
	}
	for _, p := range TimedPhases {
		if r.Ran(p) {
			set |= PhaseBit(p)
		}
	}
	set |= PhaseSet(r.Stop) << stopShift
	switch {
	case r.Stop == PhaseNone:
	case r.Interrupted:
		set |= bitInterrupted
	default:
		set |= bitFailed
	}
	if r.TTFBUnavailable {
		set |= bitTTFBUnknown
	}
	if r.RedirectIgnored {
		set |= bitIgnored
	}
	return set, true
}

// Decode : l'inverse d'Encode. ok est faux pour une valeur qu'Encode ne produit pas.
func (s PhaseSet) Decode() (r PhaseReport, ok bool) {
	for i, p := range TimedPhases {
		r.Executed[i] = s&PhaseBit(p) != 0
	}
	r.Stop = Phase(s & stopMask >> stopShift)
	r.Interrupted = s&bitInterrupted != 0
	r.TTFBUnavailable = s&bitTTFBUnknown != 0
	r.RedirectIgnored = s&bitIgnored != 0
	if back, valid := r.Encode(); !valid || back != s {
		return PhaseReport{}, false
	}
	return r, true
}

// States : les phases qui n'ont pas été mesurées normalement, par identifiant, et l'arrêt hors d'une phase chronométrée. nil :
// chaque phase a sa durée. Sans proxy, la phase proxy n'a pas de sens : elle n'est pas citée.
func (r PhaseReport) States(viaProxy bool) map[string]PhaseState {
	var out map[string]PhaseState
	put := func(p Phase) {
		if st := r.State(p); st != StateMeasured {
			if out == nil {
				out = map[string]PhaseState{}
			}
			out[p.String()] = st
		}
	}
	for _, p := range TimedPhases {
		if p != PhaseProxy || viaProxy {
			put(p)
		}
	}
	if r.Stop > PhaseDownload {
		put(r.Stop)
	}
	return out
}

// MergeProxy réunit la connexion au proxy et sa réponse dans une seule phase, into (PhaseProxy ou PhaseConnect), comme le fait
// l'affichage du proxy pour leurs durées. L'autre phase n'est plus montrée.
func (r PhaseReport) MergeProxy(into Phase) PhaseReport {
	other := PhaseConnect
	if into == PhaseConnect {
		other = PhaseProxy
	}
	if r.Ran(other) {
		r.Run(into)
		r.Executed[other-1] = false
	}
	if r.Stop == other {
		r.Stop = into
	}
	return r
}

// Phases : l'état des phases d'une mesure. ok est faux s'il n'a pas été enregistré.
func (c Check) Phases() (r PhaseReport, ok bool) {
	if c.PhaseSet == nil {
		return r, false
	}
	return c.PhaseSet.Decode()
}

// MergeProxy réunit les états de la connexion au proxy et de sa réponse (voir PhaseReport.MergeProxy) et met CheckDetail à jour.
func (c *Check) MergeProxy(into Phase) {
	r, ok := c.Phases()
	if !ok {
		return
	}
	set, ok := r.MergeProxy(into).Encode()
	if !ok {
		return
	}
	c.PhaseSet = &set
	c.Describe()
	if into == PhaseConnect { // cet affichage ne parle pas du proxy
		delete(c.PhaseStates, PhaseProxy.String())
	}
}

// PhaseMs : la durée d'une phase.
func (c Check) PhaseMs(p Phase) float64 {
	switch p {
	case PhaseDNS:
		return c.DNSMs
	case PhaseConnect:
		return c.ConnectMs
	case PhaseProxy:
		return c.ProxyMs
	case PhaseTLS:
		return c.TLSMs
	case PhaseTTFB:
		return c.TTFBMs
	case PhaseDownload:
		return c.DownloadMs
	}
	return 0
}

// Failed : la phase et l'étape où la requête s'est arrêtée, d'après le moteur. PhaseNone : elle est allée au bout (une réponse
// refusée par les règles du contrôle, un 503 par exemple, est une réponse reçue), ou l'information n'a pas été enregistrée.
func (c Check) Failed() (p Phase, step int) {
	r, ok := c.Phases()
	if !ok || r.Stop == PhaseNone || c.Redirects == nil {
		return PhaseNone, 0
	}
	return r.Stop, *c.Redirects + 1
}

// CheckDetail : ce que l'API déduit des colonnes compactes d'une mesure (voir Describe). Rien de cela n'est enregistré, et une
// mesure antérieure à ces colonnes n'a aucun de ces champs.
type CheckDetail struct {
	MeasureScope string                `json:"measure_scope,omitempty"` // périmètre appliqué : path, final ou first_response
	PathMs       *float64              `json:"path_ms,omitempty"`       // parcours complet ; seulement après une redirection, sinon total_ms
	FinalMs      *float64              `json:"final_ms,omitempty"`      // dernière requête ; seulement après une redirection, sinon total_ms
	PhaseStates  map[string]PhaseState `json:"phase_states,omitempty"`  // les phases qui n'ont pas été mesurées normalement
	FailedPhase  string                `json:"failed_phase,omitempty"`  // où la requête s'est arrêtée ; absent : réponse lue jusqu'au bout
	FailedStep   int                   `json:"failed_step,omitempty"`   // et à quelle étape du parcours (1 : la première requête)
	// RedirectIgnored : la réponse demandait une redirection que l'URL ne suit pas. Avec measure_scope et redirects, tout ce qu'il
	// faut pour savoir à quelles mesures celle-ci se compare (voir Check.Class).
	RedirectIgnored bool `json:"redirect_ignored,omitempty"`
}

// Describe remplit CheckDetail. À appeler une fois la mesure complète, et de nouveau si ses phases changent.
func (c *Check) Describe() {
	c.CheckDetail = CheckDetail{MeasureScope: c.Scope.String()}
	if c.RedirectMs != nil {
		if path, final, ok := c.PathTimes(); ok {
			c.PathMs, c.FinalMs = &path, &final
		}
	}
	if r, ok := c.Phases(); ok {
		c.PhaseStates, c.RedirectIgnored = r.States(c.ViaProxy), r.RedirectIgnored
	}
	if p, step := c.Failed(); p != PhaseNone {
		c.FailedPhase, c.FailedStep = p.String(), step
	}
}
