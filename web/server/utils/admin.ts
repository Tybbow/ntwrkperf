// Espace d'administration, côté serveur web : configuration, session (cookie signé), protection contre les essais de
// mots de passe et contre les requêtes venues d'un autre site. Le cœur (jetons, limiteur) est dans adminCore.ts.
import type { H3Event } from 'h3'

const sessions = new Sessions()
const QUARTER = 15 * 60_000
const loginByIp = new FailureLimiter(5, QUARTER) // 5 mots de passe faux par adresse et par quart d'heure…
const loginAll = new FailureLimiter(30, QUARTER) // …et 30 pour tout le site, au cas où l'adresse serait truquée
const keyByIp = new FailureLimiter(10, QUARTER)
const keyAll = new FailureLimiter(60, QUARTER)

export interface AdminConfig { path: string; password: string; secret: CryptoKey }

let warned = ''
// La clé de signature est dérivée une fois par couple (mot de passe, clé d'API), pas à chaque requête.
// Les sessions fermées sont notées en mémoire (Sessions.revoke) : un redémarrage les oublierait. La clé de signature change donc
// à chaque démarrage du serveur web : un redémarrage ferme toutes les sessions d'administration, sans qu'un jeton déconnecté
// redevienne valable. (Une seule instance du serveur web est prévue.)
const BOOT = crypto.randomUUID()
let derived: { id: string; key: Promise<CryptoKey> } | undefined

/** La configuration de l'espace d'administration, ou null (désactivé) si ADMIN_PATH / ADMIN_PASSWORD manquent ou sont faibles. */
export async function adminConfig(event: H3Event): Promise<AdminConfig | null> {
  const c = useRuntimeConfig(event)
  const path = String(c.adminPath ?? '').trim().replace(/^\/+|\/+$/g, '')
  const password = String(c.adminPassword ?? '')
  const problem = adminProblem(path, password)
  if (problem) {
    if (warned !== problem) { // une seule fois par cause, sans jamais écrire le mot de passe
      warned = problem
      webLog('error', `espace d'administration désactivé : ${problem.replace(/« [^»]* »/, '<admin>')}.`, { event: 'config.admin_disabled' })
    }
    return null
  }
  const id = `${password}\u0000${String(c.apiKey ?? '')}`
  if (derived?.id !== id) derived = { id, key: deriveSecret(password, `${String(c.apiKey ?? '')}|${BOOT}`) }
  return { path, password, secret: await derived.key }
}

export const clientIp = (event: H3Event) => clientAddress(getRequestIP(event), getHeader(event, 'x-forwarded-for')) || 'inconnue'

function wait(event: H3Event, byIp: FailureLimiter, all: FailureLimiter): number {
  return Math.max(byIp.wait(clientIp(event)), all.wait('all'))
}
function tooMany(event: H3Event, seconds: number) {
  setResponseHeader(event, 'Retry-After', seconds)
  const min = Math.ceil(seconds / 60)
  return createError({ statusCode: 429, statusMessage: `Trop de tentatives. Réessayez dans ${min} minute${min > 1 ? 's' : ''}.` })
}

// ---- session ----

export const hasSession = async (event: H3Event, cfg: AdminConfig) => !!(await sessions.verify(cfg.secret, getCookie(event, ADMIN_COOKIE)))

export async function openSession(event: H3Event, cfg: AdminConfig) {
  setCookie(event, ADMIN_COOKIE, await sessions.issue(cfg.secret), {
    httpOnly: true, // illisible par les scripts de la page
    sameSite: 'strict', // jamais envoyé depuis un autre site
    secure: getRequestProtocol(event, { xForwardedProto: true }) === 'https',
    path: `/${cfg.path}`, // envoyé seulement à l'espace d'administration, pas aux pages publiques
    maxAge: SESSION_SECONDS,
  })
}

export async function closeSession(event: H3Event, cfg: AdminConfig) {
  await sessions.revoke(cfg.secret, getCookie(event, ADMIN_COOKIE))
  deleteCookie(event, ADMIN_COOKIE, { path: `/${cfg.path}` })
}

/** Mot de passe de l'espace d'administration : vérifie, limite les essais, ouvre la session. */
export async function login(event: H3Event, cfg: AdminConfig) {
  const seconds = wait(event, loginByIp, loginAll)
  if (seconds) throw tooMany(event, seconds)
  const body = await readBody(event).catch(() => null)
  const given = typeof body?.password === 'string' ? body.password.slice(0, 256) : ''
  if (given && await safeEqual(given, cfg.password)) {
    loginByIp.reset(clientIp(event))
    await openSession(event, cfg)
    return { authenticated: true }
  }
  loginByIp.fail(clientIp(event))
  loginAll.fail('all')
  // Ni le mot de passe saisi ni l'adresse du visiteur : elle reste dans le journal d'accès du serveur placé devant le site.
  webLog('warn', 'connexion refusée à l\'administration', { event: 'auth.admin_refused', request_id: event.context.requestId as string | undefined })
  await new Promise(resolve => setTimeout(resolve, 600)) // ralentit aussi les essais en rafale
  throw createError({ statusCode: 401, statusMessage: 'Mot de passe incorrect.' })
}

/**
 * Une écriture doit venir d'une page de ce site, pas d'un autre site qui profiterait du cookie de l'administrateur
 * (CSRF). Le cookie SameSite=Strict le bloque déjà ; ce contrôle des en-têtes du navigateur double la protection.
 */
export function sameOrigin(event: H3Event): boolean {
  const site = getHeader(event, 'sec-fetch-site')
  if (site) return site === 'same-origin'
  // Navigateur sans Sec-Fetch-Site : l'origine complète (schéma, hôte, port) doit être celle du site, l'adresse publique
  // (PUBLIC_URL) si elle est réglée, sinon celle de la requête.
  const origin = getHeader(event, 'origin')
  if (!origin) return false
  try {
    const got = new URL(origin).origin
    const site = siteUrl(event)
    if (site) return got === new URL(site).origin
    return got === `${getRequestProtocol(event, { xForwardedProto: true })}://${getRequestHost(event, { xForwardedHost: true })}`
  } catch {
    return false
  }
}

// ---- clé d'API (scripts) ----

/** La forme d'une clé d'API personnelle (créée dans « Mon compte ») : elle est vérifiée par l'API, pas ici. */
const PERSONAL_KEY = /^ntw_[\w-]{43}$/

/** Une clé personnelle refusée par l'API compte comme un essai raté. */
export function personalKeyRefused(event: H3Event) {
  keyByIp.fail(clientIp(event))
  keyAll.fail('all')
}

/** 'none' sans en-tête X-API-Key ; 'valid' avec la clé du serveur ; 'personal' avec une clé de la forme d'une clé personnelle ;
 *  sinon 401, ou 429 après trop d'essais. */
export async function checkApiKey(event: H3Event): Promise<'none' | 'valid' | 'personal'> {
  const given = getHeader(event, 'x-api-key')
  if (given === undefined) return 'none'
  const seconds = wait(event, keyByIp, keyAll)
  if (seconds) throw tooMany(event, seconds)
  const key = String(useRuntimeConfig(event).apiKey ?? '')
  if (key && await safeEqual(given, key)) {
    keyByIp.reset(clientIp(event))
    return 'valid'
  }
  if (PERSONAL_KEY.test(given)) return 'personal'
  keyByIp.fail(clientIp(event))
  keyAll.fail('all')
  throw createError({ statusCode: 401, statusMessage: 'Clé d\'API invalide.' })
}
