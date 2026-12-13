// Espace d'administration : le cœur de la sécurité, sans dépendance à Nuxt ni à Node (WebCrypto, présent dans Node et dans
// tous les navigateurs). Testé avec `node --test` (voir web/tests).
// - validation de la configuration (ADMIN_PATH, ADMIN_PASSWORD) ;
// - comparaison de secrets en temps constant ;
// - jeton de session signé (HMAC-SHA256) avec expiration, révocable à la déconnexion ;
// - limiteur de tentatives (par adresse, et pour l'ensemble du site) contre les essais de mots de passe.

export const ADMIN_COOKIE = 'ntwrkperf_admin'
export const SESSION_SECONDS = 8 * 60 * 60
export const MIN_PASSWORD = 12

// Adresses déjà prises par le site : l'espace d'administration ne peut pas porter ces noms.
const RESERVED = new Set([
  'api', 'domains', 'domaines', 'monitors', 'incidents', 'documentation', 'abonnement', 'parametres',
  'fonts', 'captures', 'robots', 'sitemap', 'favicon', 'nuxt', 'a-propos', 'rapport',
  'cgu', 'confidentialite', 'mentions-legales',
  'compte', 'connexion', 'inscription', 'invitation', 'mes-urls', 'mes-abonnements', 'notifications',
  'fr', 'en', 'de', 'es', 'pt', // les langues du site : /fr/, /en/…
])
const PATH_RE = /^[a-z0-9][a-z0-9_-]{5,39}$/

/** Raison pour laquelle l'espace d'administration ne peut pas s'ouvrir avec cette configuration ; '' si tout va bien. */
export function adminProblem(path: string, password: string): string {
  if (!path) return 'ADMIN_PATH est vide'
  if (!PATH_RE.test(path)) return 'ADMIN_PATH doit faire de 6 à 40 caractères : minuscules, chiffres, tiret et tiret bas (sans « / »)'
  if (RESERVED.has(path)) return `ADMIN_PATH « ${path} » est déjà pris par une page du site`
  if (password.length < MIN_PASSWORD) return `ADMIN_PASSWORD doit faire au moins ${MIN_PASSWORD} caractères`
  return ''
}

// ---- outils ----

const text = new TextEncoder()

async function sha256(s: string): Promise<Uint8Array> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', text.encode(s)))
}

/** Égalité sans sortie anticipée : la durée ne dépend pas de l'endroit où les deux valeurs diffèrent. */
function sameBytes(a: Uint8Array, b: Uint8Array): boolean {
  if (a.length !== b.length) return false
  let diff = 0
  for (let i = 0; i < a.length; i++) diff |= a[i]! ^ b[i]!
  return diff === 0
}

const base64url = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')

/** Compare deux secrets en temps constant (les empreintes ont toujours la même longueur). */
export async function safeEqual(a: string, b: string): Promise<boolean> {
  return sameBytes(await sha256(a), await sha256(b))
}

