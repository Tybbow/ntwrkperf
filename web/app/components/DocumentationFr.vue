<script setup lang="ts">
// Documentation de l'outil : fonctionnement, mesures, lecture des écrans et gestion des URL.
// Page statique : aucun appel à l'API.
import type { Check, Monitor } from '~/utils/types'
import { API_SCRIPTS, LANGS, type Lang } from '~/utils/apiScripts'


const SECTIONS = [
  { id: 'fonctionnement', label: 'Fonctionnement' },
  { id: 'etats', label: 'États' },
  { id: 'requete', label: 'Une requête, phase par phase' },
  { id: 'reussite', label: 'Réussite ou échec' },
  { id: 'indicateurs', label: 'Indicateurs' },
  { id: 'graphiques', label: 'Graphiques' },
  { id: 'incidents', label: 'Seuils et incidents' },
  { id: 'mails', label: 'Alertes par e-mail' },
  { id: 'gestion', label: 'Gérer les URL' },
  { id: 'administration', label: 'Administration et mode du site' },
  { id: 'api', label: 'API' },
  { id: 'donnees', label: 'Données et accès' },
]

// Requête d'exemple pour la cascade : le TTFB dépasse son seuil de 100 ms.
const exampleCheck = {
  success: true, status_code: 200, measure_scope: 'path', redirects: 0, dns_ms: 18, connect_ms: 22, tls_ms: 41, ttfb_ms: 132, download_ms: 35, total_ms: 250,
} as Check
const exampleMonitor = {
  max_dns_ms: null, max_connect_ms: null, max_tls_ms: null, max_ttfb_ms: 100, max_download_ms: null, max_total_ms: null,
} as unknown as Monitor

const STATES = [
  { status: 'up', rule: 'La dernière requête a réussi.' },
  { status: 'degraded', rule: 'Les N dernières requêtes ont réussi, mais chacune a dépassé au moins un seuil de temps. N se règle par URL (3 par défaut).' },
  { status: 'down', rule: 'La dernière requête a échoué. Un seul échec suffit pour cet état. L’incident, lui, attend N échecs de suite.' },
  { status: 'nodata', rule: 'Aucune requête depuis plus de deux fois la fréquence, plus le délai maximum, plus 30 s. Le checker est probablement arrêté.' },
  { status: 'maintenance', rule: 'Une maintenance planifiée est en cours, ou la dernière réponse contient le mot de maintenance de l’URL. Les alertes de l’URL sont suspendues.' },
  { status: 'paused', rule: 'L’URL a été mise en pause : plus aucune requête n’est envoyée.' },
] as const

// ---- API ----
const lang = ref<Lang>('curl')
const origin = ref('http://localhost:3000') // remplacé par l'adresse réelle une fois dans le navigateur
onMounted(() => { origin.value = location.origin })
const code = (c: Record<Lang, string>) => c[lang.value].replaceAll('http://localhost:3000', origin.value)

const RANGES_DOC = [
  { value: '24h', role: 'Les dernières 24 heures, jusqu’à maintenant (valeur par défaut).' },
  { value: 'yesterday', role: 'Hier, de minuit à minuit.' },
  { value: 'week', role: 'La semaine en cours : depuis lundi minuit jusqu’à maintenant.' },
  { value: 'last_month', role: 'Le mois civil précédent, du 1er à minuit au 1er suivant. Avec 40 jours de mesures brutes, il se relève en entier jusqu’au 9 du mois.' },
  { value: '1h, 7d, 90m…', role: 'Toute durée écoulée jusqu’à maintenant : minutes (90m), heures (12h) ou jours (45d), 365 jours au plus. Toute autre valeur donne 24h.' },
]

