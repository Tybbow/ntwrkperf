import type { TlsSum } from './tlsTone'
// Types des réponses de l'API Go (voir internal/model).
export type Status = 'up' | 'degraded' | 'down' | 'nodata' | 'paused' | 'maintenance'

export type PhaseKey = 'dns' | 'connect' | 'proxy' | 'tls' | 'ttfb' | 'download'
/** L'état d'une phase (voir internal/model/phases.go). « measured » n'est jamais envoyé : une phase sans état a été mesurée. */
export type PhaseState = 'measured' | 'skipped' | 'interrupted' | 'failed' | 'unavailable'
/** Le périmètre des durées : tout le parcours, sa dernière requête, ou la première réponse (redirections non suivies). */
export type MeasureScope = 'path' | 'final' | 'first_response'
/** Un changement de périmètre ; at : la première mesure avec le nouveau. */
export interface ScopeChange { at: string; from: MeasureScope; to: MeasureScope }

export interface Check {
  id: string
  monitor_id: string
  checked_at: string
  success: boolean
  status_code: number
  error?: string
  dns_ms: number
  connect_ms: number
  proxy_ms?: number // réponse du proxy au CONNECT (voir PROXY_PHASE)
  via_proxy?: boolean
  tls_ms: number
  ttfb_ms: number
  download_ms: number
  total_ms: number
  size_bytes: number
  tls_expiry?: string
  ip?: string
  dns_server?: string
  maintenance?: boolean // la réponse contient le mot de maintenance de l'URL : ni incident ni alerte
  trace?: boolean // la page reçue est gardée : GET /api/monitors/<id>/checks/<id>/trace
  planned_id?: string // mesure faite pendant une maintenance planifiée : ni incident ni alerte
  // Redirections et état des phases : absents d'une mesure antérieure à leur enregistrement, ils sont alors inconnus.
  measure_scope?: MeasureScope // ce que couvrent total_ms et les phases
  redirects?: number // redirections suivies
  redirect_ms?: number // du départ au début de la dernière requête ; absent sans redirection
  redirect_ignored?: boolean // la réponse demandait une redirection que l'URL ne suit pas
  path_ms?: number // parcours complet et dernière requête, quel que soit le périmètre ; seulement après une redirection
  final_ms?: number
  phase_states?: Partial<Record<PhaseKey, PhaseState>> // les phases qui n'ont pas été mesurées normalement
  failed_phase?: string // où la requête s'est arrêtée : une phase, setup, send ou redirect
  failed_step?: number // et à quelle étape du parcours (1 : la première requête)
}

/** Une page gardée (voir Check.trace). Le corps est en base64 : il peut ne pas être de l'UTF-8. */
export interface TraceView {
  proto: string
  status_code: number
  content_type: string
  headers: { name: string; value: string }[]
  truncated: boolean
  size_bytes: number
  body: string
}

/** GET /<admin>/_api/settings/traces */
export interface TraceSettings { keep_hours: number; default_hours: number; max_hours: number; bytes: number; count: number }

/** Réponse de « Tester sans enregistrer » : la mesure, ce que la réponse contenait et chaque étape du parcours (administration seulement). */
export interface ProbeResult extends Check {
  response: { proto: string; title: string; headers: { name: string; value: string }[] }
  steps: ProbeStep[]
}

/** Une étape du parcours, telle qu'elle a été mesurée (voir internal/probe/step.go). */
export interface ProbeStep {
  step: number // 1 : la première requête
  method: string
  url: string
  status_code: number // 0 : aucune réponse
  location?: string
  proto?: string
  ip?: string // l'adresse jointe : celle du proxy s'il y en a un
  dns_server?: string
  via_proxy?: boolean
  dns_ms: number
  connect_ms: number
  proxy_ms?: number
  tls_ms: number
  ttfb_ms: number
  download_ms: number
  total_ms: number
  residual_ms: number // total_ms moins la somme des phases ; négatif : un temps compté deux fois
  send_ms?: number // envoi de la requête, compris dans residual_ms
  proxy_tls_ms?: number // négociation TLS avec le proxy, comprise dans proxy_ms
  proxy_connect_ms?: number // réponse à la demande CONNECT, comprise dans proxy_ms
  phase_states?: Partial<Record<PhaseKey, PhaseState>>
  skip_reasons?: Partial<Record<PhaseKey, SkipReason>>
  failed_phase?: string
  error?: string
  informational?: number[] // codes des réponses intermédiaires (1xx)
  tls_version?: string
  cert?: TlsCert // le certificat du site
  headers?: { name: string; value: string }[]
}
export type SkipReason = 'address' | 'forced_ip' | 'proxy_resolves' | 'plain_http' | 'reused' | 'not_reached'

