<script setup lang="ts">
// English version of the documentation: how the tool works, measurements, reading the screens and managing URLs.
// Static page: no API call. The French version is DocumentationFr; keep both in step.
import type { Check, Monitor } from '~/utils/types'
import { API_SCRIPTS, LANGS, type Lang } from '~/utils/apiScripts'

const SECTIONS = [
  { id: 'fonctionnement', label: 'How it works' },
  { id: 'etats', label: 'States' },
  { id: 'requete', label: 'A request, phase by phase' },
  { id: 'reussite', label: 'Success or failure' },
  { id: 'indicateurs', label: 'Indicators' },
  { id: 'graphiques', label: 'Charts' },
  { id: 'incidents', label: 'Thresholds and incidents' },
  { id: 'mails', label: 'Email alerts' },
  { id: 'gestion', label: 'Managing URLs' },
  { id: 'administration', label: 'Administration and site mode' },
  { id: 'api', label: 'API' },
  { id: 'donnees', label: 'Data and access' },
]

// Example request for the waterfall: the TTFB goes over its 100 ms threshold.
const exampleCheck = {
  success: true, status_code: 200, measure_scope: 'path', redirects: 0, dns_ms: 18, connect_ms: 22, tls_ms: 41, ttfb_ms: 132, download_ms: 35, total_ms: 250,
} as Check
const exampleMonitor = {
  max_dns_ms: null, max_connect_ms: null, max_tls_ms: null, max_ttfb_ms: 100, max_download_ms: null, max_total_ms: null,
} as unknown as Monitor

const STATES = [
  { status: 'up', rule: 'The last request succeeded.' },
  { status: 'degraded', rule: 'The last N requests succeeded, but each went over at least one time threshold. N is set per URL (3 by default).' },
  { status: 'down', rule: 'The last request failed. A single failure is enough for this state. The incident itself waits for N failures in a row.' },
  { status: 'nodata', rule: 'No request for more than twice the frequency, plus the maximum delay, plus 30 s. The collection service has probably stopped.' },
  { status: 'maintenance', rule: 'A scheduled maintenance is in progress, or the last response contains the maintenance word of the URL. The URL’s alerts are suspended.' },
  { status: 'paused', rule: 'The URL was paused: no request is sent any more.' },
] as const

// ---- API ----
const lang = ref<Lang>('curl')
const origin = ref('http://localhost:3000') // replaced by the real address once in the browser
onMounted(() => { origin.value = location.origin })
const code = (c: Record<Lang, string>) => c[lang.value].replaceAll('http://localhost:3000', origin.value)

const RANGES_DOC = [
  { value: '24h', role: 'The last 24 hours, up to now (default).' },
  { value: 'yesterday', role: 'Yesterday, from midnight to midnight.' },
  { value: 'week', role: 'The current week: from Monday midnight up to now.' },
  { value: 'last_month', role: 'The previous calendar month, from the 1st at midnight to the next 1st. With 40 days of raw measurements, it can be fetched in full up to the 9th of the month.' },
  { value: '1h, 7d, 90m…', role: 'Any elapsed duration up to now: minutes (90m), hours (12h) or days (45d), 365 days at most. Any other value gives 24h.' },
]