const READS = [
  { path: '/api/overview', params: '', role: 'Vue d’ensemble : nombre de domaines et d’URL, état global, incidents ouverts, disponibilité 24 h, et checker (vide quand tout va bien, stopped quand le checker ne donne plus de battement depuis 3 minutes, network quand son réseau est interrompu).' },
  { path: '/api/domains', params: '', role: 'Tous les domaines avec état, compteurs (en ligne, lent, en échec…), disponibilité et p95 sur 24 h, tls_expiry (le certificat le plus proche de sa fin, redirections comprises) et domain_expiry (la fin du nom de domaine, lue dans l’annuaire RDAP, null si inconnue).' },
  { path: '/api/domains/{id}', params: '', role: 'Un domaine et la liste de ses URL (champ urls).' },
  { path: '/api/domains/{id}/icon', params: '', role: 'L’image de l’icône du domaine (favicon). Renvoie 404 s’il n’en a pas. Le champ icon_v du domaine vaut 0 sans icône, sinon un numéro qui change avec l’image : l’ajouter à l’adresse (?v=) renouvelle le cache du navigateur.' },
  { path: '/api/domains/series', params: 'range, tz, points, fields', role: 'Historique (tranches de temps) de tous les domaines. fields=counts ne renvoie que les comptes de chaque tranche (t, checks, successes, violations) : c’est ce qui trace les barres d’historique de la liste, en bien plus léger et plus rapide.' },
  { path: '/api/domains/stats', params: 'range, tz, fields', role: 'Disponibilité et p95 de tous les domaines sur la période : pour chacun checks, successes, uptime_pct, uptime_source (home ou urls), uptime_urls_pct et p95_total_ms, avec coverage (ce qui a été lu). fields=counts laisse le p95 de côté, en bien plus rapide. p95_total_ms vaut null quand une partie des mesures brutes de la période a été purgée. Les champs en _24h de /api/domains gardent leur sens.' },
  { path: '/api/domains/{id}/series', params: 'range, tz, points', role: 'Historique de chaque URL d’un domaine.' },
  { path: '/api/domains/{id}/stats', params: 'range, tz', role: 'Le même calcul pour un domaine, avec le détail de ses URL (urls : checks, successes, uptime_pct, p95_total_ms).' },
  { path: '/api/groups', params: '', role: 'Les groupes de domaines : id, name, created_at, parent_id (le groupe qui le contient, null au premier niveau), domain_ids (ses domaines à lui, liste vide s’il n’en a pas), all_domain_ids (avec ceux de ses sous-groupes) et alerts (les règles d’alerte du groupe). Libre : la liste des domaines filtre par groupe.' },
  { path: '/api/groups/overview', params: '', role: 'L’état de chaque groupe, tel que la liste le montre : status (selon les règles ET / OU du groupe), counts (URL par état), domains_down, domains_degraded et open_incident. L’entrée « Sans groupe » (ungrouped: true) réunit les domaines qui ne sont dans aucun groupe. why explique l’état : members (ses domaines et sous-groupes), counted (ceux dont l’état est connu), down et slow (ceux que la règle de domaine juge en échec ou lents).' },
  { path: '/api/groups/dependencies', params: '', role: 'Les dépendances entre groupes dont les deux groupes vous sont visibles (edges) et l’impact potentiel qu’elles signalent (impacts : pour chaque groupe, les groupes touchés atteints, avec le chemin le plus court). enabled faux : la couche est coupée.' },
  { path: '/api/groups/alerts', params: '', role: 'Clé d’API requise. Les alertes de chaque groupe avec ceux qui les reçoivent : alerts (les règles), urls (leurs cases Panne et Lenteur), channels (les connecteurs), subscribers, pending et suspended (les abonnés), open_incident, et everyone (ce qui reçoit tout). Données privées.' },
  { path: '/api/groups/series', params: 'range, tz, points', role: 'L’historique de chaque groupe : les comptes (requêtes, réussies, au-delà d’un seuil) de chaque tranche, somme de ses domaines.' },
  { path: '/api/groups/incidents', params: 'status, group_id, range, tz, limit', role: 'Les pannes et lenteurs de groupes entiers.' },
  { path: '/api/monitors', params: 'domain_id', role: 'Les URL, avec état, dernière requête, disponibilité et p95 sur 24 h, et fail_streak (échecs de suite : l’incident de panne s’ouvre quand il atteint failure_threshold). Les en-têtes et le corps des requêtes ne sont renvoyés qu’avec la clé d’API.' },
  { path: '/api/monitors/{id}', params: '', role: 'Une URL, avec en plus status_since (début de l’état en cours).' },
  { path: '/api/monitors/{id}/checks', params: 'range, tz, from, to, before, before_id, limit', role: 'Journal des requêtes, de la plus récente à la plus ancienne, par pages de 1000 au plus.' },
  { path: '/api/monitors/{id}/export', params: 'range, tz, format, precision', role: 'Toutes les requêtes de la période en une seule réponse, du plus ancien au plus récent : CSV (défaut) ou JSON (format=json). precision=hour ou day renvoie à la place les résumés par heure ou par jour (requetes, reussies, depassements, moyennes par phase, p95, moyenne tronquée, min, max, taille), qui remontent bien après les mesures brutes : c’est ce qui permet de relever un mois entier (range=last_month&precision=day) même après le 9 du mois. Deux exports à la fois au plus : au-delà, 429 (réessayer quelques secondes après).' },
  { path: '/api/monitors/{id}/stats', params: 'range, tz', role: 'Statistiques de la période : disponibilité, moyennes par phase, médiane, p95, p99, moyenne tronquée, min, max. Les champs measure_scope, latency_checks, excluded_checks et scope_changes disent quels contrôles ont servi aux durées. Les requêtes se partagent en trois parts qui font 100 % : up_pct (disponibles), down_pct (indisponibles) et maintenance_pct (le site a répondu avec le mot de maintenance de l’URL), avec maintenance, le nombre de requêtes en maintenance. uptime_pct, lui, reste réussies sur requêtes : la maintenance y compte comme réussie. Au-delà des mesures brutes, les chiffres viennent des résumés par heure et par jour, sans médiane ni p99 : estimated vaut alors true (le p95 et la moyenne tronquée sont des estimations, voir Indicateurs), et maintenance_unknown vaut true si un résumé trop ancien pour compter la maintenance est lu (maintenance_pct est alors null). since et until sont les bornes demandées. coverage indique ce qui a été lu : effective_from et effective_to (UTC, [de, à[ : début du premier segment lu, fin du dernier, pas la première ni la dernière mesure), resolutions (raw, hourly, daily, de la partie la plus ancienne à la plus récente), segments (resolution, from, to : le détail d’une période qui mêle plusieurs résolutions) et bounds_adjusted (true quand la période lue n’est pas exactement la période demandée : un résumé se lit en entier, ou pas du tout). Mesures brutes seules : les bornes demandées, bounds_adjusted false. Une période sans mesure garde les bornes de ce qui a été lu, avec checks à 0.' },
  { path: '/api/monitors/{id}/series', params: 'range, tz, points, status', role: 'Historique de l’URL par tranche de temps : moyennes, p95, moyenne tronquée, min, max. status limite aux requêtes d’un code ou d’une classe (status=2xx,404, ou 0xx pour les requêtes sans réponse).' },
  { path: '/api/monitors/{id}/settings', params: '', role: 'Clé d’API, ou compte qui gère l’URL. Ses réglages complets, dont les vérifications de la réponse.' },
  { path: '/api/monitors/{id}/maintenance', params: 'before, before_id', role: 'Clé d’API, ou compte qui gère l’URL. Les maintenances planifiées : plage en cours (active), prochaines occurrences (upcoming), programmations (series) et historique paginé (history, history_next).' },
  { path: '/api/maintenance/next', params: '', role: 'Clé d’API ou compte : la prochaine plage (ou celle en cours) de chaque URL gérée.' },
  { path: '/api/monitors/{id}/codes', params: 'range, tz', role: 'Les codes HTTP reçus sur la période, avec le nombre de requêtes de chacun (code 0 : aucune réponse).' },
  { path: '/api/domains/{id}/tls', params: '', role: 'Chaque destination https que rencontrent les contrôles du domaine : les hôtes de ses URL (www, l’apex, un autre port…), puis ceux où mènent leurs redirections (redirect : true, sans inspection). host, port, target_ip, certificate (le dernier certificat relevé, comme dans destinations), monitors (les URL qui la rencontrent) et les champs report, last_error, checked_at et changes de /api/monitors/{id}/tls. La liste /api/domains en donne un résumé par domaine : tls (worst, findings, not_after, host, hosts).' },
  { path: '/api/monitors/{id}/tls', params: '', role: 'L’inspection TLS de l’hôte de l’URL : report (null tant qu’aucune n’a réussi, ou pour une adresse http) avec version et cipher négociés, alpn, chain (chaque certificat servi : subject, issuer, issuer_org, sans, not_before, not_after, sha256, signature_algorithm, key_algorithm, key_bits), accepted (versions acceptées) et findings (code, level crit, warn ou info, detail), last_error (l’échec de la dernière inspection), checked_at, changes (les derniers changements de certificat) et destinations (le certificat de chaque destination https relevé par les contrôles, redirections comprises : step, host, port, issuer, not_after, sha256, refused, seen_at). La liste GET /api/monitors en donne un résumé par URL : tls.worst, tls.findings, tls.not_after (l’échéance la plus proche) et tls.host (l’hôte concerné).' },
  { path: '/api/monitors/{id}/errors', params: 'range, tz', role: 'Erreurs de la période, regroupées.' },
  { path: '/api/monitors/{id}/alert', params: '', role: 'Réglages d’alerte de l’URL.' },
  { path: '/api/incidents', params: 'status, domain_id, monitor_id, range, tz, limit', role: 'Incidents (panne ou lenteur).' },
  { path: '/api/site', params: '', role: 'Le mode du site (presentation : true en mode public, private : true en mode privé), la langue par défaut (language), le nombre de domaines, d’URL et de requêtes enregistrées, alerts (l’abonnement par e-mail est disponible), views (les affichages proposés) et default_view (celui par défaut).' },
  { path: '/api/settings/mail', params: '', role: 'Clé d’API requise. Réglages d’envoi des e-mails : configuré ou non, origine (base, ou aucun réglage), serveur, port, identifiant, expéditeur, adresse de l’interface, fuseau horaire, password_set. Jamais le mot de passe.' },
  { path: '/api/subscribers', params: '', role: 'Clé d’API requise. Les adresses abonnées aux alertes, confirmées ou non, avec leurs domaines et leurs groupes. suspended signale un élément que l’adresse n’a pas le droit de suivre, pour lequel rien ne lui est envoyé.' },
  { path: '/api/admin/system', params: '', role: 'Clé d’API requise. Version installée, version de Go, présence de SECRETS_KEY et de la configuration e-mail (jamais les valeurs), et checker : le dernier battement du checker (at, started, network_down_since), null s’il n’a jamais démarré.' },
  { path: '/api/admin/tables', params: '', role: 'Clé d’API requise. La taille de chaque table de la base (name, rows, bytes, partitions), de la plus grosse à la plus petite. Les mesures brutes (checks) comptent pour une seule table, avec le nombre de ses partitions journalières.' },
  { path: '/api/admin/platform', params: 'window (1h, 24h, 7d, 14d)', role: 'Clé d’API requise. La santé de la plateforme : l’état de chaque composant (components : checker, collection, database, tasks, notifications, api, avec state normal, degraded, stopped, unknown ou stale, reason, hint, age_seconds), le dernier état du checker (checker : créneaux, catégories de résultat, histogrammes, tâches, envois, réseau, connexions, ressources), la fenêtre des 5 dernières minutes (checker_window : coverage, reconciled), l’état de l’API, la base (ping_ms, partitions), les tendances (trends) et la chronologie (events). alert_mode : le réglage des alertes internes (GET et PUT /api/settings/platform). Voir ADMIN.md, « Santé de la plateforme ».' },
  { path: '/api/settings/logs', params: '', role: 'Clé d’API requise. Les réglages des journaux (config : level, files, max_size_mb, max_files, min_free_unit, min_free), leurs valeurs d’origine (defaults), stored, et l’état des fichiers (status : dir, files, total_bytes, free_bytes, low, lost : lignes non écrites depuis le démarrage de l’API).' },
  { path: '/api/settings/proxy', params: '', role: 'Clé d’API requise. Le proxy de sortie : enabled, url, user, no_proxy (hôtes exclus), display (detailed, proxy ou none : ce que montrent les temps du proxy), password_set, et active (le proxy de l’administration s’applique). Jamais le mot de passe.' },
  { path: '/api/settings/dns', params: '', role: 'Clé d’API requise. Le serveur DNS en vigueur : value (systeme, cloudflare, google ou une IP, ou une liste séparée par des virgules avec jusqu’à deux secours), source (interface ou env), env (DNS_SERVER du .env), address (adresse interrogée).' },
  { path: '/api/settings/alerts', params: '', role: 'Clé d’API requise. Réglages d’alerte communs : cert_alerts, cert_warn_days (orange), cert_crit_days (rouge), baseline_factor (sensibilité des lenteurs), baseline_floor_ms (écart minimal), domain_alerts, domain_warn_days, domain_crit_days (nom de domaine), network_guard et network_targets (garde-fou du réseau du checker), system_email (adresses prévenues quand le checker s’arrête), stored. Les seuils de certificat sont aussi dans GET /api/site.' },
  { path: '/api/settings/retention', params: '', role: 'Clé d’API requise. Conservation des mesures, en jours : raw_days (mesures brutes, 40 par défaut), hourly_days (résumés par heure, 183), daily_days (résumés par jour, 0 : sans limite), les valeurs d’origine (defaults), stored, et usage : lignes, octets et plus ancienne date de chaque niveau (raw, hourly, daily).' },
  { path: '/api/settings/traces', params: '', role: 'Clé d’API requise. Durée de conservation des pages gardées des requêtes réussies (keep_hours, de 1 à 720), sa valeur d’origine, l’espace occupé (bytes) et leur nombre (count).' },
  { path: '/api/settings/defaults', params: '', role: 'Clé d’API requise. Les valeurs par défaut de l’ajout d’une URL (fréquence, délai, redirections, périmètre de la mesure, en-têtes de navigateur, alertes) et max_redirects, le nombre maximal de redirections de toutes les URL. Le champ stored est faux tant que rien n’est enregistré.' },
  { path: '/api/admin/stats', params: '', role: 'Clé d’API requise. Les chiffres du tableau de bord de l’administration : domaines, URL, requêtes, incidents, abonnés, taille de la base.' },
  { path: '/api/users', params: '', role: 'Clé d’API requise. Les comptes : id, email, pending (invitation en attente), admin, groups, last_login_at. Jamais le mot de passe ni son empreinte.' },
  { path: '/api/user-groups', params: '', role: 'Clé d’API requise. Les groupes d’utilisateurs : id, name, description, is_admin (le groupe des administrateurs, unique), members et access (les groupes de domaines qu’il voit : group_id et level, read ou manage).' },
  { path: '/api/spaces', params: '', role: 'Compte connecté. Les espaces du compte (le sien, créé au premier appel, puis ceux où il est invité) : id, name, role (user ou admin), owner, urls, members, puis limits (max_urls, min_interval) et defaults, les valeurs par défaut des nouvelles URL.' },
  { path: '/api/spaces/{id}/members', params: '', role: 'Compte membre de l’espace. Ses membres : user_id, email, role, owner et pending (invitation en attente).' },
  { path: '/api/subscription', params: 'token', role: 'Un abonné retrouvé par le jeton des liens de ses e-mails (page /abonnement).' },
]
const WRITES = [
  { call: 'POST /api/probe', role: 'Clé d’API, ou compte qui gère un espace (space_id : restrictions des URL d’espace, un essai toutes les 5 secondes). Teste une URL sans l’enregistrer et renvoie la requête mesurée, avec en plus response (le protocole, le titre de la page et tous les en-têtes de la réponse) et steps, une entrée par requête du parcours.' },
  { call: 'POST /api/favicon', role: 'Clé d’API requise. Cherche le favicon d’un site sans rien enregistrer. Corps JSON : url, ou icon_url pour vérifier une image donnée au lieu de chercher. Réponse : icon_url (adresse trouvée) et preview (image en data:), tous deux vides si rien n’est trouvé, et reason, la raison quand la page du site n’a pas répondu 200 (403, 404, 5xx, site injoignable, page anti-robot) ou que l’image donnée n’est pas utilisable.' },
  { call: 'GET /api/channels', role: 'Clé d’API requise. Les connecteurs d’alerte (webhook, Slack, Discord, Teams, Telegram, ntfy, et les connecteurs de tickets jira et servicenow), sans leur adresse ni leurs jetons : seul le nom du serveur est renvoyé (hint). POST /api/channels crée un connecteur (name, kind, config, all_domains ou domain_ids, enabled), PATCH /api/channels/{id} le modifie (un secret laissé vide est conservé tant que la destination et le compte ne changent pas, sinon il est à envoyer de nouveau), DELETE le supprime. SECRETS_KEY est nécessaire.' },
  { call: 'POST /api/channels/test', role: 'Clé d’API requise. Envoie un message de test, sans rien enregistrer. Corps : kind, config, et id d’un connecteur enregistré (les champs vides de config viennent alors de lui, un secret seulement pour la même destination et le même compte). Répond {ok: true} ou {ok: false, error}.' },
  { call: 'GET /api/monitors/{id}/checks/{check}/trace', role: 'Libre, en mode public comme en mode interne. La page reçue par une requête : proto, status_code, content_type, headers, truncated, size_bytes et body (en base64). Les requêtes qui en ont une portent "trace": true dans /checks. Une requête en échec garde sa page. Les autres ne la gardent que si l’URL a trace_all.' },
  { call: 'POST /api/monitors', role: 'Clé d’API requise. Ajoute une URL (409 si elle est déjà surveillée). Corps JSON : url (obligatoire), name, is_home (page d’accueil du domaine : une seule par domaine, 409 si le domaine en a déjà une), method (GET, HEAD, POST, PUT ou PATCH), headers (objet), browser_headers, body et body_type (json, form ou text), interval_seconds (de 5 à 86400), timeout_seconds, expected_status (texte : 200,204 · 2xx · 200-299. Vide = 2xx ou 3xx), expected_body, body_not_contains, body_regex, json_checks (une condition par ligne : $.status == "ok"), expected_headers, target_ip et ip_version (IP imposée, comme curl --resolve), insecure_tls, credential_id, trace_all (garder la page de chaque requête), maintenance_word (un mot dont la présence dans la réponse met l’URL en maintenance : ni incident ni alerte), alert_enabled (alerter les pannes), alert_slow (alerter aussi les lenteurs), follow_redirects, seuils, icon_url (adresse de l’icône du domaine, vide pour chercher le favicon du site), group_ids (les identifiants des groupes que le domaine de l’URL rejoint. 400 si l’un n’existe pas, et rien n’est créé), space_id (l’espace où ajouter l’URL : celui du compte par défaut) et is_public (espace : visible de tous, privé par défaut). Un compte ajoute ses URL dans son espace, avec des limites : 10 URL, une mesure par minute au plus, GET ou HEAD, ni identifiant, ni en-tête, ni IP imposée, ni adresse interne.' },
  { call: 'PATCH /api/monitors/{id}', role: 'Clé d’API requise. Modifie les champs envoyés (par exemple {"enabled": false} pour mettre en pause). icon_url vide relance la recherche du favicon. Une adresse devient l’icône du domaine, commune à toutes ses URL (400 si elle ne renvoie pas une image).' },
  { call: 'DELETE /api/monitors/{id}', role: 'Clé d’API requise. Supprime l’URL, ses requêtes et ses incidents.' },
  { call: 'POST /api/monitors/{id}/maintenance', role: 'Clé d’API, ou compte qui gère l’URL. Planifie une maintenance. Corps JSON : name, note, mode (observe ou suspend), timezone (IANA), rule {kind (once, daily, weekly, monthly), date, time, duration_minutes, weekdays (1 lundi à 7 dimanche), day ou rank et weekday, until ou count}, immediate, end_date et end_time, request_key (un même envoi ne crée qu’une programmation). /preview, même corps : les cinq prochaines occurrences et les recoupements, sans rien enregistrer.' },
  { call: 'PATCH /api/monitors/{id}/maintenance/{series}', role: 'Mêmes droits. Remplace une programmation à partir de l’occurrence from. …/occurrences/{start} (début d’origine en secondes) : {"skip": true} ignore cette occurrence, sinon elle seule est modifiée.' },
  { call: 'DELETE /api/monitors/{id}/maintenance/{series}', role: 'Mêmes droits. Annule ce qui n’a pas commencé (?from : à partir de cette date). POST …/{series}/suspend, /resume et /stop : suspendre ou reprendre la série, terminer l’intervention en cours.' },
  { call: 'PUT /api/monitors/{id}/alert', role: 'Clé d’API requise. Remplace les réglages d’alerte de l’URL : alert_enabled, alert_slow, failure_threshold (1 à 20) et les seuils max_*_ms (null : non surveillé).' },
  { call: 'DELETE /api/domains/{id}', role: 'Clé d’API, ou compte qui gère le domaine. Supprime le domaine, toutes ses URL, leurs requêtes et leurs incidents, en une seule fois.' },
  { call: 'POST /api/monitors/{id}/poll', role: 'Clé d’API requise. Mesure l’URL tout de suite, enregistre la mesure et la renvoie. Une fois toutes les 10 secondes au plus par URL (429 au-delà).' },
  { call: 'GET /api/credentials', role: 'Clé d’API requise. Identifiants d’authentification : nom, type (basic, bearer, header), en-tête, utilisateur, nombre d’URL qui l’utilisent. La valeur secrète n’est jamais renvoyée.' },
  { call: 'POST /api/credentials', role: 'Clé d’API requise. Crée un identifiant. Corps JSON : name, kind, secret, et username (basic) ou header_name (header). Demande SECRETS_KEY dans le .env.' },
  { call: 'PATCH /api/credentials/{id}', role: 'Clé d’API requise. Modifie les champs envoyés. Un secret absent ou vide garde l’ancien. Les URL qui l’utilisent sont relancées.' },
  { call: 'DELETE /api/credentials/{id}', role: 'Clé d’API requise. Supprime un identifiant (400 s’il est encore utilisé).' },
  { call: 'POST /api/groups', role: 'Clé d’API requise. Crée un groupe vide. Corps JSON : name (60 caractères au plus, unique sans tenir compte des majuscules) et parent_id (facultatif : le groupe qui le contient). 400 si le nom est vide ou déjà pris, ou si le parent dépasserait trois niveaux. 200 groupes au plus.' },
  { call: 'PUT /api/groups/{id}/parent', role: 'Clé d’API requise. Range le groupe dans un autre. Corps JSON : parent_id (null : au premier niveau). 400 si cela formerait une boucle (un groupe dans l’un de ses sous-groupes) ou dépasserait trois niveaux.' },
  { call: 'PATCH /api/groups/{id}', role: 'Clé d’API requise. Renomme le groupe, sans toucher à ses domaines. Corps JSON : name (mêmes règles qu’à la création).' },
  { call: 'PUT /api/groups/{id}/domains', role: 'Clé d’API requise. Change les domaines du groupe. Corps JSON : domain_ids (la liste complète, qui remplace l’ancienne), ou add et remove (les seuls domaines à ajouter et à retirer). Un domaine peut être dans plusieurs groupes. 400 si un identifiant n’est pas un domaine.' },
  { call: 'POST /api/groups/dependencies', role: 'Clé d’API requise. Déclare que group_id dépend de depends_on. Corps JSON : group_id, depends_on, label (facultatif, 120 caractères au plus), required (vrai par défaut). 400 pour un groupe qui dépendrait de lui-même, un doublon, une boucle (le message donne le chemin) ou un groupe inconnu.' },
  { call: 'PATCH /api/groups/dependencies/{id}', role: 'Clé d’API requise. Change label ou required d’une dépendance.' },
  { call: 'DELETE /api/groups/dependencies/{id}', role: 'Clé d’API requise. Supprime une dépendance.' },
  { call: 'PUT /api/groups/{id}/alerts', role: 'Clé d’API requise. Règle les alertes du groupe. Corps JSON, tous les champs facultatifs : down et slow (alerter), down_domain, down_group, slow_domain et slow_group (« any » : un seul suffit, OU. « all » : tous ensemble, ET). 400 si une règle est inconnue.' },
  { call: 'DELETE /api/groups/{id}', role: 'Clé d’API requise. Supprime le groupe, pas ses domaines. Ses sous-groupes remontent au premier niveau.' },
  { call: 'POST /api/subscriptions', role: 'Abonne une adresse aux pannes d’un domaine. En mode privé, un compte n’abonne que sa propre adresse, aux domaines qu’il voit. Corps JSON : email et domain_id, ou email et all: true pour tous les domaines, et language (fr, en, de, es ou pt : la langue des e-mails, celle de la page par défaut). Une adresse nouvelle reçoit un e-mail de confirmation (un au plus toutes les 10 minutes). Réponse : status pending, pending_recent, already ou subscribed.' },
  { call: 'POST /api/subscription/confirm', role: 'Confirme un abonnement. Corps JSON : token.' },
  { call: 'POST /api/subscription/language', role: 'Change la langue des e-mails d’un abonné. Corps JSON : token et language (fr, en, de, es ou pt).' },
  { call: 'POST /api/subscription/unsubscribe', role: 'Arrête les alertes d’un domaine (token, domain_id) ou toutes (token seul). Réponse : l’abonné, ou {"gone": true} s’il ne suit plus rien.' },
  { call: 'PATCH /api/subscribers/{id}', role: 'Clé d’API requise. Autorise les abonnements suspendus d’une adresse, ou retire cette autorisation. Corps JSON : authorized (true ou false).' },
  { call: 'DELETE /api/subscribers/{id}', role: 'Clé d’API requise. Retire un abonné.' },
  { call: 'PUT /api/settings/mail', role: 'Clé d’API requise. Enregistre les réglages d’envoi, qui s’appliquent sans redémarrage. Corps JSON : host, port, user, password, from, public_url, timezone. Un password vide garde l’ancien, sauf si host, port ou user change (code 400, il est à envoyer de nouveau). Il est chiffré avec SECRETS_KEY. DELETE /api/settings/mail efface les réglages : plus aucun e-mail ne part.' },
  { call: 'POST /api/settings/mail/test', role: 'Clé d’API requise. Envoie un e-mail de test. Corps JSON : to, et config (mêmes champs que PUT) pour essayer des réglages sans les enregistrer. Un toutes les 20 secondes au plus. En cas d’échec, la réponse donne la raison fournie par le serveur.' },
  { call: 'PUT /api/settings/alerts', role: 'Clé d’API requise. Enregistre ces réglages (un champ absent reprend sa valeur d’origine). DELETE revient aux valeurs d’origine.' },
  { call: 'POST /api/monitors/alerts', role: 'Clé d’API requise. Règle les alertes de plusieurs URL du site à la fois. Corps JSON : ids, et alert_enabled (pannes) et/ou alert_slow (lenteurs). Réponse : updated, le nombre d’URL modifiées, et ignored, le nombre d’URL d’espace laissées telles quelles.' },
  { call: 'PUT /api/settings/logs', role: 'Clé d’API requise. Règle les journaux sans redémarrage. Un champ absent garde sa valeur. level : none, error, warn, info, debug ou trace. files : single ou split. max_size_mb (1 à 1000), max_files (2 à 50), min_free_unit (percent ou gb) et min_free. DELETE revient aux valeurs d’origine. GET /api/logs/preview?anonymize=1 donne les dernières lignes, GET /api/logs/download?anonymize=1 le zip des fichiers (anonymize=0 pour des journaux bruts).' },
  { call: 'PUT /api/settings/proxy', role: 'Clé d’API requise. Règle le proxy de sortie, sans redémarrage. Corps JSON : enabled, url (http://hôte:port), user, password (chiffré avec SECRETS_KEY, l’ancien est gardé s’il est vide, à envoyer de nouveau si url ou user change), no_proxy, display. DELETE /api/settings/proxy revient aux variables d’environnement (HTTP_PROXY, HTTPS_PROXY, NO_PROXY).' },
  { call: 'POST /api/settings/proxy/test', role: 'Clé d’API requise. Essaie le proxy sans rien enregistrer : il se connecte, demande un tunnel et lit la réponse. Corps JSON facultatif : config (mêmes champs que PUT). Répond ok, status (200, 407, 403…), connect_ms, proxy_ms et message.' },
  { call: 'PUT /api/settings/dns', role: 'Clé d’API requise. Choisit le serveur DNS de toutes les mesures, sans redémarrage. Corps JSON : value (systeme, cloudflare, google ou une IP, vide pour revenir à DNS_SERVER du .env).' },
  { call: 'PUT /api/settings/defaults', role: 'Clé d’API requise. Enregistre les valeurs par défaut de l’ajout d’une URL (mêmes champs que la lecture). Un champ absent d’un POST /api/monitors ou d’un POST /api/probe prend cette valeur. max_redirects (de 1 à 10) limite aussi les contrôles des URL existantes. follow_redirects, measure_scope et max_redirects gardent la valeur enregistrée s’ils sont absents. DELETE /api/settings/defaults revient aux valeurs d’origine.' },
  { call: 'PUT /api/settings/retention', role: 'Clé d’API requise. Règle la conservation des mesures. Corps JSON : raw_days (2 au minimum), hourly_days, daily_days. Un champ absent reprend sa valeur d’origine. Les durées incohérentes sont refusées (400), par exemple des heures gardées moins longtemps que le brut. DELETE revient aux valeurs d’origine.' },
  { call: 'PUT /api/settings/traces', role: 'Clé d’API requise. Durée de conservation des pages gardées des requêtes réussies. Corps JSON : keep_hours (de 1 à 720).' },
  { call: 'POST /api/users', role: 'Clé d’API requise. Crée un compte et envoie l’invitation (lien valable 7 jours). Corps JSON : email et groups (identifiants de groupes d’utilisateurs). Réponse : user, mail_sent et, si l’e-mail n’est pas parti, invite_url (le lien à transmettre). Demande PASSWORD_PEPPER dans le .env (503 sans lui). POST /api/users/{id}/invite renvoie une invitation à un compte qui n’a pas encore de mot de passe.' },
  { call: 'PATCH /api/users/{id}', role: 'Clé d’API requise. Remplace les groupes du compte. Corps JSON : groups. On ne retire pas le dernier administrateur de son groupe. DELETE /api/users/{id} supprime le compte (jamais le dernier administrateur).' },
  { call: 'POST /api/user-groups', role: 'Clé d’API requise. Crée un groupe d’utilisateurs. Corps JSON : name (60 caractères au plus, unique sans tenir compte des majuscules), description et access (liste de {group_id, level}, level valant read ou manage). PATCH /api/user-groups/{id} le modifie (le groupe des administrateurs garde son nom), DELETE /api/user-groups/{id} le supprime (jamais celui des administrateurs).' },
  { call: 'POST /api/spaces/{id}/members', role: 'Admin de l’espace. Invite une adresse. Corps JSON : email et role (user : lit, ou admin : gère les URL et invite). Un compte existant est ajouté tel quel. Sinon, un compte est créé et l’invitation est envoyée (invite_url si l’e-mail n’a pas pu être envoyé). 20 invitations par espace et par jour. PATCH /api/spaces/{id}/members/{user} change le rôle (corps : role), DELETE retire le membre. Le propriétaire reste admin et ne peut pas quitter son espace.' },
  { call: 'PATCH /api/domains/{id}', role: 'Compte qui gère le domaine. Rend le domaine d’un espace public (visible de tous) ou privé (ses membres seulement) : corps JSON is_public. Un domaine du site n’a pas de visibilité (400).' },
  { call: 'GET /api/settings/accounts', role: 'Clé d’API requise. Les réglages des comptes : signup_open (inscription libre), local (par adresse e-mail), google et microsoft (enabled, client_id, secret_set : jamais le secret), max_urls, min_interval, invites_per_day, defaults et mail_configured. PUT /api/settings/accounts les enregistre (un secret vide garde l’ancien, et le secret est chiffré avec SECRETS_KEY).' },
  { call: 'PUT /api/settings/site', role: 'Clé d’API requise. Choisit la page d’accueil du site et sa langue par défaut. Corps JSON, au moins un champ : presentation (true : présentation en mode public, false : liste des domaines en mode interne), private (true : mode privé, qui demande PASSWORD_PEPPER), language (fr, en, de, es ou pt), views (les affichages proposés : liste, grille, ruche, favicons, carte, au moins un) avec default_view (l’un d’eux), dependencies (false : coupe la couche des dépendances de la carte).' },
]
const FIELDS = [
  { name: 'status', role: 'up, degraded, down, nodata ou paused (voir États).' },
  { name: 'uptime_24h', role: 'Disponibilité sur 24 h, en %. null s’il n’y a aucune requête. Pour un domaine : disponibilité du site (page d’accueil).' },
  { name: 'uptime_source', role: 'Domaine seulement. home : uptime_24h vient de la page d’accueil. urls : aucune page d’accueil définie, c’est la moyenne des URL.' },
  { name: 'uptime_urls_24h', role: 'Domaine seulement. Moyenne des disponibilités de toutes ses URL, en %.' },
  { name: 'p95_total_24h', role: 'p95 du temps total sur 24 h, en ms.' },
  { name: 'violations', role: 'Phases au-delà de leur seuil sur la dernière requête (dns, connect, tls, ttfb, download, total).' },
  { name: 'last_check', role: 'Dernière requête : success, status_code, error, dns_ms, connect_ms, tls_ms, ttfb_ms, download_ms, total_ms, size_bytes, tls_expiry, ip, dns_server.' },
]