export interface Monitor {
  suspended?: boolean // l'espace de l'URL est suspendu par l'administration
  id: string
  domain_id: string
  domain: string
  name: string
  url: string
  method: string
  space_id?: string // l'espace du domaine, dans la liste de l'administration (absent : URL du site)
  headers?: Record<string, string> // privé : seulement dans l'administration
  interval_seconds: number
  timeout_seconds: number
  expected_status: string // codes acceptés : '' (2xx ou 3xx), '503', '200,204', '2xx', '200-299'
  expected_body: string
  max_body_bytes: number
  follow_redirects: boolean
  measure_scope: 'path' | 'final' // ce que couvrent les durées quand l'URL suit les redirections
  scope_origin?: MeasureScope // le périmètre d'avant son premier changement ; absent : jamais changé
  enabled: boolean
  // Requête et vérifications : visibles seulement dans l'administration (le site public ne les reçoit pas).
  body?: string
  body_type?: '' | 'json' | 'form' | 'text'
  browser_headers?: boolean
  target_ip?: string
  ip_version?: '' | '4' | '6'
  insecure_tls?: boolean
  credential_id?: string | null
  body_not_contains?: string
  body_regex?: string
  json_checks?: string
  expected_headers?: string
  trace_all?: boolean // garder la page de chaque requête, pas seulement celle des échecs (mode interne)
  is_home: boolean // page d'accueil du domaine : sa disponibilité est celle du site (une seule par domaine)
  icon_url: string // icône du domaine : adresse de l'image ('' = aucune) ; en entrée, vide = recherche automatique
  icon_manual: boolean // saisie à la main : jamais remplacée par la recherche automatique
  icon_v: number // 0 = pas d'image ; sinon change avec l'image
  tls?: TlsSum // synthèse de ses certificats (absente : aucune destination https connue)
  alert_enabled: boolean // alerter les pannes
  alert_slow: boolean // alerter aussi les lenteurs (seuils réglés, sinon temps habituel de l'URL)
  maintenance_word?: string // si la réponse contient ce mot : maintenance (ni incident ni alerte) ; privé
  failure_threshold: number
  max_dns_ms: number | null
  max_connect_ms: number | null
  max_tls_ms: number | null
  max_ttfb_ms: number | null
  max_download_ms: number | null
  max_total_ms: number | null
  baseline?: Baseline // temps habituel (détail d'une URL qui alerte sur les lenteurs)
  created_at: string
  updated_at: string
  last_check: Check | null
  status: Status
  planned?: PlannedNow // maintenance planifiée en cours (ni nom ni commentaire : ils sont internes)
  awaiting?: boolean // une plage vient de finir : aucune mesure depuis
  violations: string[]
  status_since: string | null
  fail_streak: number // échecs consécutifs (au plus 20) ; l'incident de panne s'ouvre au seuil failure_threshold
  uptime_24h: number | null
  p95_total_24h: number | null
}

export interface Counts { up: number; degraded: number; down: number; nodata: number; paused: number; maintenance: number }
/** Maintenance planifiée : « suspend » n'envoie aucune requête, « observe » mesure sans alerter. */
export type MaintenanceMode = 'observe' | 'suspend'
export interface PlannedNow { mode: MaintenanceMode; ends_at: string }
export interface PlannedInterval { from: string; to: string; mode: MaintenanceMode }

// Un groupe de domaines, avec les identifiants des domaines qu'il réunit.
/** Règle ET / OU : « any » (un seul suffit : OU) ou « all » (tous ensemble : ET). */
export type GroupRule = 'any' | 'all'

/** Quand un groupe est en panne ou lent, et ce qui déclenche son alerte. */
export interface GroupAlerts {
  down: boolean
  slow: boolean
  down_domain: GroupRule
  down_group: GroupRule
  slow_domain: GroupRule
  slow_group: GroupRule
}

// domain_ids : ses domaines à lui ; all_domain_ids : avec ceux de ses sous-groupes. parent_id : null au premier niveau.
export interface Group { id: string; name: string; created_at: string; parent_id: string | null; domain_ids: string[]; all_domain_ids: string[]; alerts: GroupAlerts; hidden_domains?: number }

/** L'état d'un groupe tel que la liste le montre (GET /api/groups/overview). */
export interface GroupOverview {
  id: string
  ungrouped: boolean // l'entrée « Sans groupe » : ses domaines ne sont dans aucun groupe
  name: string
  parent_id: string | null
  domain_ids: string[] // avec ceux de ses sous-groupes
  domains: number
  monitors: number
  counts: Counts
  domains_down: number
  domains_degraded: number
  status: Status
  open_incident: '' | 'down' | 'slow'
  alerts: GroupAlerts
  why?: GroupWhy
}

/** Un membre d'un groupe : un de ses domaines, ou un sous-groupe (group). */
export interface MemberRef { id: string; group?: boolean }

/** Ce qui explique l'état d'un groupe, tiré du calcul de l'API et limité au périmètre du lecteur. members : ses domaines à lui
 *  et ses sous-groupes ; counted : ceux dont l'état est connu ; down, slow : ceux que la règle de domaine juge en échec ou
 *  lents (une panne compte aussi comme une lenteur), que la règle de groupe ait suffi ou non. */
export interface GroupWhy { members: number; counted: number; down: MemberRef[]; slow: MemberRef[] }

/** Une dépendance fonctionnelle : le groupe group_id dépend de depends_on (« A → B »). required : indispensable ou facultative. */
export interface GroupDependency { id: string; group_id: string; depends_on: string; label: string; required: boolean; created_at: string }

