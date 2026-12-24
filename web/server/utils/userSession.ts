// Session des comptes : un cookie qui porte le jeton de session de l'API Go. Le jeton ne sert qu'à l'API : le serveur web le lit dans
// le cookie et l'ajoute aux requêtes (en-tête X-User-Token). La connexion et le mot de passe sont gérés par l'API.
import type { H3Event } from 'h3'
import type { SessionUser } from '#shared/user'

export const USER_COOKIE = 'ntwrkperf_session'
const SESSION_SECONDS = 12 * 60 * 60 // comme l'API (db.SessionTTL)
const QUARTER = 15 * 60_000

// Limite des essais de connexion : 5 erreurs par adresse IP et par quart d'heure, 10 par compte, 50 pour tout le site.
export const userLoginByIp = new FailureLimiter(5, QUARTER)
export const userLoginByAccount = new FailureLimiter(10, QUARTER)
export const userLoginAll = new FailureLimiter(50, QUARTER)

export type { SessionUser }

/** Le jeton du cookie de session, s'il a la forme d'un jeton (sans le vérifier auprès de l'API). */
export function sessionToken(event: H3Event): string | null {
  const token = getCookie(event, USER_COOKIE)
  return token && /^[\w-]{20,100}$/.test(token) ? token : null
}

/** L'API a refusé le jeton transmis : session fermée ou expirée (voir publicError dans relay.ts). */
export function sessionRefused(err: unknown): boolean {
  return (err as { statusCode?: number })?.statusCode === 401 && /^Session expirée/.test(String((err as { statusMessage?: string })?.statusMessage ?? ''))
}

/** Le compte connecté (jeton et compte), lu une fois par requête ; null sans session valide. */
export async function currentUser(event: H3Event): Promise<{ token: string; user: SessionUser } | null> {
  if (event.context.userSession !== undefined) return event.context.userSession
  const token = sessionToken(event)
  let out: { token: string; user: SessionUser } | null = null
  if (token) {
    const { apiBase, apiKey } = useRuntimeConfig(event)
    try {
      const res = await $fetch<{ user: SessionUser | null }>('/api/auth/me', {
        baseURL: apiBase, headers: { 'X-API-Key': apiKey, 'X-User-Token': token, ...requestIdHeader(event) }, timeout: 5000,
      })
      if (res?.user) out = { token, user: res.user }
    } catch (err: any) {
      // Seul un refus de l'API (401) veut dire « session expirée ou fermée ». Une API injoignable ne déconnecte personne.
      if ((err?.statusCode ?? err?.response?.status) !== 401) throw createError({ statusCode: 503, statusMessage: 'Service momentanément indisponible' })
    }
    if (!out) deleteCookie(event, USER_COOKIE, { path: '/' })
  }
  event.context.userSession = out
  return out
}

export function setUserCookie(event: H3Event, token: string) {
  setCookie(event, USER_COOKIE, token, {
    httpOnly: true, // illisible par les scripts de la page
    sameSite: 'lax', // envoyé en arrivant par un lien (mail), jamais par un formulaire d'un autre site
    secure: getRequestProtocol(event, { xForwardedProto: true }) === 'https',
    path: '/',
    maxAge: SESSION_SECONDS,
  })
}

export function clearUserCookie(event: H3Event) {
  deleteCookie(event, USER_COOKIE, { path: '/' })
}

/** Appel direct de l'API (routes de connexion) : la clé est ajoutée ici, les erreurs de validation passent telles quelles. */
export async function callAuth<T>(event: H3Event, path: string, init: { method?: string; body?: unknown; query?: Record<string, string>; token?: string } = {}): Promise<T> {
  const { apiBase, apiKey } = useRuntimeConfig(event)
  const headers: Record<string, string> = { 'X-API-Key': apiKey, ...requestIdHeader(event) }
  if (init.token) headers['X-User-Token'] = init.token
  try {
    return await ($fetch as any)(path, { baseURL: apiBase, method: init.method ?? 'GET', body: init.body, query: init.query, headers, timeout: 15000 }) as T
  } catch (err: any) {
    const status = err?.statusCode ?? err?.response?.status
    const msg = err?.data?.error
    if ((status === 400 || status === 401 || status === 403 || status === 404 || status === 429) && msg) throw createError({ statusCode: status, statusMessage: msg })
    if (status === 503 && msg) throw createError({ statusCode: 503, statusMessage: 'Les comptes ne sont pas activés sur ce serveur.' })
    throw createError({ statusCode: 503, statusMessage: 'Service momentanément indisponible' })
  }
}

/** Écriture venue d'une page de ce site (voir sameOrigin) : sinon 403. */
export function requireSameOrigin(event: H3Event) {
  if (!sameOrigin(event)) throw createError({ statusCode: 403, statusMessage: 'Requête refusée.' })
}
