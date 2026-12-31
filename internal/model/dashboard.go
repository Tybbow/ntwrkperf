package model

import "time"

// Dashboard : la synthèse du tableau de bord de l'administration (GET /api/admin/dashboard). Tout est calculé côté serveur,
// avec les règles qui servent ailleurs (état d'une URL, état d'un groupe, santé de la plateforme). Chaque section est
// indépendante : une section qui n'a pas pu être lue est absente et nommée dans Unavailable, les autres restent valables.
// Rien de secret n'y figure : ni identifiant d'envoi, ni mot de maintenance, ni contenu d'une réponse.
type Dashboard struct {
	At          time.Time        `json:"at"`          // l'instant du calcul (UTC), pour ne jamais remplacer une réponse récente par une plus ancienne
	Unavailable []string         `json:"unavailable"` // sections demandées et non lues
	Site        *DashSite        `json:"site,omitempty"`
	Collection  *DashCollection  `json:"collection,omitempty"`
	URLs        *DashURLs        `json:"urls,omitempty"`
	Groups      *DashGroups      `json:"groups,omitempty"`
	Incidents   *DashIncidents   `json:"incidents,omitempty"`
	Maintenance *DashMaintenance `json:"maintenance,omitempty"`
	Activity    *DashActivity    `json:"activity,omitempty"`
	Ops         *DashOps         `json:"ops,omitempty"`
}

// DashSections : les sections, dans l'ordre de calcul. Le paramètre « only » en choisit quelques-unes (nouvelle tentative d'une
// section en échec) ; sans lui, toutes sont calculées.
var DashSections = []string{"site", "collection", "urls", "groups", "incidents", "maintenance", "activity", "ops"}

type DashSite struct {
	Presentation bool `json:"presentation"` // true : « / » est la page de présentation (site public) ; false : liste des domaines (site interne)
	Private      bool `json:"private"`      // connexion obligatoire (le mode privé l'emporte)
}

// Collection : la collecte des mesures est-elle en train de décrire le présent ?
const (
	CollectionOK       = "ok"       // le service de collecte tourne et les mesures arrivent
	CollectionDegraded = "degraded" // il tourne mais son réseau est interrompu ou la collecte perd des créneaux
	CollectionLate     = "late"     // il tourne, mais la dernière mesure est trop ancienne pour la fréquence des URL
	CollectionStale    = "stale"    // son dernier signal est en retard, sans qu'on puisse conclure à un arrêt
	CollectionStopped  = "stopped"  // aucun signal depuis plus de trois minutes
	CollectionUnknown  = "unknown"  // la base est illisible ou le service n'a jamais démarré
	CollectionWaiting  = "waiting"  // le service vient de démarrer : aucune mesure encore
	CollectionIdle     = "idle"     // aucune URL active : rien à mesurer
)

type DashCollection struct {
	State       string          `json:"state"`
	Fresh       bool            `json:"fresh"` // les chiffres décrivent le présent : faux, ils sont « anciens » et ne doivent pas rassurer
	Reason      string          `json:"reason,omitempty"`
	Hint        string          `json:"hint,omitempty"`
	Params      map[string]any  `json:"params,omitempty"`
	BeatAt      *time.Time      `json:"beat_at"`       // dernier signal du service de collecte
	LastCheckAt *time.Time      `json:"last_check_at"` // dernière mesure enregistrée (dans les dernières 24 h)
	Checks24h   int64           `json:"checks_24h"`
	Coverage    *float64        `json:"coverage"` // couverture de la collecte (créneaux enregistrés / terminés), si le service la publie
	Overall     string          `json:"overall"`  // le pire état des composants de la plateforme
	Components  []DashComponent `json:"components"`
}

type DashComponent struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

type DashURLs struct {
	Total       int    `json:"total"`
	Active      int    `json:"active"`
	Paused      int    `json:"paused"`
	Domains     int    `json:"domains"`
	ByStatus    Counts `json:"by_status"`   // une URL dans un seul état (voir Counts), même somme que Total
	Maintenance int    `json:"maintenance"` // dont en maintenance détectée (un attribut des URL en ligne, pas un état de plus)
}

