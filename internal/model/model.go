// Package model contient les types partagés entre le checker et l'API.
package model

import (
	"fmt"
	"strings"
	"time"
)

type Monitor struct {
	SpaceID         ID                `json:"-"` // espace du domaine (0 : domaine du site) : l'URL d'un espace est « restreinte » (pas d'adresse interne)
	ID              ID                `json:"id"`
	DomainID        ID                `json:"domain_id"`
	Domain          string            `json:"domain"`
	Name            string            `json:"name"`
	URL             string            `json:"url"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers"`
	Body            string            `json:"body"`
	IntervalSeconds int               `json:"interval_seconds"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	ExpectedStatus  StatusSpec        `json:"expected_status"`
	ExpectedBody    string            `json:"expected_body"`
	MaxBodyBytes    int64             `json:"max_body_bytes"`
	FollowRedirects bool              `json:"follow_redirects"`
	MeasureScope    string            `json:"measure_scope"` // avec le suivi des redirections : MeasurePath ou MeasureFinal (voir scope.go)
	Enabled         bool              `json:"enabled"`
	// Requête : type du corps (json, form, text ; vide = aucun Content-Type ajouté), en-têtes d'un navigateur envoyés
	// par défaut, IP imposée (comme curl --resolve : l'URL garde son nom pour le Host et le SNI), IPv4 ou IPv6 imposé,
	// certificat non vérifié, identifiant (voir Credential).
	BodyType       string `json:"body_type"`
	BrowserHeaders bool   `json:"browser_headers"`
	TargetIP       string `json:"target_ip"`
	IPVersion      string `json:"ip_version"` // "", "4" ou "6"
	InsecureTLS    bool   `json:"insecure_tls"`
	CredentialID   *ID    `json:"credential_id"`
	// Vérifications de la réponse, en plus du code et du texte attendus.
	BodyNotContains string `json:"body_not_contains"` // ne doit pas apparaître dans le corps
	BodyRegex       string `json:"body_regex"`        // expression régulière à retrouver dans le corps
	JSONChecks      string `json:"json_checks"`       // une condition JSONPath par ligne : $.status == "ok"
	ExpectedHeaders string `json:"expected_headers"`  // un en-tête de réponse par ligne : « Nom » ou « Nom: valeur »
	// Garder la page de chaque requête, pas seulement celle des échecs (mode interne seulement : voir check_traces).
	TraceAll bool `json:"trace_all"`

	// Identifiant résolu et déchiffré par le checker ou l'API juste avant la requête ; jamais sérialisé.
	Auth    *Auth  `json:"-"`
	AuthErr string `json:"-"` // identifiant illisible (clé SECRETS_KEY absente ou changée) : la requête n'est pas envoyée

	// Page d'accueil du domaine : la disponibilité du site est celle de cette page. Une seule par domaine.
	IsHome bool `json:"is_home"`
	// Suspended : l’espace de l’URL est suspendu par l’administration. Elle n’est plus mesurée, son réglage (Enabled) est gardé.
	Suspended bool `json:"suspended,omitempty"`

	// Icône du domaine (vue « Favicons »), commune à toutes les URL du domaine : adresse de l'image.
	// En entrée, vide = recherche automatique sur le site, sinon adresse saisie. En sortie, l'adresse actuelle.
	// Rien n'est stocké avec le monitor : voir la table domain_icons.
	IconURL string `json:"icon_url"`

	// Alertes : seuils en ms par phase (nil = non surveillé).
	AlertEnabled     bool     `json:"alert_enabled"` // alerter les pannes
	AlertSlow        bool     `json:"alert_slow"`    // alerter aussi les lenteurs (seuils ci-dessous, sinon temps habituel de l'URL)
	FailureThreshold int      `json:"failure_threshold"`
	MaxDNSMs         *float64 `json:"max_dns_ms"`
	MaxConnectMs     *float64 `json:"max_connect_ms"`
	MaxTLSMs         *float64 `json:"max_tls_ms"`
	MaxTTFBMs        *float64 `json:"max_ttfb_ms"`
	MaxDownloadMs    *float64 `json:"max_download_ms"`
	MaxTotalMs       *float64 `json:"max_total_ms"`
	// Maintenance : si la réponse contient ce mot, l'URL est en maintenance (ni incident ni alerte).
	MaintenanceWord string `json:"maintenance_word"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	// Périmètre réglé avant son premier changement (absent : jamais changé depuis qu'il est enregistré) : c'est celui des
	// mesures antérieures à cet enregistrement, pour autant qu'on le sache (voir Scope.Comparable). Il ne se règle pas.
	ScopeOrigin Scope `json:"scope_origin,omitempty"`
	// Maintenance planifiée (voir Store.attachPlanned) : celle qui est en cours, et la fin de la dernière passée.
	Planned        *PlannedNow `json:"planned,omitempty"`
	PlannedEndedAt *time.Time  `json:"-"`
}

// HidePrivate efface ce qui décrit la façon d'interroger le serveur (en-têtes, corps, IP imposée, identifiant, vérifications
// de la réponse, mot de maintenance) : jetons d'accès éventuels, adresses internes. Seule l'administration les lit. Le texte
// attendu (expected_body) reste : la fiche publique d'une URL l'affiche.
func (m *Monitor) HidePrivate() {
	m.Headers, m.Body, m.BodyType, m.TargetIP, m.IPVersion = nil, "", "", "", ""
	m.InsecureTLS, m.CredentialID, m.TraceAll = false, nil, false
	m.BodyNotContains, m.BodyRegex, m.JSONChecks, m.ExpectedHeaders, m.MaintenanceWord = "", "", "", "", ""
}

func (m Monitor) Interval() time.Duration { return time.Duration(m.IntervalSeconds) * time.Second }
func (m Monitor) Timeout() time.Duration  { return time.Duration(m.TimeoutSeconds) * time.Second }