/** Un groupe touché (target) que group_id atteint par ses dépendances : path va de l'un à l'autre, tous deux compris. */
export interface DependencyImpact { group_id: string; target_id: string; target_status: Status; path: string[]; required: boolean }

/** GET /api/groups/dependencies : enabled faux quand la couche est coupée (rien d'autre n'est alors rendu). */
export interface DependencyView { enabled: boolean; edges: GroupDependency[]; impacts: DependencyImpact[] }

/** Une panne ou une lenteur d'un groupe entier. */
export interface GroupIncident {
  id: string
  group_id: string
  group_name: string
  kind: 'down' | 'slow'
  started_at: string
  resolved_at: string | null
  detail: string
  closed_reason?: ClosedReason
}

/** Pourquoi un incident est clos sans retour à la normale constaté : une lenteur suivie jusqu'au changement du périmètre de la mesure. */
export type ClosedReason = 'scope_changed' | 'suspended'

export interface DomainSummary {
  id: string
  space_id?: string // l'espace du domaine (absent : domaine du site)
  is_public?: boolean
  name: string
  created_at: string
  monitors: number
  status: Status
  counts: Counts
  open_incidents: number
  uptime_24h: number | null // disponibilité du site (page d'accueil)
  uptime_source: 'home' | 'urls' // « urls » : aucune page d'accueil définie, moyenne des URL
  uptime_urls_24h: number | null // moyenne des disponibilités de toutes les URL
  p95_total_24h: number | null
  tls_expiry: string | null
  domain_expiry: string | null // fin du nom de domaine (annuaire RDAP), null si inconnue
  icon_v: number // 0 = pas d'icône ; sinon change avec l'image (renouvelle le cache du navigateur)
  tls?: TlsSum // le cadenas : synthèse des certificats de ses URL (absente : aucune destination https connue)
}

export interface DomainDetail extends DomainSummary { urls: Monitor[] }

/** Un domaine sur la période choisie (GET /api/domains/stats?range=). Voir model.PeriodDomain côté API. */
export interface PeriodDomain {
  id: string
  checks: number // somme de ses URL : les parts à additionner pour un groupe
  successes: number
  uptime_pct: number | null // la page d'accueil, sinon la moyenne des URL
  uptime_source: 'home' | 'urls'
  uptime_urls_pct: number | null // moyenne des URL, chacune pour autant
  p95_total_ms: number | null // null aussi avec fields=counts, ou si des mesures brutes de la période sont purgées
}

export interface PeriodURL { id: string; checks: number; successes: number; uptime_pct: number | null; p95_total_ms: number | null }

export interface PeriodStats {
  since: string
  until: string
  uptime_pct: number | null // moyenne des domaines
  coverage: Coverage
  domains: PeriodDomain[]
}

/** Un domaine et le détail de ses URL sur la période (GET /api/domains/{id}/stats?range=). */
export interface DomainPeriodStats extends PeriodDomain { since: string; until: string; coverage: Coverage; urls: PeriodURL[] }

export interface Overview {
  domains: number
  monitors: number
  status: Status
  counts: Counts
  open_incidents: number
  uptime_24h: number | null
  checker: '' | 'stopped' | 'network' // état du service de mesure : vide quand tout va bien
}

export interface Bucket {
  t: string
  checks: number
  successes: number
  violations: number
  maintenance?: number // contrôles dont la réponse était une page de maintenance (comptés aussi dans successes)
  maintenance_unknown?: true // une partie de la tranche vient d'un cumul ancien qui ne les comptait pas
  planned?: number // contrôles faits pendant une maintenance planifiée (succès ou échec)
  planned_fail?: number // ceux d'entre eux qui ont échoué
  avg_dns_ms: number | null
  avg_connect_ms: number | null
  avg_proxy_ms?: number | null
  avg_tls_ms: number | null
  avg_ttfb_ms: number | null
  avg_download_ms: number | null
  avg_total_ms: number | null
  p95_total_ms: number | null
  trim_mean_total_ms: number | null
  min_total_ms: number | null
  max_total_ms: number | null
  avg_size_bytes: number | null
  excluded?: number // mesures réussies écartées des durées : le périmètre a changé dans la tranche
  maint?: MaintCurve // les temps des requêtes en maintenance détectée de la tranche, pour la courbe seule (voir curveBucket)
  gap?: true // trou entre deux mesures brutes : ajouté par la page d'une URL pour couper la courbe, jamais par l'API
  cut?: MeasureScope[] // de même, à un changement de périmètre : celui d'avant, puis chaque nouveau
}

export interface MaintCurve {
  n: number // nombre de requêtes chronométrées
  avg_dns_ms: number | null
  avg_connect_ms: number | null
  avg_proxy_ms?: number | null
  avg_tls_ms: number | null
  avg_ttfb_ms: number | null
  avg_download_ms: number | null
  avg_total_ms: number | null
  p95_total_ms: number | null
  trim_mean_total_ms: number | null
  min_total_ms: number | null
  max_total_ms: number | null
  avg_size_bytes: number | null
}

