// Relais vers l'API Go : la clé est ajoutée côté serveur et n'atteint jamais le navigateur.
// Trois niveaux d'accès :
//  - none : visiteur anonyme en mode privé : seulement le mode du site (la page de connexion en a besoin) et les liens des mails
//    d'abonnement ;
//  - public : lecture libre (sauf les données privées), et l'abonnement aux alertes par mail. Le visiteur sans compte est annoncé à l'API
//    (X-Visitor) : elle ne lui montre que les domaines publics ;
//  - user : un compte connecté : le niveau public, plus son espace (ajouter, modifier, mettre en pause ses URL, les rendre publiques,
//    inviter). Son jeton de session (X-User-Token) est transmis : l'API limite tout à son périmètre ;
//  - admin : tout le reste (ajouter, modifier, supprimer une URL, abonnés, mails, réglages). Réservé à la session de
//    l'espace d'administration, ou à une requête portant la clé d'API (X-API-Key) pour les scripts.
// La clé personnelle d'un compte (X-API-Key aussi) lit comme « public », mais dans le périmètre du compte : elle est transmise à
// l'API (X-User-Key), qui la vérifie.
// Les messages d'erreur ne décrivent jamais le fonctionnement interne : introuvable, requête invalide ou
// service indisponible. Seuls les messages de validation d'un formulaire sont transmis tels quels.
import { FetchError } from 'ofetch'
import type { H3Event } from 'h3'

export type Access = 'none' | 'public' | 'user' | 'admin'

const SAFE_PATH = /^[a-z0-9/_-]+$/i
const STREAMED = /(\/(export|icon)|^logs\/download)$/
// En-têtes de la réponse transmis tels quels : type, nom de fichier, cache de l'icône et ses protections (un SVG ouvert
// directement ne doit exécuter aucun script).
const FORWARDED = ['content-type', 'content-disposition', 'cache-control', 'content-security-policy', 'x-content-type-options']

const PUBLIC_READS = /^(overview|site|domains|domains\/(series|stats)|domains\/[0-9A-Za-z]{10}|domains\/[0-9A-Za-z]{10}\/(series|stats|icon|tls)|monitors|monitors\/[0-9A-Za-z]{10}|monitors\/[0-9A-Za-z]{10}\/(checks|export|stats|series|errors|codes|alert|tls)|monitors\/[0-9A-Za-z]{10}\/checks\/[0-9A-Za-z]{10}\/trace|incidents|subscription|groups|groups\/(overview|series|incidents|dependencies))$/
// Données privées : adresses des abonnés, configuration du mail, statistiques de l'administration.
// Les pages gardées (la réponse du serveur surveillé) se lisent comme le reste : tout visiteur, en mode public aussi (démonstration).
const ADMIN_READS = /^(subscribers|users|user-groups|settings\/(accounts|mail|dns|defaults|traces|alerts|retention|proxy|logs|platform)|groups\/alerts|logs\/preview|logs\/download|admin\/(stats|dashboard|system|tables|platform|usage|hidden-urls)|credentials|channels|maintenance\/next|monitors\/[0-9A-Za-z]{10}\/maintenance)$/
const WRITES: Record<string, { public?: RegExp; admin: RegExp }> = {
  POST: { public: /^(subscriptions|subscription\/(confirm|unsubscribe|language))$/, admin: /^(probe|favicon|groups|groups\/dependencies|users|users\/[0-9A-Za-z]{10}\/invite|user-groups|monitors|monitors\/alerts|credentials|channels|channels\/test|monitors\/[0-9A-Za-z]{10}\/poll|monitors\/[0-9A-Za-z]{10}\/maintenance(\/preview|\/[0-9A-Za-z]{10}\/(suspend|resume|stop))?|settings\/(mail|proxy)\/test)$/ },
  PATCH: { admin: /^((monitors|subscribers|credentials|channels|groups|groups\/dependencies|users|user-groups)\/[0-9A-Za-z]{10}|monitors\/[0-9A-Za-z]{10}\/maintenance\/[0-9A-Za-z]{10}(\/occurrences\/\d{1,12})?)$/ },
  PUT: { admin: /^(settings\/(accounts|site|dns|defaults|traces|mail|alerts|retention|proxy|logs|platform)|groups\/[0-9A-Za-z]{10}\/(domains|alerts|parent)|monitors\/[0-9A-Za-z]{10}\/alert|admin\/spaces\/[0-9A-Za-z]{10}\/suspension)$/ },
  DELETE: { admin: /^((monitors|domains|subscribers|credentials|channels|groups|groups\/dependencies|users|user-groups)\/[0-9A-Za-z]{10}|monitors\/[0-9A-Za-z]{10}\/maintenance\/[0-9A-Za-z]{10}|settings\/(defaults|mail|alerts|retention|proxy|logs))$/ },
}