// Check est le résultat d'une requête. Les durées sont en millisecondes.
type Check struct {
	ID          ID         `json:"id"`
	MonitorID   ID         `json:"monitor_id"`
	CheckedAt   time.Time  `json:"checked_at"`
	Success     bool       `json:"success"`
	StatusCode  int        `json:"status_code"`
	Error       string     `json:"error,omitempty"`
	DNSMs       float64    `json:"dns_ms"`
	ConnectMs   float64    `json:"connect_ms"`
	TLSMs       float64    `json:"tls_ms"`
	TTFBMs      float64    `json:"ttfb_ms"`
	DownloadMs  float64    `json:"download_ms"`
	TotalMs     float64    `json:"total_ms"`
	SizeBytes   int64      `json:"size_bytes"`
	TLSExpiry   *time.Time `json:"tls_expiry,omitempty"`
	Certs       []DestCert `json:"-"`                     // certificats des destinations https du parcours (gardés à part : table monitor_certs)
	IP          string     `json:"ip,omitempty"`          // adresse du serveur contacté (résolue par le DNS)
	DNSServer   string     `json:"dns_server,omitempty"`  // serveur DNS interrogé pour la résolution
	Maintenance bool       `json:"maintenance,omitempty"` // la réponse contient le mot de maintenance de l'URL : ni incident ni alerte
	ProxyMs     float64    `json:"proxy_ms"`              // temps de réponse du proxy à la demande CONNECT (la connexion au proxy est dans ConnectMs)
	ViaProxy    bool       `json:"via_proxy,omitempty"`   // la mesure est passée par un proxy : DNS et adresse sont alors ceux du proxy
	Trace       bool       `json:"trace,omitempty"`       // la page reçue est gardée (voir Store.GetTrace) ; rempli à la lecture d'une liste
	PlannedID   ID         `json:"planned_id,omitempty"`  // l'occurrence de maintenance planifiée en cours au départ de la mesure
	// Redirections (voir scope.go) et état des phases (voir phases.go). Absents d'une mesure antérieure à leur enregistrement.
	Redirects  *int      `json:"redirects,omitempty"`   // redirections suivies : la dernière requête est l'étape redirects + 1
	RedirectMs *float64  `json:"redirect_ms,omitempty"` // du départ au début de la dernière requête ; absent sans redirection
	Scope      Scope     `json:"-"`
	PhaseSet   *PhaseSet `json:"-"`
	CheckDetail
}

// Report retourne un résumé lisible du check (utilisé par la CLI et les tests).
func (c Check) Report() string {
	var b strings.Builder
	line := func(name, format string, args ...any) {
		fmt.Fprintf(&b, "%-15s"+format+"\n", append([]any{name}, args...)...)
	}
	line("Succès", "%v", c.Success)
	line("Statut", "%d", c.StatusCode)
	if c.Error != "" {
		line("Erreur", "%s", c.Error)
	}
	r, known := c.Phases()
	for _, p := range TimedPhases {
		switch {
		case p == PhaseProxy && !c.ViaProxy:
		case known && r.State(p) == StateSkipped: // elle n'a pas eu lieu : ce n'est pas une durée de 0 ms
			line(p.Title(), "%8s", "—")
		default:
			line(p.Title(), "%8.2f ms", c.PhaseMs(p))
		}
	}
	line("Total", "%8.2f ms", c.TotalMs)
	if path, final, ok := c.PathTimes(); ok && c.RedirectMs != nil {
		line("Redirections", "%8.2f ms (%d)", *c.RedirectMs, *c.Redirects)
		line("Parcours", "%8.2f ms", path)
		line("Requête finale", "%8.2f ms", final)
	}
	if p, step := c.Failed(); p != PhaseNone {
		line("Arrêt", "%s, étape %d", p, step)
	}
	line("Taille", "%d octets", c.SizeBytes)
	if c.IP != "" {
		line("IP", "%s", c.IP)
	}
	if c.DNSServer != "" {
		line("Serveur DNS", "%s", c.DNSServer)
	}
	if c.TLSExpiry != nil {
		line("Cert exp.", "%s (%d j)", c.TLSExpiry.Format("2006-01-02"), int(time.Until(*c.TLSExpiry).Hours()/24))
	}
	return b.String()
}

// MonitorView est un monitor accompagné de son dernier résultat.
type MonitorView struct {
	Monitor
	LastCheck   *Check      `json:"last_check"`
	Status      string      `json:"status"`
	Awaiting    bool        `json:"awaiting,omitempty"` // maintenance planifiée finie, aucune mesure depuis
	Violations  []string    `json:"violations"`         // phases au-delà du seuil sur le dernier check
	StatusSince *time.Time  `json:"status_since"`       // début de la série réussite/échec en cours (détail uniquement)
	FailStreak  int         `json:"fail_streak"`        // échecs consécutifs sur les derniers checks lus (au plus 20)
	Uptime24h   *float64    `json:"uptime_24h"`
	P95Total24h *float64    `json:"p95_total_24h"`
	Baseline    *Baseline   `json:"baseline,omitempty"` // temps habituel (détail d'une URL qui alerte sur les lenteurs)
	IconManual  bool        `json:"icon_manual"`        // icône du domaine saisie à la main : jamais remplacée automatiquement
	IconV       int64       `json:"icon_v"`             // icône du domaine : 0 = pas d'image ; voir DomainSummary.IconV
	TLS         *TLSSummary `json:"tls,omitempty"`      // synthèse de ses certificats (absente : aucune destination https connue)
	Space       ID          `json:"space_id,omitempty"` // espace du domaine, dans la liste lue par un administrateur (absent : URL du site)
}

// Icon est l'image d'un domaine : son favicon.
type Icon struct {
	URL         string // adresse d'où l'image a été téléchargée
	ContentType string // image/png, image/x-icon, image/svg+xml…
	Data        []byte
}