/** Un code HTTP (0 : aucune réponse) et le nombre de requêtes qui l'ont reçu. */
export interface CodeCount { code: number; count: number }
export interface Series {
  id: string
  step_seconds: number
  buckets: Bucket[]
  planned?: PlannedInterval[]
  measure_scope?: MeasureScope // périmètre des durées de la dernière tranche mesurée (séries d'une URL)
  scope_changes?: ScopeChange[]
}
// Tranches réduites à leurs comptes (/api/domains/series?fields=counts) : de quoi tracer les barres d'historique.
export type CountBucket = Pick<Bucket, 't' | 'checks' | 'successes' | 'violations' | 'maintenance' | 'maintenance_unknown' | 'planned' | 'planned_fail'>
export interface CountSeries { id: string; step_seconds: number; buckets: CountBucket[] }

/** Ce que les statistiques ont réellement lu, par rapport à la période demandée (since, until) : voir model.Coverage côté API. */
export type Resolution = 'raw' | 'hourly' | 'daily'
export interface Coverage {
  effective_from: string // UTC, début du premier segment lu
  effective_to: string // UTC, fin (exclue) du dernier
  resolutions: Resolution[]
  bounds_adjusted: boolean // la période lue n'est pas exactement la période demandée
  segments: { resolution: Resolution; from: string; to: string }[]
}

export interface Stats {
  since: string
  until: string
  coverage?: Coverage // absent d'une API plus ancienne
  checks: number
  successes: number
  uptime_pct: number | null
  maintenance: number
  up_pct: number | null
  down_pct: number | null
  maintenance_pct: number | null
  avg_dns_ms: number | null
  avg_connect_ms: number | null
  avg_proxy_ms?: number | null
  avg_tls_ms: number | null
  avg_ttfb_ms: number | null
  avg_download_ms: number | null
  avg_total_ms: number | null
  min_total_ms: number | null
  p50_total_ms: number | null
  p95_total_ms: number | null
  p99_total_ms: number | null
  trim_mean_total_ms: number | null
  max_total_ms: number | null
  avg_size_bytes: number | null
  estimated?: boolean // p95 et moyenne tronquée tirés des résumés : une estimation
  maintenance_unknown?: boolean // une partie de la période vient de résumés qui ne comptaient pas la maintenance
  // Les mesures que couvrent les durées ci-dessus.
  measure_scope?: MeasureScope // absent : aucune mesure retenue ne l'a enregistré
  latency_checks: number // réussies hors maintenance, retenues
  excluded_checks: number // réussies hors maintenance, écartées : leur périmètre ne se compare pas
  undetermined_checks: number // parmi les retenues, celles dont le périmètre n'a pas été enregistré
  latency_from: string | null
  latency_to: string | null
  scope_changes?: ScopeChange[]
  redirected_checks: number
  avg_redirect_ms?: number | null
  avg_path_ms?: number | null
  avg_final_ms?: number | null
  phase_checks?: Partial<Record<PhaseKey, number>> // sur combien de mesures porte la moyenne d'une phase, quand ce ne sont pas toutes
}

// Inspection TLS d'une URL https (GET /api/monitors/{id}/tls).
export interface TlsFinding { code: string; level: 'crit' | 'warn' | 'info'; detail?: string }
export interface TlsCert {
  subject: string
  subject_org?: string
  subject_ou?: string
  issuer: string
  issuer_org?: string
  issuer_ou?: string
  sans?: string[]
  not_before: string
  not_after: string
  sha256: string
  signature_algorithm: string
  key_algorithm: string
  key_bits?: number
}
export interface TlsReport {
  host: string
  port: string
  ip?: string
  via_proxy: boolean
  checked_at: string
  version: string
  cipher: string
  alpn?: string
  chain: TlsCert[]
  accepted: string[]
  findings: TlsFinding[]
}
export interface TlsChange { changed_at: string; old_sha256: string; new_sha256: string; old_issuer: string; new_issuer: string; old_not_after: string | null; new_not_after: string | null }
export interface MonitorTls { report: TlsReport | null; last_error?: string; checked_at: string | null; changes: TlsChange[] }
/** Le certificat d'une destination https que rencontrent les contrôles : l'adresse de l'URL (step 1) ou celle où mène une redirection. */
export interface DestCert {
  step: number
  host: string
  port: string
  issuer: string
  not_after: string
  sha256: string
  refused?: boolean // la vérification l'a refusé (autre nom, autorité inconnue, expiré…)
  seen_at: string
}

export interface ErrorGroup { error: string; status_code: number; count: number; first: string; last: string }

export interface Incident {
  id: string
  monitor_id: string
  monitor_name: string
  url: string
  domain: string
  domain_id: string
  started_at: string
  resolved_at: string | null
  last_error: string
  kind: 'down' | 'slow'
  closed_reason?: ClosedReason
}