// Ce que voit un visiteur anonyme en mode privé : le mode du site, et les liens des mails d'abonnement.
const NONE_READS = /^(site|subscription)$/
const NONE_WRITES = /^subscription\/(confirm|unsubscribe|language)$/

const ID = '[0-9A-Za-z]{10}'
// L'espace d'un compte connecté. L'API vérifie ses droits (admin de l'espace, plafond d'URL, restrictions des URL d'espace).
// « settings » (tous les réglages d'une URL) et les maintenances ne sont rendus qu'à qui gère l'URL.
const USER_READS = new RegExp(`^(spaces(/${ID}/members)?|auth/account|auth/subscriptions|auth/keys|monitors/${ID}/(settings|maintenance))$`)
const USER_MAINTENANCE = `monitors/${ID}/maintenance`
const USER_WRITES: Record<string, RegExp> = {
  POST: new RegExp(`^(monitors|probe|monitors/${ID}/poll|spaces/${ID}/members|auth/password|auth/preferences|auth/profile|auth/views|auth/keys)$|^${USER_MAINTENANCE}(/preview|/${ID}/(suspend|resume|stop))?$`),
  PATCH: new RegExp(`^(monitors|domains)/${ID}$|^spaces/${ID}/members/${ID}$|^${USER_MAINTENANCE}/${ID}(/occurrences/\\d{1,12})?$`),
  PUT: new RegExp('^auth/subscriptions$'),
  DELETE: new RegExp(`^(monitors|domains)/${ID}$|^spaces/${ID}/members/${ID}$|^auth/account$|^auth/keys/${ID}$|^${USER_MAINTENANCE}/${ID}$`),
}

/** Une clé personnelle ne fait que lire ce qui se lit sur le site ; l'API limite ensuite à ce que voit son compte. */
export const keyAllowed = (method: string, path: string): boolean => method === 'GET' && PUBLIC_READS.test(path) && path !== 'subscription'

/** Cet appel existe-t-il pour ce niveau d'accès ? */
export function allowed(method: string, path: string, access: Access): boolean {
  if (access === 'user' && (method === 'GET' ? USER_READS.test(path) : !!USER_WRITES[method]?.test(path))) return true
  if (access === 'none') return method === 'GET' ? NONE_READS.test(path) : method === 'POST' && NONE_WRITES.test(path)
  if (method === 'GET') return PUBLIC_READS.test(path) || (access === 'admin' && ADMIN_READS.test(path))
  const w = WRITES[method]
  return !!w && (!!w.public?.test(path) || (access === 'admin' && w.admin.test(path)))
}

/** Ce que le mode privé laisse voir d'un visiteur anonyme : le mode et la langue, rien sur le contenu. */
function publicSite(data: any) {
  return { presentation: false, private: !!data?.private, accounts: !!data?.accounts, signup: !!data?.signup, google: !!data?.google, microsoft: !!data?.microsoft, language: data?.language, alerts: false, domains: 0, monitors: 0, checks: 0, views: data?.views, default_view: data?.default_view }
}

const notFound = () => createError({ statusCode: 404, statusMessage: 'Introuvable' })
const unavailable = () => createError({ statusCode: 503, statusMessage: 'Service momentanément indisponible' })
export const KEY_REFUSED = 'Clé d\'API invalide.'