const READS = [
  { path: '/api/overview', params: '', role: 'Overview: number of domains and URLs, overall state, open incidents, 24 h availability, and checker (empty when all is well, stopped when the collection service has sent no heartbeat for 3 minutes, network when its network is interrupted).' },
  { path: '/api/domains', params: '', role: 'All domains with state, counters (up, slow, failing…), 24 h availability and p95, tls_expiry (the certificate closest to its end, redirects included) and domain_expiry (the end of the domain name, read from the RDAP directory, null if unknown).' },
  { path: '/api/domains/{id}', params: '', role: 'One domain and the list of its URLs (urls field).' },
  { path: '/api/domains/{id}/icon', params: '', role: 'The domain icon image (favicon). Returns 404 if it has none. The domain icon_v field is 0 without an icon, otherwise a number that changes with the image: adding it to the address (?v=) renews the browser cache.' },
  { path: '/api/domains/series', params: 'range, tz, points, fields', role: 'History (time slices) of all domains. fields=counts returns only the counts of each slice (t, checks, successes, violations): this is what draws the history bars of the list, much lighter and faster.' },
  { path: '/api/domains/stats', params: 'range, tz, fields', role: 'Availability and p95 of all domains over the period: for each one checks, successes, uptime_pct, uptime_source (home or urls), uptime_urls_pct and p95_total_ms, with coverage (what was read). fields=counts leaves the p95 out, much faster. p95_total_ms is null when part of the raw measurements of the period has been purged. The _24h fields of /api/domains keep their meaning.' },
  { path: '/api/domains/{id}/series', params: 'range, tz, points', role: 'History of each URL of a domain.' },
  { path: '/api/domains/{id}/stats', params: 'range, tz', role: 'The same calculation for one domain, with the detail of its URLs (urls: checks, successes, uptime_pct, p95_total_ms).' },
  { path: '/api/groups', params: '', role: 'The domain groups: id, name, created_at, parent_id (the group containing it, null at the top level), domain_ids (its own domains, empty list if it has none), all_domain_ids (with those of its subgroups) and alerts (the group alert rules). Open: the domain list filters by group.' },
  { path: '/api/groups/overview', params: '', role: 'The state of each group, as the list shows it: status (following the group AND / OR rules), counts (URLs by state), domains_down, domains_degraded and open_incident. The “No group” entry (ungrouped: true) gathers the domains that are in no group. why explains the state: members (its domains and subgroups), counted (those with a known state), down and slow (those the domain rule judges failing or slow).' },
  { path: '/api/groups/dependencies', params: '', role: 'The dependencies between groups whose two groups you can see (edges) and the potential impact they report (impacts: for each group, the affected groups it reaches, with the shortest path). enabled false: the layer is turned off.' },
  { path: '/api/groups/alerts', params: '', role: 'API key required. The alerts of each group with who receives them: alerts (the rules), urls (their Outage and Slowness boxes), channels (the connectors), subscribers, pending and suspended (the subscribers), open_incident, and everyone (what receives everything). Private data.' },
  { path: '/api/groups/series', params: 'range, tz, points', role: 'The history of each group: the counts (requests, successful, over a threshold) of each slice, summed over its domains.' },
  { path: '/api/groups/incidents', params: 'status, group_id, range, tz, limit', role: 'The outages and slowness of whole groups.' },
  { path: '/api/monitors', params: 'domain_id', role: 'The URLs, with state, last request, 24 h availability and p95, and fail_streak (failures in a row: the outage incident opens when it reaches failure_threshold). Request headers and body are only returned with the API key.' },
  { path: '/api/monitors/{id}', params: '', role: 'One URL, with in addition status_since (start of the current state).' },
  { path: '/api/monitors/{id}/checks', params: 'range, tz, from, to, before, before_id, limit', role: 'Request log, from the most recent to the oldest, in pages of 1000 at most.' },
  { path: '/api/monitors/{id}/export', params: 'range, tz, format, precision', role: 'All the requests of the period in a single response, from oldest to most recent: CSV (default) or JSON (format=json). precision=hour or day returns instead the summaries by hour or by day (requetes, reussies, depassements, averages per phase, p95, trimmed mean, min, max, size), which go back well beyond the raw measurements: this is how a whole month can be fetched (range=last_month&precision=day) even after the 9th of the month. Two exports at a time at most: beyond that, 429 (retry a few seconds later).' },
  { path: '/api/monitors/{id}/stats', params: 'range, tz', role: 'Statistics of the period: availability, averages per phase, median, p95, p99, trimmed mean, min, max. The average of a phase covers the checks where it took place (phase_checks gives their number when it is not all of them). measure_scope says what the durations cover, latency_checks how many checks they use, excluded_checks how many are left out because their scope differs, scope_changes when the scope changed during the period, and redirected_checks, avg_redirect_ms, avg_path_ms and avg_final_ms describe the redirects followed. Requests split into three shares that add up to 100%: up_pct (available), down_pct (unavailable) and maintenance_pct (the site answered with the URL maintenance word), with maintenance, the number of requests in maintenance. uptime_pct, for its part, stays successful over requests: maintenance counts as successful there. Beyond the raw measurements, the figures come from the hour and day summaries, with no median or p99: estimated is then true (the p95 and the trimmed mean are estimates, see Indicators), and maintenance_unknown is true if a summary too old to count maintenance is read (maintenance_pct is then null). since and until are the requested bounds; coverage says what was read: effective_from and effective_to (UTC, [from, to[: start of the first segment read, end of the last one, not the first or last measurement), resolutions (raw, hourly, daily, from the oldest part to the most recent), segments (resolution, from, to: the detail of a period mixing several resolutions) and bounds_adjusted (true when the period read is not exactly the period requested: a summary is read whole, or not at all). Raw measurements only: the requested bounds, bounds_adjusted false. A period without any measurement keeps the bounds of what was read, with checks at 0.' },
  { path: '/api/monitors/{id}/series', params: 'range, tz, points, status', role: 'History of the URL by time slice: averages, p95, trimmed mean, min, max. status limits to the requests of a code or a class (status=2xx,404; 0xx: no response). measure_scope and scope_changes have the same meaning as in stats, and excluded counts the checks a slice leaves out of its durations.' },
  { path: '/api/monitors/{id}/settings', params: '', role: 'API key, or an account that manages the URL. Its full settings, including the response checks.' },
  { path: '/api/monitors/{id}/maintenance', params: 'before, before_id', role: 'API key, or an account that manages the URL. Scheduled maintenance: window in progress (active), next occurrences (upcoming), schedules (series) and paginated history (history, history_next).' },
  { path: '/api/maintenance/next', params: '', role: 'API key or account: the next window (or the current one) of each managed URL.' },
  { path: '/api/monitors/{id}/codes', params: 'range, tz', role: 'The HTTP codes received over the period, with the number of requests of each (code 0: no response).' },
  { path: '/api/domains/{id}/tls', params: '', role: 'Each https destination reached by the checks of the domain: the hosts of its URLs (www, the apex, another port…), then those its redirects lead to (redirect: true, without inspection). host, port, target_ip, certificate (the latest certificate seen, as in destinations), monitors (the URLs that reach it) and the report, last_error, checked_at and changes fields of /api/monitors/{id}/tls. The /api/domains list gives a summary per domain: tls (worst, findings, not_after, host, hosts).' },
  { path: '/api/monitors/{id}/tls', params: '', role: 'The TLS inspection of the URL host: report (null until one has succeeded, or for an http address) with the negotiated version and cipher, alpn, chain (each certificate served: subject, issuer, issuer_org, sans, not_before, not_after, sha256, signature_algorithm, key_algorithm, key_bits), accepted (accepted versions) and findings (code, level crit, warn or info, detail); last_error (the failure of the last inspection), checked_at, changes (the latest certificate changes) and destinations (the certificate of each https destination seen by the checks, redirects included: step, host, port, issuer, not_after, sha256, refused, seen_at). The GET /api/monitors list gives a summary per URL: tls.worst, tls.findings, tls.not_after (the nearest expiry) and tls.host (the host concerned).' },
  { path: '/api/monitors/{id}/errors', params: 'range, tz', role: 'Errors of the period, grouped.' },
  { path: '/api/monitors/{id}/alert', params: '', role: 'Alert settings of the URL.' },
  { path: '/api/incidents', params: 'status, domain_id, monitor_id, range, tz, limit', role: 'Incidents (outage or slowness).' },
  { path: '/api/site', params: '', role: 'The site mode (presentation: true in public mode, private: true in private mode), the default language (language), the number of domains, URLs and recorded requests, alerts (email subscription is available), views (the displays offered) and default_view (the default one).' },
  { path: '/api/settings/mail', params: '', role: 'API key required. Mail sending settings: configured or not, origin (database, or no settings), server, port, user, sender, interface address, time zone, password_set. Never the password.' },
  { path: '/api/subscribers', params: 'id', role: 'API key required. The addresses subscribed to alerts, confirmed or not, with their domains and groups, account (an active account holds the address) and coverage (domains, groups, urls and inherited, the number of domains covered only through a group). With id, only that subscriber, with inherited_names, the names of those domains. suspended marks an item the address is not allowed to follow and space a domain of a personal space, for which nothing is sent to it.' },
  { path: '/api/admin/system', params: '', role: 'API key required. Installed version, Go version, presence of SECRETS_KEY and of the mail configuration (never the values), and checker: the last heartbeat of the collection service (at, started, network_down_since), null if it never started.' },
  { path: '/api/admin/tables', params: '', role: 'API key required. The size of each database table (name, rows, bytes, partitions), from largest to smallest. The raw measurements (checks) count as a single table, with the number of its daily partitions.' },
  { path: '/api/admin/platform', params: 'window (1h, 24h, 7d, 14d)', role: 'API key required. Platform health: the state of each component (components: checker, collection, database, tasks, notifications, api, with state normal, degraded, stopped, unknown or stale, reason, hint, age_seconds), the collection service\'s last state (checker: slots, result categories, histograms, tasks, sending, network, connections, resources), the window of the last 5 minutes (checker_window: coverage, reconciled), the API\'s state, the database (ping_ms, partitions), trends and the timeline (events). alert_mode: the internal alerts setting (GET and PUT /api/settings/platform). See ADMIN.md, “Platform health”.' },
  { path: '/api/settings/logs', params: '', role: 'API key required. The log settings (config: level, files, max_size_mb, max_files, min_free_unit, min_free), their original values (defaults), stored, and the state of the files (status: dir, files, total_bytes, free_bytes, low, lost: lines not written since the API started).' },
  { path: '/api/settings/proxy', params: '', role: 'API key required. The outgoing proxy: enabled, url, user, no_proxy (excluded hosts), display (detailed, proxy or none: what the proxy times show), password_set, and active (the administration proxy applies). Never the password.' },
  { path: '/api/settings/dns', params: '', role: 'API key required. The DNS server in force: value (systeme, cloudflare, google or an IP, or a comma-separated list with up to two backups), source (interface or env), env (DNS_SERVER from .env), address (address queried).' },
  { path: '/api/settings/alerts', params: '', role: 'API key required. Common alert settings: cert_alerts, cert_warn_days (orange), cert_crit_days (red), baseline_factor (slowness sensitivity), baseline_floor_ms (minimum gap), domain_alerts, domain_warn_days, domain_crit_days (domain name), network_guard and network_targets (collection service network safeguard), system_email (addresses warned when the collection service stops), stored. The certificate thresholds are also in GET /api/site.' },
  { path: '/api/settings/retention', params: '', role: 'API key required. Retention of measurements, in days: raw_days (raw measurements, 40 by default), hourly_days (hourly summaries, 183), daily_days (daily summaries, 0: no limit), the original values (defaults), stored, and usage: rows, bytes and oldest date of each level (raw, hourly, daily).' },
  { path: '/api/settings/traces', params: '', role: 'API key required. How long the kept pages of successful requests are kept (keep_hours, from 1 to 720), its original value, the space used (bytes) and their number (count).' },
  { path: '/api/settings/defaults', params: '', role: 'API key required. The default values when adding a URL (frequency, timeout, redirects, measurement scope, browser headers, alerts) and max_redirects, the maximum number of redirects of every URL. The stored field is false until something is saved.' },
  { path: '/api/admin/stats', params: '', role: 'API key required. The figures of the administration dashboard: domains, URLs, requests, incidents, subscribers, database size.' },
  { path: '/api/users', params: '', role: 'API key required. The accounts: id, email, pending (invitation pending), admin, groups, last_login_at. Never the password or its fingerprint.' },
  { path: '/api/user-groups', params: '', role: 'API key required. The user groups: id, name, description, is_admin (the administrators group, unique), members and access (the domain groups it sees: group_id and level, read or manage).' },
  { path: '/api/spaces', params: '', role: 'Signed-in account. The account spaces (its own, created at the first call, then those it is invited to): id, name, role (user or admin), owner, urls, members, then limits (max_urls, min_interval) and defaults, the default values of new URLs.' },
  { path: '/api/spaces/{id}/members', params: '', role: 'Account that is a member of the space. Its members: user_id, email, role, owner and pending (invitation pending).' },
  { path: '/api/subscription', params: 'token', role: 'A subscriber found by the token of the links in their emails (page /abonnement).' },
]
const WRITES = [
  { call: 'POST /api/probe', role: 'API key, or an account that manages a space (space_id: space URL restrictions, one test every 5 seconds). Tests a URL without saving it and returns the measured request, with in addition response (the protocol, the page title and all the response headers) and steps: one entry per request of the path, with its own durations, status code, destination, IP, certificate and phase states.' },
  { call: 'POST /api/favicon', role: 'API key required. Looks for the favicon of a site without saving anything. JSON body: url, or icon_url to check a given image instead of searching. Response: icon_url (address found) and preview (image as data:), both empty if nothing is found, and reason, the reason when the site page did not answer 200 (403, 404, 5xx, unreachable site, anti-bot page) or the given image cannot be used.' },
  { call: 'GET /api/channels', role: 'API key required. The alert connectors (webhook, Slack, Discord, Teams, Telegram, ntfy, and the ticket connectors jira and servicenow), without their address or tokens: only the server name is returned (hint). POST /api/channels creates a connector (name, kind, config, all_domains or domain_ids, enabled), PATCH /api/channels/{id} changes it (a secret left empty is kept as long as the destination and the account do not change, otherwise it must be sent again), DELETE removes it. SECRETS_KEY is required.' },
  { call: 'POST /api/channels/test', role: 'API key required. Sends a test message, saving nothing. Body: kind, config, and id of a saved connector (the empty config fields then come from it, a secret only for the same destination and account). Answers {ok: true} or {ok: false, error}.' },
  { call: 'GET /api/monitors/{id}/checks/{check}/trace', role: 'Open, in public mode as in internal mode. The page received by a request: proto, status_code, content_type, headers, truncated, size_bytes and body (base64). The requests that have one carry "trace": true in /checks. A failed request keeps its page. The others keep it only if the URL has trace_all.' },
  { call: 'POST /api/monitors', role: 'API key required. Adds a URL (409 if it is already monitored). JSON body: url (required), name, is_home (home page of the domain: only one per domain, 409 if the domain already has one), method (GET, HEAD, POST, PUT or PATCH), headers (object), browser_headers, body and body_type (json, form or text), interval_seconds (from 5 to 86400), timeout_seconds, expected_status (text: 200,204 · 2xx · 200-299. Empty = 2xx or 3xx), expected_body, body_not_contains, body_regex, json_checks (one condition per line: $.status == "ok"), expected_headers, target_ip and ip_version (forced IP, like curl --resolve), insecure_tls, credential_id, trace_all (keep the page of every request), maintenance_word (a word whose presence in the response puts the URL in maintenance: no incident or alert), alert_enabled (alert on outages), alert_slow (also alert on slowness), follow_redirects, measure_scope (path, the default, or final: what the durations cover when redirects are followed), thresholds, icon_url (address of the domain icon, empty to look for the site favicon), group_ids (the identifiers of the groups the URL domain joins; 400 if one does not exist, and nothing is created), space_id (the space to add the URL to: the account\'s own by default) and is_public (space: visible to everyone, private by default). An account adds its URLs to its space, with limits: 10 URLs, one measurement per minute at most, GET or HEAD, no credential, header, forced IP or internal address.' },
  { call: 'PATCH /api/monitors/{id}', role: 'API key required. Changes the fields sent (for example {"enabled": false} to pause). An empty icon_url restarts the favicon search. An address becomes the domain icon, shared by all its URLs (400 if it does not return an image).' },
  { call: 'DELETE /api/monitors/{id}', role: 'API key required. Deletes the URL, its requests and its incidents.' },
  { call: 'POST /api/monitors/{id}/maintenance', role: 'API key, or an account that manages the URL. Schedules a maintenance. JSON body: name, note, mode (observe or suspend), timezone (IANA), rule {kind (once, daily, weekly, monthly), date, time, duration_minutes, weekdays (1 Monday to 7 Sunday), day or rank and weekday, until or count}, immediate, end_date and end_time, request_key (the same submission creates one schedule only). /preview, same body: the next five occurrences and overlaps, saving nothing.' },
  { call: 'PATCH /api/monitors/{id}/maintenance/{series}', role: 'Same rights. Replaces a schedule from the occurrence from. …/occurrences/{start} (original start in seconds): {"skip": true} skips this occurrence, otherwise it alone is changed.' },
  { call: 'DELETE /api/monitors/{id}/maintenance/{series}', role: 'Same rights. Cancels what has not started (?from: from that date). POST …/{series}/suspend, /resume and /stop: suspend or resume the series, end the maintenance in progress.' },
  { call: 'PUT /api/monitors/{id}/alert', role: 'API key required. Replaces the alert settings of the URL: alert_enabled, alert_slow, failure_threshold (1 to 20) and the max_*_ms thresholds (null: not monitored).' },
  { call: 'DELETE /api/domains/{id}', role: 'API key, or an account that manages the domain. Deletes the domain, all its URLs, their requests and their incidents, at once.' },
  { call: 'POST /api/monitors/{id}/poll', role: 'API key required. Measures the URL right now, saves the measurement and returns it. At most once every 10 seconds per URL (429 beyond).' },
  { call: 'GET /api/credentials', role: 'API key required. Authentication credentials: name, type (basic, bearer, header), header, user, number of URLs that use it. The secret value is never returned.' },
  { call: 'POST /api/credentials', role: 'API key required. Creates a credential. JSON body: name, kind, secret, and username (basic) or header_name (header). Requires SECRETS_KEY in the .env.' },
  { call: 'PATCH /api/credentials/{id}', role: 'API key required. Changes the fields sent. A missing or empty secret keeps the old one. The URLs that use it are restarted.' },
  { call: 'DELETE /api/credentials/{id}', role: 'API key required. Deletes a credential (400 if it is still in use).' },
  { call: 'POST /api/groups', role: 'API key required. Creates an empty group. JSON body: name (60 characters at most, unique regardless of case) and parent_id (optional: the group containing it). 400 if the name is empty or taken, or if the parent would exceed three levels. 200 groups at most.' },
  { call: 'PUT /api/groups/{id}/parent', role: 'API key required. Puts the group inside another. JSON body: parent_id (null: top level). 400 if this would form a loop (a group inside one of its subgroups) or exceed three levels.' },
  { call: 'PATCH /api/groups/{id}', role: 'API key required. Renames the group, without touching its domains. JSON body: name (same rules as at creation).' },
  { call: 'PUT /api/groups/{id}/domains', role: 'API key required. Changes the group domains. JSON body: domain_ids (the full list, which replaces the previous one), or add and remove (only the domains to add and to remove). A domain can be in several groups. 400 if an identifier is not a domain.' },
  { call: 'POST /api/groups/dependencies', role: 'API key required. Declares that group_id depends on depends_on. JSON body: group_id, depends_on, label (optional, 120 characters at most), required (true by default). 400 for a group depending on itself, a duplicate, a loop (the message gives the path) or an unknown group.' },
  { call: 'PATCH /api/groups/dependencies/{id}', role: 'API key required. Changes the label or required of a dependency.' },
  { call: 'DELETE /api/groups/dependencies/{id}', role: 'API key required. Deletes a dependency.' },
  { call: 'PUT /api/groups/{id}/alerts', role: 'API key required. Sets the group alerts. JSON body, all fields optional: down and slow (alert), down_domain, down_group, slow_domain and slow_group (“any”: one is enough, OR; “all”: all together, AND). 400 if a rule is unknown.' },
  { call: 'DELETE /api/groups/{id}', role: 'API key required. Deletes the group, not its domains.' },
  { call: 'POST /api/subscriptions', role: 'Subscribes an address to the outages of a domain. In private mode, an account subscribes only its own address, to the domains it sees. JSON body: email and domain_id, or email and all: true for all domains, plus language (fr, en, de, es or pt: the language of the emails, that of the page by default). A domain of a personal space answers 409: its alerts are not followed by subscription. A new address receives a confirmation email (one every 10 minutes at most). Response: status pending, pending_recent, already or subscribed.' },
  { call: 'POST /api/subscription/confirm', role: 'Confirms a subscription. JSON body: token.' },
  { call: 'POST /api/subscription/language', role: 'Changes the language of a subscriber emails. JSON body: token and language (fr, en, de, es or pt).' },
  { call: 'POST /api/subscription/unsubscribe', role: 'Stops the alerts of one domain (token, domain_id) or all of them (token alone). Response: the subscriber, or {"gone": true} if they follow nothing any more.' },
  { call: 'PATCH /api/subscribers/{id}', role: 'API key required. Authorizes the suspended subscriptions of an address, or withdraws that authorization. JSON body: authorized (true or false).' },
  { call: 'DELETE /api/subscribers/{id}', role: 'API key required. Removes a subscriber.' },
  { call: 'PUT /api/settings/mail', role: 'API key required. Saves the sending settings, which apply without a restart. JSON body: host, port, user, password, from, public_url, timezone. An empty password keeps the old one, unless host, port or user changes (code 400, send it again). It is encrypted with SECRETS_KEY. DELETE /api/settings/mail clears the settings: no email is sent any more.' },
  { call: 'POST /api/settings/mail/test', role: 'API key required. Sends a test email. JSON body: to, and config (same fields as PUT) to try settings without saving them. One every 20 seconds at most; on failure, the reason given by the server.' },
  { call: 'PUT /api/settings/alerts', role: 'API key required. Saves these settings (a missing field takes its original value). DELETE goes back to the original values.' },
  { call: 'POST /api/monitors/alerts', role: 'API key required. Sets the alerts of several site URLs at once. JSON body: ids, and alert_enabled (outages) and/or alert_slow (slowness). Response: updated, the number of URLs changed, and ignored, the number of space URLs left as they are.' },
  { call: 'PUT /api/settings/logs', role: 'API key required. Sets the logs without a restart; a missing field keeps its value. level: none, error, warn, info, debug or trace; files: single or split; max_size_mb (1 to 1000); max_files (2 to 50); min_free_unit (percent or gb) and min_free. DELETE goes back to the original values. GET /api/logs/preview?anonymize=1 gives the latest lines, GET /api/logs/download?anonymize=1 the zip of the files (anonymize=0 for raw logs).' },
  { call: 'PUT /api/settings/proxy', role: 'API key required. Sets the outgoing proxy, without a restart. JSON body: enabled, url (http://host:port), user, password (encrypted with SECRETS_KEY; empty: the old one is kept, unless url or user changes), no_proxy, display. DELETE /api/settings/proxy goes back to the environment variables (HTTP_PROXY, HTTPS_PROXY, NO_PROXY).' },
  { call: 'POST /api/settings/proxy/test', role: 'API key required. Tries the proxy without saving anything: it connects, asks for a tunnel and reads the response. Optional JSON body: config (same fields as PUT). Answers ok, status (200, 407, 403…), connect_ms, proxy_ms and message.' },
  { call: 'PUT /api/settings/dns', role: 'API key required. Chooses the DNS server of all measurements, without a restart. JSON body: value (systeme, cloudflare, google or an IP, empty to go back to DNS_SERVER from the .env).' },
  { call: 'PUT /api/settings/defaults', role: 'API key required. Saves the default values when adding a URL (same fields as the read). A field missing from a POST /api/monitors or a POST /api/probe takes this value. max_redirects (from 1 to 10) also limits the checks of existing URLs. follow_redirects, measure_scope and max_redirects keep the saved value when they are missing. DELETE /api/settings/defaults goes back to the original values.' },
  { call: 'PUT /api/settings/retention', role: 'API key required. Sets the retention of measurements. JSON body: raw_days (2 at minimum), hourly_days, daily_days. A missing field takes its original value. Inconsistent durations are refused (400), for example hours kept for less time than the raw data. DELETE goes back to the original values.' },
  { call: 'PUT /api/settings/traces', role: 'API key required. How long the kept pages of successful requests are kept. JSON body: keep_hours (from 1 to 720).' },
  { call: 'POST /api/users', role: 'API key required. Creates an account and sends the invitation (link valid for 7 days). JSON body: email and groups (identifiers of user groups). Response: user, mail_sent and, if the email did not go out, invite_url (the link to pass on). Requires PASSWORD_PEPPER in the .env (503 without it). POST /api/users/{id}/invite sends a new invitation to an account that has no password yet.' },
  { call: 'PATCH /api/users/{id}', role: 'API key required. Replaces the groups of the account. JSON body: groups. The last administrator cannot be removed from their group. DELETE /api/users/{id} deletes the account (never the last administrator).' },
  { call: 'POST /api/user-groups', role: 'API key required. Creates a user group. JSON body: name (60 characters at most, unique regardless of case), description and access (list of {group_id, level}, level being read or manage). PATCH /api/user-groups/{id} changes it (the administrators group keeps its name), DELETE /api/user-groups/{id} deletes it (never the administrators group).' },
  { call: 'POST /api/spaces/{id}/members', role: 'Space admin. Invites an address. JSON body: email and role (user: reads, or admin: manages the URLs and invites). An existing account is added as it is; otherwise an account is created and the invitation goes out (invite_url if the email did not go out). 20 invitations per space and per day. PATCH /api/spaces/{id}/members/{user} changes the role (body: role), DELETE removes the member. The owner stays admin and cannot leave their space.' },
  { call: 'PATCH /api/domains/{id}', role: 'Account that manages the domain. Makes a space domain public (visible to everyone) or private (its members only): JSON body is_public. A site domain has no visibility (400).' },
  { call: 'GET /api/settings/accounts', role: 'API key required. The account settings: signup_open (open sign-up), local (by email address), google and microsoft (enabled, client_id, secret_set: never the secret), max_urls, min_interval, invites_per_day, defaults and mail_configured. PUT /api/settings/accounts saves them (an empty secret keeps the old one; the secret is encrypted with SECRETS_KEY).' },
  { call: 'PUT /api/settings/site', role: 'API key required. Chooses the site home page and its default language. JSON body, at least one field: presentation (true: presentation in public mode, false: domain list in internal mode), private (true: private mode, which requires PASSWORD_PEPPER), language (fr, en, de, es or pt), views (the displays offered: liste, grille, ruche, favicons, carte, at least one) with default_view (one of them), dependencies (false: turns off the map dependency layer).' },
]
const FIELDS = [
  { name: 'status', role: 'up, degraded, down, nodata or paused (see States).' },
  { name: 'uptime_24h', role: 'Availability over 24 h, in %. null if there is no request. For a domain: availability of the site (home page).' },
  { name: 'uptime_source', role: 'Domain only. home: uptime_24h comes from the home page - urls: no home page defined, it is the average of the URLs.' },
  { name: 'uptime_urls_24h', role: 'Domain only. Average of the availability of all its URLs, in %.' },
  { name: 'p95_total_24h', role: 'p95 of the total time over 24 h, in ms.' },
  { name: 'violations', role: 'Phases over their threshold on the last request (dns, connect, tls, ttfb, download, total).' },
  { name: 'last_check', role: 'Last request: success, status_code, error, dns_ms, connect_ms, tls_ms, ttfb_ms, download_ms, total_ms, size_bytes, tls_expiry, ip, dns_server, redirects.' },
  { name: 'measure_scope', role: 'On a check, what total_ms and the phases cover: path (every request of the path), final (the last request) or first_response (redirects not followed). Absent on checks made before it was recorded. After a redirect, redirect_ms, path_ms and final_ms are always given.' },
  { name: 'phase_states', role: 'On a check, the phases without a full measurement: skipped, interrupted, failed or unavailable. A phase missing from it was measured, even at 0 ms. failed_phase and failed_step say where the request stopped.' },
]