type DashGroups struct {
	Evaluated    int         `json:"evaluated"` // groupes évalués (sans « Sans groupe »)
	Roots        int         `json:"roots"`
	Subgroups    int         `json:"subgroups"`
	RootsHit     int         `json:"roots_affected"`
	SubgroupsHit int         `json:"subgroups_affected"`
	Down         int         `json:"down"`
	Slow         int         `json:"slow"`
	Items        []DashGroup `json:"items"` // les groupes affectés, les plus graves d'abord (50 au plus)
	// Linked : « dépendance affectée » : des groupes qui ne sont pas en échec ni lents eux-mêmes, mais dont une dépendance déclarée
	// l'est (couche des dépendances active seulement). Un lien déclaré oriente l'investigation, il ne prouve pas la cause : ces
	// groupes ne comptent pas parmi les groupes affectés.
	Linked      []DashLinked `json:"linked"`
	LinkedTotal int          `json:"linked_total"`
}

// DashLinked : un groupe dont une dépendance est touchée. Via : les noms des groupes du chemin de dépendance, du groupe au groupe
// touché.
type DashLinked struct {
	ID           ID       `json:"id"`
	Name         string   `json:"name"`
	GroupPath    []string `json:"group_path"` // le groupe, de la racine au groupe
	TargetID     ID       `json:"target_id"`  // le groupe touché
	TargetName   string   `json:"target_name"`
	TargetStatus string   `json:"target_status"`
	Via          []string `json:"via"`
	Direct       bool     `json:"direct"`
	Required     bool     `json:"required"`
	Label        string   `json:"label,omitempty"` // le libellé du premier lien déclaré
}

type DashGroup struct {
	ID           ID          `json:"id"`
	Name         string      `json:"name"`
	Path         []string    `json:"path"` // de la racine au groupe
	Root         bool        `json:"root"`
	Status       string      `json:"status"` // down ou degraded
	Alerts       GroupAlerts `json:"alerts"` // les règles ET / OU appliquées
	Members      int         `json:"members"`
	Counted      int         `json:"counted"`
	DownCount    int         `json:"down_count"`
	SlowCount    int         `json:"slow_count"` // membres lents ou pires (une panne compte aussi comme une lenteur)
	OpenIncident string      `json:"open_incident"`
	URLIncidents int         `json:"url_incidents"` // incidents d'URL ouverts dans ses domaines (à part de l'incident du groupe)
}

type DashIncidents struct {
	OpenURLDown    int `json:"open_url_down"`
	OpenURLSlow    int `json:"open_url_slow"`
	OpenGroupDown  int `json:"open_group_down"`
	OpenGroupSlow  int `json:"open_group_slow"`
	Opened24hURL   int `json:"opened_24h_url"` // ouverts pendant les dernières 24 h, résolus ou non
	Opened24hGroup int `json:"opened_24h_group"`
	// Items : les incidents ouverts, les plus graves d'abord, puis les plus anciens (50 au plus). Le total est la somme des
	// quatre compteurs d'incidents ouverts ci-dessus.
	Items []DashIncident `json:"items"`
	// HiddenOpen : les incidents d'URL ouverts dans des espaces privés : comptés ci-dessus, jamais détaillés.
	HiddenOpen int `json:"hidden_open,omitempty"`
	// Watch : des signaux à surveiller, jamais comptés avec les incidents : une URL en échec dont l'incident n'est pas encore
	// ouvert (échecs consécutifs sous le seuil) ou dont les alertes sont coupées.
	Watch      []DashWatch `json:"watch"`
	WatchTotal int         `json:"watch_total"`
	// WatchHidden : parmi WatchTotal, ceux des espaces privés.
	WatchHidden int            `json:"watch_hidden,omitempty"`
	Recent      []DashRecovery `json:"recent"` // les derniers rétablissements
}

type DashIncident struct {
	Kind      string    `json:"kind"`      // url ou group
	ID        ID        `json:"id"`        // l'incident
	TargetID  ID        `json:"target_id"` // l'URL ou le groupe
	Name      string    `json:"name"`
	Domain    string    `json:"domain,omitempty"` // URL : son domaine
	DomainID  ID        `json:"domain_id,omitempty"`
	Path      []string  `json:"path,omitempty"` // groupe : de la racine au groupe
	State     string    `json:"state"`          // down ou slow
	StartedAt time.Time `json:"started_at"`     // ouverture de l'incident (pas le premier échec observé)
	// Dernier constat : pour une URL, le code HTTP et l'erreur de sa dernière mesure, où elle s'est arrêtée (comme CheckDetail), les
	// phases au-delà de leur seuil ; pour un groupe, les membres touchés sur les membres comptés.
	StatusCode   int        `json:"status_code,omitempty"`
	Error        string     `json:"error,omitempty"`
	FailedPhase  string     `json:"failed_phase,omitempty"`
	FailedStep   int        `json:"failed_step,omitempty"`
	Violations   []string   `json:"violations,omitempty"`
	ViaProxy     bool       `json:"via_proxy,omitempty"` // le seuil de la connexion porte alors aussi sur la réponse du proxy
	LastCheckAt  *time.Time `json:"last_check_at,omitempty"`
	Counted      int        `json:"counted,omitempty"`
	Hit          int        `json:"hit,omitempty"`
	URLIncidents int        `json:"url_incidents,omitempty"` // groupe : incidents d'URL ouverts dans ses domaines
}

