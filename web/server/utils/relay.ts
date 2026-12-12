// Relais vers l'API Go : la clé est ajoutée côté serveur et n'atteint jamais le navigateur.
// Deux niveaux d'accès :
//  - public : lecture libre (sauf les données privées), et l'abonnement aux alertes par mail ;
//  - admin : tout le reste (ajouter, modifier, supprimer une URL, abonnés, mails, réglages). Réservé à la session de
//    l'espace d'administration, ou à une requête portant la clé d'API (X-API-Key) pour les scripts.
// Les messages d'erreur ne décrivent jamais le fonctionnement interne : introuvable, requête invalide ou
// service indisponible. Seuls les messages de validation d'un formulaire sont transmis tels quels.
import { FetchError } from 'ofetch'
import type { H3Event } from 'h3'

export type Access = 'public' | 'admin'

const SAFE_PATH = /^[a-z0-9/_-]+$/i
const STREAMED = /(\/(export|icon)|^logs\/download)$/
// En-têtes de la réponse transmis tels quels : type, nom de fichier, cache de l'icône et ses protections (un SVG ouvert
// directement ne doit exécuter aucun script).
const FORWARDED = ['content-type', 'content-disposition', 'cache-control', 'content-security-policy', 'x-content-type-options']

const PUBLIC_READS = /^(overview|site|domains|domains\/series|domains\/[0-9A-Za-z]{10}|domains\/[0-9A-Za-z]{10}\/(series|icon)|monitors|monitors\/[0-9A-Za-z]{10}|monitors\/[0-9A-Za-z]{10}\/(checks|export|stats|series|errors|codes|alert)|monitors\/[0-9A-Za-z]{10}\/checks\/[0-9A-Za-z]{10}\/trace|incidents|subscription|groups|groups\/(overview|series|incidents))$/
// Données privées : adresses des abonnés, configuration du mail, statistiques de l'administration.
// Les pages gardées (la réponse du serveur surveillé) se lisent comme le reste : tout visiteur, en mode public aussi (démonstration).
const ADMIN_READS = /^(subscribers|settings\/(mail|dns|defaults|traces|alerts|retention|proxy|logs)|groups\/alerts|logs\/preview|logs\/download|admin\/(stats|system|tables)|credentials|channels)$/
const WRITES: Record<string, { public?: RegExp; admin: RegExp }> = {
  POST: { public: /^(subscriptions|subscription\/(confirm|unsubscribe|language))$/, admin: /^(probe|favicon|groups|monitors|monitors\/alerts|credentials|channels|channels\/test|monitors\/[0-9A-Za-z]{10}\/poll|settings\/(mail|proxy)\/test)$/ },
  PATCH: { admin: /^(monitors|credentials|channels|groups)\/[0-9A-Za-z]{10}$/ },
  PUT: { admin: /^(settings\/(site|dns|defaults|traces|mail|alerts|retention|proxy|logs)|groups\/[0-9A-Za-z]{10}\/(domains|alerts))$/ },
  DELETE: { admin: /^((monitors|subscribers|credentials|channels|groups)\/[0-9A-Za-z]{10}|settings\/(defaults|mail|alerts|retention|proxy|logs))$/ },
}

/** Cet appel existe-t-il pour ce niveau d'accès ? */
export function allowed(method: string, path: string, access: Access): boolean {
  if (method === 'GET') return PUBLIC_READS.test(path) || (access === 'admin' && ADMIN_READS.test(path))
  const w = WRITES[method]
  return !!w && (!!w.public?.test(path) || (access === 'admin' && w.admin.test(path)))
}

const notFound = () => createError({ statusCode: 404, statusMessage: 'Introuvable' })
const unavailable = () => createError({ statusCode: 503, statusMessage: 'Service momentanément indisponible' })

/** Erreur renvoyée au navigateur, à partir du code et du message de l'API. */
function publicError(method: string, status: number, message: string | undefined) {
  if (status === 404) return notFound()
  // 400 et 409 sur une écriture : message de validation destiné à l'utilisateur (champ à corriger, doublon).
  if (method !== 'GET' && (status === 400 || status === 409) && message) return createError({ statusCode: status, statusMessage: message })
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
function hideSecrets(path: string, data: any) {
  const strip = (m: any) => { if (m && typeof m === 'object') for (const k of PRIVATE_FIELDS) delete m[k] }
  if (path === 'monitors' && Array.isArray(data)) data.forEach(strip)
  else if (/^monitors\/[0-9A-Za-z]{10}$/.test(path)) strip(data)
  else if (/^domains\/[0-9A-Za-z]{10}$/.test(path) && Array.isArray(data?.urls)) data.urls.forEach(strip)
  return data
}

export async function relay(event: H3Event, path: string, access: Access): Promise<unknown> {
  const method = event.method
  if (!SAFE_PATH.test(path) || path.includes('..')) throw notFound()
  if (!allowed(method, path, access)) {
    // Un appel d'administration sans droit : on le dit (il est documenté). Un appel inconnu : introuvable.
    if (allowed(method, path, 'admin')) throw createError({ statusCode: 401, statusMessage: 'Accès réservé : clé d\'API requise (en-tête X-API-Key).' })
    throw method === 'GET' ? notFound() : createError({ statusCode: 405, statusMessage: 'Méthode non autorisée' })
  }
  const { apiBase, apiKey } = useRuntimeConfig(event)
  try {
    // Export (volumineux) et icône (image) : la réponse n'est pas du JSON, on la fait suivre au fil de l'eau.
    if (method === 'GET' && STREAMED.test(path)) {
      const res = await $fetch.raw(`/api/${path}`, {
        baseURL: apiBase, query: getQuery(event), headers: { 'X-API-Key': apiKey },
        responseType: 'stream', ignoreResponseError: true, timeout: 70000,
      })
      if (!res.ok) throw publicError(method, res.status, undefined)
      for (const h of FORWARDED) {
        const v = res.headers.get(h)
        if (v) setResponseHeader(event, h, v)
      }
      return sendStream(event, res._data as ReadableStream)
    }
    const data = await $fetch<unknown>(`/api/${path}`, {
      baseURL: apiBase,
      method,
      body: method === 'GET' ? undefined : await readBody(event),
      query: getQuery(event),
      headers: { 'X-API-Key': apiKey },
      timeout: 70000, // un test peut durer jusqu'à 60 s
    })
    return access === 'public' ? hideSecrets(path, data) : data
  } catch (err) {
    if (err && typeof err === 'object' && 'statusCode' in err && !(err instanceof FetchError)) throw err // erreur déjà formée ci-dessus
    if (err instanceof FetchError && err.statusCode) throw publicError(method, err.statusCode, err.data?.error)
    throw unavailable()
  }
}