/** Adresse abonnée aux alertes par mail. Un abonnement suspendu n'envoie rien : l'adresse n'a pas, ou plus, le droit de le suivre. */
export interface Subscriber {
  id: string
  email: string
  confirmed: boolean
  all_domains: boolean
  all_limited?: boolean // « tous les domaines » se limite à ceux que voit le compte de l'adresse
  all_suspended?: boolean // « tous les domaines » est suspendu
  domains: { id: string; name: string; suspended?: boolean; space?: boolean }[] // space : sans effet, voir les alertes du site
  groups: { id: string; name: string; suspended?: boolean }[]
  account?: boolean // un compte actif porte cette adresse
  // Ce que ses abonnements actifs touchent parmi les domaines du site (liste de l'administration). inherited : par un groupe seul,
  // leurs noms ne venant que pour un abonné demandé seul (?id=).
  coverage?: { domains: number; groups: number; urls: number; inherited: number; inherited_names?: string[] }
  suspended?: boolean // au moins un abonnement est suspendu ou limité
  authorized?: boolean // au moins un abonnement ne tient qu'à l'autorisation d'un administrateur
  hidden_domains?: number // ceux d'un espace que l'administration ne voit pas
  language: string // langue de ses mails (« » : celle du site)
  created_at: string
}

/** État de l'envoi des mails (page Paramètres) ; le mot de passe n'est jamais renvoyé. */
export interface MailSettings {
  configured: boolean
  source: 'env' | 'database'
  host: string
  port: number
  user: string
  password_set: boolean
  from: string
  public_url: string
  timezone: string
  secrets_key: boolean
  /** Réglages enregistrés illisibles (mot de passe chiffré avec une autre clé). */
  error?: string
}

/** Corps de PUT /api/settings/mail et de la config d'un mail de test. Mot de passe vide = conservé. */
export interface MailInput {
  host: string
  port: number
  user: string
  password: string
  from: string
  public_url: string
  timezone: string
}

/** GET /api/site : le mode du site et les compteurs de la page de présentation. */
export interface SiteInfo {
  presentation: boolean // true : « / » affiche la présentation (mode public)
  private?: boolean // true : connexion obligatoire, chacun ne voit que son périmètre (mode privé)
  accounts?: boolean // les comptes sont activés : la connexion existe
  signup?: boolean // n'importe qui peut créer un compte par son adresse mail
  google?: boolean // connexion par Google disponible
  microsoft?: boolean // connexion par Microsoft disponible
  domains: number
  monitors: number
  checks: number // mesures enregistrées (estimation)
  alerts: boolean // l'abonnement aux alertes par mail est disponible
  cert_warn_days: number // certificat en orange sous ce nombre de jours
  cert_crit_days: number // en rouge sous celui-ci
  language: string // langue par défaut du site (fr, en, de, es, pt)
  views?: string[] // affichages de la liste proposés par le site (Paramètres > Site > Affichages)
  default_view?: string // celui d'un visiteur qui n'a rien choisi
  proxy_display?: 'detailed' | 'proxy' | 'none' // ce que montrent les mesures faites par un proxy
  dependencies?: boolean // la carte propose la couche des dépendances entre groupes
}

/** GET /<admin>/_api/admin/stats : le tableau de bord de l'administration. */
export interface AdminStats {
  presentation: boolean
  domains: number
  monitors: { total: number; active: number; paused: number }
  checks: { total: number; last_24h: number }
  incidents: { open: number; open_down: number; open_slow: number; last_24h: number }
  subscribers: { total: number; confirmed: number; pending: number }
  database_bytes: number
  last_check_at: string | null
  fastest_interval_seconds: number | null // fréquence la plus rapide des URL actives
}

/** GET /api/admin/tables : ce qu'occupe une table de la base. */
export interface TableSize { name: string; rows: number; bytes: number; partitions: number }

/** Un niveau de précision des mesures : ce qu'il occupe et sa plus ancienne ligne. */
export interface RetentionTier { rows: number; bytes: number; oldest: string | null }
/** GET et PUT /api/settings/retention : durées en jours, depuis maintenant. */
export interface RetentionSettings {
  raw_days: number // mesures brutes
  hourly_days: number // cumuls d'une heure (0 : aucun)
  daily_days: number // cumuls d'un jour (0 : sans limite)
  defaults: { raw_days: number; hourly_days: number; daily_days: number }
  stored: boolean
  unreadable?: boolean // le réglage enregistré est illisible : rien n'est cumulé ni purgé
  usage: { raw: RetentionTier; hourly: RetentionTier; daily: RetentionTier }
}

/** Identifiant (Basic, Bearer, en-tête) réutilisable par plusieurs URL ; la valeur secrète n'est jamais renvoyée. */
export interface Credential {
  id: string
  name: string
  kind: 'basic' | 'bearer' | 'header'
  header_name: string
  username: string
  used_by: number
  created_at: string
  updated_at: string
}

/** GET /<admin>/_api/settings/defaults : valeurs proposées à l'ajout d'une URL. */
export interface MonitorDefaults {
  interval_seconds: number
  timeout_seconds: number
  follow_redirects: boolean
  measure_scope: 'path' | 'final'
  max_redirects: number // commun à toutes les URL, y compris celles déjà créées
  browser_headers: boolean
  alert_enabled: boolean
  alert_slow: boolean
  failure_threshold: number
  max_dns_ms: number | null
  max_connect_ms: number | null
  max_tls_ms: number | null
  max_ttfb_ms: number | null
  max_download_ms: number | null
  max_total_ms: number | null
  stored: boolean // faux : valeurs d'origine, rien n'a été enregistré
}