type DashWatch struct {
	MonitorID   ID         `json:"monitor_id"`
	Name        string     `json:"name"`
	Domain      string     `json:"domain"`
	Reason      string     `json:"reason"` // pending : échecs sous le seuil ; alerts_off : alertes coupées
	Streak      int        `json:"streak"`
	Required    int        `json:"required"`
	Since       *time.Time `json:"since"` // premier échec observé de la série
	StatusCode  int        `json:"status_code,omitempty"`
	Error       string     `json:"error,omitempty"`
	FailedPhase string     `json:"failed_phase,omitempty"`
	FailedStep  int        `json:"failed_step,omitempty"`
}

type DashRecovery struct {
	Kind       string    `json:"kind"`
	TargetID   ID        `json:"target_id"`
	Name       string    `json:"name"`
	Domain     string    `json:"domain,omitempty"`
	Path       []string  `json:"path,omitempty"`
	State      string    `json:"state"`
	StartedAt  time.Time `json:"started_at"`
	ResolvedAt time.Time `json:"resolved_at"`
	DomainID   ID        `json:"-"` // le domaine de l'URL (0 : un groupe)
}

type DashMaintenance struct {
	Total    int                  `json:"total"`            // URL en maintenance, planifiée ou détectée : chacune une fois
	Planned  int                  `json:"planned"`          // dont pendant une plage planifiée
	Detected int                  `json:"detected"`         // dont la dernière mesure a détecté la page de maintenance
	Items    []DashMaintenanceURL `json:"items"`            // 30 au plus
	Hidden   int                  `json:"hidden,omitempty"` // dont dans des espaces privés : comptées, jamais détaillées
}

type DashMaintenanceURL struct {
	MonitorID   ID          `json:"monitor_id"`
	Name        string      `json:"name"`
	Domain      string      `json:"domain"`
	LastSeenAt  time.Time   `json:"last_seen_at"` // dernière mesure : celle qui a détecté la maintenance
	Since       *time.Time  `json:"since"`        // première mesure de la série en cours ; nil : la série dépasse la fenêtre de 24 h
	SinceBefore bool        `json:"since_before_window"`
	Detected    bool        `json:"detected"`
	Planned     *PlannedNow `json:"planned,omitempty"`
}

type DashActivity struct {
	From  time.Time  `json:"from"` // début de la première heure
	Hours []DashHour `json:"hours"`
}

// DashHour : une heure pleine (UTC, alignée sur l'heure) ; la dernière est partielle. Checks : mesures reçues pendant l'heure ;
// sans aucune, l'heure est inconnue (Known faux) et ses compteurs ne valent pas zéro.
type DashHour struct {
	At     time.Time `json:"at"`
	Known  bool      `json:"known"`
	Checks int64     `json:"checks"`
	URL    int       `json:"url"`   // incidents d'URL ouverts pendant l'heure (résolus ou non)
	Group  int       `json:"group"` // incidents de groupe ouverts pendant l'heure
}

type DashOps struct {
	Checks24h      int64            `json:"checks_24h"`
	ChecksTotal    int64            `json:"checks_total"` // estimation
	DatabaseBytes  int64            `json:"database_bytes"`
	Subscribers    SubscriberTotals `json:"subscribers"`
	MailConfigured bool             `json:"mail_configured"`
	Channels       DashChannels     `json:"channels"`
	Notifications  string           `json:"notifications"` // état du composant « envois » de la santé de la plateforme (normal, dégradé, inconnu…)
}

type DashChannels struct {
	Total   int `json:"total"`
	Enabled int `json:"enabled"`
	Failing int `json:"failing"` // actifs dont le dernier envoi a échoué
}