// The values of the URL parameters stay in French (they are what the application reads).
const PARAMS = [
  { name: 'range', where: 'All pages', values: '15m, 30m, 1h, 2h, 4h, 6h, 12h, 24h (default), 48h, 72h, 7d, 14d, 30d', role: 'Period shown' },
  { name: 'vue', where: 'Domains', values: 'liste (default), grille, ruche, favicons, carte', role: 'How the domains are shown (list, grid, honeycomb, favicons, map), among those the site offers' },
  { name: 'tri', where: 'Domains (list)', values: 'domaine, en-ligne, historique, p95, dispo, panne, lente - absent: by state', role: 'Column that sorts the list' },
  { name: 'ordre', where: 'Domains (list)', values: 'asc (default), desc', role: 'Sort direction' },
  { name: 'page', where: 'Domains (list, grid)', values: 'number, 1 by default', role: 'Page shown' },
  { name: 'par', where: 'Domains (list, grid)', values: '25 (default), 50, 100', role: 'Number of domains per page (the last choice is remembered)' },
  { name: 'domaine', where: 'Domains', values: 'free text', role: 'Keeps only the domains whose name contains this text' },
  { name: 'groupe', where: 'Domains', values: 'identifier of a group', role: 'Keeps only the domains of this group (a group that no longer exists is ignored)' },
  { name: 'status', where: 'Incidents', values: 'resolved, all', role: 'Resolved incidents, or all (default: ongoing)' },
  { name: 'domain', where: 'Incidents', values: 'identifier', role: 'Incidents of a single domain' },
  { name: 'data', where: 'URL', values: 'raw', role: 'Latency chart in raw data (all periods, from 15 min to 30 d)' },
]
</script>