// DomainSummary résume l'état d'un domaine (agrégé sur ses monitors).
type DomainSummary struct {
	SpaceID       ID          `json:"space_id,omitempty"` // espace du domaine (absent : domaine du site)
	Public        bool        `json:"is_public"`
	ID            ID          `json:"id"`
	Name          string      `json:"name"`
	CreatedAt     time.Time   `json:"created_at"`
	Monitors      int         `json:"monitors"`
	Status        string      `json:"status"` // pire état parmi ses URL
	Counts        Counts      `json:"counts"`
	OpenIncidents int         `json:"open_incidents"`
	Uptime24h     *float64    `json:"uptime_24h"`      // disponibilité du site (page d'accueil), en %, nil si aucun check
	UptimeSource  string      `json:"uptime_source"`   // "home" (page d'accueil) ou "urls" (aucune page d'accueil surveillée)
	UptimeURLs24h *float64    `json:"uptime_urls_24h"` // moyenne des disponibilités de toutes les URL
	P95Total24h   *float64    `json:"p95_total_24h"`
	TLSExpiry     *time.Time  `json:"tls_expiry"`    // certificat le plus proche de l'expiration
	TLS           *TLSSummary `json:"tls,omitempty"` // synthèse des certificats de ses URL (le cadenas), absente sans destination https
	DomainExpiry  *time.Time  `json:"domain_expiry"` // fin du nom de domaine (annuaire RDAP), nil si inconnue
	// IconV : 0 s'il n'y a pas d'icône, sinon un nombre qui change avec l'image. L'image est servie par
	// GET /api/domains/{id}/icon?v=… : ajouter la version à l'adresse renouvelle le cache du navigateur.
	IconV int64 `json:"icon_v"`
}

// Counts : nombre de monitors par état.
type Counts struct {
	Up       int `json:"up"`
	Degraded int `json:"degraded"`
	Down     int `json:"down"`
	NoData   int `json:"nodata"`
	Paused   int `json:"paused"`
	// Maintenance : en maintenance planifiée ou détectée. Chaque URL compte dans un seul état.
	Maintenance int `json:"maintenance"`
}

func (c *Counts) Add(status string) {
	switch status {
	case StatusUp:
		c.Up++
	case StatusDegraded:
		c.Degraded++
	case StatusDown:
		c.Down++
	case StatusNoData:
		c.NoData++
	case StatusPaused:
		c.Paused++
	case StatusMaintenance:
		c.Maintenance++
	}
}

type Incident struct {
	ID           ID         `json:"id"`
	MonitorID    ID         `json:"monitor_id"`
	MonitorName  string     `json:"monitor_name"`
	URL          string     `json:"url"`
	Domain       string     `json:"domain"`
	DomainID     ID         `json:"domain_id"`
	StartedAt    time.Time  `json:"started_at"`
	ResolvedAt   *time.Time `json:"resolved_at"`
	LastError    string     `json:"last_error"`
	Kind         string     `json:"kind"`                    // "down" (échecs) ou "slow" (seuil de temps dépassé)
	ClosedReason string     `json:"closed_reason,omitempty"` // vide : retour à la normale constaté, ou incident ouvert ; voir ClosedScopeChanged
}

// ClosedScopeChanged : une lenteur suivie jusqu'au changement du périmètre de la mesure. Les mesures d'avant et d'après ne se
// comparent pas : l'incident est clos sans qu'un retour à la normale ait été constaté.
const ClosedScopeChanged = "scope_changed"

// ClosedSuspended : l'espace a été suspendu pendant l'incident. Rien n'a été constaté depuis : ce n'est pas un retour à la normale,
// et il n'est annoncé à personne.
const ClosedSuspended = "suspended"

// Subscriber : une adresse abonnée aux alertes par mail. Le jeton des liens n'est jamais renvoyé par l'API.
type Subscriber struct {
	ID         ID          `json:"id"`
	Email      string      `json:"email"`
	Confirmed  bool        `json:"confirmed"`
	AllDomains bool        `json:"all_domains"`
	Domains    []DomainRef `json:"domains"`
	Groups     []GroupRef  `json:"groups"`
	// HiddenDomains : les domaines suivis que l'administration ne voit pas (ceux d'un espace), retirés de Domains.
	HiddenDomains int       `json:"hidden_domains,omitempty"`
	Language      string    `json:"language"` // langue de ses mails ("" : celle du site)
	CreatedAt     time.Time `json:"created_at"`
	Token         string    `json:"-"`
	// Account : un compte actif porte cette adresse. Coverage : ce que ses abonnements touchent (liste de l'administration seule).
	Account  bool                `json:"account,omitempty"`
	Coverage *SubscriberCoverage `json:"coverage,omitempty"`

	// Ses droits du moment (voir db.SubscriberRights), relus à chaque demande et jamais enregistrés.
	AllGranted   bool `json:"-"`                       // un administrateur a autorisé « tous les domaines » pour cette adresse
	AllLimited   bool `json:"all_limited,omitempty"`   // « tous les domaines » se limite à ceux que voit le compte de l'adresse
	AllSuspended bool `json:"all_suspended,omitempty"` // « tous les domaines » n'envoie rien : l'adresse n'a pas de compte actif
	Suspended    bool `json:"suspended,omitempty"`     // au moins un abonnement qu'elle n'a pas, ou plus, le droit de suivre en entier
	Authorized   bool `json:"authorized,omitempty"`    // au moins un abonnement ne tient qu'à l'autorisation d'un administrateur
}

// DomainRef : un domaine désigné par son identifiant et son nom.
type DomainRef struct {
	ID        ID     `json:"id"`
	Name      string `json:"name"`
	Granted   bool   `json:"-"`                   // abonné : autorisé par un administrateur
	Suspended bool   `json:"suspended,omitempty"` // abonné : l'adresse n'a pas, ou plus, le droit de le suivre
	Space     bool   `json:"space,omitempty"`     // abonné : domaine d'un espace, dont les alertes du site ne disent rien
}

// SubscriberCoverage : ce que les abonnements actifs d'une adresse touchent parmi les domaines du site, chacun compté une fois.
type SubscriberCoverage struct {
	Domains int `json:"domains"`
	Groups  int `json:"groups"`
	URLs    int `json:"urls"` // toutes les URL de ces domaines, en pause ou sans alerte comprises
	// Inherited : parmi Domains, ceux qui ne viennent que d'un groupe suivi : l'adresse reçoit les alertes du groupe, pas de chaque
	// URL. Leurs noms ne sont donnés que pour un abonné demandé seul (la liste complète grossirait trop).
	Inherited      int      `json:"inherited"`
	InheritedNames []string `json:"inherited_names,omitempty"`
}