/** Clé de signature des sessions : changer le mot de passe ou la clé d'API ferme toutes les sessions ouvertes. */
export async function deriveSecret(password: string, apiKey: string): Promise<CryptoKey> {
  const raw = await sha256(`ntwrkperf-admin-session|${password}|${apiKey}`)
  return crypto.subtle.importKey('raw', raw as BufferSource, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign'])
}

// ---- sessions ----

async function sign(key: CryptoKey, body: string): Promise<string> {
  return base64url(new Uint8Array(await crypto.subtle.sign('HMAC', key, text.encode(body))))
}

export class Sessions {
  // Sessions fermées avant leur expiration : identifiant → expiration (secondes). Vidé de ce qui est périmé.
  private revoked = new Map<string, number>()

  /** Nouveau jeton : v1.<expiration>.<identifiant>.<signature>. */
  async issue(key: CryptoKey, now = Date.now()): Promise<string> {
    const nonce = base64url(crypto.getRandomValues(new Uint8Array(16)))
    const body = `v1.${Math.floor(now / 1000) + SESSION_SECONDS}.${nonce}`
    return `${body}.${await sign(key, body)}`
  }

  /** Identifiant et expiration d'un jeton valide (bien signé, non expiré, non révoqué) ; null sinon. */
  async verify(key: CryptoKey, token: string | undefined, now = Date.now()): Promise<{ id: string; exp: number } | null> {
    const p = (token ?? '').split('.')
    if (p.length !== 4 || p[0] !== 'v1' || !/^\d{1,12}$/.test(p[1]!) || !/^[\w-]{1,64}$/.test(p[2]!) || !/^[\w-]{1,64}$/.test(p[3]!)) return null
    const want = await sign(key, p.slice(0, 3).join('.'))
    if (!sameBytes(text.encode(p[3]!), text.encode(want))) return null
    const exp = Number(p[1])
    if (exp * 1000 <= now || this.revoked.has(p[2]!)) return null
    return { id: p[2]!, exp }
  }

  /** Ferme la session d'un jeton valide, tout de suite. */
  async revoke(key: CryptoKey, token: string | undefined, now = Date.now()) {
    const s = await this.verify(key, token, now)
    if (!s) return
    for (const [id, exp] of this.revoked) if (exp * 1000 <= now) this.revoked.delete(id)
    this.revoked.set(s.id, s.exp)
  }
}

// ---- limiteur d'échecs ----

/** Au plus `max` échecs par clé sur `windowMs` ; au-delà, la clé est bloquée jusqu'à ce que le plus ancien expire. */
export class FailureLimiter {
  private hits = new Map<string, number[]>()
  private max: number
  private windowMs: number
  private maxKeys: number

  constructor(max: number, windowMs: number, maxKeys = 5000) {
    this.max = max
    this.windowMs = windowMs
    this.maxKeys = maxKeys
  }

  private recent(key: string, now: number): number[] {
    const list = (this.hits.get(key) ?? []).filter(t => now - t < this.windowMs)
    if (list.length) this.hits.set(key, list)
    else this.hits.delete(key)
    return list
  }

  /** Secondes à attendre avant de pouvoir réessayer ; 0 si la clé n'est pas bloquée. */
  wait(key: string, now = Date.now()): number {
    const list = this.recent(key, now)
    if (list.length < this.max) return 0
    return Math.max(1, Math.ceil((list[0]! + this.windowMs - now) / 1000))
  }

  fail(key: string, now = Date.now()) {
    const list = this.recent(key, now)
    list.push(now)
    this.hits.set(key, list)
    if (this.hits.size > this.maxKeys) { // mémoire bornée : on oublie d'abord ce qui est périmé, puis le plus ancien
      for (const k of [...this.hits.keys()]) this.recent(k, now)
      while (this.hits.size > this.maxKeys) this.hits.delete(this.hits.keys().next().value!)
    }
  }

  reset(key: string) { this.hits.delete(key) }
}

// ---- adresse du visiteur ----

/** Adresse locale ou privée (IPv4, IPv6, IPv4 notée en IPv6) : celle d'un serveur placé devant, jamais d'un visiteur d'Internet. */
export function isPrivateAddress(ip: string): boolean {
  const a = ip.trim().toLowerCase().replace(/^::ffff:(?=\d+\.)/, '')
  const v4 = a.match(/^(\d{1,3})\.(\d{1,3})\.\d{1,3}\.\d{1,3}$/)
  if (v4) {
    const [x, y] = [Number(v4[1]), Number(v4[2])]
    return x === 127 || x === 10 || (x === 172 && y >= 16 && y <= 31) || (x === 192 && y === 168)
  }
  return a === '::1' || /^f[cd][0-9a-f]{2}:/.test(a) || /^fe[89ab][0-9a-f]:/.test(a)
}

/**
 * Adresse du visiteur, pour la limite d'essais. X-Forwarded-For n'est cru que s'il vient d'un serveur placé devant
 * l'interface (adresse locale ou privée : nginx sur la machine, réseau Docker) ; et seule sa dernière valeur compte, celle
 * que ce serveur a ajoutée : les précédentes viennent du visiteur, qui peut les inventer pour changer d'adresse à chaque
 * essai. Sans serveur devant, l'en-tête est ignoré.
 */
export function clientAddress(peer: string | undefined, forwardedFor: string | undefined): string {
  const direct = (peer ?? '').trim()
  if (!forwardedFor || !direct || !isPrivateAddress(direct)) return direct
  const last = forwardedFor.split(',').map(s => s.trim()).filter(Boolean).pop()
  return last || direct
}