/** GET /<admin>/_api/settings/dns */
export interface DnsSettings {
  value: string // un serveur ou une liste séparée par des virgules : le principal, puis au plus deux de secours (systeme, cloudflare, google, adresse IP)
  source: 'interface' | 'env'
  env: string
  address: string // adresse réellement interrogée ; vide : DNS de la machine
}

/** GET /<admin>/_api/admin/system */
/** Dernier battement du checker (il écrit toutes les 15 s). */
export interface CheckerBeat { at: string; started: string; network_down_since?: string }
export interface SystemInfo { version: string; go_version: string; secrets_key: boolean; mail_configured: boolean; accounts: boolean; checker: CheckerBeat | null }

/** Un compte (administration des comptes). `pending` : invité, n'a pas encore choisi son mot de passe. */
export interface UserAccount { id: string; email: string; pending: boolean; admin: boolean; groups: { id: string; name: string; is_admin: boolean }[]; last_login_at?: string; created_at: string }
/** Un groupe d'utilisateurs. Le groupe administrateur (`is_admin`) voit et gère tout. */
export interface UserGroup { id: string; name: string; description: string; is_admin: boolean; members: number; access: { group_id: string; level: 'read' | 'manage' }[]; created_at: string }

/** Canal d'alerte (webhook, Slack, Discord, Teams, Telegram, ntfy). L'adresse et les jetons ne sont jamais renvoyés : `hint` ne dit que le serveur. */
export type ChannelKind = 'webhook' | 'slack' | 'discord' | 'teams' | 'telegram' | 'ntfy' | 'jira' | 'servicenow'
/** Les alertes de tous les groupes avec ceux qui les reçoivent (GET /api/groups/alerts, administration). */
export interface GroupAlertView {
  id: string
  name: string
  alerts: GroupAlerts
  urls: { domains: number; urls: number; alert_down: number; alert_slow: number }
  open_incident: '' | 'down' | 'slow'
  channels: { id: string; name: string; kind: string; enabled: boolean }[]
  subscribers: number
  pending: number
  suspended?: number
}
export interface GroupAlertsOverview {
  groups: GroupAlertView[]
  everyone: { channels: { id: string; name: string; kind: string; enabled: boolean }[]; subscribers: number; pending: number; suspended?: number }
  ungrouped: { domains: number; urls: number; alert_down: number; alert_slow: number }
}

/** Les journaux (Paramètres > Système > Journaux). */
export interface LogsConfig {
  level: 'none' | 'error' | 'warn' | 'info' | 'debug'
  files: 'single' | 'split'
  max_size_mb: number
  max_files: number
  min_free_unit: 'percent' | 'gb'
  min_free: number
}
export interface LogsSettings {
  config: LogsConfig
  defaults: LogsConfig
  stored: boolean
  status: {
    dir: string // vide : aucun dossier de journaux (LOG_DIR), tout reste sur la sortie des conteneurs
    files: { name: string; size: number; modified: string }[]
    total_bytes: number
    free_bytes: number
    disk_bytes: number
    low: boolean // l'espace libre est sous le minimum : les fichiers ne reçoivent plus rien
    lost: number // lignes absentes des fichiers depuis le démarrage de l'API
  }
}

/** Le proxy de sortie (Paramètres > Surveillance > Proxy) ; le mot de passe n'est jamais renvoyé. */
export interface ProxySettings {
  secrets_key: boolean
  enabled: boolean
  url?: string
  user?: string
  password_set?: boolean
  no_proxy?: string
  display: 'detailed' | 'proxy' | 'none'
  active: boolean // le proxy de l'administration s'applique en ce moment
  error?: string
}

export interface Channel {
  id: string
  name: string
  kind: ChannelKind
  enabled: boolean
  all_domains: boolean
  domains: { id: string; name: string }[]
  hidden_domains?: number // ceux d'un espace que l'administration ne voit pas
  groups: { id: string; name: string }[]
  hint: string
  last_attempt_at: string | null
  last_sent_at: string | null
  last_error: string // vide : le dernier envoi a réussi
  created_at: string
}

/** Le temps habituel d'une URL (médiane et p95 de ses requêtes réussies des 7 derniers jours). */
export interface Baseline {
  samples: number
  p50_ms: number
  p95_ms: number
  first_at: string
  computed_at: string
  ready: boolean // assez de mesures et 24 h écoulées : la référence sert à alerter
  slow_after_ms?: number // au-delà, une requête est lente
}

/** GET /<admin>/_api/settings/alerts : réglages d'alerte communs à toutes les URL. */
export interface AlertSettings {
  cert_alerts: boolean
  cert_warn_days: number
  cert_crit_days: number
  baseline_factor: number
  baseline_floor_ms: number
  domain_alerts: boolean
  domain_warn_days: number
  domain_crit_days: number
  network_guard: boolean
  network_targets: string // adresses hôte:port séparées par des virgules, vide : celles d'origine
  system_email: string // adresses prévenues quand le checker s'arrête
  stored: boolean // faux : valeurs d'origine
}

/** Un espace personnel vu par un de ses membres (GET /api/spaces). */
export interface SpaceInfo { id: string; name: string; role: 'user' | 'admin'; owner: boolean; urls: number; members: number; suspended_at?: string }
export interface SpaceMember { user_id: string; email: string; role: 'user' | 'admin'; owner: boolean; pending: boolean }