// Stats agrège les checks d'un monitor sur une période.
//
// Les comptes et la disponibilité portent sur tous les checks. Les durées (en ms) ne portent que sur les checks réussis hors
// maintenance dont le périmètre se compare au dernier de la période (voir Scope.Comparable) ; LatencyChecks et ExcludedChecks les
// comptent. La moyenne d'une phase ne porte que sur les checks où elle a eu lieu : vide si elle n'a jamais eu lieu.
type Stats struct {
	Since     time.Time `json:"since"`
	Until     time.Time `json:"until"`
	Checks    int       `json:"checks"`
	Successes int       `json:"successes"`
	UptimePct *float64  `json:"uptime_pct"` // réussies sur requêtes : la maintenance y compte comme réussie, même en échec si elle était planifiée
	// Trois parts des requêtes qui font 100 % : disponibles, indisponibles, en maintenance (le site a répondu avec le mot
	// de maintenance de l'URL, ou la mesure a été faite pendant une maintenance planifiée). MaintenanceUnknown : une partie de la période se lit dans des cumuls faits avant qu'ils
	// gardent la maintenance ; sa part est alors inconnue (maintenance_pct vide) et ces requêtes comptent comme disponibles.
	Maintenance        int      `json:"maintenance"`
	MaintenanceUnknown bool     `json:"maintenance_unknown"`
	UpPct              *float64 `json:"up_pct"`
	DownPct            *float64 `json:"down_pct"`
	MaintenancePct     *float64 `json:"maintenance_pct"`
	AvgDNSMs           *float64 `json:"avg_dns_ms"`
	AvgConnectMs       *float64 `json:"avg_connect_ms"`
	AvgProxyMs         *float64 `json:"avg_proxy_ms"`
	AvgTLSMs           *float64 `json:"avg_tls_ms"`
	AvgTTFBMs          *float64 `json:"avg_ttfb_ms"`
	AvgDownload        *float64 `json:"avg_download_ms"`
	AvgTotalMs         *float64 `json:"avg_total_ms"`
	MinTotalMs         *float64 `json:"min_total_ms"`
	P50TotalMs         *float64 `json:"p50_total_ms"`
	P95TotalMs         *float64 `json:"p95_total_ms"`
	P99TotalMs         *float64 `json:"p99_total_ms"`
	TrimMeanMs         *float64 `json:"trim_mean_total_ms"` // moyenne sans les 5 % les plus lents
	MaxTotalMs         *float64 `json:"max_total_ms"`
	AvgSizeBytes       *float64 `json:"avg_size_bytes"`
	// Estimated : une partie de la période se lit dans les cumuls d'une heure ou d'un jour. Le p95 et la moyenne tronquée
	// sont alors la moyenne pondérée de ceux de chaque cumul, pas ceux de l'ensemble des requêtes : une estimation, qui peut
	// sous-estimer une lenteur concentrée sur quelques tranches. La médiane et le p99 sont vides.
	Estimated bool `json:"estimated"`
	// Coverage : la période réellement lue pour ces statistiques, par rapport à la période demandée (Since, Until).
	Coverage Coverage `json:"coverage"`
	// Périmètre des durées ci-dessus.
	MeasureScope     string         `json:"measure_scope,omitempty"`   // path, final ou first_response ; absent si aucune mesure retenue ne l'a enregistré
	LatencyChecks    int            `json:"latency_checks"`            // réussies hors maintenance, retenues pour les durées
	ExcludedChecks   int            `json:"excluded_checks"`           // réussies hors maintenance, écartées : leur périmètre ne se compare pas
	UnscopedChecks   int            `json:"undetermined_checks"`       // parmi les retenues, celles dont le périmètre n'a pas été enregistré
	LatencyFrom      *time.Time     `json:"latency_from"`              // première mesure retenue, ou début de son cumul
	LatencyTo        *time.Time     `json:"latency_to"`                // dernière mesure retenue, ou fin de son cumul
	ScopeChanges     []ScopeChange  `json:"scope_changes,omitempty"`   // changements de périmètre pendant la période
	RedirectedChecks int            `json:"redirected_checks"`         // parmi les retenues, celles qui ont suivi au moins une redirection
	AvgRedirectMs    *float64       `json:"avg_redirect_ms,omitempty"` // temps moyen des redirections ; absent si aucune n'a été suivie
	AvgPathMs        *float64       `json:"avg_path_ms,omitempty"`     // parcours complet, de même
	AvgFinalMs       *float64       `json:"avg_final_ms,omitempty"`    // dernière requête, de même
	PhaseChecks      map[string]int `json:"phase_checks,omitempty"`    // combien de mesures ont donné la moyenne d'une phase, quand ce ne sont pas toutes
	// PxConnect : part de AvgConnectMs due aux requêtes passées par un proxy (leur connexion divisée par toutes les
	// requêtes retenues). Sert à la mise en forme « une seule phase Proxy » ; nil si inconnue (cumuls anciens). PxChecks : combien
	// de mesures retenues ont ouvert une connexion à un proxy, parmi celles dont l'état des phases a été enregistré. Les autres comptent
	// dans chaque phase, même à 0 ms, comme avant cet enregistrement.
	PxConnect *float64 `json:"-"`
	PxChecks  int      `json:"-"`
}

// PhaseCount : sur combien de mesures porte la moyenne d'une phase.
func (s Stats) PhaseCount(p Phase, avg *float64) int {
	if n, partial := s.PhaseChecks[p.String()]; partial {
		return n
	}
	if avg == nil {
		return 0
	}
	return s.LatencyChecks
}

// Résolutions de lecture : une période se lit dans les mesures brutes, dans les cumuls d'une heure ou dans ceux d'un jour.
const (
	ResolutionRaw    = "raw"
	ResolutionHourly = "hourly"
	ResolutionDaily  = "daily"
)

// CoverageSegment : un morceau de la période lu à une seule résolution, [From, To[ en UTC.
type CoverageSegment struct {
	Resolution string    `json:"resolution"`
	From       time.Time `json:"from"`
	To         time.Time `json:"to"`
}