const PARAMS = [
  { name: 'range', where: 'Toutes les pages', values: '15m, 30m, 1h, 2h, 4h, 6h, 12h, 24h (défaut), 48h, 72h, 7d, 14d, 30d', role: 'Période affichée' },
  { name: 'vue', where: 'Domaines', values: 'liste (défaut), grille, ruche, favicons, carte', role: 'Affichage des domaines (parmi ceux que le site propose)' },
  { name: 'tri', where: 'Domaines (liste)', values: 'domaine, en-ligne, historique, p95, dispo, panne, lente, ou absent : par état', role: 'Colonne qui trie la liste' },
  { name: 'ordre', where: 'Domaines (liste)', values: 'asc (défaut), desc', role: 'Sens du tri' },
  { name: 'page', where: 'Domaines (liste, grille)', values: 'numéro, 1 par défaut', role: 'Page affichée' },
  { name: 'par', where: 'Domaines (liste, grille)', values: '25 (défaut), 50, 100', role: 'Nombre de domaines par page (le dernier choix est mémorisé)' },
  { name: 'domaine', where: 'Domaines', values: 'texte libre', role: 'Ne garde que les domaines dont le nom contient ce texte' },
  { name: 'groupe', where: 'Domaines', values: 'identifiant d\'un groupe', role: 'Ne garde que les domaines de ce groupe (un groupe qui n’existe plus est ignoré)' },
  { name: 'status', where: 'Incidents', values: 'resolved, all', role: 'Incidents résolus, ou tous (défaut : en cours)' },
  { name: 'domain', where: 'Incidents', values: 'identifiant', role: 'Incidents d’un seul domaine' },
  { name: 'data', where: 'URL', values: 'raw', role: 'Graphique de latence en données brutes (toutes les périodes, de 15 min à 30 j)' },
]
</script>