// ---- Santé de la plateforme (GET admin/platform, version 2.4.1) ----
export type PlatformState = 'normal' | 'degraded' | 'stopped' | 'unknown' | 'stale'
export interface PlatformComponent { id: string; state: PlatformState; reason?: string; params?: Record<string, number | string>; hint?: string; age_seconds?: number }
export interface HistSnap { count: number; sum_ms: number; max_ms: number; counts: number[] }
export interface Quantiles { p50_ms: number | null; p95_ms: number | null; max_ms: number | null }
export interface SlotCounts {
  eligible: number; missed: number; suspended?: number; started: number; in_flight: number; persisted: number
  ignored_network: number; write_failed: number; cancelled_reconfig: number; cancelled_shutdown: number
}
export interface ProcResources {
  goroutines: number; heap_bytes: number; sys_bytes: number; num_gc: number; gc_pause_ms: number
  rss_bytes: number | null; cpu_seconds: number | null; mem_limit: number | null; cpu_limit: number | null
  num_cpu: number; gomaxprocs: number; uptime_seconds: number
}
export interface TaskState {
  every_seconds: number; errors_tracked: boolean; runs: number; failures: number; running: boolean
  last_start: string | null; last_end: string | null; last_success: string | null; last_failure: string | null; last_duration_ms: number | null
}
export interface ChannelState { sent: number; failed: number; waiting: number; oldest_waiting: string | null }
export interface DBPool { max_open: number; open: number; in_use: number; idle: number; wait_count: number; wait_ms: number }
export interface CheckerTelemetry {
  gen: string; started: string; at: string; monitors: number; fastest_interval_seconds: number
  slots: SlotCounts; results: Record<string, number>; last_write: string | null; last_sync: string | null; sync_failures: number
  tasks: Record<string, TaskState>; channels: Record<string, ChannelState>; db: DBPool; resources: ProcResources
  network: { enabled: boolean; known: boolean; down: boolean; since: string | null; transitions: number; last_recovery: string | null; dns_fallbacks: number }
  self: { beats_failed: number; samples_saved: number; samples_failed: number; events_dropped: number }
}
export interface PlatformEvent { id: number; at: string; component: string; kind: string; detail?: Record<string, unknown> }
export interface PlatformReport {
  now: string; window: string; alert_mode: 'off' | 'observe' | 'notify'; overall: PlatformState
  components: PlatformComponent[]; heartbeat_at: string | null; checker: CheckerTelemetry | null
  checker_window: { from: string; to: string; since_boot: boolean; slots: SlotCounts; results: Record<string, number>; coverage: number | null; lateness: Quantiles; write: Quantiles; reconciled: boolean } | null
  api: { gen: string; started: string; routes: Record<string, { count: number; client_errors: number; server_errors: number; timeouts: number; sum_ms: number; max_ms: number; slow: number }>; manual_polls: number; manual_probes: number; db: DBPool; resources: ProcResources }
  database: { reachable: boolean; ping_ms: number | null; partitions: number; last_partition_day: string | null }
  trends: {
    step_seconds: number
    checker: { at: string; restart?: boolean; eligible: number; missed: number; persisted: number; ignored: number; write_failed: number; target_failures: number; coverage: number | null; late_p95_ms: number | null; write_p95_ms: number | null; rss_bytes: number | null; goroutines: number }[]
    api: { at: string; restart?: boolean; count: number; server_errors: number; timeouts: number; p95_ms: number | null; rss_bytes: number | null }[]
  }
  events: PlatformEvent[]
  web?: { gen: string; started: string; totals: { count: number; failed: number; timeouts: number; upstream5xx: number }; last5min: { count: number; failed: number; timeouts: number; upstream_5xx: number; avg_ms: number | null }; resources: { rss_bytes: number; heap_bytes: number; uptime_seconds: number } }
}

// ---- Tableau de bord de l'administration (GET /api/admin/dashboard, voir internal/model/dashboard.go) ----

export type DashSection = 'site' | 'collection' | 'urls' | 'groups' | 'incidents' | 'maintenance' | 'activity' | 'ops'

export type CollectionState = 'ok' | 'degraded' | 'late' | 'stale' | 'stopped' | 'unknown' | 'waiting' | 'idle'

export interface DashCollection {
  state: CollectionState
  fresh: boolean // faux : les chiffres sont des « données anciennes », jamais un bilan rassurant
  reason?: string
  hint?: string
  params?: Record<string, unknown>
  beat_at: string | null // dernier signal du service de collecte
  last_check_at: string | null // dernière mesure enregistrée (24 dernières heures)
  checks_24h: number
  coverage: number | null
  overall: string
  components: Array<{ id: string; state: string }>
}

export interface DashURLs { total: number; active: number; paused: number; domains: number; by_status: Counts; maintenance: number }