// Coverage dit ce que les statistiques ont réellement lu. Un cumul (une heure, un jour) se lit en entier ou pas du tout,
// parce qu'on ne sait pas répartir ses requêtes : la période lue peut donc déborder de celle qu'on a demandée (la tranche
// qui contient une borne se lit en entier) ou s'en écarter (une tranche commencée avant la borne demandée n'est pas lue).
// Les bornes demandées sont celles de Stats.Since et Stats.Until ; toutes les dates sont en UTC, intervalles [de, à[.
//
//   - EffectiveFrom, EffectiveTo : début du premier segment, fin du dernier. Ce ne sont pas la première et la dernière mesure.
//   - Resolutions : les résolutions lues, de la plus ancienne partie à la plus récente.
//   - Segments : le détail, pour une période qui mêle plusieurs résolutions.
//   - BoundsAdjusted : la période lue n'est pas exactement la période demandée (une borne déplacée, ou un trou ou un
//     recouvrement entre deux segments). Sans rapport avec l'absence de mesures : une période vide lue en brut n'est pas ajustée.
//
// Une période sans aucune mesure garde les bornes de ce qui a été lu : checks vaut 0 dans les statistiques.
type Coverage struct {
	EffectiveFrom  time.Time         `json:"effective_from"`
	EffectiveTo    time.Time         `json:"effective_to"`
	Resolutions    []string          `json:"resolutions"`
	BoundsAdjusted bool              `json:"bounds_adjusted"`
	Segments       []CoverageSegment `json:"segments"`
}

// FillShares calcule les trois parts des requêtes : disponibles, indisponibles et en maintenance (détectée ou planifiée). Une
// requête en maintenance est déjà comptée dans Successes : elle n'est plus comptée disponible.
func (s *Stats) FillShares() {
	if s.Checks == 0 {
		return
	}
	maint := min(s.Maintenance, s.Successes)
	pct := func(n int) *float64 { v := 100 * float64(n) / float64(s.Checks); return &v }
	s.UpPct, s.DownPct, s.MaintenancePct = pct(s.Successes-maint), pct(s.Checks-s.Successes), pct(maint)
	if s.MaintenanceUnknown {
		s.MaintenancePct = nil
	}
}

// Bucket : agrégat des checks sur une tranche de temps [T, T+step[.
//
// Les moyennes portent sur les checks chronométrés, échecs compris. Celle d'une phase est rapportée à tous, même à ceux où elle n'a pas
// eu lieu, pour que les phases empilées fassent la durée totale ; elle est vide si la phase n'a eu lieu dans aucun. Quand le
// périmètre de la mesure change pendant la tranche, seuls comptent les checks comparables au dernier.
type Bucket struct {
	T          time.Time `json:"t"`
	Checks     int       `json:"checks"`
	Successes  int       `json:"successes"`
	Violations int       `json:"violations"` // checks réussis hors maintenance mais au-delà d'un seuil
	// Maintenance : les checks de la tranche dont la réponse était une page de maintenance détectée (comptés aussi dans
	// Successes). MaintenanceUnknown : une partie de la tranche vient d'un cumul ancien qui ne les comptait pas.
	Maintenance        int      `json:"maintenance,omitempty"`
	MaintenanceUnknown bool     `json:"maintenance_unknown,omitempty"`
	Planned            int      `json:"planned,omitempty"`      // voir CountBucket
	PlannedFail        int      `json:"planned_fail,omitempty"` // voir CountBucket
	AvgDNSMs           *float64 `json:"avg_dns_ms"`
	AvgConnect         *float64 `json:"avg_connect_ms"`
	AvgProxyMs         *float64 `json:"avg_proxy_ms"`
	AvgTLSMs           *float64 `json:"avg_tls_ms"`
	AvgTTFBMs          *float64 `json:"avg_ttfb_ms"`
	AvgDownload        *float64 `json:"avg_download_ms"`
	AvgTotalMs         *float64 `json:"avg_total_ms"`
	P95TotalMs         *float64 `json:"p95_total_ms"`
	TrimMeanMs         *float64 `json:"trim_mean_total_ms"` // moyenne sans les 5 % les plus lents
	MinTotalMs         *float64 `json:"min_total_ms"`
	MaxTotalMs         *float64 `json:"max_total_ms"`
	AvgSize            *float64 `json:"avg_size_bytes"`
	PxConnect          *float64 `json:"-"`                  // part de AvgConnect due aux requêtes passées par un proxy, divisée par toutes les requêtes ; nil si inconnue
	Excluded           int      `json:"excluded,omitempty"` // réussies hors maintenance écartées des durées : le périmètre a changé dans la tranche
	// Scope : le périmètre des durées de la tranche (séries d'une URL). ScopeUnknown : aucune durée, ou une mesure au moins dont le
	// périmètre n'a pas été enregistré (Unscoped).
	Scope    Scope `json:"-"`
	Unscoped bool  `json:"-"`
	// Maint : les temps des requêtes de la tranche en maintenance détectée. Absent sans elles.
	Maint *MaintCurve `json:"maint,omitempty"`
}

// MaintCurve : les temps des requêtes en maintenance détectée d'une tranche, avec les mêmes noms que dans Bucket. Seule la
// courbe les lit, quand la tranche n'a aucune autre mesure chronométrée : aucun indicateur, export, alerte ni référence.
type MaintCurve struct {
	N           int      `json:"n"` // le nombre de requêtes chronométrées : le poids de cette partie
	AvgDNSMs    *float64 `json:"avg_dns_ms"`
	AvgConnect  *float64 `json:"avg_connect_ms"`
	AvgProxyMs  *float64 `json:"avg_proxy_ms"`
	AvgTLSMs    *float64 `json:"avg_tls_ms"`
	AvgTTFBMs   *float64 `json:"avg_ttfb_ms"`
	AvgDownload *float64 `json:"avg_download_ms"`
	AvgTotalMs  *float64 `json:"avg_total_ms"`
	P95TotalMs  *float64 `json:"p95_total_ms"`
	TrimMeanMs  *float64 `json:"trim_mean_total_ms"`
	MinTotalMs  *float64 `json:"min_total_ms"`
	MaxTotalMs  *float64 `json:"max_total_ms"`
	AvgSize     *float64 `json:"avg_size_bytes"`
	PxConnect   *float64 `json:"px_connect_ms,omitempty"` // voir Bucket.PxConnect
}