/** Erreur renvoyée au navigateur, à partir du code et du message de l'API. */
function publicError(method: string, status: number, message: string | undefined) {
  if (status === 404) return notFound()
  // 400 et 409 sur une écriture : message de validation destiné à l'utilisateur (champ à corriger, doublon).
  if (method !== 'GET' && (status === 400 || status === 409) && message) return createError({ statusCode: status, statusMessage: message })
  // 401 : la clé personnelle est inconnue ou révoquée.
  if (status === 401 && message?.startsWith('clé')) return createError({ statusCode: 401, statusMessage: KEY_REFUSED })
  // 401 : la session d'un compte a expiré (l'API l'a refusée). 403 sur une écriture : hors des droits du compte.
  if (status === 401 && message?.startsWith('session')) return createError({ statusCode: 401, statusMessage: 'Session expirée : reconnectez-vous.' })
  if (method !== 'GET' && status === 403 && message) return createError({ statusCode: 403, statusMessage: message })
  // 502 sur une écriture : un mail qui n'a pas pu partir ; le message le dit sans rien révéler du serveur.
  // 429 : un des plafonds de l'API (mails par heure…).
  if (method !== 'GET' && (status === 502 || status === 429) && message) return createError({ statusCode: status, statusMessage: message })
  // 429 sur une lecture : les exports simultanés sont plafonnés.
  if (status === 429) return createError({ statusCode: 429, statusMessage: 'Trop de requêtes : réessayez dans un instant.' })
  if (status >= 400 && status < 500 && status !== 401 && status !== 403) return createError({ statusCode: 400, statusMessage: 'Requête invalide' })
  return unavailable() // 401/403 (configuration) et 5xx : rien sur la cause
}

// Tout ce qui touche à la façon d'interroger un serveur (en-têtes, corps, IP imposée, identifiant, vérifications) ne
// sort que par l'administration : jetons d'accès éventuels, adresses internes, noms d'identifiants.
const PRIVATE_FIELDS = ['headers', 'body', 'body_type', 'target_ip', 'ip_version', 'insecure_tls', 'credential_id',
  'body_not_contains', 'body_regex', 'json_checks', 'expected_headers', 'trace_all', 'maintenance_word']
export function hideSecrets(path: string, data: any) {
  const strip = (m: any) => { if (m && typeof m === 'object') for (const k of PRIVATE_FIELDS) delete m[k] }
  if (path === 'monitors') (Array.isArray(data) ? data : [data]).forEach(strip) // liste, ou URL ajoutée (POST)
  else if (/^monitors\/[0-9A-Za-z]{10}$/.test(path)) strip(data)
  else if (/^domains\/[0-9A-Za-z]{10}$/.test(path) && Array.isArray(data?.urls)) data.urls.forEach(strip)
  return data
}