<template>
  <div>
    <header class="intro">
      <h1 class="headline">Documentation</h1>
      <p class="lead muted">
        What the tool measures, how to read each screen and how to manage the monitored URLs.
      </p>
    </header>

    <div class="doc">
      <nav class="toc" aria-label="Contents">
        <ul>
          <li v-for="s in SECTIONS" :key="s.id"><a :href="`#${s.id}`">{{ s.label }}</a></li>
        </ul>
      </nav>

      <article class="prose">
        <!-- ------------------------------------------------------------------ -->
        <section id="fonctionnement">
          <h2>How it works</h2>
          <p>
            The tool queries URLs at regular intervals and times each step of the response.
            Four services work together.
          </p>
          <dl class="defs">
            <dt>Collection service</dt>
            <dd>Sends the requests at the frequency of each URL, measures the phases, records the result and opens or closes incidents.</dd>
            <dt>Database</dt>
            <dd>PostgreSQL. Keeps every request for 40 days (adjustable), then summaries by hour and by day.</dd>
            <dt>API</dt>
            <dd>Computes the states, statistics and curves from the database.</dd>
            <dt>Interface</dt>
            <dd>
              Shows this data and refreshes it every 30 seconds. It also carries the administration area, which keeps
              adding, changing and deleting URLs to itself (see Administration and site mode).
            </dd>
          </dl>

          <h3>Domains and URLs</h3>
          <p>
            Each monitored URL belongs to a domain, derived from its host name:
            <code>example.com</code> and <code>api.example.com</code> are two distinct domains. A leading <code>www.</code>
            is ignored: <code>www.example.com</code> and <code>example.com</code> go into the same domain (the monitored
            URL itself stays the one you entered). A URL that is already monitored (same address, same method, same forced IP) is
            refused when adding it, by the interface as by the API (409 response).
            A domain appears with its first URL and disappears with its last.
          </p>

          <h3>The pages</h3>
          <dl class="defs">
            <dt>Domains</dt>
            <dd>
              <p>
                All domains, as a list (default view), a grid, a honeycomb, favicons or a map: state, history,
                p95 and availability over the chosen period, number of URLs failing or slow. Hovering over these two numbers shows the URLs
                concerned. The site icon is shown between the state dot and the domain name in the list, at the top
                right of the card in the grid.
              </p>
              <p>
                <strong>Group.</strong> When groups exist, a selector next to the search keeps only the domains
                of one group and its subgroups, in every view. The choice is in the address (<code>?groupe=</code>). <code>?groupe=aucun</code> keeps the domains that are in no group, and <code>?affichage=groupes</code> switches the list to the by-group view.
              </p>
              <p>
                <strong>Map.</strong> The list drawn as a tree, from left to right: the site, its groups and their subgroups (by group)
                or its domains (by domain), then the URLs of each domain. Each dot carries the colour and symbol of its state: a tick
                (online), an exclamation mark (slow), a cross (failing), two bars (paused), a question mark (no data), a clock
                (measurements too old) and a blue wrench (maintenance). A group's state follows its AND / OR rules, subgroups
                included. The root takes the most severe state among the domains in your scope, without applying those rules: it
                can fail while every visible group is online. The “i” button of the root and of each group opens the “Why this state?” window:
                the time of the calculation, the rule applied, the counted members, those failing or slow, and those hidden by the
                display (collapsed branch, filter, search, “No group”). “Show” reveals an item's path without changing your choices,
                “Restore my view” hides it again. When the data cannot explain the state, the window says “Origin of the state not
                determined”.
              </p>
              <p>
                “Expand all” opens every branch, then becomes “Collapse all”.
                Clicking the dot of a group or domain expands or collapses its branch, clicking a name opens its page, clicking the
                padlock opens the certificate and the TLS configuration. A collapsed branch keeps its node and a summary of its
                contents (a group's domains counted once, a domain's URLs). An anomaly appearing under a collapsed branch does not
                expand it: a red circle and the words “new anomaly” mark it. “Anomalies only” keeps only the branches leading to a
                failing or slow URL, or one without recent data. “Collapse branches without anomaly” folds the branches that are
                entirely online and keeps the paths to an anomaly, a maintenance or a pause expanded, even under an online group.
                “Domains in no group” (by group) adds those that are in no group, hidden by default. The search covers groups and
                domains and keeps the groups that place each result. “Text version” shows the same tree as lists, for keyboard and
                screen reader users.
              </p>
              <p>
                <strong>Dependencies.</strong> By group, “Show dependencies” draws the dependencies declared by the administration
                between groups: A → B means “A depends on B”, and the potential impact travels from B to A. A dashed arrow is
                required, a dotted one optional. A purple diamond and a note (“risk linked to Authentication”, “indirect dependency to
                check”) mark that a direct or indirect dependency is failing, slow or without recent data. This note never replaces
                the group's measured state and changes neither incidents nor alerts. A group's explanation gives the path
                (Shop → API → Authentication) and the groups it can affect. “Only those of the explained group” limits the arrows to
                that group.
              </p>
              <p>
                <strong>Displays.</strong> The administration chooses those the site offers and the default one (Settings > Public site >
                Displays), and can reset the accounts' choices. Each account then hides the ones it does not want in “My account >
                Displays”.
              </p>
              <p>
                <strong>Sorting.</strong> By default, the list puts the failing domains first, then slow, then without data,
                each in alphabetical order, like the grid and the honeycomb. A click on a column header sorts the
                domains, a second click reverses the direction. “Online” sorts on the share of URLs that are up, “History” on
                the number of periods with failures or slowness. In the left sidebar, “failing” and
                “slow” lead to this list.
              </p>
              <p>
                <strong>Pages.</strong> In the list and the grid, domains are shown in pages of 25, 50 or 100, chosen
                under the list.
              </p>
              <p>
                <strong>Honeycomb.</strong> The domains are laid out in one large cell that grows with their number: one
                cell per domain, with its first two letters. It fills from top to bottom, line by line: the
                domains in trouble are at the top left. The inside is green as long as the site answers, the outline is
                red if at least one URL is failing, yellow if at least one URL is slow (a failure wins over
                slowness), grey without data or paused. The availability over the chosen period is written under the letters. Hovering over a
                cell shows the state of the moment: availability, URLs up, failing, slow, p95, certificate, and
                the history of the period, as in the list. On a phone, the whole honeycomb fits in the width. When the cells are
                small, <strong>Enlarge</strong> makes them bigger and <strong>Whole view</strong> goes back to the overview.
                Tapping a cell shows its name, state, availability and <strong>Open the page</strong> (in a dense honeycomb,
                the first tap also enlarges it).
              </p>
              <p>
                <strong>Favicons.</strong> All the domains are gathered in one large rectangle: each domain is
                represented by the icon of its site, on a faded light tile. The outline is green when all URLs
                are up, red (at least one URL failing) or yellow (at least one URL slow) with a glow when something is
                wrong. A paused domain is greyed out. As in the honeycomb, the domains in trouble are at the top
                left. Hovering over an icon shows the domain name and the same figures and history as the honeycomb. A click opens its
                page. Without an icon, the tile shows the first two letters of the name.
              </p>
            </dd>
            <dt>Domain</dt>
            <dd>
              Each URL of the domain with the detail of its last request, and the p95 latency of the URLs compared on one
              chart, even for a single URL. Under the curves, bars count by period the failed requests
              (red) and the slow requests (yellow) of all the URLs of the domain.
            </dd>
            <dt>URL</dt>
            <dd>
              Indicators, latency by phase, last request, configuration (with the countdown to the next
              poll), errors, response size and request log, with CSV export (see Managing URLs, Export). If the next poll is late
              beyond the maximum delay, the page says so: the collection service may have stopped.
            </dd>
            <dt>Incidents</dt>
            <dd>Outages and slowness, filterable by state, by domain and by period.</dd>
            <dt>Report</dt>
            <dd>
              Two scripts, in Python and PowerShell, that fetch through the API the availability and measurements of all
              domains and all URLs (yesterday and the previous month), as CSV for Power BI or a spreadsheet, with the steps
              to build a report from them. See the <NuxtLinkLocale to="/rapport">Report</NuxtLinkLocale> page.
            </dd>
            <dt>Administration</dt>
            <dd>
              A separate area, protected by a password and a secret address: dashboard, URL management,
              domain groups, email alerts (sending, test email, subscribers) and site settings. It is not linked from any public
              page.
            </dd>
          </dl>

          <h3>Period and refresh</h3>
          <p>
            The selector at the top of the page offers 13 periods, from 15 minutes to 30 days. The chosen period applies to
            every view of the domains (list, grid, honeycomb, favicons, groups), to the page of a domain and of a URL, to the
            charts, the histories and the incident list. Availability and p95 cover that same period everywhere. The state
            (up, failing, slow) stays that of the last measurement. When part of the raw measurements of the period has been
            purged, the p95 of a domain shows “—”: it cannot be derived from the hourly summaries.
          </p>
          <p>
            Data refreshes every 30 seconds. Clicking “Updated … ago” pauses
            the refresh. Clicking again restarts it.
          </p>
          <p>
            A banner at the top of the pages warns when the figures are no longer up to date: in red when the collection service
            has sent no news for 3 minutes (measurements are interrupted), in amber when its network is
            interrupted. It disappears by itself when everything is back to normal.
          </p>

          <h3>Direct links</h3>
          <p>
            Filters are kept in the page address: a copied link reopens exactly the same view.
            For example <code>/?vue=grille&amp;domaine=wiki&amp;range=7d</code> or <code>/incidents?status=all</code>.
          </p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Parameter</th><th>Page</th><th>Values</th><th>Effect</th></tr></thead>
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
          <h2>States</h2>
          <p>Each URL is in one of these six states, recomputed at every request.</p>
          <ul class="states">
            <li v-for="s in STATES" :key="s.status">
              <StatusDot :status="s.status" label />
              <span>{{ s.rule }}</span>
            </li>
          </ul>
          <p>
            A domain takes the most serious state of its URLs. It is “in maintenance” or “paused” only if none of its URLs is in a more serious state (failing, slow, no data, online).
          </p>

          <h3>History bars</h3>
          <p>
            Each bar represents a slice of time. Hovering over a bar shows the time and the number of requests.
          </p>
          <ul class="swatches">
            <li><span class="sw" style="background: var(--down)" aria-hidden="true" />At least one failed request</li>
            <li><span class="sw" style="background: var(--degraded)" aria-hidden="true" />At least one request over a threshold</li>
            <li><span class="sw" style="background: var(--up)" aria-hidden="true" />All requests normal</li>
            <li><span class="sw" style="background: var(--maint)" aria-hidden="true" />Maintenance, scheduled or detected</li>
            <li><span class="sw" style="background: var(--nodata-soft)" aria-hidden="true" />No request</li>
          </ul>
          <p>
            A slice with several results splits its bar in proportion to the checks, without showing their order. During a
            scheduled maintenance window everything is purple, with or without measurements: an HTTP 503 counts as
            maintenance, not as a failure. The detail of the slice gives the number of failed requests.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="requete">
          <h2>A request, phase by phase</h2>
          <p>
            An HTTPS request goes through five successive phases. The tool measures each one separately: this is what
            tells you whether slowness comes from the network, the encryption or the server.
          </p>
          <figure class="example">
            <Waterfall :check="exampleCheck" :monitor="exampleMonitor" />
            <figcaption class="muted">Example: only the TTFB goes over its 100 ms threshold, the server takes too long to answer.</figcaption>
          </figure>

          <ol class="phases">
            <li v-for="p in PHASES" :key="p.key">
              <span class="phase-name"><span class="sw" :style="{ background: p.color }" aria-hidden="true" />{{ p.label }}</span>
              <span v-if="p.key === 'dns'">
                Translation of the domain name into an IP address, by the configured DNS server (Cloudflare 1.1.1.1 by default, Google,
                the machine's own or the company's).
                A high value points to the DNS server or the zone configuration.
              </span>
              <span v-else-if="p.key === 'connect'">
                Opening of the TCP connection (SYN / SYN-ACK). Mostly reflects the network distance to the server.
              </span>
              <span v-else-if="p.key === 'tls'">
                Negotiation of HTTPS encryption. Not performed for an HTTP address. Grows with the server load
                or a long certificate chain.
              </span>
              <span v-else-if="p.key === 'ttfb'">
                <em>Time To First Byte</em>: from the end of sending the request to the first byte received. It includes
                the round trip, intermediaries (CDN, reverse proxy) and the server's work (application, database): a high
                value often points to the server, without proving it on its own. An interim response
                (<code>103 Early Hints</code>) counts as the first byte: waiting for the final response then moves into the
                download.
              </span>
              <span v-else>
                From the first to the last byte read of the response. Depends on the page size and the bandwidth. Reading
                stops at the URL's maximum size (10 MiB by default), and so does the measurement. The size recorded is that
                of the response as read, after decompression: not the network traffic.
              </span>
            </li>
          </ol>
          <p>
            The <strong>total time</strong> is measured separately, from the start to the end of the request. Each request
            opens a new connection: DNS, connection and TLS are therefore measured every time, as for a first-time visitor
            (DNS and CDN caches still apply). The sum of the phases is very close to it without always being equal:
            sending the request (a large POST body, for instance) and small gaps between two phases belong to no phase.
            The last request shows
            this time as “Unattributed”.
          </p>
          <p>
            <strong>When the URL follows redirects</strong>, the “Measurement scope” setting decides what is measured. “Full
            path, redirects included” is the default: each phase adds up all the steps, and waiting for a redirect response
            counts in the TTFB. “Final request only” keeps the last request, whatever its result. In both cases the time spent
            on redirects is recorded separately, the IP and code are those of the last request, and the maximum delay covers
            the whole path. “Test without saving” gives the duration of each step. In the “Requests” list of a URL,
            “2 redirects” shows the share of the redirects and that of the final request. After a change of scope, durations only
            cover the checks of the latest one, and the page says how many are left out. Availability always counts every
            check.
          </p>
          <p>
            A phase that did not take place shows “—” instead of a duration: no DNS with a forced IP, no TLS over HTTP. A
            phase cut by the maximum delay is marked “interrupted”, and one that ends with an error is marked “failed”.
          </p>
          <p>
            <strong>Behind a proxy</strong> (Settings > Monitoring > Proxy), the DNS measured is that of the proxy name (the proxy
            resolves the site) and the connection is the TCP connection to the proxy. In HTTPS, the proxy then answers the
            <code>CONNECT</code> request: this time is one more phase, <strong>Proxy</strong>, between the connection and the TLS. It runs from
            the end of the connection to the proxy to the end of its response headers: sending the request, the proxy's work (it
            resolves the site name and connects to it, without these times being separated) and the response. With an
            <code>https://</code> proxy, the TLS negotiation with the proxy is part of it; the TLS phase remains the site's. The TCP threshold applies to the connection and the proxy together. The proxy test in the administration measures
            the same way, towards <code>example.com:443</code>. The display is chosen in the administration: <em>detailed</em> (the
            connection to the proxy and its response as two phases), <em>Proxy</em> (a single phase that combines both; on an
            average, only the connection of requests that went through the proxy joins it) or <em>none</em> (everything is in a
            single phase named Connection). Both times are always recorded: changing the display loses nothing. The Proxy phase appears in a
            chart or a table only if its data has one. To compare periods, the detailed display is the safest.
          </p>

          <h3>Also recorded</h3>
          <dl class="defs">
            <dt>HTTP code</dt><dd>Response code (200, 301, 404, 503…).</dd>
            <dt>Size</dt><dd>Bytes received, read up to 10 MiB at most.</dd>
            <dt>IP address</dt><dd>Address of the server contacted (last hop in case of redirect). It is followed by “resolved by DNS”, or “forced, no DNS” when the URL has an IP to contact, or “no DNS resolution” when the address is written in the URL.</dd>
            <dt>DNS server</dt><dd>Server that answered the resolution.</dd>
            <dt>Certificate</dt><dd>Host and expiry date of the HTTPS certificate that ends first, among the URL address and the destinations of its redirects. Shown in orange then red under thresholds adjustable in the administration (30 and 7 days by default).</dd>
            <dt>Certificate and TLS</dt>
            <dd>
              Once a day, and as soon as a check sees a certificate with another fingerprint, the collection service inspects the host of each
              https URL, by the same path as the check (DNS, forced IP, proxy): a few TLS handshakes, no HTTP request. A padlock
              next to the domain name (list, grid, domain page, map) and on a URL page sums it up: red if a certificate fails, was refused by a check or
              is under the red threshold, yellow for a real weakness (TLS 1.0 or 1.1, RC4, 3DES, weak key or signature) or under
              the orange threshold, green otherwise. A click opens the details, host by host: the chain summary, each certificate
              (validity, issued by, issued to, names covered, SHA-256 fingerprint, signature, key), the negotiated version and
              suite, the accepted versions and the findings. CBC suites, RSA key exchange and a missing TLS 1.3 are noted without
              colouring the padlock: most servers keep them for old clients, and browsers negotiate a modern suite anyway. Implementation flaws (ROBOT, POODLE-TLS, Heartbleed) and TLS compression are not checked: they
              need a dedicated scanner. Certificate changes are kept for a year. The hosts that redirects lead to are not inspected: the checks
              read their certificate on the way (issuer, expiry date, fingerprint), with no extra request. A change of authority (Let's Encrypt → another)
              sends a certificate alert, a plain renewal by the same authority is only recorded.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="reussite">
          <h2>Success or failure</h2>
          <p>A request succeeds if all three conditions are met:</p>
          <ul>
            <li>the response arrives before the maximum delay of the URL (10 s by default).</li>
            <li>the HTTP code is the expected one: any 2xx or 3xx by default, or a specific code if the URL requires one.</li>
            <li>the expected text, if defined, is in the response.</li>
          </ul>
          <p>
            Otherwise it fails, with a message that gives the reason: <code>statut 503</code>, expected text
            not found, timeout, unknown domain name, connection refused, invalid certificate…
            Redirects are followed, 9 at most by default (from 1 to 10, in the administration’s default values), unless the
            option is turned off: a 3xx code then counts
            as a normal response. The credential, headers and body set for the URL are only sent to the same
            protocol, host and port.
          </p>
          <p>
            A request with no response (timeout, connection that does not complete, connection refused…) keeps the times
            of the phases reached. The one where it stopped is in red, marked “interrupted” if the maximum delay was reached or
            “failed” otherwise. The phases that were not reached stay at “—”.
          </p>
          <p>
            Requests present themselves like a browser (Chrome on Windows, HTTP/2): <code>User-Agent</code>,
            <code>Accept</code>, <code>Accept-Language</code>, <code>Sec-Ch-Ua*</code> and <code>Sec-Fetch-*</code>.
            Without this, some sites answer a monitoring tool with 403 or 429. Headers specific to a URL
            (the <code>headers</code> field of the API) replace those. Some sites (eBay, for example) still block
            any automated request to their pages: monitor a light page instead, such as
            <code>/robots.txt</code>, which shows just as well that the site is online.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="indicateurs">
          <h2>Indicators</h2>
          <p>
            The indicators below (averages per phase, median, p95, p99, minimum, maximum) only cover
            successful requests: a failed request has no meaningful duration. The charts, for their part, also show the
            failed requests whose duration was measured (503 or 403 response, timeout during DNS…), to see
            what happened.
          </p>
          <p>
            Availability is a share of the <strong>requests made</strong>, not of elapsed time: two successful requests in a day
            make 100%. The number of requests (“Failures: 3 / 1,440”) says how many measurements it rests on, and an incident
            shorter than the URL's interval can slip between two requests. For a service commitment over time, the maximum gap
            allowed between two measurements must be agreed separately. 100% and 0% are reserved for exact values: one failure
            in 43,200 requests shows as “&gt; 99.99%”, never “100%”.
          </p>
          <dl class="defs">
            <dt>Availability</dt>
            <dd>
              Share of successful requests (on a URL page, without those in maintenance, counted separately: see below). For a domain, two figures: the <strong>site availability</strong>, that of its home
              page (the URL marked as such in the administration, only one per domain), answers “is the site open?”. The
              <strong>average URL availability</strong> shows the state of the whole. A secondary page that is failing lowers
              the second, not the first: it appears in the Failing and Slow columns. Without a home page defined,
              the site takes the average of the URLs, and the domain page says so. Each URL weighs the same, whatever its
              frequency. The global availability (left sidebar) is the average of the availability of the sites. Below it, a ring shows the share of URLs that are failing (red), slow (amber), up (green) and without data (grey), with the number of URLs to watch in the centre.
            </dd>
            <dt>Observed availability</dt>
            <dd>
              The collection service makes point-in-time checks: availability rests on the checks carried out, and an outage between two
              checks can go unnoticed. Example: two checks succeeded, at 10:00 and at 10:01. A restart between 10:00:20 and
              10:00:28 was not seen: the observed success rate is 100% over these two checks, and the state of the service
              between them remains unknown. A higher frequency reduces these blind spots without proving absolute
              continuity. An HTTP 200 code is not a success by itself: the check also verifies the expected text, headers and
              timeout, and a maintenance page can answer 200. Missing data is neither an outage nor availability.
            </dd>
            <dt>Unavailability</dt>
            <dd>Share of failed requests (unexpected code, timeout, expected text missing…).</dd>
            <dt>Maintenance</dt>
            <dd>
              Share of requests where the site answered with the maintenance word of the URL (“Expected response” field). Neither
              available nor unavailable (a maintenance page can answer 200): availability, unavailability and maintenance together make 100% of the requests.
              It is counted in the raw measurements and in the hour and day summaries. Summaries made before this version did
              not count it: for a period that reads them, it shows as “Unknown”, and those requests count as available.
            </dd>
            <dt>Scheduled maintenance</dt>
            <dd>
              A check made during a window counts as maintenance, whatever its result: an HTTP 503 is not counted as a failure.
              Its code and error stay recorded and visible. Latencies of successful responses are computed as usual. If checks
              are suspended, no measurement is created: the window counts neither as available nor as unavailable, and
              collection coverage does not expect those checks.
            </dd>
            <dt>Median</dt><dd>Half the requests are faster, the other half slower.</dd>
            <dt>Average</dt><dd>Sum of the times divided by the number of requests. A single spike pulls it up.</dd>
            <dt>Trimmed mean</dt>
            <dd>
              Average after discarding the 5% slowest requests. It ignores isolated spikes.
              Below 20 requests, 5% is less than one request: it then equals the average.
            </dd>
            <dt>p95</dt>
            <dd>
              95% of requests are faster than this value. It describes the unfavourable cases, the ones one
              visitor in twenty experiences.
            </dd>
            <dt>Estimated values (≈)</dt>
            <dd>
              Beyond the raw measurements (40 days by default), a period is read from the hour and day summaries. Averages,
              minimum, maximum and counts stay exact. The p95 and the trimmed mean become the weighted average of each
              summary's value: an estimate, shown with “≈”, which can underestimate slowness concentrated in a few hours (six
              slow requests on one day out of two give a real p95 of 1,010 ms, estimated at 510 ms). The median and the p99
              are no longer shown. A summary is read whole: a period that starts or ends mid-hour (or mid-day) counts the
              whole hour if it starts within the period, not at all otherwise.
            </dd>
            <dt>Calculation period</dt>
            <dd>
              When the raw measurements have been purged, a period is read from summaries read whole: the period actually
              analysed can then differ from the period requested. The page of a URL flags it with the “Calculation period”
              button above the indicators, only when the bounds have moved; it gives the requested period, the period actually
              analysed and the resolution (raw measurements, hourly summaries, daily summaries). Example: one full hour of
              failures (60 requests, 00:00 - 01:00) followed by one full successful hour (60 requests, 01:00 - 02:00).
              Requested from 00:30 to 01:30, the period gives 50% while the raw measurements exist, with the requested
              bounds. Once purged, only the 01:00 - 02:00 summary starts within the period: availability is 100%, over the
              analysed period 01:00 - 02:00. The calculation is the same, it is the population that is no longer the same:
              read it with those bounds. A period mixing several resolutions (days, then hours, then raw measurements) is
              detailed segment by segment. A slice without measurements does not move the bounds. The charts, cut into whole
              slices, are not concerned. Dates follow the time zone and format of your browser; the API returns them in UTC.
            </dd>
            <dt>p99</dt><dd>Only one request in a hundred is slower.</dd>
            <dt>Minimum, maximum</dt><dd>The fastest and the slowest request.</dd>
            <dt>Failures</dt><dd>Failed requests out of the total number of requests of the period.</dd>
            <dt>Response size</dt>
            <dd>
              Average size and its change between the start and the end of the period. A sudden drop often
              signals an error page served with a 200 code.
            </dd>
          </dl>
          <aside class="note">
            <p><strong>p95 or trimmed mean?</strong></p>
            <p>
              Out of 100 requests, the p95 is the 95<sup>th</sup> fastest: a high value, above the average.
              The trimmed mean averages the 95 fastest: it stays close to the average, without the spikes.
              The first says “how slow it can get”, the second “how long it usually takes”.
            </p>
          </aside>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="graphiques">
          <h2>Charts</h2>
          <dl class="defs">
            <dt>Slices</dt>
            <dd>
              Over a period, requests are grouped into slices of a round duration (1 min, 5 min, 1 h…) to
              show about 120 points. A slice is never shorter than the frequency of the URL.
            </dd>
            <dt>Minimum, Average, Maximum</dt>
            <dd>
              Average shows the stacked phases, as areas. Minimum and Maximum draw the total time of the
              fastest and the slowest request of each slice. The three can be combined. A slice that contains
              failed requests with a measured duration (503 response, timeout…) counts them: an outage
              leaves no gap in the curve, it makes it rise.
            </dd>
            <dt>Maintenance</dt>
            <dd>
              The curve does not stop during maintenance, detected or scheduled: the measured phases are still drawn, and the
              tooltip says “Measured during maintenance”. When a slice mixes requests in detected maintenance with other
              measured requests, the curve shows only the others. The timings of detected maintenance responses are used by
              the curve only: they count in no indicator, export or alert. A window that suspends checks has no measurement:
              the curve stays empty there.
            </dd>
            <dt>p95 and trimmed mean</dt>
            <dd>
              Drawn only when each slice holds enough requests: a period of 24 h or more, a URL
              checked at least once a minute, and not when Minimum and Maximum are shown together.
            </dd>
            <dt>Raw data</dt>
            <dd>
              On all periods, from 15 min to 30 d: one request, one point, with no grouping or averaging. It is one or
              the other: choosing Minimum, Average or Maximum leaves the raw data, and choosing the raw data unticks these
              three buttons. A request with no response (timeout…) shows the phases reached, to
              see where it got stuck, as in averaged mode. The chart covers the whole chosen period, and the choice is
              kept in the address (<code>?data=raw</code>). Long periods load more points: at one request per
              minute, 30 d hold about 43,000 (17 MB). At one request every 10 seconds, 30 d hold 259,000 (100 MB): a good
              connection is needed. Beyond 4,000 points on screen, only the real minimum and maximum of each pixel column
              are drawn, so the curve keeps all its peaks. Where measurements are missing, the curve stops.
            </dd>
            <dt>Zooming into a period</dt>
            <dd>
              Drag horizontally on the latency chart of a URL, with the mouse or a finger, to show only that range. You can
              do it again inside the range you get. In the top left corner of the chart, “Previous zoom” (arrow) returns to the previous range, “Reset zoom” (frame) to the whole period. With the
              keyboard, “Choose a range with the keyboard” appears when it receives focus, just before the chart. In averaged
              mode, the range snaps to whole slices. Zooming does not read the database again and changes neither the chosen
              period, nor the address, nor the other charts. The history bar keeps the whole period and frames the range
              shown. Changing the period or the URL clears the zoom.
            </dd>
            <dt>Moving and stretching the range</dt>
            <dd>
              On the page of a URL, you can grab that frame, with the mouse or a finger. Drag its centre to move the range
              without changing its duration, or one of its two handles to change only its start or its end. The chart follows
              while you drag, and the statistics are computed on release. “Previous zoom” returns to the state before the whole
              gesture, and the Escape key drops a gesture in progress. With the keyboard, the centre and both handles receive
              focus: the arrows move by one cell of the bar, by ten with Shift, Home and End go to the edges. The frame does not
              snap to the cells. A vertical zoom set by hand keeps the same ceiling during and after the gesture.
            </dd>
            <dt>Selection statistics</dt>
            <dd>
              Under a zoomed chart: number of checks, failures, then in raw data minimum, average, maximum, median and p95 of
              the range shown. The range includes its start and excludes its end. Durations cover successful checks, outside
              maintenance, and follow the code filter (2xx, 5xx…). With no check kept, a duration shows “—”. In averaged
              mode, only the counts are exact: durations require the raw data. If the frame of the bar cuts a slice, the counts
              cover the slices it touches and are preceded by “≈”. The title gives the selected duration and the last line the first and
              last checks actually used. The “i” next to the title details the bounds, the counts and the calculation rules.
            </dd>
            <dt>Vertical zoom</dt>
            <dd>
              The grey slider to the right of the chart lowers the top of the axis: moving it down zooms in on the base, down to 5 ms at the top of the axis. The axis follows the series shown: isolating a phase in the legend makes it start from that phase.
              An isolated 10 s timeout no longer flattens the normal requests: it goes out of the frame, and the tooltip keeps its
              exact value. To show everything, move the slider back up or double-click it.
            </dd>
            <dt>Hover</dt>
            <dd>
              A vertical line follows the mouse and a dot marks the measurement: at the top of the phase stack (the total
              time), and on each curve shown. The tooltip gives the date and all the values at that moment.
            </dd>
            <dt>Legend</dt>
            <dd>
              Hovering over an item highlights it. Clicking shows only that one. Clicking others
              adds them, clicking again removes them. The behaviour is the same on a domain page. The
              “?” button to the right of the legend opens the chart help: the five phases and what each curve represents.
            </dd>
            <dt>Orange line</dt><dd>Total time threshold, if defined.</dd>
            <dt>“Scope changed” line</dt>
            <dd>
              The measurement scope was changed at that moment. The curve stops there, because the durations on either side do not
              cover the same requests.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="incidents">
          <h2>Thresholds and incidents</h2>
          <p>
            Each URL can have a maximum time per phase and for the total. A threshold left empty is not
            monitored. The “incident after N checks in a row” setting avoids reacting to an isolated failure or slowdown.
          </p>
          <dl class="defs">
            <dt>Outage</dt><dd>Opens after N failures in a row. Closes at the first success.</dd>
            <dt>Slowness</dt><dd>Opens after N successful requests in a row over a threshold. Closes at the first normal request. If it closes right after a change of the measurement scope, its state is “Tracking interrupted”: no return to normal was observed. Without a Total threshold, a URL that alerts on slowness is compared with its usual time (median and spread of its last 7 days, recomputed every hour, no alert before 24 h of measurements).</dd>
            <dt>Maintenance</dt><dd>If the response contains the maintenance word of the URL (“Expected response”), no incident or alert: open incidents do not move, and the page received is kept. Its timings count in no average or p95 (the maintenance page answers fast and says nothing about the speed of the site), but the curve draws them (see Charts); the request still counts in availability.</dd>
            <dt>Scheduled maintenance</dt><dd>During the window, no incident, no outage or slowness alert and no recovery message for this URL, and nothing is sent afterwards. Incidents already open stay open until a new measurement allows a conclusion. Certificate, domain name and platform alerts are not muted. Requests made during the window do not open a group incident, but the failure of another URL of the group alerts as usual.</dd>
          </dl>
          <p>
            Each URL has two boxes in the administration list: <strong>Outage</strong> and <strong>Slowness</strong>.
            Those at the top of the list set them for all the URLs shown. The common settings (slowness sensitivity,
            orange and red certificate thresholds) are in Settings > Notifications > Alerts.
          </p>
          <p>
            The start of an incident is the time of the first failure observed in the series; its end, that of the first
            successful check after it. Between two checks, the state of the site remains unknown. A URL has only one incident
            open at a time, and none if its alerts are turned off. Pausing a URL closes its current
            incident.
          </p>
          <p>
            Between the first failure and the N-th, the URL is already “failing” everywhere (red dot: its last check failed), but
            with no incident or email: the outage is only confirmed at the N-th. The URL page, the “Failing” window and the Incidents page say so: “No incident yet:
            1 failure in a row out of 3”. The cause is given alongside: the phase where the request stopped, or what the
            code received means when all the phases succeeded (403: access denied, often robot filtering).
          </p>
          <p>
            The bell, at the top right, lists the latest incidents. A new incident also makes a
            window appear for 8 seconds: red for an outage, yellow for slowness. It pauses while the
            mouse is over it. Each notification can be marked as read, one by one or all together. This state is
            kept in the browser used, not shared between people or between devices.
            “See all notifications” opens the <NuxtLinkLocale to="/notifications">Notifications</NuxtLinkLocale> page: all incidents (outages and slowness, of URLs and of groups) with the number of unread ones, a filter by category, “Mark all as read” and “Delete all” (on the category shown), deleting a single notification, and a display that unrolls as you scroll. The read and deleted state is kept in this browser. Signed in, the “Also everything that is public” box (on the page and in the bell) limits the notifications to the incidents of the domains of your spaces when you untick it.
          </p>
          <p>
            Outages can also be sent by email: see Email alerts. Signed in, the “My subscriptions” page (in the account menu) chooses the followed domains and groups, with two rectangles and arrows.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="mails">
          <h2>Email alerts</h2>
          <p>
            An email goes out when an outage incident opens, then when it closes. For a URL whose Slowness box is
            ticked, slowness does the same (“Slowness”, then “Response time back to normal”). A certificate that falls below
            the orange threshold, then below the red threshold, sends an alert at each threshold, once per certificate and per domain.
            It names the hosts that present it, including those redirects lead to.
            Every 30 seconds, the outages and recoveries that appeared since the previous pass are
            combined into a single email per subscriber, grouped by domain: three URLs of a domain that went down together make one
            email, not three. An outage opened and closed between two passes sends nothing.
          </p>
          <p>
            For each URL that is down, the email gives the start time, the cause, the phase where the request stopped
            (“timeout, TLS phase”), the duration of each phase reached and the link to the URL page. The
            recovery email gives the duration of the outage.
          </p>
          <p>
            Domain names follow the same rule as certificates: an alert at the orange threshold and one at the red
            threshold (30 and 7 days by default), based on the end date published by the registry (RDAP). The same alerts
            also go to the connectors (webhook, Slack, Discord, Teams, Telegram, ntfy, or a Jira or ServiceNow ticket per incident), set in
            Settings > Notifications > Connectors. Finally, the “System alerts” addresses are warned when the
            collection service stops or its network is interrupted for more than 2 minutes, then when they return.
          </p>
          <p>
            When at least 5 domains, and at least half of the domains followed, go down at the same time, the email
            announces it as a probable general outage: an outage this wide usually comes from the monitoring
            network (connection, DNS) rather than from the sites.
          </p>
          <h3>Subscribing</h3>
          <p>
            On the page of a site domain, the field “Receive this domain's outages by email”. A domain of a personal space
            cannot be followed by subscription, even when public: its members set the alerts in “My account”. The administration area
            (Settings > Notifications > Subscribers) subscribes an address to all domains, present and future. An address receives nothing until it has
            clicked the link in the confirmation email: nobody can register someone else's address. Each email
            contains a link to stop the alerts of one domain, or all. These links open a page where you have to
            click: a mail client that opens links to scan them neither confirms nor unsubscribes anyone. A
            deleted domain takes its subscriptions with it. The language of the emails is the one chosen on the page where the person
            subscribes, and it can be changed on the “My subscription” page. In private mode, an address only receives the alerts of what its
            account sees, unless an administrator has authorized it. A subscription that is no longer allowed is suspended, not deleted.
          </p>
          <p>
            The subscriber list shows, for each address, whether an account holds it and how many domains, groups and URLs its
            active subscriptions cover, each domain counted once. For a domain added by a group, the address receives the group
            alerts, not those of each URL.
          </p>
          <h3>Setting up sending</h3>
          <p>
            The sending server is set in the administration (Settings > Notifications > Email sending): server,
            port, user, password, sender. The password is encrypted in the database with
            <code>SECRETS_KEY</code> and is not shown again afterwards. A button sends a test email with the values of the
            form, before saving them. Changes apply within a few seconds. Without a server set, no email goes out, and
            incidents are not kept waiting. The old <code>SMTP_*</code> variables of an existing <code>.env</code> file
            are copied once into the administration when updating, then ignored. Only the site address stays in the
            <code>.env</code>, and it is also used when the interface address is left empty in the administration:
          </p>
          <pre class="inline-code" tabindex="0"><code>PUBLIC_URL=https://monitoring.exemple.com           # site address: email links, SEO tags, sitemap.xml</code></pre>
          <p>
            With the <code>.env</code> file, then restart with <code>docker compose up -d api checker</code>. The password never travels in clear: on port
            587, a server that does not offer STARTTLS is refused. If the server is unreachable, emails wait and
            go out later (retries further and further apart, up to 15 minutes). The API sends at most
            30 emails per hour (confirmations and tests): the form is open to everyone.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="gestion">
          <h2>Managing URLs</h2>
          <p>
            The site’s URLs are managed in the administration area (Monitored URLs page). The public pages have no
            write button: the Configuration section of a URL page is read-only.
          </p>
          <p>
            With an account, the URLs of your space are managed in “My URLs”. “Add a URL” offers two forms: “Basic”
            (address, name, frequency, text expected in the response, visibility, icon and alerts) and “Advanced”, the
            administration form without the settings refused to space URLs (methods other than GET and HEAD, body, headers,
            credential, forced IP, unverified certificate, typed icon, site groups). Each URL then has its “Edit” button
            (response checks, alert thresholds per phase) and its “Maintenance” button.
          </p>
          <dl class="defs">
            <dt>Add</dt>
            <dd>
              “Add a URL” button on the dashboard or in the URL list. The form has four parts: the address, the name, the icon and the frequency, then “Request”
              (method, timeout, headers, body, credential), always shown, and three collapsed panels, “Connection” (forced IP, certificate),
              “Expected response” (codes, content checks) and “Alerts”, whose summary gives the values that will apply.
              “Test without saving” sends a real request and compares its phases with the thresholds entered: handy
              for choosing realistic thresholds.
            </dd>
            <dt>Home page</dt>
            <dd>
              The “Home page of the domain” box (when adding as when changing) designates the page whose availability
              stands for that of the site. A domain has only one: to choose another, untick the
              first one first (otherwise, the addition or change is refused, naming the page concerned). When this
              version was introduced, the pages named “Accueil” were taken over, and failing that the page at the root of the site.
            </dd>
            <dt>Change</dt>
            <dd>“Change” button of the URL list: name, domain icon, polling frequency and maximum delay, expected text, redirects followed or not and measurement scope, alerts on or off, number of checks and thresholds. A frequency change is picked up by the collection service in under a minute.</dd>
            <dt>Domain icon</dt>
            <dd>
              The favicon is looked for on the site as soon as a URL is added: home page tags, web app
              manifest, then <code>/favicon.ico</code> and <code>/apple-touch-icon.png</code>. A subdomain without an
              icon takes that of its parent domain. Among the images found, the sharpest is kept (the vector format
              first). The favicon is looked for by the server, with the same DNS as the requests: it also works for internal
              sites. An icon found is read again every week. A site without an icon is retried every day.
              In the add form, the search starts by itself as soon as the URL is entered (after a short pause
              in typing): the icon appears in the “Domain icon” field, a cog turns during the search, and
              if nothing is found the field stays empty. The “Fetch favicon” button restarts the search, also when changing a URL. When an image address is entered, it becomes “Check the icon” and shows the image or the reason for the refusal.
              This field also lets you give the icon yourself:
              the address of an image (PNG, ICO, SVG, GIF, JPEG or WebP of 512 KiB at most). An icon entered is never
              replaced by the automatic search. Emptying the field goes back to the automatic search. The icon is
              shared by all the URLs of the domain.
            </dd>
            <dt>Maintenance</dt>
            <dd>
              “Maintenance” button of the URL list: a page for the URL, with the window in progress, the next occurrences, the
              series and the history. A maintenance is one-off or recurring (every day, some days of the week, every month), in
              the chosen time zone. Two modes: keep checking without sending alerts, or suspend checks. An upcoming occurrence can
              be edited, skipped or cancelled, alone or with the following ones. A maintenance in progress can be ended early: the
              history keeps the planned and the actual end. The name and the comment are never published.
            </dd>
            <dt>Pause</dt>
            <dd>From the URL list, or from the URL’s edit page. Requests stop within 10 seconds, the history is kept. “Resume” restarts monitoring.</dd>
            <dt>Delete</dt>
            <dd>
              From the URL list. Final, after confirmation: the URL, all its requests and its incidents. The domain is deleted
              with its last URL.
            </dd>
            <dt>Export</dt>
            <dd>
              From the URL page, as CSV. The last hour, the last 6 or 24 hours give every request:
              time (UTC), success, code, error, time of each phase and total in ms, size in bytes, IP and DNS server, then the
              redirects followed, the measurement scope and the state of the phases.
              The last 7 and 30 days give a summary by hour, the previous month and the last 12 months a summary
              by day (requests, successful, averages per phase, p95, minimum, maximum): these summaries are kept well
              after the raw measurements.
            </dd>
          </dl>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="administration">
          <h2>Administration and site mode</h2>
          <p>
            Anyone can view the pages of the site. Changing anything goes through the administration area,
            which is set in the <code>.env</code> file and requires two secrets: an address and a password.
          </p>
          <pre class="inline-code" tabindex="0"><code>ADMIN_PATH=gestion-x7k2           # secret address: https://…/gestion-x7k2 (6 to 40 characters: lowercase letters, digits, - and _)