// Group : un groupe de domaines, avec les domaines qu'il réunit.
type Group struct {
	ID        ID        `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	ParentID  *ID       `json:"parent_id"`  // le groupe qui le contient (null : premier niveau)
	DomainIDs []ID      `json:"domain_ids"` // ses domaines à lui (ceux qu'on choisit)
	// AllDomainIDs : ses domaines et ceux de ses sous-groupes, sans doublon : ce que la liste montre quand on filtre sur lui.
	AllDomainIDs []ID        `json:"all_domain_ids"`
	Alerts       GroupAlerts `json:"alerts"`
	// HiddenDomains : ses domaines à lui que l'administration ne voit pas (ceux d'un espace). Ils restent dans le groupe.
	HiddenDomains int `json:"hidden_domains,omitempty"`
}

// GroupAlerts : quand un groupe est en panne ou lent. Deux règles par type d'alerte : une pour dire quand un domaine est
// touché (une de ses URL, ou toutes), une pour dire quand le groupe l'est (un de ses domaines, ou tous). Une règle vaut
// RuleAny (un seul suffit : OU) ou RuleAll (tous ensemble : ET).
type GroupAlerts struct {
	Down       bool   `json:"down"`        // alerter quand le groupe est en panne
	Slow       bool   `json:"slow"`        // alerter quand le groupe est lent
	DownDomain string `json:"down_domain"` // un domaine est en panne quand une (any) ou toutes (all) ses URL le sont
	DownGroup  string `json:"down_group"`  // le groupe est en panne quand un (any) ou tous (all) ses domaines le sont
	SlowDomain string `json:"slow_domain"`
	SlowGroup  string `json:"slow_group"`
}

const (
	RuleAny = "any"
	RuleAll = "all"
)

// ValidRule : la valeur d'une règle ET / OU.
func ValidRule(r string) bool { return r == RuleAny || r == RuleAll }

// GroupIncident : une panne ou une lenteur d'un groupe entier (voir GroupAlerts). Il y en a au plus un d'ouvert par groupe.
type GroupIncident struct {
	ID           ID         `json:"id"`
	GroupID      ID         `json:"group_id"`
	GroupName    string     `json:"group_name"`
	Kind         string     `json:"kind"` // "down" ou "slow"
	StartedAt    time.Time  `json:"started_at"`
	ResolvedAt   *time.Time `json:"resolved_at"`
	Detail       string     `json:"detail"`                  // les domaines touchés
	ClosedReason string     `json:"closed_reason,omitempty"` // voir Incident.ClosedReason
	// SlowURLs : pour une lenteur ouverte, les URL lentes à la dernière évaluation et la classe de la mesure qui le montre.
	SlowURLs map[ID]ScopeClass `json:"-"`
}

// GroupRef : un groupe désigné par son identifiant et son nom.
type GroupRef struct {
	ID        ID     `json:"id"`
	Name      string `json:"name"`
	Granted   bool   `json:"-"`                   // comme pour DomainRef
	Suspended bool   `json:"suspended,omitempty"` // comme pour DomainRef
}

// CountBucket : une tranche réduite à ses comptes. C'est tout ce qu'il faut aux barres d'historique, et la réponse est
// bien plus légère que celle des tranches complètes.
type CountBucket struct {
	T          time.Time `json:"t"`
	Checks     int       `json:"checks"`
	Successes  int       `json:"successes"`
	Violations int       `json:"violations"`
	// Maintenance, MaintenanceUnknown : voir Bucket.
	Maintenance        int  `json:"maintenance,omitempty"`
	MaintenanceUnknown bool `json:"maintenance_unknown,omitempty"`
	// Planned : les checks faits pendant une maintenance planifiée (comptés ici et pas dans Maintenance), PlannedFail ceux
	// qui ont échoué.
	Planned     int `json:"planned,omitempty"`
	PlannedFail int `json:"planned_fail,omitempty"`
}

// CountSeries : série de tranches réduites à leurs comptes.
type CountSeries struct {
	ID          ID            `json:"id"`
	StepSeconds int           `json:"step_seconds"`
	Buckets     []CountBucket `json:"buckets"`
	// Planned : les plages de maintenance planifiée de la période (séries d'une URL seulement).
	Planned []PlannedInterval `json:"planned,omitempty"`
}

// Counts réduit la série à ses comptes.
func (s Series) Counts() CountSeries {
	out := CountSeries{ID: s.ID, StepSeconds: s.StepSeconds, Buckets: make([]CountBucket, len(s.Buckets))}
	for i, b := range s.Buckets {
		out.Buckets[i] = CountBucket{T: b.T, Checks: b.Checks, Successes: b.Successes, Violations: b.Violations,
			Maintenance: b.Maintenance, MaintenanceUnknown: b.MaintenanceUnknown,
			Planned: b.Planned, PlannedFail: b.PlannedFail}
	}
	out.Planned = s.Planned
	return out
}

// Series : série temporelle d'un monitor ou d'un domaine.
type Series struct {
	ID          ID       `json:"id"` // monitor_id ou domain_id selon l'endpoint
	StepSeconds int      `json:"step_seconds"`
	Buckets     []Bucket `json:"buckets"`
	// Planned : les plages de maintenance planifiée de la période (séries d'une URL seulement).
	Planned []PlannedInterval `json:"planned,omitempty"`
	// Séries d'une URL seulement. MeasureScope : le périmètre des durées de la dernière tranche mesurée (path, final ou
	// first_response), absent s'il n'a pas été enregistré. ScopeChanges : les changements de périmètre pendant la période.
	MeasureScope string        `json:"measure_scope,omitempty"`
	ScopeChanges []ScopeChange `json:"scope_changes,omitempty"`
}

// CodeCount : le nombre de requêtes qui ont reçu ce code HTTP (0 : aucune réponse).
type CodeCount struct {
	Code  int `json:"code"`
	Count int `json:"count"`
}

// ErrorGroup : erreurs identiques regroupées.
type ErrorGroup struct {
	Error      string    `json:"error"`
	StatusCode int       `json:"status_code"`
	Count      int       `json:"count"`
	First      time.Time `json:"first"`
	Last       time.Time `json:"last"`
}

// AlertSettings : réglages d'alerte d'un monitor (par URL).
type AlertSettings struct {
	AlertEnabled     bool     `json:"alert_enabled"`
	AlertSlow        bool     `json:"alert_slow"`
	FailureThreshold int      `json:"failure_threshold"`
	MaxDNSMs         *float64 `json:"max_dns_ms"`
	MaxConnectMs     *float64 `json:"max_connect_ms"`
	MaxTLSMs         *float64 `json:"max_tls_ms"`
	MaxTTFBMs        *float64 `json:"max_ttfb_ms"`
	MaxDownloadMs    *float64 `json:"max_download_ms"`
	MaxTotalMs       *float64 `json:"max_total_ms"`
}

type Overview struct {
	Domains       int      `json:"domains"`
	Monitors      int      `json:"monitors"`
	Status        string   `json:"status"` // pire état global
	Counts        Counts   `json:"counts"`
	OpenIncidents int      `json:"open_incidents"`
	Uptime24h     *float64 `json:"uptime_24h"`
	// Checker : l'état du service qui fait les mesures. Vide quand tout va bien, « stopped » quand il ne donne plus de
	// battement depuis 3 minutes (les chiffres affichés ne sont plus à jour), « network » quand son réseau est interrompu.
	Checker string `json:"checker"`
}

// SiteInfo : ce que la page d'accueil publique a besoin de savoir (lisible sans clé : aucun détail privé).
type SiteInfo struct {
	Presentation bool  `json:"presentation"` // true : « / » affiche la présentation (mode public)
	Private      bool  `json:"private"`      // true : connexion obligatoire, chacun ne voit que son périmètre (mode privé)
	Accounts     bool  `json:"accounts"`     // les comptes sont activés (PASSWORD_PEPPER) : la connexion existe
	Signup       bool  `json:"signup"`       // n'importe qui peut créer un compte par son adresse mail
	Google       bool  `json:"google"`       // la connexion par Google est disponible
	Microsoft    bool  `json:"microsoft"`    // la connexion par Microsoft est disponible
	Domains      int   `json:"domains"`
	Monitors     int   `json:"monitors"`
	Checks       int64 `json:"checks"` // mesures enregistrées (estimation)
	Alerts       bool  `json:"alerts"` // l'abonnement aux alertes par mail est disponible (envoi configuré)
	// Certificat : jours restants sous lesquels il passe en orange, puis en rouge (Paramètres > Notifications > Alertes).
	CertWarnDays int `json:"cert_warn_days"`
	CertCritDays int `json:"cert_crit_days"`
	// Language : la langue par défaut du site (Paramètres > Site), pour les adresses sans langue et les mails.
	Language string `json:"language"`
	// ProxyDisplay : ce que montrent les mesures faites par le proxy (detailed, proxy ou none). Seul le mode est public.
	ProxyDisplay string `json:"proxy_display"`
	// Views : les affichages de la liste que le site propose (Paramètres > Site > Affichages), DefaultView celui d'un
	// visiteur qui n'a rien choisi. Chacun masque ensuite ceux qu'il ne veut pas voir, dans son navigateur.
	Views       []string `json:"views"`
	DefaultView string   `json:"default_view"`
	// Dependencies : la carte propose la couche des dépendances entre groupes (Paramètres > Site public > Affichages).
	Dependencies bool `json:"dependencies"`
}

// AllViews : les affichages de la liste des domaines (et des groupes), dans l'ordre des boutons.
var AllViews = []string{"liste", "grille", "ruche", "favicons", "carte"}

// AdminStats : le tableau de bord de l'espace d'administration.
type AdminStats struct {
	Presentation  bool             `json:"presentation"`
	Domains       int              `json:"domains"`
	Monitors      MonitorTotals    `json:"monitors"`
	Checks        CheckTotals      `json:"checks"`
	Incidents     IncidentTotals   `json:"incidents"`
	Subscribers   SubscriberTotals `json:"subscribers"`
	DatabaseBytes int64            `json:"database_bytes"`
	LastCheckAt   *time.Time       `json:"last_check_at"` // dernière mesure des dernières 24 h ; nil : aucune
	// Fréquence la plus rapide parmi les URL actives (secondes) : sert à juger si la dernière requête est trop ancienne.
	FastestInterval *int `json:"fastest_interval_seconds"`
}

type MonitorTotals struct {
	Total  int `json:"total"`
	Active int `json:"active"`
	Paused int `json:"paused"`
}

type CheckTotals struct {
	Total   int64 `json:"total"` // estimation (statistiques de PostgreSQL)
	Last24h int64 `json:"last_24h"`
}

type IncidentTotals struct {
	Open     int `json:"open"`
	OpenDown int `json:"open_down"`
	OpenSlow int `json:"open_slow"`
	Last24h  int `json:"last_24h"` // ouverts pendant les dernières 24 h
}

type SubscriberTotals struct {
	Total     int `json:"total"`
	Confirmed int `json:"confirmed"`
	Pending   int `json:"pending"`
}

// Redirections qu'un contrôle peut suivre : la limite d'origine, et le plafond qu'aucun réglage ne dépasse.
const (
	DefaultMaxRedirects = 9
	TopMaxRedirects     = 10
)

// MonitorDefaults : valeurs proposées à l'ajout d'une URL (Paramètres > Valeurs par défaut). Un champ absent de la
// requête d'ajout prend la valeur d'ici ; une URL déjà créée n'est jamais modifiée. MaxRedirects est à part : c'est la limite de tous
// les contrôles, quelle que soit la date de création de l'URL.
type MonitorDefaults struct {
	IntervalSeconds  int      `json:"interval_seconds"`
	TimeoutSeconds   int      `json:"timeout_seconds"`
	FollowRedirects  bool     `json:"follow_redirects"`
	MeasureScope     string   `json:"measure_scope"` // voir Monitor.MeasureScope
	MaxRedirects     int      `json:"max_redirects"`
	BrowserHeaders   bool     `json:"browser_headers"`
	AlertEnabled     bool     `json:"alert_enabled"`
	AlertSlow        bool     `json:"alert_slow"`
	FailureThreshold int      `json:"failure_threshold"`
	MaxDNSMs         *float64 `json:"max_dns_ms"`
	MaxConnectMs     *float64 `json:"max_connect_ms"`
	MaxTLSMs         *float64 `json:"max_tls_ms"`
	MaxTTFBMs        *float64 `json:"max_ttfb_ms"`
	MaxDownloadMs    *float64 `json:"max_download_ms"`
	MaxTotalMs       *float64 `json:"max_total_ms"`
}

// Channel : une destination des alertes (webhook, Slack, Discord, Teams, Telegram, ntfy). L'adresse et les jetons ne
// sortent jamais de la base : Hint ne dit que le nom du serveur.
type Channel struct {
	ID            ID          `json:"id"`
	Name          string      `json:"name"`
	Kind          string      `json:"kind"`
	Enabled       bool        `json:"enabled"`
	AllDomains    bool        `json:"all_domains"`
	Domains       []DomainRef `json:"domains"`                  // les domaines suivis quand AllDomains est faux
	HiddenDomains int         `json:"hidden_domains,omitempty"` // ceux que l'administration ne voit pas
	Groups        []GroupRef  `json:"groups"`                   // les groupes suivis quand AllDomains est faux
	Hint          string      `json:"hint"`
	LastAttemptAt *time.Time  `json:"last_attempt_at"`
	LastSentAt    *time.Time  `json:"last_sent_at"`
	LastError     string      `json:"last_error"` // vide : le dernier envoi a réussi
	CreatedAt     time.Time   `json:"created_at"`
}

// Baseline : le temps habituel d'une URL, calculé sur ses requêtes réussies des 7 derniers jours.
type Baseline struct {
	Samples    int       `json:"samples"`
	P50Ms      float64   `json:"p50_ms"`
	P95Ms      float64   `json:"p95_ms"`
	FirstAt    time.Time `json:"first_at"`
	ComputedAt time.Time `json:"computed_at"`
	Ready      bool      `json:"ready"`                   // assez de mesures et 24 h écoulées : la référence sert à alerter
	SlowAfter  float64   `json:"slow_after_ms,omitempty"` // au-delà, une requête est lente (selon les réglages d'alerte)
}

// AlertGlobals : réglages d'alerte communs à toutes les URL (Paramètres > Notifications > Alertes).
type AlertGlobals struct {
	CertAlerts      bool    `json:"cert_alerts"`       // alerter quand un certificat approche de sa fin
	CertWarnDays    int     `json:"cert_warn_days"`    // orange : jours restants
	CertCritDays    int     `json:"cert_crit_days"`    // rouge : jours restants
	BaselineFactor  float64 `json:"baseline_factor"`   // sensibilité : multiple de l'écart habituel toléré
	BaselineFloorMs float64 `json:"baseline_floor_ms"` // dépassement minimal, en ms, pour parler de lenteur

	DomainAlerts   bool `json:"domain_alerts"`    // alerter quand un nom de domaine approche de sa fin
	DomainWarnDays int  `json:"domain_warn_days"` // orange : jours restants
	DomainCritDays int  `json:"domain_crit_days"` // rouge : jours restants

	NetworkGuard   bool   `json:"network_guard"`   // ne pas compter les pannes quand c'est le réseau du checker qui est tombé
	NetworkTargets string `json:"network_targets"` // adresses hôte:port séparées par des virgules qui disent « le réseau marche » (vide : celles d'origine)
	SystemEmail    string `json:"system_email"`    // adresses (séparées par des virgules) prévenues quand le checker s'arrête
}

// Retention : combien de temps chaque niveau de précision est gardé (Paramètres > Données > Base de données).
// Les mesures brutes (une ligne par requête) alimentent des cumuls d'une heure, puis d'un jour, qui gardent le nombre de
// requêtes, les moyennes par phase, le minimum, le maximum et le p95 de chaque tranche.
type Retention struct {
	RawDays    int `json:"raw_days"`    // mesures brutes, en jours (2 au minimum)
	HourlyDays int `json:"hourly_days"` // cumuls d'une heure, en jours depuis maintenant (0 : pas gardés)
	DailyDays  int `json:"daily_days"`  // cumuls d'un jour, en jours depuis maintenant (0 : sans limite)
}

// DefaultRetention : 40 jours bruts (de quoi relever le mois précédent), des heures jusqu'à 6 mois, des jours ensuite.
func DefaultRetention() Retention { return Retention{RawDays: 40, HourlyDays: 183, DailyDays: 0} }

// DefaultAlertGlobals : les valeurs tant que rien n'est enregistré.
func DefaultAlertGlobals() AlertGlobals {
	return AlertGlobals{CertAlerts: true, CertWarnDays: 30, CertCritDays: 7, BaselineFactor: 3, BaselineFloorMs: 300,
		DomainAlerts: true, DomainWarnDays: 30, DomainCritDays: 7, NetworkGuard: true}
}

// SlowAfter : au-delà de ce temps (ms), une requête est lente par rapport à d'habitude : la médiane plus l'écart
// habituel (p95 - médiane) multiplié par la sensibilité, avec un plancher pour ne pas s'alarmer d'un écart de quelques ms.
func (g AlertGlobals) SlowAfter(b Baseline) float64 {
	return b.P50Ms + max(g.BaselineFloorMs, g.BaselineFactor*(b.P95Ms-b.P50Ms))
}

// User : un compte. L'empreinte du mot de passe ne sort jamais de la base.
type User struct {
	ID          ID          `json:"id"`
	Email       string      `json:"email"`
	DisplayName string      `json:"display_name"` // pseudo choisi ; vide : l'initiale de l'adresse
	Pending     bool        `json:"pending"`      // invité, n'a pas encore choisi son mot de passe
	Admin       bool        `json:"admin"`        // membre du groupe administrateur
	Groups      []UserGroup `json:"groups"`       // ses groupes d'utilisateurs
	LastLoginAt *time.Time  `json:"last_login_at,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	HiddenViews []string    `json:"hidden_views,omitempty"` // affichages masqués (seulement dans /api/auth/me)
}

// UserGroup : un groupe d'utilisateurs. Le groupe administrateur (Admin) voit et gère tout.
type UserGroup struct {
	ID          ID            `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Admin       bool          `json:"is_admin"`
	Members     int           `json:"members"`
	Access      []GroupAccess `json:"access"` // les groupes de domaines qu'il voit (inutile pour le groupe administrateur)
	CreatedAt   time.Time     `json:"created_at"`
}

// GroupAccess : l'accès d'un groupe d'utilisateurs à un groupe de domaines. Level : read (lecture) ou manage (gérer les URL).
type GroupAccess struct {
	GroupID ID     `json:"group_id"`
	Level   string `json:"level"`
}