export async function relay(event: H3Event, path: string, access: Access, token?: string, userKey?: string): Promise<unknown> {
  const method = event.method
  if (!SAFE_PATH.test(path) || path.includes('..')) throw notFound()
  if (userKey && !keyAllowed(method, path)) throw createError({ statusCode: 403, statusMessage: 'Une clé personnelle permet seulement de lire les domaines, les URL et leurs mesures.' })
  if (!allowed(method, path, access)) {
    // Un appel d'administration sans droit : on le dit (il est documenté). Un appel inconnu : introuvable.
    if (allowed(method, path, 'admin')) throw createError({ statusCode: 401, statusMessage: 'Accès réservé : clé d\'API requise (en-tête X-API-Key).' })
    throw method === 'GET' ? notFound() : createError({ statusCode: 405, statusMessage: 'Méthode non autorisée' })
  }
  const { apiBase, apiKey } = useRuntimeConfig(event)
  const headers: Record<string, string> = { 'X-API-Key': apiKey }
  if (token) headers['X-User-Token'] = token
  else if (userKey) headers['X-User-Key'] = userKey
  else if (access !== 'admin') headers['X-Visitor'] = '1' // sans compte : l'API ne montre que le public
  Object.assign(headers, requestIdHeader(event))
  // Un chargement de l'interface fait de plusieurs requêtes : son identifiant et le rang de la requête suivent jusqu'à l'API.
  const load = getHeader(event, 'x-load-id')
  if (load && /^[A-Za-z0-9-]{16,64}$/.test(load)) {
    headers['X-Load-ID'] = load
    const page = getHeader(event, 'x-load-page')
    if (page && /^\d{1,5}$/.test(page)) headers['X-Load-Page'] = page
  }
  // Une requête rejouée en visiteur après un refus de session est une seconde tentative (voir api/[...path].ts).
  const attempt = (event.context.relayAttempt = Number(event.context.relayAttempt ?? 0) + 1)
  const trace = { request_id: headers['X-Request-ID'], load_id: headers['X-Load-ID'], page: headers['X-Load-Page'], route: webRoute(`/api/${path}`), attempt }
  webLog('trace', 'appel à l’API', { event: 'relay.started', method, ...trace })
  let status: number | undefined
  const started = Date.now()
  let outcome: 'ok' | 'failed' | 'timeout' | 'upstream5xx' = 'ok' // pour l'autosurveillance (voir telemetry.ts)
  try {
    // Export (volumineux) et icône (image) : la réponse n'est pas du JSON, on la fait suivre au fil de l'eau.
    if (method === 'GET' && STREAMED.test(path)) {
      const res = await $fetch.raw(`/api/${path}`, {
        baseURL: apiBase, query: getQuery(event), headers,
        responseType: 'stream', ignoreResponseError: true, timeout: 70000,
      })
      status = res.status
      if (!res.ok) {
        if (res.status >= 500) outcome = 'upstream5xx'
        // Le corps n'est pas lu : avec un jeton de compte, un refus (401) de l'API ne peut être que celui de la session.
        throw publicError(method, res.status, res.status === 401 ? (token ? 'session' : userKey ? 'clé' : undefined) : undefined)
      }
      for (const h of FORWARDED) {
        const v = res.headers.get(h)
        if (v) setResponseHeader(event, h, v)
      }
      // Avec un compte ou sa clé, la réponse dépend de lui : un cache partagé ne doit pas la garder (l'icône reste dans son navigateur).
      if (access !== 'public' || userKey) setResponseHeader(event, 'Cache-Control', (res.headers.get('cache-control') ?? 'no-store').replace(/\bpublic\b/, 'private'))
      return sendStream(event, res._data as ReadableStream)
    }
    const data = await $fetch<unknown>(`/api/${path}`, {
      onResponse: ({ response }) => { status = response.status },
      baseURL: apiBase,
      method,
      body: method === 'GET' ? undefined : await readBody(event),
      query: getQuery(event),
      headers,
      timeout: 70000, // un test peut durer jusqu'à 60 s
    })
    // Des données vivantes, et propres à l'appelant (compte, mode du site) : jamais gardées par un cache partagé.
    setResponseHeader(event, 'Cache-Control', 'private, no-store')
    if (access === 'none' && path === 'site') return publicSite(data) // en mode privé, ni les nombres ni le reste
    return access === 'admin' ? data : hideSecrets(path, data)
  } catch (err) {
    if (err && typeof err === 'object' && 'statusCode' in err && !(err instanceof FetchError)) throw err // erreur déjà formée ci-dessus
    if (err instanceof FetchError && err.statusCode) {
      if (err.statusCode >= 500) outcome = 'upstream5xx'
      throw publicError(method, err.statusCode, err.data?.error)
    }
    outcome = /timeout|aborted/i.test(String((err as Error)?.name ?? '') + String((err as Error)?.message ?? '')) ? 'timeout' : 'failed'
    throw unavailable()
  } finally {
    // Sans code HTTP, l'API n'a pas répondu. La réponse d'un export ou d'une icône part ensuite : sa fin est celle de la requête.
    webLog('trace', 'réponse de l’API', { event: 'relay.finished', ...trace, http_status: status, outcome, duration_ms: Date.now() - started })
    countRelay(outcome, Date.now() - started)
  }
}
