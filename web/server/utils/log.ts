// Journaux du serveur web. Chaque ligne reste sur la sortie standard du processus et, selon le niveau réglé dans
// l'administration (Paramètres > Système > Journaux), part par lots vers l'API, qui l'écrit dans le dossier des journaux sous le
// service « web » (le serveur web n'a pas accès à ce dossier).
//
// Seuls les champs de la liste ci-dessous sortent, et seulement s'ils ont la forme attendue : ni adresse, ni chemin reçu, ni
// message d'erreur libre, ni mot de passe, jeton ou corps de requête. L'API applique sa propre liste à la réception.
import { $fetch } from 'ofetch'

export type LogLevel = 'trace' | 'debug' | 'info' | 'warn' | 'error'
const RANK: Record<LogLevel, number> = { trace: 5, debug: 10, info: 20, warn: 30, error: 40 }
const MIN_RANK: Record<string, number> = { none: 99, error: 40, warn: 30, info: 20, debug: 10, trace: 5 }

const NUM = /^-?\d{1,15}(\.\d{1,6})?$/
const TOKEN = /^[A-Za-z0-9_+-]{1,64}$/
const OP_ID = /^[A-Za-z0-9-]{8,64}$/
const FIELDS: Record<string, RegExp> = {
  event: /^[a-z0-9_]{1,32}(\.[a-z0-9_]{1,32}){0,3}$/,
  request_id: OP_ID, load_id: OP_ID,
  method: TOKEN, reason: TOKEN, outcome: TOKEN, error_type: TOKEN,
  route: /^\/[A-Za-z0-9_/{}<>.-]{0,159}$/,
  http_status: NUM, duration_ms: NUM, attempt: NUM, page: NUM, lost: NUM,
}

// Les segments d'adresse du site. Tout autre segment est remplacé : {id} pour un identifiant, {x} pour le reste.
const SEGMENTS = new Set(('_api _nuxt a-propos abonnement accept acces account accounts adresse affichages admin alert alertes alertes-groupes alerts ancienne-version api ' +
  'auth abonnes base callback cgu channels checks cles codes comptes compte confidentialite confirm connecteurs connexion credentials ' +
  'dashboard de defaults dependencies dns documentation domaines domains donnees download en errors es export favicon favicon.ico ' +
  'favicon.svg ajouter fr groupes groupes-utilisateurs groups icon identifiants incidents ingest inscription invitation invite journaux langue ' +
  'hidden-urls keys language llms.txt login logout logs mail maintenance me members mentions-legales mes-abonnements mes-urls mode monitors next notifications nouvelle occurrences ' +
  'oidc overview pages parametres parent password platform poll preferences preview probe profile proxy pt rapport register ' +
  'retention robots.txt sante series settings site sitemap.xml spaces start stats subscribers subscription subscriptions surveillance ' +
  'resume stop suspend suspension system systeme tables test tls trace traces unsubscribe urls user-groups usage users utilisation valeurs-par-defaut version views').split(' '))