ADMIN_PASSWORD=un-mot-de-passe-long   # at least 12 characters
API_KEY=une-cle-longue                # for scripts (X-API-Key header)</code></pre>
          <figure class="shot">
            <img src="/captures/en/parametres.webp" width="1440" height="1194" loading="lazy" decoding="async"
                 alt="The administration settings: six cards, Monitoring, Notifications, Public site, Data, Access and security, Operations, with their pages">
            <figcaption class="muted">The administration settings, arranged by theme (screenshot in French).</figcaption>
          </figure>
          <dl class="defs">
            <dt>Secret address</dt>
            <dd>
              It appears in no page nor in <code>robots.txt</code>. Any other address gets a 404 error,
              like a page that does not exist. This is a first protection, in addition to the password. It carries no language prefix:
              its language follows the choice made in the header, otherwise the site language.
            </dd>
            <dt>Login</dt>
            <dd>
              Password only. After 5 errors, login is blocked for a quarter of an hour. The session lasts 8 hours
              and ends with “Log out”. Changing <code>ADMIN_PASSWORD</code> or <code>API_KEY</code> closes all
              open sessions. Without <code>ADMIN_PATH</code> or with a password that is too short, the administration
              area stays closed.
            </dd>
            <dt>Content</dt>
            <dd>
              Dashboard (the state of collection, the incidents to handle, the detected maintenance and the affected groups,
              with the operations figures), Monitored URLs (add, change, pause, delete, Outage and Slowness boxes of each URL),
              Groups (gather domains, see below) and Settings, arranged by theme. Each settings page has its help on the right, and settings apply within a few
              seconds, without a restart. Those that come from the <code>.env</code> file are shown read-only.
            </dd>
            <dt>Groups</dt>
            <dd>
              Gather domains under a name, for example “Production” or “Customers”. In the Groups tab, the list of
              all the groups lets you create, rename and delete them (the domains are never deleted with them). To
              put domains in a group, choose it, select domains in the “Domains” rectangle (a
              search field filters the list), then click the right arrow. The left arrow removes them. A domain can be in several groups. The
              domain list then has a “Group” selector that keeps only the domains of the group, in every
              view. Group management is only in the administration, in internal mode as in public mode.
              A group can contain others, up to three levels (“In” on each group, or at creation): its domains then include
              those of its subgroups, and for its alert rules each subgroup counts as one member, hit according to its own rules.
              A subscription, a connector or an account access on a group also covers its subgroups. Deleting a group moves its
              subgroups to the top level.
              A group can also alert: the “Alerts” button of the list opens a window with two AND / OR rules per alert type (outage, slowness) that say
              when a domain is affected (one or all of its URLs) and when the group is (one or all of its domains). The group
              incident is announced to the group's subscribers, to those of all domains and to the connectors that follow the group. Next to the
              period, “Domains / Groups / My sites” changes the display: by group, with a “No group” entry, or only the domains of the signed-in account (“My sites”).
            </dd>
            <dt>Monitoring</dt>
            <dd>
              Credentials (Basic, Bearer or header, encrypted in the database and never shown again), the default values for
              adding a URL (frequency, timeout, redirects, alerts), DNS resolution (a main server and up to
              two backups) and the outgoing proxy (address, encrypted credentials, excluded hosts, and three displays of its
              times: detailed, a single Proxy phase, or none).
            </dd>
            <dt>Notifications</dt>
            <dd>
              Alerts (slowness sensitivity, certificates, domain names, collection service network safeguard, addresses
              warned when the collection service stops), mail sending (SMTP server and test email), connectors (webhook,
              Slack, Discord, Teams, Telegram, ntfy, and Jira and ServiceNow tickets) and subscribers.
            </dd>
            <dt>Public site</dt>
            <dd>Public or Internal mode, the site language, the public address and search engine optimisation.</dd>
            <dt>Data</dt>
            <dd>
              The size of each table, the retention of measurements (raw, by hour, by day) and that of the kept
              pages.
            </dd>
            <dt>Access and security</dt>
            <dd>Access to the administration, sign-up and sign-in, accounts and their groups, and the keys (only whether they are set).</dd>
            <dt>Operations</dt>
            <dd>
              How ntwrkperf itself runs. Platform usage shows what the site and each personal space consume, as numbers only:
              the administration never receives the domains, addresses or measurements of a private space. From there, a space
              can be suspended: its URLs are no longer measured and its alerts stop, nothing is deleted, and its members are
              told by email. Platform health spots an anomaly (collection service, database, background tasks,
              sending, API, resources). Logs sets the level, files, rotation and minimum free space, and prepares the anonymised
              archive for support. The Trace level details every step: a check is
              followed by its run_id, then its incident and alerts by incident_id. No URL, address or name appears in it. Version and status gives the installed version and the collection service's last signal.
            </dd>
          </dl>

          <h3>Site mode</h3>
          <p>
            The Site mode setting in Settings chooses what visitors see at the base address of the site.
          </p>
          <dl class="defs">
            <dt>Internal</dt>
            <dd>
              Default. The home page is the domain list. The site asks search engines not to
              index it (<code>robots.txt</code>). This is the setting for a tool used inside a company.
            </dd>
            <dt>Public</dt>
            <dd>
              The home page is a presentation page, with its tags for search engines (title, description,
              Open Graph, structured data, <code>sitemap.xml</code>, with the page of each domain). The domain list moves to the address
              <code>/domaines</code>. The site address, needed for these tags, is <code>PUBLIC_URL</code>.
            </dd>
          </dl>

          <h3>Languages</h3>
          <p>
            The interface exists in French, English, German, Spanish and Portuguese. The language is in the address of each public page
            (<code>/fr/</code>, <code>/en/</code>, <code>/de/</code>, <code>/es/</code>, <code>/pt/</code>) and a selector in the header changes it.
            An address without a language (<code>/</code> and old links) leads to the browser language, remembered in a cookie,
            otherwise to the default language of the site, set in Settings > Public site > Site language. That language is also the one
            of the system alerts and of the connectors. Subscribers receive their emails in the language of the page where they subscribed.
            This documentation, the Report page and the legal pages exist in French and English only: German, Spanish and Portuguese show the English version.
          </p>

          <h3>Putting the site online</h3>
          <p>
            The administration password must never travel in clear: on the internet, put an HTTPS
            server (Caddy, nginx…) in front of the interface and have the interface listen on the machine only
            (<code>WEB_HOST=127.0.0.1</code> in <code>.env</code>). The API already listens on the machine only
            (<code>API_HOST</code>). The session cookie is then marked <code>Secure</code>, and reserved for
            the administration area. The security headers (<code>X-Frame-Options</code>,
            <code>X-Content-Type-Options</code>, <code>Referrer-Policy</code>) are sent by the interface. The
            <a href="https://github.com/Tybbow/ntwrkperf/blob/main/INSTALL.md" target="_blank" rel="noopener">INSTALL.md</a>
            guide gives the full nginx configuration, with the certificate.
          </p>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="api">
          <h2>API</h2>
          <p>
            The interface reads its data from a JSON API, available at the same address as the interface, under
            <code>/api/</code>. The same calls can be used to query the data from a script or another tool.
          </p>
          <dl class="defs">
            <dt>Address</dt><dd><code>{{ origin }}/api/…</code>: that of the interface, port 3000.</dd>
            <dt>Authentication</dt>
            <dd>
              Reading is open: no key for the data of the public pages. Writing (adding, changing, deleting a URL,
              removing a subscriber, sending a test email, changing a setting) and reading private data (subscribers, state of
              mail sending, administration statistics) require the API key (<code>API_KEY</code> of the
              <code>.env</code> file) in the <code>X-API-Key</code> header. Subscribing to email alerts stays open: it is
              confirmed by the link in the email. A wrong key gets a 401 error. After 10 errors in 15 minutes, 429.
              It does not open the private content of personal spaces.
            </dd>
            <dt>Personal key</dt>
            <dd>
              With an account, you can create up to 5 keys in “My account”. They go in the same <code>X-API-Key</code> header and
              read the domains, URLs, measurements, groups and incidents your account sees, without being able to change anything:
              any other request gets a 403 error. A revoked key gets a 401 error.
            </dd>
            <dt>Format</dt>
            <dd>
              JSON. Durations in milliseconds, sizes in bytes, percentages from 0 to 100, dates in
              ISO 8601 format in UTC (<code>2026-11-28T02:49:57Z</code>).
            </dd>
            <dt>Period</dt><dd><code>range</code> parameter, see “Choosing the period” below.</dd>
            <dt>Errors</dt>
            <dd>An unrecognised parameter does not cause an error: it takes its default value (for example <code>range</code> → 24 h). Otherwise, HTTP code 404 (not found) or 503 (service unavailable), with a short message in <code>statusMessage</code>. When creating or changing a URL, a 400 or 409 code points to the field to fix.</dd>
          </dl>

          <h3>Choosing the period</h3>
          <p>The <code>range</code> parameter is used the same way on all the calls that cover a period.</p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Value</th><th>Period</th></tr></thead>
              <tbody>
                <tr v-for="r in RANGES_DOC" :key="r.value">
                  <td class="nowrap"><code>{{ r.value }}</code></td><td>{{ r.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="after">
            “Yesterday” and “week” are computed in a time zone: add <code>tz=Europe/Paris</code>
            (IANA name, UTC by default). Without it, “yesterday” runs from midnight to midnight UTC, i.e. 1 h or 2 h
            off French time. The bounds are <code>from</code> included and <code>to</code> excluded.
          </p>
          <p class="after">
            The stats, the series, the errors, the log, the export and the incidents accept these values.
            <code>range</code> cannot be combined with <code>from</code> and <code>to</code> on the log
            (<code>/checks</code>). For incidents, a period keeps those that were active during that time,
            including an incident that started earlier and is still open.
          </p>
          <pre class="inline-code" tabindex="0"><code>{{ origin }}/api/monitors/7ZUayEpVtQ/stats?range=yesterday&amp;tz=Europe/Paris
{{ origin }}/api/monitors/7ZUayEpVtQ/checks?range=week&amp;tz=Europe/Paris&amp;limit=1000
{{ origin }}/api/incidents?range=yesterday&amp;tz=Europe/Paris</code></pre>

          <h3>Reading</h3>
          <p>All these calls are GETs.</p>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Call</th><th>Parameters</th><th>Returns</th></tr></thead>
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
            <code>/checks</code> is paginated: <code>limit</code> is 100 by default, 1000 at most, and
            <code>before</code> and <code>before_id</code> (date and <code>id</code> of the last request received) give the next
            page, without losing a request with the same date. To fetch a whole
            period without paginating, use <code>/export</code>, which walks through the database for you. <code>points</code> sets
            the approximate number of slices of a series (120 by default, 500 at most).
          </p>

          <h3>Main fields</h3>
          <dl class="defs">
            <template v-for="f in FIELDS" :key="f.name">
              <dt><code>{{ f.name }}</code></dt><dd>{{ f.role }}</dd>
            </template>
          </dl>

          <h3>Writing</h3>
          <div class="table-scroll" tabindex="0">
            <table class="grid-table params">
              <thead><tr><th>Call</th><th>Effect</th></tr></thead>
              <tbody>
                <tr v-for="w in WRITES" :key="w.call">
                  <td class="nowrap"><code>{{ w.call }}</code></td><td>{{ w.role }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p class="after">
            Only these write calls are accepted at this address. The others get a 405 error. Without a key,
            a call that requires one gets a 401 error. Example, with curl:
          </p>
          <pre class="inline-code" tabindex="0"><code>curl -X POST "{{ origin }}/api/monitors" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://exemple.fr/", "name": "Accueil", "interval_seconds": 300}'</code></pre>

          <h3>Example scripts</h3>
          <p>
            Three short scripts, in the language of your choice. To change the period, edit the
            <code>PERIODE</code> variable of the export script. They only use tools that are already there:
            curl with jq, Python with no module to install, PowerShell with <code>Invoke-RestMethod</code>.
            The code and its output labels are in French.
          </p>
          <p>
            For a complete report (availability and measurements of all domains, as CSV for Power BI), see the
            <NuxtLinkLocale to="/rapport">Report</NuxtLinkLocale> page.
          </p>
          <div class="langs" role="group" aria-label="Language of the examples">
            <button v-for="l in LANGS" :key="l.value" type="button" :aria-pressed="lang === l.value" @click="lang = l.value">{{ l.label }}</button>
          </div>
          <figure v-for="s in API_SCRIPTS" :key="s.id" class="script">
            <figcaption>
              <strong>{{ s.titleEn }}</strong>
              <span class="muted">{{ s.introEn }}</span>
            </figcaption>
            <CodeBlock :code="code(s.code)" :lang="lang === 'curl' ? 'bash' : lang" />
          </figure>
        </section>

        <!-- ------------------------------------------------------------------ -->
        <section id="donnees">
          <h2>Data and access</h2>
          <p>
            The raw measurements (one row per request) are kept 40 days by default, enough to fetch the whole previous
            month with <code>range=last_month</code>. Each hour and then each finished day is summarised in one row per URL
            (number of requests, averages per phase, minimum, maximum, p95): hours are kept 6 months, days
            with no limit. The durations are set in Settings, Data, Database. The raw measurements are stored in one
            table per day (PostgreSQL partitions): every hour, days that are too old are deleted at once. Incidents are kept.
          </p>
          <p>
            On a period longer than the raw measurements, the stats and the series are read from the summaries: the
            availability, the minimum and the maximum stay exact, the averages are weighted, but there is no median
            or p99 any more, and no filter by HTTP code. The request log, the errors and the codes received only cover the
            raw measurements, and so does the export except with <code>precision=hour</code> or <code>precision=day</code>.
          </p>
          <p>
            The DNS server used for resolution is chosen at startup, with the
            <code>DNS_SERVER</code> variable (<code>.env</code> file), or in Settings > Monitoring > DNS resolution. A comma-separated
            list adds up to two backup servers (<code>systeme,cloudflare</code>): they are used only
            if the main one does not answer (error, or nothing after 3 seconds), never for a name that does not exist,
            and each request records the server that answered. It applies to the collection service as to the “Test” button:
          </p>
          <ul>
            <li><code>cloudflare</code> (1.1.1.1, default) or <code>google</code> (8.8.8.8): public DNS.</li>
            <li>
              <code>systeme</code>: the machine's DNS. This is the choice to make in a company: only it knows the internal
              names (<code>intranet.entreprise.local</code>…). In a container, it appears under the address
              <code>127.0.0.11</code>, Docker's resolver, which relays to the machine's.
            </li>
            <li>the IP address of a DNS server, with or without a port: <code>10.0.0.53</code>, <code>10.0.0.53:5353</code>.</li>
          </ul>
          <p>
            Viewing is open: anyone who reaches the interface sees the states, measurements and incidents
            (including through the API). The addresses of subscribers, the mail configuration and writes are reserved for
            the administration (password) and the API key.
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