<template>
  <div>
    <header class="intro">
      <h1 class="headline">Documentation</h1>
      <p class="lead muted">
        Ce que mesure l’outil, comment lire chaque écran et comment gérer les URL surveillées.
      </p>
    </header>

    <div class="doc">
      <nav class="toc" aria-label="Sommaire">
        <ul>
          <li v-for="s in SECTIONS" :key="s.id"><a :href="`#${s.id}`">{{ s.label }}</a></li>
        </ul>
      </nav>

      <article class="prose">
        <!-- ------------------------------------------------------------------ -->
        <section id="fonctionnement">
          <h2>Fonctionnement</h2>
          <p>
            L’outil interroge des URL à intervalle régulier et chronomètre chaque étape de la réponse.
            Quatre services travaillent ensemble.
          </p>
          <dl class="defs">
            <dt>Checker</dt>
            <dd>Envoie les requêtes à la fréquence de chaque URL, mesure les phases, enregistre le résultat et ouvre ou ferme les incidents.</dd>
            <dt>Base de données</dt>
            <dd>PostgreSQL. Conserve chaque requête pendant 40 jours (réglable), puis des résumés par heure et par jour.</dd>
            <dt>API</dt>
            <dd>Calcule les états, les statistiques et les courbes à partir de la base.</dd>
            <dt>Interface</dt>
            <dd>
              Affiche ces données et les actualise toutes les 30 secondes. Elle porte aussi l’espace d’administration, qui
              garde l’ajout, la modification et la suppression des URL (voir Administration et mode du site).
            </dd>
          </dl>

          <h3>Domaines et URL</h3>
          <p>
            Chaque URL surveillée appartient à un domaine, déduit de son nom d’hôte :
            <code>example.com</code> et <code>api.example.com</code> sont deux domaines distincts. Le <code>www.</code> du
            début est ignoré : <code>www.example.com</code> et <code>example.com</code> vont dans le même domaine (l’URL
            surveillée, elle, reste celle que vous avez saisie). Une URL déjà surveillée (même adresse, même méthode, même IP imposée) est
            refusée à l’ajout, par l’interface comme par l’API (réponse 409).
            Un domaine apparaît avec sa première URL et disparaît avec sa dernière.
          </p>

          <h3>Les pages</h3>
          <dl class="defs">
            <dt>Domaines</dt>
            <dd>
              <p>
                Tous les domaines, en liste (affichage par défaut), en grille, en ruche, en favicons ou en carte : état, historique,
                p95 et disponibilité sur la période choisie, nombre d’URL en échec ou lentes. Survoler ces deux nombres affiche les URL
                concernées. L’icône du site est affichée entre la pastille d’état et le nom du domaine en liste, en haut à
                droite de la carte en grille.
              </p>
              <p>
                <strong>Groupe.</strong> Quand des groupes existent, un sélecteur à côté de la recherche ne garde que les domaines
                d’un groupe et de ses sous-groupes, dans tous les affichages. Le choix est dans l’adresse (<code>?groupe=</code>). <code>?groupe=aucun</code> garde les domaines qui ne sont dans aucun groupe, et <code>?affichage=groupes</code> passe la liste en affichage par groupe.
              </p>
              <p>
                <strong>Carte.</strong> La liste dessinée en arbre, de gauche à droite : le site, ses groupes et leurs sous-groupes (par
                groupe) ou ses domaines (par domaine), puis les URL de chaque domaine. Chaque point porte la couleur et le symbole de
                son état : coche (en ligne), point d’exclamation (lent), croix (en échec), deux barres (en pause), point
                d’interrogation (sans données), horloge (mesures trop anciennes) et clé bleue (maintenance). L’état d’un groupe suit
                ses règles ET / OU, ses sous-groupes compris. La racine prend l’état le plus grave des domaines de votre périmètre,
                sans appliquer ces règles : elle peut donc être en échec alors que tous les groupes visibles sont en ligne.
                Le bouton « i » de la racine et de chaque groupe ouvre la fenêtre « Pourquoi cet état ? » : l’heure du calcul, la
                règle appliquée, les membres comptés, ceux qui sont en échec ou lents, et ceux que l’affichage masque (branche
                réduite, filtre, recherche, « Sans groupe »). « Afficher » révèle le chemin d’un élément sans changer vos choix,
                « Restaurer ma vue » le masque de nouveau. Faute d’explication tirée des données, la fenêtre indique « Origine
                de l’état non déterminée ».
              </p>
              <p>
                « Tout développer » ouvre toutes les branches, puis devient « Tout réduire ».
                Un clic sur le point d’un groupe ou d’un domaine développe ou réduit sa branche, un clic sur un nom ouvre sa page,
                un clic sur le cadenas ouvre le certificat et la configuration TLS. Une branche réduite garde son nœud et la synthèse
                de son contenu (domaines d’un groupe comptés une seule fois, URL d’un domaine). Une anomalie apparue sous une
                branche réduite ne la déplie pas : un cercle rouge et la mention « nouvelle anomalie » la signalent.
                « Anomalies uniquement » ne garde que les branches qui mènent à une URL en échec, lente ou sans données récentes.
                « Réduire les branches sans anomalie » replie les branches entièrement en ligne et laisse développés les
                chemins vers une anomalie, une maintenance ou une pause, y compris sous un groupe en ligne. « Domaines sans
                groupe » (par groupe) ajoute ceux qui ne sont dans aucun groupe, masqués par défaut. La recherche porte sur les
                groupes et les domaines et garde les groupes qui situent chaque résultat. « Version texte » présente la même
                arborescence en listes, pour le clavier et les lecteurs d’écran.
              </p>
              <p>
                <strong>Dépendances.</strong> Par groupe, « Afficher les dépendances » dessine les dépendances déclarées par
                l’administration entre groupes : A → B signifie « A dépend de B », et l’impact potentiel se propage de B vers A.
                Une flèche en tirets est indispensable, en pointillés facultative. Un losange violet et une mention (« risque lié à
                Authentification », « dépendance indirecte à examiner ») signalent qu’une dépendance directe ou indirecte est en
                échec, lente ou sans données récentes. Cette annotation ne remplace jamais l’état mesuré du groupe et ne change ni
                les incidents ni les alertes. L’explication d’un groupe donne le chemin (Boutique → API → Authentification) et les
                groupes qu’il peut toucher. « Seulement celles du groupe expliqué » limite les flèches à ce groupe.
              </p>
              <p>
                <strong>Affichages.</strong> L’administration choisit ceux que le site propose et celui par défaut (Paramètres >
                Site public > Affichages), et peut remettre à zéro les choix des comptes. Chaque compte masque ensuite ceux qu’il ne
                veut pas voir dans « Mon compte > Affichages ».
              </p>
              <p>
                <strong>Tri.</strong> Par défaut, la liste met en tête les domaines en échec, puis lents, puis sans données,
                chacun par ordre alphabétique, comme la grille et la ruche. Un clic sur l’en-tête d’une colonne trie les
                domaines, un second clic inverse le sens. « En ligne » trie sur la part des URL en ligne, « Historique » sur
                le nombre de périodes avec des échecs ou une lenteur. Dans la barre de gauche, « en échec » et
                « lentes » mènent à cette liste.
              </p>
              <p>
                <strong>Pages.</strong> En liste et en grille, les domaines s’affichent par pages de 25, 50 ou 100, au choix
                sous la liste.
              </p>
              <p>
                <strong>Ruche.</strong> Les domaines sont rangés dans une grande alvéole qui grandit avec leur nombre : une
                alvéole par domaine, avec ses deux premières lettres. Elle se remplit de haut en bas, ligne par ligne : les
                domaines en difficulté sont en haut à gauche. L’intérieur est vert tant que le site répond, le contour est
                rouge si une URL au moins est en échec, jaune si une URL au moins est lente (un échec l’emporte sur une
                lenteur), gris sans données ou en pause. La disponibilité sur la période choisie est écrite sous les lettres. Survoler une
                alvéole affiche l’état de l’instant : disponibilité, URL en ligne, en échec, lentes, p95, certificat, et
                l’historique de la période, comme en liste. Sur téléphone, la ruche tient entière dans la largeur. Quand les
                alvéoles sont petites, <strong>Agrandir</strong> les grossit et <strong>Vue entière</strong> revient à
                l’ensemble. Toucher une alvéole affiche son nom, son état, sa disponibilité et <strong>Ouvrir la fiche</strong>
                (dans une ruche dense, le premier toucher l’agrandit aussi).
              </p>
              <p>
                <strong>Favicons.</strong> Tous les domaines sont réunis dans un grand rectangle : chaque domaine y est
                représenté par l’icône de son site, sur une tuile claire estompée. Le contour est vert quand toutes les URL
                sont en ligne, rouge (une URL au moins en échec) ou jaune (une URL au moins lente) avec une lueur en cas de
                problème. Un domaine en pause est grisé. Comme dans la ruche, les domaines en difficulté sont en haut à
                gauche. Survoler une icône affiche le nom du domaine et les mêmes chiffres et historique que la ruche. Un clic ouvre sa
                page. Sans icône, la tuile affiche les deux premières lettres du nom.
              </p>
            </dd>
            <dt>Domaine</dt>
            <dd>
              Chaque URL du domaine avec le détail de sa dernière requête, et la latence p95 des URL comparées sur un même
              graphique, même pour une seule URL. Sous les courbes, des barres comptent par période les requêtes en échec
              (rouge) et les requêtes lentes (jaune) de toutes les URL du domaine.
            </dd>
            <dt>URL</dt>
            <dd>
              Indicateurs, latence par phase, dernière requête, configuration (avec le compte à rebours du prochain
              contrôle), erreurs, taille de la réponse et journal des requêtes, avec export CSV (voir Gérer les URL, Exporter). Si le prochain contrôle tarde
              au-delà du délai maximum, la page le signale : le checker est peut-être arrêté.
            </dd>
            <dt>Incidents</dt>
            <dd>Pannes et lenteurs, filtrables par état, par domaine et par période.</dd>
            <dt>Rapport</dt>
            <dd>
              Deux scripts, en Python et en PowerShell, qui relèvent par l’API la disponibilité et les mesures de tous les
              domaines et de toutes les URL (hier et le mois précédent), en CSV pour Power BI ou un tableur, avec la marche
              à suivre pour en faire un rapport. Voir la page <NuxtLinkLocale to="/rapport">Rapport</NuxtLinkLocale>.
            </dd>
            <dt>Administration</dt>
            <dd>
              Un espace à part, protégé par un mot de passe et une adresse secrète : tableau de bord, gestion des URL,
              groupes de domaines, alertes par e-mail (envoi, e-mail de test, abonnés) et paramètres du site. Il n’est lié depuis aucune page
              publique.
            </dd>
          </dl>

          <h3>Période et actualisation</h3>
          <p>
            Le sélecteur en haut de page propose 13 périodes, de 15 minutes à 30 jours. La période choisie s’applique à
            toutes les vues des domaines (liste, grille, ruche, favicons, groupes), à la page d’un domaine et à celle d’une
            URL, aux graphiques, aux historiques et à la liste des incidents. Disponibilité et p95 portent partout sur
            cette même période. L’état (en ligne, en échec, lente) reste celui de la dernière mesure. Quand une partie des
            mesures brutes de la période a été purgée, le p95 d’un domaine affiche « — » : il ne se déduit pas des résumés
            par heure.
          </p>
          <p>
            Les données se rafraîchissent toutes les 30 secondes. Cliquer sur « Mis à jour il y a… » suspend
            l’actualisation. Cliquer de nouveau la relance.
          </p>
          <p>
            Un bandeau en haut des pages prévient quand les chiffres ne sont plus à jour : en rouge quand le checker
            n’envoie plus de battement depuis 3 minutes (les mesures sont interrompues), en ambre quand son réseau est
            interrompu. Il disparaît de lui-même au retour à la normale.
          </p>

          <h3>Liens directs</h3>
          <p>
            Les filtres sont repris dans l’adresse de la page : un lien copié rouvre exactement le même affichage.
            Par exemple <code>/?vue=grille&amp;domaine=wiki&amp;range=7d</code> ou <code>/incidents?status=all</code>.
          </p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Paramètre</th><th>Page</th><th>Valeurs</th><th>Effet</th></tr></thead>
              <tbody>
                <tr v-for="p in PARAMS" :key="p.name + p.where">
                  <td><code>{{ p.name }}</code></td><td>{{ p.where }}</td><td class="muted">{{ p.values }}</td><td>{{ p.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="etats">
          <h2>États</h2>
          <p>Chaque URL est dans l’un de ces six états, recalculé à chaque requête.</p>
          <ul class="states">
            <li v-for="s in STATES" :key="s.status">
              <StatusDot :status="s.status" label />
              <span>{{ s.rule }}</span>
            </li>
          </ul>
          <p>
            Un domaine prend l’état le plus grave de ses URL. Il n’est « en maintenance » ou « en pause » que si aucune de ses URL n’est dans un autre état plus défavorable (échec, lenteur, sans données, en ligne).
          </p>

          <h3>Barres d’historique</h3>
          <p>
            Chaque barre représente une tranche de temps. Survoler une barre affiche l’heure et le nombre de requêtes.
          </p>
          <ul class="swatches">
            <li><span class="sw" style="background: var(--down)" aria-hidden="true" />Au moins une requête en échec</li>
            <li><span class="sw" style="background: var(--degraded)" aria-hidden="true" />Au moins une requête au-delà d’un seuil</li>
            <li><span class="sw" style="background: var(--up)" aria-hidden="true" />Toutes les requêtes normales</li>
            <li><span class="sw" style="background: var(--maint)" aria-hidden="true" />Maintenance, planifiée ou détectée</li>
            <li><span class="sw" style="background: var(--nodata-soft)" aria-hidden="true" />Aucune requête</li>
          </ul>
          <p>
            Une tranche qui mêle plusieurs résultats partage sa case en proportion des contrôles, sans indiquer leur ordre.
            Pendant une maintenance planifiée, tout est violet, avec ou sans mesure : un HTTP 503 y compte en maintenance, pas
            en échec. Le détail de la tranche donne le nombre de requêtes en échec.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="requete">
          <h2>Une requête, phase par phase</h2>
          <p>
            Une requête HTTPS passe par cinq étapes successives. L’outil mesure chacune séparément : c’est ce
            qui permet de savoir si la lenteur vient du réseau, du chiffrement ou du serveur.
          </p>
          <figure class="example">
            <Waterfall :check="exampleCheck" :monitor="exampleMonitor" />
            <figcaption class="muted">Exemple : seul le TTFB dépasse son seuil de 100 ms, le serveur met trop de temps à répondre.</figcaption>
          </figure>

          <ol class="phases">
            <li v-for="p in PHASES" :key="p.key">
              <span class="phase-name"><span class="sw" :style="{ background: p.color }" aria-hidden="true" />{{ p.label }}</span>
              <span v-if="p.key === 'dns'">
                Traduction du nom de domaine en adresse IP, auprès du serveur DNS configuré (Cloudflare 1.1.1.1 par défaut, Google,
                celui de la machine ou celui de l’entreprise).
                Une valeur élevée désigne le serveur DNS ou la configuration de la zone.
              </span>
              <span v-else-if="p.key === 'connect'">
                Ouverture de la connexion TCP (SYN / SYN-ACK). Reflète surtout la distance réseau jusqu’au serveur.
              </span>
              <span v-else-if="p.key === 'tls'">
                Négociation du chiffrement HTTPS. Nulle pour une adresse en HTTP. Augmente avec la charge du serveur
                ou une chaîne de certificats longue.
              </span>
              <span v-else-if="p.key === 'ttfb'">
                <em>Time To First Byte</em> : de la fin de l’envoi de la requête au premier octet reçu. Il comprend le
                trajet aller-retour, les intermédiaires (CDN, proxy inverse) et le travail du serveur (application, base de
                données) : une valeur élevée désigne souvent le serveur, sans le prouver à elle seule. Une réponse provisoire
                (<code>103 Early Hints</code>) compte comme premier octet : l’attente de la réponse finale passe alors dans
                le téléchargement.
              </span>
              <span v-else>
                Du premier au dernier octet lu de la réponse. Dépend de la taille de la page et du débit. La lecture
                s’arrête à la taille maximale de l’URL (10 Mio par défaut), et la mesure avec elle. La taille relevée est
                celle de la réponse lue, après décompression : pas le trafic réseau.
              </span>
            </li>
          </ol>
          <p>
            Le <strong>temps total</strong> est mesuré à part, du début à la fin de la requête. Chaque requête ouvre une
            connexion neuve : DNS, connexion et TLS sont donc mesurés à chaque fois, comme pour un premier visiteur (les
            caches DNS et CDN restent possibles). La somme des phases en est très proche sans lui être toujours égale :
            l’envoi de la requête (un gros corps en POST, par exemple) et de petits intervalles entre deux phases
            n’appartiennent à aucune phase. Quand l’URL suit les redirections, « Périmètre de la mesure » décide des requêtes
            comptées : le parcours complet, où chaque phase additionne toutes les étapes, ou la requête finale uniquement.
            Dans la liste « Requêtes » d’une URL, la mention « 2 redirections » donne la part des redirections et celle de la
            requête finale.
            L’IP et le code relevés sont ceux de la dernière requête. Une phase qui n’a pas eu lieu affiche « — » : pas de
            DNS avec une IP imposée, pas de TLS en HTTP.
          </p>
          <p>
            <strong>Derrière un proxy</strong> (Paramètres > Surveillance > Proxy), le DNS mesuré est celui du nom du proxy (c’est lui
            qui résout le site) et la connexion est la connexion TCP au proxy. En HTTPS, le proxy répond ensuite à la demande
            <code>CONNECT</code> : ce temps est une phase de plus, <strong>Proxy</strong>, entre la connexion et le TLS. Elle va de la fin de
            la connexion au proxy à la fin des en-têtes de sa réponse : envoi de la demande, travail du proxy (il résout le nom du
            site et s’y connecte, sans que ces temps soient séparés) et réponse. Avec un proxy en <code>https://</code>, la négociation
            TLS avec le proxy en fait partie, et la phase TLS reste celle du site. Le seuil TCP s’applique à la connexion et
            au proxy ensemble. Le test du proxy dans l’administration mesure de la même façon, vers <code>example.com:443</code>.
            L’affichage se choisit dans l’administration : <em>détaillé</em> (la connexion au proxy et sa réponse comme deux phases),
            <em>Proxy</em> (une seule phase qui réunit les deux. Sur une moyenne, seule la connexion des requêtes passées par le
            proxy la rejoint) ou <em>aucun</em> (tout est dans une phase nommée Connexion). Les deux temps sont toujours enregistrés :
            changer d’affichage ne perd rien. La phase Proxy n’apparaît dans un graphique ou un tableau que si ses données en ont un.
            Pour comparer des périodes, l’affichage détaillé est le plus sûr.
          </p>

          <h3>Également relevé</h3>
          <dl class="defs">
            <dt>Code HTTP</dt><dd>Code de la réponse (200, 301, 404, 503…).</dd>
            <dt>Taille</dt><dd>Octets reçus, lus jusqu’à 10 Mio au maximum.</dd>
            <dt>Adresse IP</dt><dd>Adresse du serveur contacté (dernier saut en cas de redirection). Elle est suivie de « résolue par le DNS », ou de « imposée, sans DNS » quand l’URL a une IP à contacter, ou « sans résolution DNS » quand l’adresse est écrite dans l’URL.</dd>
            <dt>Serveur DNS</dt><dd>Serveur qui a répondu à la résolution.</dd>
            <dt>Certificat</dt><dd>Hôte et date d’expiration du certificat HTTPS qui prend fin le premier, parmi l’adresse de l’URL et les destinations de ses redirections. Affichée en orange puis en rouge sous des seuils réglables dans l’administration (30 et 7 jours par défaut).</dd>
            <dt>Certificat et TLS</dt>
            <dd>
              Une fois par jour, et aussitôt qu’une mesure voit un certificat d’une autre empreinte, le checker inspecte l’hôte de
              chaque URL https, par le même chemin que la mesure (DNS, IP imposée, proxy) : quelques négociations TLS, sans requête
              HTTP. Un cadenas à côté du nom du domaine (liste, grille, page du domaine, carte) et sur la fiche d’une URL le
              résume : rouge si un certificat est en défaut, refusé par un contrôle ou sous le seuil rouge, jaune pour une faiblesse réelle (TLS 1.0 ou
              1.1, RC4, 3DES, clé ou signature faible) ou sous le seuil orange, vert sinon. Un clic ouvre le détail, hôte par hôte
              : le résumé de la chaîne, chaque certificat (validité, émis par, émis pour, noms couverts, empreinte SHA-256,
              signature, clé), la version et la suite négociées, les versions acceptées et les constats. Les suites CBC,
              l’échange de clé RSA et l’absence de TLS 1.3 sont notés sans colorer le cadenas : la plupart des serveurs les
              gardent pour les anciens clients, et les navigateurs négocient de toute façon une suite moderne. Ne sont pas cherchées les failles d’implémentation
              (ROBOT, POODLE-TLS, Heartbleed) ni la compression TLS, qui demandent un scanner dédié. Les changements de certificat
              sont conservés un an. Les hôtes où mènent les redirections ne sont pas inspectés : les contrôles relèvent leur
              certificat au passage (émetteur, date de fin, empreinte), sans requête de plus. Un changement d’autorité (Let’s Encrypt → une autre) envoie une alerte de certificat, un
              simple renouvellement par la même autorité est seulement noté.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="reussite">
          <h2>Réussite ou échec</h2>
          <p>Une requête réussit si les trois conditions sont remplies :</p>
          <ul>
            <li>la réponse arrive avant le délai maximum de l’URL (10 s par défaut).</li>
            <li>le code HTTP est celui attendu : n’importe quel 2xx ou 3xx par défaut, ou un code précis si l’URL en impose un.</li>
            <li>le texte attendu, s’il est défini, figure dans la réponse.</li>
          </ul>
          <p>
            Sinon elle échoue, avec un message qui en donne la raison : <code>statut 503</code>, texte attendu
            introuvable, délai dépassé, nom de domaine inconnu, connexion refusée, certificat invalide…
            Les redirections sont suivies, 9 au maximum par défaut (réglable de 1 à 10 dans les valeurs par défaut de
            l’administration), sauf si l’option est désactivée : un code 3xx compte
            alors comme une réponse normale. L’identifiant, les en-têtes et le corps définis pour l’URL ne sont envoyés
            qu’avec le même protocole, le même hôte et le même port.
          </p>
          <p>
            Une requête sans réponse (délai dépassé, connexion qui n’aboutit pas, connexion refusée…) garde les temps
            des phases atteintes. Celle où elle s’est arrêtée est en rouge, marquée « interrompue » si le délai maximum est
            atteint, « en erreur » sinon. Les phases qui n’ont pas été atteintes restent à « — ».
          </p>
          <p>
            Les requêtes se présentent comme un navigateur (Chrome sous Windows, HTTP/2) : <code>User-Agent</code>,
            <code>Accept</code>, <code>Accept-Language</code>, <code>Sec-Ch-Ua*</code> et <code>Sec-Fetch-*</code>.
            Sans cela, certains sites répondent 403 ou 429 à un outil de surveillance. Les en-têtes propres à une URL
            (champ <code>headers</code> de l’API) remplacent ceux-là. Certains sites (eBay, par exemple) bloquent quand
            même toute requête automatique vers leurs pages : surveillez alors une page légère, comme
            <code>/robots.txt</code>, qui indique tout autant que le site est en ligne.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="indicateurs">
          <h2>Indicateurs</h2>
          <p>
            Les indicateurs ci-dessous (moyennes par phase, médiane, p95, p99, minimum, maximum) ne portent que sur les
            requêtes réussies : une requête en échec n’a pas de durée significative. Les graphiques, eux, montrent aussi les
            requêtes en échec dont une durée a été mesurée (réponse 503 ou 403, délai dépassé pendant le DNS…), pour voir
            ce qui s’est passé.
          </p>
          <p>
            La disponibilité est une part des <strong>requêtes faites</strong>, pas du temps écoulé : deux requêtes réussies dans
            une journée font 100 %. Le nombre de requêtes (« Échecs : 3 / 1 440 ») dit sur combien de mesures elle repose, et un
            incident plus court que l’intervalle de l’URL peut passer entre deux requêtes. Pour un engagement de service sur la
            durée, il faut convenir à part de l’écart maximal admis entre deux mesures. 100 % et 0 % sont réservés aux
            valeurs exactes : un échec sur 43 200 requêtes s’affiche « &gt; 99,99 % », jamais « 100 % ».
          </p>
          <dl class="defs">
            <dt>Disponibilité</dt>
            <dd>
              Part des requêtes réussies (sur la page d’une URL, sans celles en maintenance, comptées à part : voir plus bas). Pour un domaine, deux chiffres : la <strong>disponibilité du site</strong>, celle de sa page
              d’accueil (l’URL marquée comme telle dans l’administration, une seule par domaine), répond à « le site est-il ouvert ? ». La
              <strong>disponibilité moyenne des URL</strong> montre l’état de l’ensemble. Une page secondaire en échec baisse
              la seconde, pas la première : elle apparaît dans les colonnes En échec et Lente. Sans page d’accueil définie,
              le site prend la moyenne des URL, et la page du domaine le précise. Chaque URL pèse autant, quelle que soit sa
              fréquence. La disponibilité globale (barre de gauche) est la moyenne des disponibilités des sites. Sous elle, un anneau montre la part des URL en échec (rouge), lentes (ambre), en ligne (vert) et sans données (gris), avec au centre le nombre d’URL à surveiller.
            </dd>
            <dt>Disponibilité observée</dt>
            <dd>
              La sonde fait des contrôles ponctuels : la disponibilité repose sur les contrôles effectués, et une interruption
              entre deux contrôles peut passer inaperçue. Exemple : deux contrôles ont réussi, à 10 h 00 et à 10 h 01. Un
              redémarrage entre 10 h 00 min 20 s et 10 h 00 min 28 s n’a pas été vu : le taux de succès observé est de 100 %
              sur ces deux contrôles, et l’état du service entre eux reste inconnu. Une fréquence plus élevée réduit ces
              angles morts sans prouver une continuité absolue. Un code HTTP 200 n’est pas à lui seul un succès : le contrôle
              vérifie aussi le texte, les en-têtes et le délai attendus, et une page de maintenance peut répondre 200.
              L’absence de données ne vaut ni panne ni disponibilité.
            </dd>
            <dt>Indisponibilité</dt>
            <dd>Part des requêtes en échec (code inattendu, délai dépassé, texte attendu absent…).</dd>
            <dt>Maintenance</dt>
            <dd>
              Part des requêtes où le site a répondu avec le mot de maintenance de l’URL (champ « Réponse attendue »). Ni
              disponibles, ni indisponibles (une page de maintenance peut répondre 200) : la disponibilité, l’indisponibilité et la maintenance font ensemble 100 % des requêtes.
              Elle est comptée dans les mesures brutes et dans les résumés par heure et par jour. Les résumés faits avant cette
              version ne la comptaient pas : pour une période qui en lit, elle s’affiche « Inconnue », et ces requêtes comptent
              comme disponibles.
            </dd>
            <dt>Maintenance planifiée</dt>
            <dd>
              Un contrôle réalisé pendant une plage compte en maintenance, quel que soit son résultat : un HTTP 503 n’est pas
              compté comme un échec. Son code et son erreur restent enregistrés et visibles. Les latences des réponses réussies
              se calculent comme d’habitude. Si les contrôles sont suspendus, aucune mesure n’est créée : la plage ne compte ni
              comme disponible ni comme indisponible, et la couverture de la collecte ne les attend pas.
            </dd>
            <dt>Médiane</dt><dd>La moitié des requêtes est plus rapide, l’autre moitié plus lente.</dd>
            <dt>Moyenne</dt><dd>Somme des temps divisée par le nombre de requêtes. Un seul pic la tire vers le haut.</dd>
            <dt>Moyenne tronquée</dt>
            <dd>
              Moyenne après avoir écarté les 5 % de requêtes les plus lentes. Elle ignore les pics isolés.
              En dessous de 20 requêtes, 5 % fait moins d’une requête : elle égale alors la moyenne.
            </dd>
            <dt>p95</dt>
            <dd>
              95 % des requêtes sont plus rapides que cette valeur. Elle décrit les cas défavorables, ceux que
              ressent un visiteur sur vingt.
            </dd>
            <dt>Valeurs estimées (≈)</dt>
            <dd>
              Au-delà des mesures brutes (40 jours par défaut), une période se lit dans les résumés par heure et par jour.
              Les moyennes, le minimum, le maximum et les comptes restent exacts. Le p95 et la moyenne tronquée deviennent la
              moyenne pondérée de ceux de chaque résumé : une estimation, précédée de « ≈ », qui peut sous-estimer une
              lenteur concentrée sur quelques heures (six requêtes lentes un seul jour sur deux font un p95 réel de
              1 010 ms, estimé à 510 ms). La médiane et le p99 ne s’affichent plus. Un résumé se lit en entier : une
              période qui commence ou finit en cours d’heure (ou de jour) compte l’heure entière si elle commence dans la
              période, pas du tout sinon.
            </dd>
            <dt>Période de calcul</dt>
            <dd>
              Quand les mesures brutes sont purgées, une période se lit dans des résumés lus en entier : la période
              réellement analysée peut alors différer de la période demandée. La page d’une URL le signale par le bouton
              « Période de calcul » au-dessus des indicateurs, seulement quand les bornes diffèrent de la demande. Il donne la période
              demandée, la période effectivement analysée et la résolution (mesures brutes, résumés d’une heure, résumés d’un
              jour). Exemple : une heure entière en échec (60 requêtes, 00:00–01:00) suivie d’une heure entière réussie
              (60 requêtes, 01:00–02:00). Demandée de 00:30 à 01:30, la période donne 50 % tant que les mesures brutes
              existent, avec les bornes demandées. Une fois purgées, seul le résumé de 01:00 à 02:00 commence dans la
              période : la disponibilité est de 100 %, sur la période analysée 01:00–02:00. Le calcul est le même, c’est
              la population qui n’est plus la même : à lire avec ces bornes. Une période mêlant plusieurs résolutions
              (jours, puis heures, puis mesures brutes) est détaillée segment par segment. L’absence de mesures dans une
              tranche ne déplace pas les bornes. Les graphiques, découpés en tranches entières, ne sont pas concernés.
              Les dates sont celles du fuseau et du format de votre navigateur. L’API les renvoie en UTC.
            </dd>
            <dt>p99</dt><dd>Seule une requête sur cent est plus lente.</dd>
            <dt>Minimum, maximum</dt><dd>La requête la plus rapide et la plus lente.</dd>
            <dt>Échecs</dt><dd>Requêtes en échec sur le nombre total de requêtes de la période.</dd>
            <dt>Taille de la réponse</dt>
            <dd>
              Taille moyenne et sa variation entre le début et la fin de la période. Une chute brutale signale
              souvent une page d’erreur servie avec un code 200.
            </dd>
          </dl>
          <aside class="note">
            <p><strong>p95 ou moyenne tronquée ?</strong></p>
            <p>
              Sur 100 requêtes, le p95 est la 95<sup>e</sup> plus rapide : une valeur haute, au-dessus de la moyenne.
              La moyenne tronquée fait la moyenne des 95 plus rapides : elle reste proche de la moyenne, sans les pics.
              Le premier indique jusqu’où le temps de réponse peut monter, la seconde le temps de réponse habituel.
            </p>
          </aside>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="graphiques">
          <h2>Graphiques</h2>
          <dl class="defs">
            <dt>Tranches</dt>
            <dd>
              Sur une période, les requêtes sont regroupées en tranches de durée ronde (1 min, 5 min, 1 h…) pour
              afficher environ 120 points. Une tranche n’est jamais plus courte que la fréquence de l’URL.
            </dd>
            <dt>Minimum, Moyenne, Maximum</dt>
            <dd>
              Moyenne affiche les phases empilées, en aires. Minimum et Maximum tracent le temps total de la
              requête la plus rapide et la plus lente de chaque tranche. Les trois se combinent. Une tranche qui contient
              des requêtes en échec avec une durée mesurée (réponse 503, délai dépassé…) les compte : une panne
              ne laisse pas de trou dans la courbe, elle la fait monter.
            </dd>
            <dt>Maintenance</dt>
            <dd>
              La courbe ne s’interrompt pas pendant une maintenance, détectée ou planifiée : les phases mesurées restent
              dessinées, et l’infobulle indique « Mesuré pendant une maintenance ». Quand une tranche mêle des requêtes en
              maintenance détectée et d’autres requêtes mesurées, la courbe ne montre que les autres. Les durées des réponses
              de maintenance détectée ne servent qu’à la courbe : elles n’entrent dans aucun indicateur, export ni alerte. Une
              plage qui suspend les contrôles n’a aucune mesure : la courbe y reste vide.
            </dd>
            <dt>p95 et moyenne tronquée</dt>
            <dd>
              Tracés seulement quand chaque tranche contient assez de requêtes : période de 24 h ou plus, URL
              contrôlée au moins une fois par minute, et pas quand Minimum et Maximum sont affichés ensemble.
            </dd>
            <dt>Données brutes</dt>
            <dd>
              Sur toutes les périodes, de 15 min à 30 j : une requête, un point, sans regroupement ni moyenne. C’est l’un ou
              l’autre : choisir Minimum, Moyenne ou Maximum quitte les données brutes, et choisir les données brutes décoche ces
              trois boutons. Une requête sans réponse (délai dépassé…) montre les phases atteintes, pour
              voir où elle a bloqué, comme en mode moyenné. Le graphique couvre toute la période choisie, et le choix est
              gardé dans l’adresse (<code>?data=raw</code>). Les longues périodes chargent plus de points : à une requête par
              minute, 30 j en comptent environ 43 000 (17 Mo). À une requête toutes les 10 secondes, 30 j en comptent
              259 000 (100 Mo) : prévoyez une bonne connexion. Au-delà de 4 000 points à l’écran, seuls le minimum et le
              maximum réels de chaque colonne de pixels sont tracés, la courbe garde donc tous ses pics. Quand il manque des mesures,
              la courbe s’interrompt.
            </dd>
            <dt>Agrandir une période</dt>
            <dd>
              Faites glisser horizontalement sur le graphique de latence d’une URL, à la souris ou au doigt, pour n’afficher que
              cette plage. Vous pouvez recommencer dans la plage obtenue. En haut à gauche du graphique, « Zoom précédent » (flèche) revient à la plage précédente,
              « Réinitialiser le zoom » (cadre) à toute la période. Au clavier, « Choisir une plage au clavier » apparaît quand il reçoit
              le focus, juste avant le graphique. En mode moyenné, la plage s’aligne sur des tranches entières. Le zoom
              ne relit pas la base et ne change ni la période choisie, ni l’adresse, ni les autres graphiques. La barre
              d’historique garde toute la période et encadre la plage affichée. Changer de période ou d’URL efface le zoom.
            </dd>
            <dt>Déplacer et étirer la plage</dt>
            <dd>
              Sur la fiche d’une URL, ce cadre se saisit, à la souris ou au doigt. Faites glisser son centre pour déplacer la
              plage sans changer sa durée, ou l’une de ses deux poignées pour ne changer que son début ou sa fin. Le graphique
              suit pendant le geste, et les statistiques sont calculées au relâchement. « Zoom précédent » revient à l’état
              d’avant le geste entier, et la touche Échap abandonne un geste en cours. Au clavier, le centre et les deux poignées
              reçoivent le focus : les flèches avancent d’une case de la barre, de dix avec Maj, Origine et Fin vont jusqu’aux
              bords. Le cadre ne s’aligne pas sur les cases. Un zoom vertical réglé à la main garde le même plafond pendant et
              après le geste.
            </dd>
            <dt>Statistiques de la sélection</dt>
            <dd>
              Sous un graphique agrandi : nombre de contrôles, échecs, puis en données brutes minimum, moyenne, maximum,
              médiane et p95 de la plage affichée. La plage comprend son début et exclut sa fin. Les durées portent sur les
              contrôles réussis, hors maintenance, et suivent le filtre par code (2xx, 5xx…). Sans contrôle retenu, une
              durée affiche « — ». En mode moyenné, seuls les nombres sont exacts : les durées demandent les données brutes. Si le
              cadre de la barre coupe une tranche, les nombres portent sur les tranches touchées et sont précédés de « ≈ ». Le titre donne la durée
              sélectionnée et la dernière ligne, le premier et le dernier contrôle réellement exploités. Le « i » à côté du titre détaille les bornes,
              les comptes et les règles de calcul.
            </dd>
            <dt>Zoom vertical</dt>
            <dd>
              La glissière grise à droite du graphique abaisse le haut de l’axe : en la descendant, on zoome sur la base, jusqu’à 5 ms en haut de l’axe. L’axe suit les séries affichées : en isolant une phase dans la légende, il part de cette phase.
              Un délai dépassé isolé (10 s) n’écrase plus les requêtes normales : il sort du cadre, et l’infobulle garde sa
              valeur exacte. Pour tout afficher, remonter la glissière ou double-cliquer dessus.
            </dd>
            <dt>Survol</dt>
            <dd>
              Une ligne verticale suit la souris et un point marque la mesure : en haut de la pile des phases (le temps
              total), et sur chaque courbe affichée. L’infobulle donne la date et toutes les valeurs de ce moment.
            </dd>
            <dt>Légende</dt>
            <dd>
              Survoler un élément le met en avant. Cliquer n’affiche plus que lui. Cliquer sur d’autres les
              ajoute, cliquer de nouveau les retire. Le comportement est le même sur la page d’un domaine. Le bouton
              « ? » à droite de la légende ouvre l’aide du graphique : les cinq phases et ce que chaque courbe représente.
            </dd>
            <dt>Ligne orange</dt><dd>Seuil du temps total, s’il est défini.</dd>
            <dt>Trait « Périmètre modifié »</dt>
            <dd>
              Le périmètre de la mesure a été modifié à ce moment. La courbe s’y interrompt, car les durées de part et d’autre ne
              couvrent pas les mêmes requêtes.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="incidents">
          <h2>Seuils et incidents</h2>
          <p>
            Chaque URL peut avoir un temps maximum par phase et pour le total. Un seuil laissé vide n’est pas
            surveillé. Le réglage « Incident après N contrôles consécutifs » évite de réagir à un échec ou à un ralentissement isolé.
          </p>
          <dl class="defs">
            <dt>Panne</dt><dd>S’ouvre après N échecs de suite. Se ferme à la première réussite.</dd>
            <dt>Lenteur</dt><dd>S’ouvre après N requêtes réussies de suite au-delà d’un seuil. Se ferme à la première requête normale. Sans seuil Total, une URL qui alerte sur les lenteurs est comparée à son temps habituel (médiane et écart de ses 7 derniers jours, recalculés chaque heure, sans alerte avant 24 h de mesures).</dd>
            <dt>Maintenance</dt><dd>Si la réponse contient le mot de maintenance de l’URL (« Réponse attendue »), ni incident ni alerte : les incidents ouverts restent inchangés, et la page reçue est conservée. Ses durées ne comptent dans aucune moyenne ni aucun p95 (la page de maintenance répond vite et ne dit rien de la vitesse du site), mais la courbe les dessine (voir Graphiques). Dans les indicateurs d’une URL, la requête compte dans la part « Maintenance » : ni disponible, ni indisponible.</dd>
            <dt>Maintenance planifiée</dt><dd>Pendant la plage, ni incident, ni alerte de panne ou de lenteur, ni message de rétablissement pour cette URL, et rien n’est renvoyé après coup. Les incidents déjà ouverts le restent jusqu’à une nouvelle mesure qui permet de conclure. Les alertes de certificat, de nom de domaine et de plateforme ne sont pas coupées. Les requêtes de la plage ne déclenchent pas d’incident de groupe, mais la panne d’une autre URL du groupe alerte normalement.</dd>
          </dl>
          <p>
            Chaque URL a deux cases dans la liste d’administration : <strong>Panne</strong> et <strong>Lenteur</strong>.
            Celles du haut de la liste les règlent pour toutes les URL affichées. Les réglages communs (sensibilité des
            lenteurs, seuils orange et rouge des certificats) sont dans Paramètres > Notifications > Alertes.
          </p>
          <p>
            Le début d’un incident est l’heure du premier échec observé de la série, et sa fin celle du premier contrôle réussi
            après lui. Entre deux contrôles, l’état du site reste inconnu. Une URL n’a qu’un incident
            ouvert à la fois, et aucun si ses alertes sont désactivées. Mettre une URL en pause ferme son
            incident en cours.
          </p>
          <p>
            Entre le premier échec et le N-ième, l’URL est déjà « en échec » partout (pastille rouge : son dernier contrôle a échoué), mais
            sans incident ni e-mail : la panne n’est confirmée qu’au N-ième. La page de l’URL, la fenêtre « En échec » et la page Incidents l’indiquent : « Pas encore d’incident :
            1 échec consécutif sur 3 ». La cause est donnée à côté : l’étape où la requête s’est arrêtée, ou ce que veut
            dire le code reçu quand toutes les phases ont abouti (403 : accès refusé, souvent un filtrage des robots).
          </p>
          <p>
            La cloche, en haut à droite, liste les derniers incidents. Un nouvel incident fait aussi apparaître une
            fenêtre pendant 8 secondes : rouge pour une panne, jaune pour une lenteur. Elle se met en pause tant que la
            souris est dessus. Chaque notification se marque comme lue, une par une ou toutes ensemble. Cet état est
            gardé dans le navigateur utilisé, pas partagé entre les personnes ni entre les appareils.
            « Voir toutes les notifications » ouvre la page <NuxtLinkLocale to="/notifications">Notifications</NuxtLinkLocale> : tous les incidents (pannes et lenteurs, d’URL et de groupes) avec le nombre de non lues, un filtre par catégorie, « Tout marquer comme lu » et « Tout supprimer » (sur la catégorie affichée), la suppression d’une seule notification, et un affichage qui se déroule au fil du défilement. Les notifications lues ou supprimées sont mémorisées dans ce navigateur. Pour un compte connecté, décocher la case « Aussi tout ce qui est public » (dans la page et dans la cloche) limite les notifications aux incidents des domaines de ses espaces.
          </p>
          <p>
            Les pannes peuvent aussi être envoyées par e-mail : voir Alertes par mail. Pour un compte connecté, la page « Mes abonnements » (dans le menu du compte) permet de choisir les domaines et les groupes suivis, avec deux rectangles et des flèches.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="mails">
          <h2>Alertes par e-mail</h2>
          <p>
            Un e-mail est envoyé quand un incident de panne s’ouvre, puis quand il se ferme. Pour une URL dont la case Lenteur est
            cochée, les lenteurs font de même (« Lenteur », puis « Temps de réponse normal »). Un certificat qui passe sous
            le seuil orange, puis sous le seuil rouge, envoie une alerte à chaque seuil, une fois par certificat et par domaine.
            Elle cite les hôtes qui le présentent, y compris ceux où mènent les redirections.
            Toutes les 30 secondes, les pannes et les retours à la normale apparus depuis le passage précédent sont
            réunis en un seul e-mail par abonné, regroupés par domaine : trois URL d’un domaine tombées ensemble font un
            e-mail, pas trois. Une panne ouverte et refermée entre deux passages n’envoie rien.
          </p>
          <p>
            Pour chaque URL en panne, l’e-mail donne l’heure du début, la cause, la phase où la requête s’est arrêtée
            (« timeout, phase TLS »), la durée de chaque phase atteinte et le lien vers la page de l’URL. L’e-mail de
            retour donne la durée de la panne.
          </p>
          <p>
            Les noms de domaine suivent la même règle que les certificats : une alerte au seuil orange et une au seuil
            rouge (30 et 7 jours par défaut), d’après la date de fin publiée par le registre (RDAP). Les mêmes alertes
            sont aussi envoyées vers les connecteurs (webhook, Slack, Discord, Teams, Telegram, ntfy, ou un ticket Jira ou ServiceNow par incident), réglés dans
            Paramètres > Notifications > Connecteurs. Enfin, les adresses « Alertes du système » sont prévenues quand le
            checker s’arrête ou que son réseau est interrompu plus de 2 minutes, puis à leur retour.
          </p>
          <p>
            Quand au moins 5 domaines, et au moins la moitié des domaines suivis, tombent en même temps, l’e-mail
            l’annonce comme une panne générale probable : une coupure aussi large vient en général du réseau de la
            surveillance (connexion, DNS) plutôt que des sites.
          </p>
          <h3>S’abonner</h3>
          <p>
            Sur la page d’un domaine, le champ « Recevoir les pannes de ce domaine par e-mail ». L’espace d’administration
            (Paramètres > Notifications > Abonnés) abonne une adresse à tous les domaines, présents et futurs. Une adresse ne reçoit rien tant qu’elle n’a pas
            cliqué sur le lien de l’e-mail de confirmation : personne ne peut inscrire l’adresse d’un autre. Chaque e-mail
            contient un lien pour arrêter les alertes d’un domaine, ou toutes. Ces liens ouvrent une page où il faut
            cliquer : une messagerie qui ouvre les liens pour les analyser ne confirme ni ne désabonne personne. Un
            domaine supprimé emporte ses abonnements. La langue des e-mails est celle de la page où la personne s’abonne, et elle
            se change sur la page « Mon abonnement ». En mode privé, une adresse ne reçoit que les alertes de ce que voit son
            compte, sauf si un administrateur l’a autorisée. Un abonnement qui n’est plus permis est suspendu, sans être supprimé.
          </p>
          <h3>Configurer l’envoi</h3>
          <p>
            Le serveur d’envoi se règle dans l’administration (Paramètres > Notifications > Envoi des e-mails) : serveur,
            port, identifiant, mot de passe, expéditeur. Le mot de passe est chiffré dans la base avec
            <code>SECRETS_KEY</code> et ne s’affiche plus ensuite. Un bouton envoie un e-mail de test avec les valeurs du
            formulaire, avant de les enregistrer. Les changements s’appliquent en quelques secondes. Sans serveur réglé,
            aucun e-mail n’est envoyé, et les incidents ne sont pas mis en attente. Les anciennes variables
            <code>SMTP_*</code> d’un fichier <code>.env</code> existant sont copiées une seule fois dans l’administration
            à la mise à jour, puis ignorées. Seule l’adresse du site reste dans le <code>.env</code>, elle sert aussi
            quand l’adresse de l’interface est laissée vide dans l’administration :
          </p>
          <pre class="inline-code" tabindex="0"><code>PUBLIC_URL=https://monitoring.exemple.com           # adresse du site : liens des mails, balises SEO, sitemap.xml</code></pre>
          <p>
            Avec le fichier <code>.env</code>, relancez ensuite <code>docker compose up -d api checker</code>. Le mot de passe ne circule jamais en clair : sur le port
            587, un serveur qui ne propose pas STARTTLS est refusé. Si le serveur est injoignable, les e-mails restent en attente et
            sont renvoyés plus tard (nouvel essai de plus en plus espacé, jusqu’à 15 minutes). L’API envoie au plus
            30 e-mails par heure (confirmations et tests) : le formulaire est ouvert à tous.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="gestion">
          <h2>Gérer les URL</h2>
          <p>
            Les URL du site se gèrent dans l’espace d’administration (page URL surveillées). Les pages publiques n’ont aucun
            bouton d’écriture : la section Configuration de la page d’une URL est en lecture seule.
          </p>
          <p>
            Avec un compte, les URL de votre espace se gèrent dans « Mes URL ». « Ajouter une URL » propose deux formulaires :
            « Basique » (adresse, nom, fréquence, texte présent dans la réponse, visibilité, icône et alertes) et « Avancé », le
            formulaire de l’administration sans les réglages refusés aux URL d’espace (méthodes autres que GET et HEAD, corps,
            en-têtes, identifiant, IP imposée, certificat non vérifié, icône saisie, groupes du site). Chaque URL a ensuite ses
            boutons « Modifier » (vérifications de la réponse, seuils d’alerte par phase) et « Maintenance ».
          </p>
          <dl class="defs">
            <dt>Ajouter</dt>
            <dd>
              Bouton « Ajouter une URL » du tableau de bord ou de la liste des URL. Le formulaire a quatre parties : l’adresse, le nom, l’icône et la fréquence, puis « Requête »
              (méthode, délai, en-têtes, corps, identifiant), toujours affichée, et trois panneaux repliés, « Connexion » (IP imposée, certificat),
              « Réponse attendue » (codes, vérifications du contenu) et « Alertes », dont le résumé donne les valeurs qui s’appliqueront.
              « Tester sans enregistrer » envoie une vraie requête et compare ses phases aux seuils saisis : pratique
              pour choisir des seuils réalistes.
            </dd>
            <dt>Page d’accueil</dt>
            <dd>
              La case « Page d’accueil du domaine » (à l’ajout comme à la modification) désigne la page dont la disponibilité
              représente celle du site. Un domaine n’en a qu’une : pour en choisir une autre, décochez d’abord la
              première (sinon, l’ajout ou la modification est refusé en indiquant la page concernée). Au passage à cette
              version, les pages nommées « Accueil » ont été reprises, et à défaut la page à la racine du site.
            </dd>
            <dt>Modifier</dt>
            <dd>Bouton « Modifier » de la liste des URL : nom, icône du domaine, fréquence et délai maximum du contrôle, texte attendu, redirections suivies ou non, activation des alertes, nombre de contrôles consécutifs et seuils. Un changement de fréquence est repris par le checker en moins d’une minute.</dd>
            <dt>Icône du domaine</dt>
            <dd>
              Le favicon est cherché sur le site dès l’ajout d’une URL : balises de la page d’accueil, manifeste de
              l’application web, puis <code>/favicon.ico</code> et <code>/apple-touch-icon.png</code>. Un sous-domaine sans
              icône prend celle de son domaine parent. Parmi les images trouvées, la plus nette est gardée (le format vectoriel
              d’abord). Le favicon est cherché par le serveur, avec le même DNS que les requêtes : il fonctionne aussi pour les sites
              internes. Une icône trouvée est relue chaque semaine. Un site sans icône est réessayé chaque jour.
              Dans le formulaire d’ajout, la recherche démarre automatiquement dès que l’URL est saisie (après une courte pause
              de frappe) : l’icône apparaît dans le champ « Icône du domaine », une roue crantée tourne pendant la recherche, et
              si rien n’est trouvé le champ reste vide. Le bouton « Chercher le favicon » relance la recherche, aussi dans la modification d’une URL. Quand une adresse d’image est saisie, il devient « Vérifier l’icône » et affiche l’image ou la raison du refus.
              Ce champ permet aussi de donner l’icône soi-même :
              l’adresse d’une image (PNG, ICO, SVG, GIF, JPEG ou WebP de 512 Kio au plus). Une icône saisie n’est jamais
              remplacée par la recherche automatique. Vider le champ revient à la recherche automatique. L’icône est
              commune à toutes les URL du domaine.
            </dd>
            <dt>Maintenance</dt>
            <dd>
              Bouton « Maintenance » de la liste des URL : une page propre à l’URL, avec la plage en cours, les prochaines
              occurrences, les séries et l’historique. Une maintenance est ponctuelle ou récurrente (tous les jours, certains jours
              de la semaine, chaque mois), dans le fuseau horaire choisi. Deux modes : continuer les contrôles sans envoyer
              d’alertes, ou suspendre les contrôles. Une occurrence à venir se modifie, s’ignore ou s’annule, seule ou avec les
              suivantes. Une intervention en cours peut être terminée avant l’heure : l’historique garde l’heure prévue et l’heure
              réelle. Le nom et le commentaire ne sont jamais publiés.
            </dd>
            <dt>Mettre en pause</dt>
            <dd>Depuis la liste des URL, ou depuis la page de modification de l’URL. Les requêtes s’arrêtent dans les 10 secondes, l’historique est conservé. « Reprendre » relance la surveillance.</dd>
            <dt>Supprimer</dt>
            <dd>
              Depuis la liste des URL. Définitif, après confirmation : l’URL, toutes ses requêtes et ses incidents. Le domaine est supprimé
              avec sa dernière URL.
            </dd>
            <dt>Exporter</dt>
            <dd>
              Depuis la page de l’URL, en CSV. La dernière heure, les 6 ou les 24 dernières heures donnent chaque requête :
              heure (UTC), réussite, code, erreur, temps de chaque phase et total en ms, taille en octets, IP et serveur DNS.
              Les 7 et 30 derniers jours donnent un résumé par heure, le mois précédent et les 12 derniers mois un résumé
              par jour (requêtes, réussies, moyennes par phase, p95, minimum, maximum) : ces résumés sont conservés bien
              après les mesures brutes.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="administration">
          <h2>Administration et mode du site</h2>
          <p>
            Hors mode privé, tout le monde peut consulter les pages du site. Toute modification passe par l’espace d’administration,
            qui se règle dans le fichier <code>.env</code> et demande deux secrets : une adresse et un mot de passe.
          </p>
          <pre class="inline-code" tabindex="0"><code>ADMIN_PATH=gestion-x7k2           # adresse secrète : https://…/gestion-x7k2 (6 à 40 caractères : minuscules, chiffres, - et _)
ADMIN_PASSWORD=un-mot-de-passe-long   # 12 caractères au moins
API_KEY=une-cle-longue                # pour les scripts (en-tête X-API-Key)</code></pre>
          <figure class="shot">
            <img src="/captures/fr/parametres.webp" width="1440" height="1194" loading="lazy" decoding="async"
                 alt="Les paramètres de l’administration : six cartes, Surveillance, Notifications, Site public, Données, Accès et sécurité, Exploitation, avec leurs pages">
            <figcaption class="muted">Les paramètres de l’administration, rangés par thème.</figcaption>
          </figure>
          <dl class="defs">
            <dt>Adresse secrète</dt>
            <dd>
              Elle n’apparaît dans aucune page ni dans <code>robots.txt</code>. Toute autre adresse reçoit une erreur 404,
              comme une page qui n’existe pas. C’est une première protection, qui double celle du mot de passe. Elle ne porte aucun préfixe de langue :
              sa langue suit le choix fait dans l’en-tête, sinon la langue du site.
            </dd>
            <dt>Connexion</dt>
            <dd>
              Mot de passe seul. Au bout de 5 erreurs, la connexion est bloquée un quart d’heure. La session dure 8 heures
              et se ferme avec « Se déconnecter ». Changer <code>ADMIN_PASSWORD</code> ou <code>API_KEY</code> ferme toutes
              les sessions ouvertes. Sans <code>ADMIN_PATH</code> ou avec un mot de passe trop court, l’espace
              d’administration reste fermé.
            </dd>
            <dt>Contenu</dt>
            <dd>
              Tableau de bord (l’état de la collecte, les incidents à traiter, les maintenances détectées et les groupes affectés,
              avec les chiffres d’exploitation), URL surveillées (ajouter, modifier, mettre en pause, supprimer, cases Panne et Lenteur de chaque URL),
              Groupes (réunir des domaines, voir ci-dessous) et Paramètres, rangés par thème. Chaque page de réglages a son aide à droite, et les réglages s’appliquent en quelques
              secondes, sans redémarrage. Ceux qui viennent du fichier <code>.env</code> sont affichés en lecture seule.
            </dd>
            <dt>Groupes</dt>
            <dd>
              Réunissent des domaines sous un nom, par exemple « Production » ou « Clients ». Dans l’onglet Groupes, la liste de
              tous les groupes permet d’en créer, d’en renommer et d’en supprimer (les domaines ne sont jamais supprimés avec). Pour
              ajouter des domaines à un groupe, choisissez-le, sélectionnez des domaines dans le rectangle « Domaines » (un
              champ de recherche en filtre la liste), puis cliquez sur la flèche vers la droite. La flèche vers la gauche les retire. Un domaine peut être dans plusieurs groupes. La
              liste des domaines a ensuite un sélecteur « Groupe » qui ne garde que les domaines du groupe, dans tous les
              affichages. La gestion des groupes n’est que dans l’administration, en mode interne comme en mode public.
              Un groupe peut en contenir d’autres, sur trois niveaux au plus (« Dans » sur chaque groupe, ou à la création) : ses
              domaines comprennent alors ceux de ses sous-groupes, et pour ses règles d’alerte chaque sous-groupe compte comme un
              membre, touché selon ses propres règles. Un abonnement, un connecteur ou un accès de compte sur un groupe couvre
              aussi ses sous-groupes. Supprimer un groupe remonte ses sous-groupes au premier niveau.
              Un groupe peut aussi alerter : le bouton « Alertes » de la liste ouvre une fenêtre où deux règles ET / OU par type d’alerte (panne, lenteur) indiquent
              quand un domaine est touché (une ou toutes ses URL) et quand le groupe l’est (un ou tous ses domaines). L’incident
              du groupe est annoncé aux abonnés du groupe, à ceux de tous les domaines et aux connecteurs qui suivent le groupe. À côté de la
              période, « Domaines / Groupes / Mes sites » change l’affichage : par groupe, avec une entrée « Sans groupe », ou seulement les domaines du compte connecté (« Mes sites »).
            </dd>
            <dt>Surveillance</dt>
            <dd>
              Les identifiants (Basic, Bearer ou en-tête, chiffrés dans la base et jamais réaffichés), les valeurs par défaut de
              l’ajout d’une URL (fréquence, délai, redirections, alertes), la résolution DNS (un serveur principal et jusqu’à
              deux de secours) et le proxy de sortie (adresse, identifiants chiffrés, hôtes exclus, et trois affichages de ses
              temps : détaillé, une seule phase Proxy, ou aucun).
            </dd>
            <dt>Notifications</dt>
            <dd>
              Les alertes (sensibilité des lenteurs, certificats, noms de domaine, garde-fou du réseau du checker, adresses
              prévenues quand le checker s’arrête), l’envoi des e-mails (serveur SMTP et e-mail de test), les connecteurs (webhook,
              Slack, Discord, Teams, Telegram, ntfy, et les tickets Jira et ServiceNow) et les abonnés.
            </dd>
            <dt>Site public</dt>
            <dd>Le mode du site, la langue du site, les affichages proposés, l’adresse publique et le référencement.</dd>
            <dt>Données</dt>
            <dd>
              La taille de chaque table, la durée de conservation des mesures (brutes, par heure, par jour) et celle des pages
              gardées.
            </dd>
            <dt>Accès et sécurité</dt>
            <dd>L’accès à l’administration, l’inscription et la connexion, les comptes et leurs groupes, et les clés (leur présence seulement).</dd>
            <dt>Exploitation</dt>
            <dd>
              Le fonctionnement de ntwrkperf lui-même. La santé de la plateforme repère une anomalie (service de collecte, base de
              données, tâches de fond, envois, API, ressources). Les journaux règlent niveau, fichiers, rotation et espace libre
              minimum, et préparent l’archive anonymisée pour le support. Le niveau Trace détaille chaque étape : un contrôle
              se suit par son run_id, puis son incident et ses envois par incident_id. Aucune URL, adresse ni nom n’y figure. Version et état donne la version installée et le
              dernier signal du service de collecte.
            </dd>
          </dl>

          <h3>Mode du site</h3>
          <p>
            Le réglage Mode du site des Paramètres choisit ce que voient les visiteurs à l’adresse de base du site.
          </p>
          <dl class="defs">
            <dt>Interne</dt>
            <dd>
              Par défaut. L’accueil est la liste des domaines. Le site demande aux moteurs de recherche de ne pas
              l’indexer (<code>robots.txt</code>). Ce réglage convient à un outil interne d’entreprise.
            </dd>
            <dt>Public</dt>
            <dd>
              L’accueil est une page de présentation, avec ses balises pour les moteurs de recherche (titre, description,
              Open Graph, données structurées, <code>sitemap.xml</code>, avec la page de chaque domaine). La liste des domaines est accessible à l’adresse
              <code>/domaines</code>. L’adresse du site, nécessaire à ces balises, est <code>PUBLIC_URL</code>.
            </dd>
          </dl>

          <h3>Langues</h3>
          <p>
            L’interface existe en français, anglais, allemand, espagnol et portugais. La langue est dans l’adresse de chaque page publique
            (<code>/fr/</code>, <code>/en/</code>, <code>/de/</code>, <code>/es/</code>, <code>/pt/</code>) et un sélecteur dans l’en-tête la change.
            Une adresse sans langue (<code>/</code> et les anciens liens) mène à la langue du navigateur, mémorisée dans un cookie,
            sinon à la langue par défaut du site, réglée dans Paramètres > Site public > Langue du site. Cette langue est aussi celle
            des alertes du système et des connecteurs. Les abonnés reçoivent leurs e-mails dans la langue de la page où ils se sont abonnés.
            Cette documentation, la page Rapport et les pages légales n’existent qu’en français et en anglais : l’allemand, l’espagnol
            et le portugais affichent la version anglaise.
          </p>

          <h3>Mettre le site en ligne</h3>
          <p>
            Le mot de passe de l’administration ne doit jamais circuler en clair : sur internet, placez devant l’interface un
            serveur HTTPS (Caddy, nginx…) et faites écouter l’interface sur la machine seulement
            (<code>WEB_HOST=127.0.0.1</code> dans <code>.env</code>). L’API écoute déjà sur la machine seulement
            (<code>API_HOST</code>). Le cookie de session est alors marqué <code>Secure</code>, et réservé à
            l’espace d’administration. Les en-têtes de sécurité (<code>X-Frame-Options</code>,
            <code>X-Content-Type-Options</code>, <code>Referrer-Policy</code>) sont envoyés par l’interface. Le guide
            <a href="https://github.com/Tybbow/ntwrkperf/blob/main/INSTALL.md" target="_blank" rel="noopener">INSTALL.md</a>
            donne la configuration nginx complète, avec le certificat.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="api">
          <h2>API</h2>
          <p>
            L’interface lit ses données dans une API JSON, accessible à la même adresse qu’elle, sous
            <code>/api/</code>. Les mêmes appels servent à interroger les données depuis un script ou un autre outil.
          </p>
          <dl class="defs">
            <dt>Adresse</dt><dd><code>{{ origin }}/api/…</code> : celle de l’interface, port 3000.</dd>
            <dt>Authentification</dt>
            <dd>
              La lecture est libre : aucune clé n’est demandée pour les données des pages publiques. L’écriture (ajouter, modifier, supprimer une URL,
              retirer un abonné, envoyer un e-mail de test, changer un réglage) et la lecture des données privées (abonnés, état de
              l’envoi des e-mails, statistiques de l’administration) demandent la clé d’API (<code>API_KEY</code> du fichier
              <code>.env</code>) dans l’en-tête <code>X-API-Key</code>. L’abonnement aux alertes par e-mail reste ouvert : il est
              confirmé par le lien de l’e-mail. Une clé fausse reçoit une erreur 401. Après 10 erreurs en 15 minutes, l’API répond 429.
              Elle n’ouvre pas le contenu privé des espaces personnels.
            </dd>
            <dt>Clé personnelle</dt>
            <dd>
              Avec un compte, vous pouvez créer jusqu’à 5 clés dans « Mon compte ». Elles passent dans le même en-tête
              <code>X-API-Key</code> et lisent les domaines, les URL, leurs mesures, les groupes et les incidents que votre compte
              voit, sans rien pouvoir modifier : toute autre demande reçoit une erreur 403. Une clé révoquée reçoit une erreur 401.
            </dd>
            <dt>Format</dt>
            <dd>
              JSON. Durées en millisecondes, tailles en octets, pourcentages de 0 à 100, dates au format
              ISO 8601 en UTC (<code>2026-11-28T02:49:57Z</code>).
            </dd>
            <dt>Période</dt><dd>Paramètre <code>range</code>, voir « Choisir la période » ci-dessous.</dd>
            <dt>Erreurs</dt>
            <dd>Un paramètre non reconnu ne provoque pas d’erreur : il prend sa valeur par défaut (par exemple <code>range</code> → 24 h). Sinon, code HTTP 404 (introuvable) ou 503 (service indisponible), avec un message court dans <code>statusMessage</code>. À la création ou la modification d’une URL, un code 400 ou 409 indique le champ à corriger.</dd>
          </dl>

          <h3>Choisir la période</h3>
          <p>Le paramètre <code>range</code> s’utilise de la même façon sur tous les appels qui portent sur une période.</p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Valeur</th><th>Période</th></tr></thead>
              <tbody>
                <tr v-for="r in RANGES_DOC" :key="r.value">
                  <td class="nowrap"><code>{{ r.value }}</code></td><td>{{ r.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="after">
            « Hier » et « semaine » se calculent dans un fuseau horaire : ajoutez <code>tz=Europe/Paris</code>
            (nom IANA, UTC par défaut). Sans cela, « hier » va de minuit à minuit UTC, soit 1 h ou 2 h de
            décalage avec l’heure française. Les bornes sont <code>from</code> incluse et <code>to</code> exclue.
          </p>
          <p class="after">
            Les stats, la série, les erreurs, le journal, l’export et les incidents acceptent ces valeurs.
            <code>range</code> ne se combine pas avec <code>from</code> et <code>to</code> sur le journal
            (<code>/checks</code>). Pour les incidents, une période retient ceux qui étaient actifs pendant ce temps,
            y compris un incident commencé plus tôt et toujours ouvert.
          </p>
          <pre class="inline-code" tabindex="0"><code>{{ origin }}/api/monitors/7ZUayEpVtQ/stats?range=yesterday&amp;tz=Europe/Paris
{{ origin }}/api/monitors/7ZUayEpVtQ/checks?range=week&amp;tz=Europe/Paris&amp;limit=1000
{{ origin }}/api/incidents?range=yesterday&amp;tz=Europe/Paris</code></pre>

          <h3>Lecture</h3>
          <p>Tous ces appels sont des GET.</p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Appel</th><th>Paramètres</th><th>Renvoie</th></tr></thead>
              <tbody>
                <tr v-for="r in READS" :key="r.path">
                  <td class="nowrap"><code>{{ r.path }}</code></td>
                  <td class="muted">{{ r.params || '—' }}</td>
                  <td>{{ r.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="after">
            <code>/checks</code> est paginé : <code>limit</code> vaut 100 par défaut, 1000 au maximum, et
            <code>before</code> et <code>before_id</code> (date et <code>id</code> de la dernière requête reçue) donnent la page
            suivante, sans perdre une requête de même date. Pour récupérer toute une
            période sans paginer, utilisez <code>/export</code>, qui parcourt la base à votre place. <code>points</code> fixe
            le nombre approximatif de tranches d’une série (120 par défaut, 500 au maximum).
          </p>

          <h3>Champs principaux</h3>
          <dl class="defs">
            <template v-for="f in FIELDS" :key="f.name">
              <dt><code>{{ f.name }}</code></dt><dd>{{ f.role }}</dd>
            </template>
          </dl>

          <h3>Écriture</h3>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Appel</th><th>Effet</th></tr></thead>
              <tbody>
                <tr v-for="w in WRITES" :key="w.call">
                  <td class="nowrap"><code>{{ w.call }}</code></td><td>{{ w.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="after">
            Seuls ces appels d’écriture sont acceptés à cette adresse. Les autres reçoivent une erreur 405. Sans clé,
            un appel qui en demande une reçoit une erreur 401. Exemple, avec curl :
          </p>
          <pre class="inline-code" tabindex="0"><code>curl -X POST "{{ origin }}/api/monitors" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://exemple.fr/", "name": "Accueil", "interval_seconds": 300}'</code></pre>

          <h3>Scripts d’exemple</h3>
          <p>
            Trois scripts courts, dans le langage de votre choix. Pour changer de période, modifiez la variable
            <code>PERIODE</code> du script d’export. Ils n’utilisent que des outils déjà présents :
            curl avec jq, Python sans module à installer, PowerShell avec <code>Invoke-RestMethod</code>.
          </p>
          <p>
            Pour un rapport complet (disponibilité et mesures de tous les domaines, en CSV pour Power BI), voir la page
            <NuxtLinkLocale to="/rapport">Rapport</NuxtLinkLocale>.
          </p>
          <div class="langs" role="group" aria-label="Langage des exemples">
            <button v-for="l in LANGS" :key="l.value" type="button" :aria-pressed="lang === l.value" @click="lang = l.value">{{ l.label }}</button>
          </div>
          <figure v-for="s in API_SCRIPTS" :key="s.id" class="script">
            <figcaption>
              <strong>{{ s.title }}</strong>
              <span class="muted">{{ s.intro }}</span>
            </figcaption>
            <CodeBlock :code="code(s.code)" :lang="lang === 'curl' ? 'bash' : lang" />
          </figure>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="donnees">
          <h2>Données et accès</h2>
          <p>
            Les mesures brutes (une ligne par requête) sont conservées 40 jours par défaut, ce qui permet de relever tout le mois
            précédent avec <code>range=last_month</code>. Chaque heure puis chaque jour terminé en est résumé en une ligne par URL
            (nombre de requêtes, moyennes par phase, minimum, maximum, p95) : par défaut, les heures sont conservées 6 mois, les jours
            sans limite. Les durées se règlent dans Paramètres, Données, Base de données. Les mesures brutes sont rangées dans une
            table par jour (partitions PostgreSQL) : chaque heure, les jours trop anciens sont supprimés d’un coup. Les incidents sont conservés.
          </p>
          <p>
            Sur une période plus longue que les mesures brutes, les stats et la série se lisent dans les résumés : la
            disponibilité, le minimum et le maximum restent exacts, les moyennes sont pondérées, mais il n’y a plus de médiane
            ni de p99, ni de filtre par code HTTP. Le journal des requêtes, les erreurs et les codes reçus ne portent que sur les
            mesures brutes, et l’export aussi sauf avec <code>precision=hour</code> ou <code>precision=day</code>.
          </p>
          <p>
            Le serveur DNS utilisé pour les résolutions se choisit au démarrage, avec la variable
            <code>DNS_SERVER</code> (fichier <code>.env</code>), ou dans Paramètres > Surveillance > Résolution DNS. Une liste séparée par
            des virgules ajoute jusqu’à deux serveurs de secours (<code>systeme,cloudflare</code>) : ils ne sont interrogés que
            si le principal ne répond pas (erreur, ou aucune réponse au bout de 3 secondes), jamais pour un nom qui n’existe pas,
            et chaque requête enregistre le serveur qui a répondu. Il vaut pour le checker comme pour le bouton « Tester » :
          </p>
          <ul>
            <li><code>cloudflare</code> (1.1.1.1, par défaut) ou <code>google</code> (8.8.8.8) : DNS publics.</li>
            <li>
              <code>systeme</code> : le DNS de la machine. C’est le choix habituel en entreprise : seul le DNS de la machine connaît les noms
              internes (<code>intranet.entreprise.local</code>…). En conteneur, il apparaît sous l’adresse
              <code>127.0.0.11</code>, le résolveur de Docker, qui relaie vers celui de la machine.
            </li>
            <li>l’adresse IP d’un serveur DNS, avec ou sans port : <code>10.0.0.53</code>, <code>10.0.0.53:5353</code>.</li>
          </ul>
          <p>
            Hors mode privé, la consultation est libre : toute personne qui atteint l’interface voit les états, les mesures et les incidents
            (y compris par l’API). Les adresses des abonnés, la configuration de l’e-mail et les écritures sont réservées à
            l’administration (mot de passe) et à la clé d’API.
          </p>
        </section>
      </article>
    </div>
  </div>
</template>

<style scoped>
.intro { margin: 16px 0 48px; }
.lead { margin: 12px 0 0; max-width: 72ch; font-size: var(--step-1); text-wrap: pretty; }

.doc { display: grid; grid-template-columns: 220px minmax(0, 1fr); gap: 56px; align-items: start; }
.toc { position: sticky; top: 92px; }
.toc ul { list-style: none; margin: 0; padding: 0 0 0 14px; border-left: 1px solid var(--line); display: grid; gap: 8px; }
.toc a { color: var(--ink-2); text-decoration: none; font-size: var(--step--1); }
.toc a:hover { color: var(--ink); }

/* Le texte occupe toute la colonne, comme les autres pages (Domaines, Incidents) : pas de limite de largeur. */
.prose { max-width: none; }
.prose p, .prose li, .prose dd { text-wrap: pretty; }
.prose section { scroll-margin-top: 84px; padding-bottom: 40px; margin-bottom: 40px; border-bottom: 1px solid var(--line-soft); }
.prose section:last-child { border-bottom: 0; }
.prose h2 { font-size: var(--step-3); font-weight: 700; font-stretch: 80%; letter-spacing: -0.005em; margin-bottom: 16px; }
.prose h3 { font-size: var(--step-1); margin: 32px 0 8px; }
.prose p { margin: 0 0 14px; line-height: 1.6; }
/* Plusieurs paragraphes dans une définition : de l'air entre eux, aucun après le dernier. */
.defs dd p:last-child { margin-bottom: 0; }
.prose ul { margin: 0 0 14px; padding-left: 20px; line-height: 1.6; }
.prose code {
  font-family: ui-monospace, 'SFMono-Regular', Menlo, monospace; font-size: 0.86em;
  background: var(--surface); border: 1px solid var(--line-soft); border-radius: 4px; padding: 1px 5px;
}

/* Définitions : terme à gauche, explication à droite. */
.defs { display: grid; grid-template-columns: 11rem minmax(0, 1fr); gap: 10px 24px; margin: 0 0 14px; line-height: 1.6; }
.defs dt { font-weight: 650; }
.defs dd { margin: 0; color: var(--ink); }

.table-scroll { overflow-x: auto; margin: 4px 0 0; }
.params td { padding-top: 8px; padding-bottom: 8px; font-size: var(--step--1); }

.prose .states { list-style: none; padding: 0; display: grid; gap: 12px; margin-bottom: 18px; }
.states li { display: grid; grid-template-columns: 8.5rem minmax(0, 1fr); gap: 16px; align-items: baseline; }

.prose .swatches { list-style: none; padding: 0; display: flex; flex-wrap: wrap; gap: 8px 22px; font-size: var(--step--1); color: var(--ink-2); }
.swatches li, .phase-name { display: inline-flex; align-items: center; gap: 8px; }
.sw { width: 14px; height: 10px; border-radius: 2px; flex: none; }

.example { margin: 8px 0 24px; padding: 18px 20px 14px; background: var(--surface); border: 1px solid var(--line); border-radius: 10px; }
.example figcaption { margin-top: 12px; font-size: var(--step--1); }
.shot { margin: 8px 0 24px; }
.shot img { display: block; width: 100%; height: auto; border: 1px solid var(--line); border-radius: 10px; }
.shot figcaption { margin-top: 10px; font-size: var(--step--1); }

/* Les phases forment une séquence : liste numérotée, nom en couleur de phase. */
.prose .phases { padding-left: 22px; display: grid; gap: 12px; margin-bottom: 18px; }
.phases li { padding-left: 4px; }
.phases li::marker { color: var(--ink-3); font-weight: 600; }
.phase-name { font-weight: 650; margin-right: 8px; }

.nowrap { white-space: nowrap; }
.inline-code {
  margin: 0 0 14px; padding: 12px 16px; overflow-x: auto; background: var(--surface); border: 1px solid var(--line);
  border-radius: 10px; font-size: 0.82rem; line-height: 1.6;
}
.inline-code code { background: none; border: 0; padding: 0; font-size: inherit; }
.prose .after { margin-top: 12px; font-size: var(--step--1); color: var(--ink-2); }
.langs { display: inline-flex; gap: 2px; border: 1px solid var(--line); border-radius: 8px; padding: 2px; background: var(--surface); margin: 4px 0 18px; }
.langs button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 5px 14px; border-radius: 6px; cursor: pointer;
}
.langs button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.langs button:hover:not([aria-pressed='true']) { color: var(--ink); }
.script { margin: 0 0 24px; }
.script figcaption { display: grid; gap: 2px; margin-bottom: 8px; }
.script figcaption span { font-size: var(--step--1); }
.note { margin: 18px 0 0; padding: 14px 18px; border: 1px solid color-mix(in srgb, var(--phase-ttfb) 40%, var(--line)); background: var(--surface); border-radius: 8px; }
.note p:last-child { margin-bottom: 0; }

@media (max-width: 900px) {
  .doc { grid-template-columns: minmax(0, 1fr); gap: 24px; }
  .toc { position: static; }
  .toc ul { display: flex; flex-wrap: wrap; gap: 6px 18px; border-left: 0; padding: 0; }
}
@media (max-width: 600px) {
  .defs, .states li { grid-template-columns: 1fr; gap: 2px; }
  .defs dd { margin-bottom: 10px; }
  .prose h2 { font-size: var(--step-2); }
}
</style>