/** La route d'une adresse, sans ce qu'elle porte : /fr/monitors/{id}, /<admin>/parametres, /{x}. */
export function webRoute(path: string | undefined, adminPath = ''): string {
  const bare = (path ?? '').split(/[?#]/)[0] ?? ''
  const out = bare.split('/').slice(0, 12).map((s) => {
    if (!s) return s
    if (adminPath && s === adminPath) return '<admin>'
    if (SEGMENTS.has(s)) return s
    return /^[0-9A-Za-z]{10}$/.test(s) ? '{id}' : '{x}'
  }).join('/')
  return out || '/'
}

/** Le message d'une ligne : une seule ligne, sans adresse ni nom d'hôte, 200 caractères au plus. */
export function scrubMessage(msg: string): string {
  const out = msg
    .replace(/[\u0000-\u001f\u007f-\u009f\u2028\u2029]/g, ' ')
    .replace(/\b[a-z][a-z0-9+.-]*:\/\/[^\s"'<>]+/gi, '[masqué]')
    .replace(/[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+/g, '[masqué]')
    .replace(/\b(\d{1,3}\.){3}\d{1,3}\b/g, '[masqué]')
    .replace(/\b([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}\b/gi, '[masqué]')
    .replace(/[0-9a-f]*(:[0-9a-f]*){3,}/gi, '[masqué]')
  return out.length > 200 ? `${out.slice(0, 200)}…` : out
}

interface Line { t: string; level: LogLevel; msg: string; fields: Record<string, string> }
type Fields = Record<string, string | number | undefined | null>

const HELD_MAX = 500
const QUEUE_MAX = 2000
let level: string | undefined = 'info' // le niveau réglé dans l'administration ; absent tant qu'il n'a pas été lu
let held: Line[] = [] // les lignes écrites avant que le niveau soit connu : « Aucun » ne doit rien laisser passer au démarrage
let queue: Line[] = []
let lost = 0 // lignes qui n'iront pas dans les fichiers : file pleine ou envoi refusé
let sending = false
let timer: unknown // le minuteur d'envoi (Node : un objet ; le type DOM dit nombre)
let lastLevelRead = 0

const enabled = (l: LogLevel) => RANK[l] >= (MIN_RANK[level ?? 'trace'] ?? 20)

function output(line: Line) {
  const fields = Object.entries(line.fields).map(([k, v]) => ` ${k}=${v}`).join('')
  const text = `time=${line.t} level=${line.level.toUpperCase()} service=web msg=${JSON.stringify(line.msg)}${fields}`
  console[line.level === 'trace' || line.level === 'debug' ? 'log' : line.level](text)
  if (!sending) return
  if (queue.length < QUEUE_MAX) queue.push(line)
  else lost++ // l'API injoignable ne fait pas grossir la mémoire sans fin
}

/** Écrit une ligne si son niveau est assez grave pour le réglage en vigueur. */
export function webLog(l: LogLevel, msg: string, fields: Fields = {}) {
  if (!enabled(l)) return
  const clean: Record<string, string> = {}
  for (const [k, v] of Object.entries(fields)) {
    if (v === undefined || v === null || v === '') continue
    if (FIELDS[k]?.test(String(v))) clean[k] = String(v)
  }
  const line: Line = { t: new Date().toISOString(), level: l, msg: scrubMessage(msg), fields: clean }
  if (level !== undefined) output(line)
  else if (held.length < HELD_MAX) held.push(line)
  else lost++
}

/** Le niveau lu dans l'administration. Les lignes retenues sortent alors, ou non, selon lui. */
export function setWebLevel(value: string) {
  level = value
  const waiting = held
  held = []
  for (const line of waiting) if (enabled(line.level)) output(line)
}

/** L'en-tête qui rattache un appel à l'API à la requête du navigateur en cours. */
export function requestIdHeader(event: { context?: object } | undefined): Record<string, string> {
  const id = (event?.context as { requestId?: unknown } | undefined)?.requestId
  return typeof id === 'string' && id ? { 'X-Request-ID': id } : {}
}

/** Démarre l'envoi par lots et la relecture du niveau (une fois). */
export function startWebLogs(apiBase: string, apiKey: string) {
  if (timer) return
  level = undefined
  sending = true
  const started = Date.now()
  const headers = { 'X-API-Key': apiKey }
  const flush = async () => {
    if (level === undefined || Date.now() - lastLevelRead > 10_000) {
      lastLevelRead = Date.now()
      try {
        // X-Log-Poll : cette relecture, toutes les 10 s, ne remplit pas les journaux de l'API.
        const s = await $fetch<{ config?: { level?: string } }>('/api/settings/logs', { baseURL: apiBase, headers: { ...headers, 'X-Log-Poll': '1' }, timeout: 5000 })
        setWebLevel(s.config?.level ?? level ?? 'info')
      } catch {
        // L'API ne répond pas : on garde le dernier niveau, ou la valeur d'origine au bout d'une minute.
        if (level === undefined && Date.now() - started > 60_000) setWebLevel('info')
      }
    }
    if (!queue.length) return
    const lines = queue.splice(0, 400)
    try {
      await $fetch('/api/logs/ingest', { baseURL: apiBase, method: 'POST', headers, body: { lines }, timeout: 5000 })
      if (lost) {
        const n = lost
        lost = 0
        webLog('warn', 'des lignes de journal du serveur web ne sont pas dans les fichiers', { event: 'log.lines_lost', lost: n })
      }
    } catch {
      lost += lines.length // perdues pour les fichiers ; elles sont restées sur la sortie standard
    }
  }
  const t = setInterval(flush, 2000)
  ;(t as { unref?: () => void }).unref?.()
  timer = t
  void flush()
}

/** Pour les tests : remet l'état d'un processus neuf, au niveau donné. */
export function resetWebLog(value = 'info') {
  level = value
  held = []
  queue = []
  lost = 0
  sending = false
}