export interface DashGroup {
  id: string; name: string; path: string[]; root: boolean; status: 'down' | 'degraded'; alerts: GroupAlerts
  members: number; counted: number; down_count: number; slow_count: number; open_incident: '' | 'down' | 'slow'; url_incidents: number
}
/** Un groupe en ligne dont une dépendance déclarée est touchée : « Dépendance affectée ». Un lien déclaré oriente l'enquête, il ne prouve pas la cause. */
export interface DashLinked {
  id: string; name: string; group_path: string[]; target_id: string; target_name: string; target_status: Status
  via: string[]; direct: boolean; required: boolean; label?: string
}
export interface DashGroups {
  evaluated: number; roots: number; subgroups: number; roots_affected: number; subgroups_affected: number; down: number; slow: number
  items: DashGroup[]; linked: DashLinked[]; linked_total: number
}

export interface DashIncident {
  kind: 'url' | 'group'; id: string; target_id: string; name: string; domain?: string; domain_id?: string; path?: string[]
  state: 'down' | 'slow'; started_at: string; status_code?: number; error?: string; failed_phase?: string; failed_step?: number
  violations?: string[]; via_proxy?: boolean; last_check_at?: string
  counted?: number; hit?: number; url_incidents?: number
}
export interface DashWatch {
  monitor_id: string; name: string; domain: string; reason: 'pending' | 'alerts_off'; streak: number; required: number
  since: string | null; status_code?: number; error?: string; failed_phase?: string; failed_step?: number
}
export interface DashRecovery { kind: 'url' | 'group'; target_id: string; name: string; domain?: string; path?: string[]; state: 'down' | 'slow'; started_at: string; resolved_at: string }
export interface DashIncidents {
  open_url_down: number; open_url_slow: number; open_group_down: number; open_group_slow: number
  opened_24h_url: number; opened_24h_group: number
  items: DashIncident[]; watch: DashWatch[]; watch_total: number; recent: DashRecovery[]
  hidden_open?: number; watch_hidden?: number // URL d'espaces : comptées, jamais détaillées
}

export interface DashMaintenanceURL { monitor_id: string; name: string; domain: string; last_seen_at: string; since: string | null; since_before_window: boolean; detected: boolean; planned?: PlannedNow }
export interface DashMaintenance { total: number; planned: number; detected: number; items: DashMaintenanceURL[]; hidden?: number }

export interface DashHour { at: string; known: boolean; checks: number; url: number; group: number }
export interface DashActivity { from: string; hours: DashHour[] }

export interface DashOps {
  checks_24h: number; checks_total: number; database_bytes: number
  subscribers: { total: number; confirmed: number; pending: number }
  mail_configured: boolean
  channels: { total: number; enabled: number; failing: number }
  notifications: string
}

export interface Dashboard {
  at: string
  unavailable: DashSection[]
  site?: { presentation: boolean; private: boolean }
  collection?: DashCollection
  urls?: DashURLs
  groups?: DashGroups
  incidents?: DashIncidents
  maintenance?: DashMaintenance
  activity?: DashActivity
  ops?: DashOps
}

/** Administration > Maintenance d'une URL. Une occurrence est une plage précise ; une programmation la répète. */
export interface MaintenanceRule {
  kind: 'once' | 'daily' | 'weekly' | 'monthly'
  date: string
  time: string
  duration_minutes: number
  weekdays?: number[]
  day?: number
  rank?: number
  weekday?: number
  until?: string
  count?: number
}
export interface Occurrence {
  series_id: string
  original_start: string
  starts_at: string
  ends_at: string
  ended_at?: string
  mode: MaintenanceMode
  name: string
  note: string
  status: 'planned' | 'skipped' | 'cancelled'
  checks: number // -1 : les mesures de cette époque ont été purgées
  failures: number
}
export interface MaintenanceSeries {
  id: string
  name: string
  note: string
  mode: MaintenanceMode
  timezone: string
  rule: MaintenanceRule
  ends_before?: string
  suspended_at?: string
  next: Occurrence | null
  remaining?: number
}
export interface MaintenancePage {
  monitor: { id: string; name: string; url: string; method: string; domain_id: string; enabled: boolean; interval_seconds: number }
  planned: PlannedNow | null
  active: Occurrence[]
  upcoming: Occurrence[]
  series: MaintenanceSeries[]
  history: Occurrence[]
  history_next: { before: string; before_id: string } | null
}
export interface MaintenancePreview {
  slots: { date: string; start: string; end: string; offset: string; repeats?: boolean; skipped?: 'missing_hour' | 'missing_day' }[]
  duration_minutes: number
  overlaps: { name: string; start: string; end: string; mode: MaintenanceMode }[]
}

/** Utilisation de la plateforme (GET /api/admin/usage) : des nombres, jamais le contenu d'un espace. */
export interface UsageCounts { domains: number; urls: number; active: number; paused: number; checks_24h: number; fastest: number | null; every: [number, number, number, number] }
export interface UsageAccount {
  id: string; email: string; admin: boolean; pending: boolean; created_at: string; last_login_at: string | null; groups: string[]
  space: (UsageCounts & { id: string; invited: number; suspended_at?: string; suspended_by?: string }) | null
  member_of: number // espaces d'autres comptes, comptés chez leur propriétaire
  subscriptions: { all: boolean; domains: number; groups: number; space_domains: number } | null
  last_key_used_at: string | null
}
export interface Usage { since: string; until: string; max_urls: number; site: UsageCounts; accounts: UsageAccount[] }
