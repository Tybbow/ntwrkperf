// Mise en forme des valeurs affichées : dans la langue de la page (nombres, dates, unités), à l'heure locale.
import type { Bucket, Status } from './types'

/** Espace insécable entre un nombre et son unité (« 3 s », « 250 ms ») : jamais coupés en fin de ligne, dans aucune langue. */
const NB = '\u00a0'

const nf = (digits: number) => new Intl.NumberFormat(langTag(), { maximumFractionDigits: digits, minimumFractionDigits: digits })

/** Entier avec séparateur de milliers : 247 166. */
export const fmtInt = (v: number | null | undefined): string => (v == null ? '—' : new Intl.NumberFormat(langTag()).format(v))

export function fmtMs(v: number | null | undefined): string {
  if (v == null) return '—'
  if (v >= 1000) return `${nf(v >= 10000 ? 1 : 2).format(v / 1000)}${NB}s`
  return `${v > 0 ? fmtMillis(v) : nf(1).format(v)}${NB}ms`
}

/** Une durée mesurée, en millisecondes sans l'unité (un tableau la donne une fois). Trop courte pour s'écrire avec une décimale, elle
 *  devient « < 0,1 » et jamais « 0,0 » : la phase a bien eu lieu. */
export function fmtMillis(v: number): string {
  if (v >= 0 && v < 0.05) return `<${NB}${nf(1).format(0.1)}`
  return nf(Math.abs(v) < 10 ? 1 : 0).format(v)
}

/**
 * Pourcentage écrit comme la langue le veut : « 99,9 % » en français et en allemand, « 99.9% » en anglais. 100 % et 0 % sont
 * réservés aux valeurs exactes : un échec sur 43 200 s'écrit « > 99,99 % » et « < 0,01 % », jamais « 100 % » et « 0 % ».
 */
export function fmtPct(v: number | null | undefined): string {
  if (v == null) return '—'
  const pct = (x: number, digits: number) =>
    new Intl.NumberFormat(langTag(), { style: 'percent', minimumFractionDigits: digits, maximumFractionDigits: digits }).format(x / 100)
  if (v === 100 || v === 0) return pct(v, 0)
  const digits = v >= 99 || v < 1 ? 2 : 1
  const step = 10 ** -digits
  const shown = Math.round(v / step) * step
  if (shown >= 100) return `>${NB}${pct(100 - step, digits)}`
  if (shown <= 0) return `<${NB}${pct(step, digits)}`
  return pct(v, digits)
}

/** La part d'une durée dans une autre : « 80 % ». Près des extrêmes, comme fmtPct : 99,6 % ne s'écrit pas 100 %. « — » si le tout est nul. */
export function fmtShare(part: number, whole: number): string {
  if (!(whole > 0)) return '—'
  const share = part / whole
  if (share < 0.01 || share > 0.99) return fmtPct(100 * share)
  return new Intl.NumberFormat(langTag(), { style: 'percent', maximumFractionDigits: 0 }).format(share)
}

export function fmtBytes(v: number | null | undefined): string {
  if (v == null) return '—'
  if (v < 1024) return `${Math.round(v)}${NB}${tr('unit.byte')}`
  if (v < 1024 * 1024) return `${nf(v < 10240 ? 1 : 0).format(v / 1024)}${NB}${tr('unit.kb')}`
  return `${nf(1).format(v / 1024 / 1024)}${NB}${tr('unit.mb')}`
}

export function fmtDateTime(iso: string | null | undefined): string {
  if (!iso) return '—'
  return new Date(iso).toLocaleString(langTag(), { dateStyle: 'short', timeStyle: 'medium' })
}

export function fmtTime(iso: string): string {
  return new Date(iso).toLocaleTimeString(langTag(), { hour: '2-digit', minute: '2-digit' })
}

/** « il y a 12 s », « il y a 3 min », « il y a 2 h », « il y a 4 j » (« 12 s ago », « vor 12 s »… selon la langue). */
export function fmtAgo(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return tr('time.never')
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 60) return tr('time.agoS', { n: s })
  if (s < 3600) return tr('time.agoMin', { n: Math.floor(s / 60) })
  if (s < 86400) return tr('time.agoH', { n: Math.floor(s / 3600) })
  return tr('time.agoD', { n: Math.floor(s / 86400) })
}

/** Durée en secondes : « 45 s », « 2 min 05 s », « 1 h 05 ». */
export function fmtSeconds(total: number): string {
  const s = Math.max(0, Math.round(total))
  if (s < 60) return `${s}${NB}s`
  if (s < 3600) return `${Math.floor(s / 60)}${NB}${tr('unit.min')}${NB}${String(s % 60).padStart(2, '0')}${NB}s`
  return `${Math.floor(s / 3600)}${NB}${tr('unit.h')}${NB}${String(Math.floor((s % 3600) / 60)).padStart(2, '0')}`
}

/** Durée écoulée depuis iso : « 14 min », « 3 h 20 », « 2 j ». */
export function fmtDuration(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return '—'
  const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
  if (s < 60) return `${s}${NB}s`
  if (s < 3600) return `${Math.floor(s / 60)}${NB}${tr('unit.min')}`
  if (s < 86400) {
    const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60)
    return m ? `${h}${NB}${tr('unit.h')}${NB}${String(m).padStart(2, '0')}` : `${h}${NB}${tr('unit.h')}`
  }
  return `${Math.floor(s / 86400)}${NB}${tr('unit.d')}`
}

/** Une durée exacte, unités nulles omises : « 1 h 30 min », « 6 j 4 h », « 17 min 12 s ». */
export function fmtSpan(ms: number): string {
  const s = Math.round(ms / 1000)
  const parts = [[Math.floor(s / 86400), tr('unit.d')], [Math.floor((s % 86400) / 3600), tr('unit.h')],
    [Math.floor((s % 3600) / 60), tr('unit.min')], [s % 60, 's']] as const
  return parts.filter(([n]) => n).map(([n, unit]) => `${n}${NB}${unit}`).join(' ') || `0${NB}s`
}

/** « (UTC+2) » : le décalage de l'heure locale à cet instant, avec l'espace insécable qui le précède. */
export function fmtOffset(t: number): string {
  const minutes = -new Date(t).getTimezoneOffset(), m = Math.abs(minutes)
  return `${NB}(UTC${minutes < 0 ? '−' : '+'}${Math.floor(m / 60)}${m % 60 ? `:${String(m % 60).padStart(2, '0')}` : ''})`
}

/** Début et fin d'une plage, à l'heure du navigateur. Quand l'heure change entre les deux, chacune dit son décalage : « 02:30 »
 *  existe deux fois cette nuit-là. */
export function fmtBounds(start: number, end: number): [string, string] {
  const offset = (t: number) => new Date(t).getTimezoneOffset()
  const shown = (t: number) => `${fmtDateTime(new Date(t).toISOString())}${offset(start) === offset(end) ? '' : fmtOffset(t)}`
  return [shown(start), shown(end)]
}

export function daysUntil(iso: string | null | undefined, now = Date.now()): number | null {
  if (!iso) return null
  return Math.floor((new Date(iso).getTime() - now) / 86400000)
}

/** Le libellé d'un état dans la langue de la page : lu à l'affichage (statusLabel.up), jamais figé. */
export const statusLabel = new Proxy({} as Record<Status, string>, { get: (_, key) => tr(`statusName.${String(key)}`) })

/** Ordre d'affichage des domaines dans les vues Ruche et Favicons : ceux en difficulté d'abord. */
export const statusRank: Record<Status, number> = { down: 0, degraded: 1, nodata: 2, maintenance: 3, up: 4, paused: 5 }

/** Deux premiers caractères d'un domaine, sans point : « x. » donne « X ». */
export const domainAbbr = (name: string) => name.slice(0, 2).replace(/\./g, '').replace(/^./, c => c.toUpperCase())

/** État d'une tranche de temps pour les barres d'historique. */
export function bucketStatus(b: Pick<Bucket, 'checks' | 'successes' | 'violations' | 'maintenance' | 'planned' | 'planned_fail'>): Status {
  if (b.checks === 0) return 'nodata'
  const p = bucketParts(b)
  if (p.failures) return 'down'
  if (p.slow) return 'degraded'
  return p.ok ? 'up' : 'maintenance'
}

/** Les parts d'une tranche, en nombre de contrôles. Chacun compte une seule fois : fait pendant une maintenance planifiée,
 *  sinon échec, sinon maintenance détectée, sinon lenteur, sinon conforme. plannedFailures : les requêtes en échec pendant une
 *  plage, comptées en maintenance et jamais en échec ; le détail d'une tranche les signale. */
export function bucketParts(b: Pick<Bucket, 'checks' | 'successes' | 'violations' | 'maintenance' | 'planned' | 'planned_fail'>) {
  const planned = Math.min(b.planned ?? 0, b.checks)
  const plannedFailures = Math.min(b.planned_fail ?? 0, planned, b.checks - b.successes)
  const failures = b.checks - b.successes - plannedFailures
  const succeeded = b.successes - (planned - plannedFailures) // hors des plages planifiées
  const detected = Math.max(0, Math.min(b.maintenance ?? 0, succeeded))
  const slow = Math.max(0, Math.min(b.violations, succeeded - detected))
  return { failures, maintenance: planned + detected, detected, planned, plannedFailures, slow, ok: Math.max(0, succeeded - detected - slow) }
}

/** La tranche telle qu'une courbe la dessine : sans aucune durée à elle, les temps de ses requêtes en maintenance détectée, pour
 *  que la maintenance ne fasse pas un trou. Les indicateurs, eux, lisent la tranche d'origine. */
export const curveBucket = (b: Bucket): Bucket => (b.avg_total_ms == null && b.maint ? { ...b, ...b.maint } : b)

/** Les durées dessinées pour cette tranche viennent-elles de requêtes faites en maintenance, détectée ou planifiée ? */
export function drawnFromMaintenance(b: Bucket): boolean {
  const drawn = curveBucket(b)
  return drawn.avg_total_ms != null && (drawn !== b || bucketParts(b).maintenance === b.checks)
}

/** L'empilement d'une case de la barre, de bas en haut : échecs, maintenance, lenteurs, conformes. Les proportions sont celles
 *  des contrôles, sans ordre dans le temps. Une part présente garde au moins un cinquième de la case, pour rester visible.
 *  null sans maintenance : la case garde sa couleur unique. */
export function bucketStack(b: Pick<Bucket, 'checks' | 'successes' | 'violations' | 'maintenance' | 'planned' | 'planned_fail'>): { tone: 'down' | 'maint' | 'degraded' | 'up', from: number, to: number }[] | null {
  const p = bucketParts(b)
  if (!p.maintenance) return null
  const parts = ([['down', p.failures], ['maint', p.maintenance], ['degraded', p.slow], ['up', p.ok]] as const).filter(([, n]) => n > 0)
  const shares = parts.map(([, n]) => Math.max(n / b.checks, 0.2))
  const total = shares.reduce((a, c) => a + c, 0)
  let at = 0
  return parts.map(([tone], i) => {
    const from = at
    at = i === parts.length - 1 ? 1 : at + shares[i]! / total
    return { tone, from, to: at }
  })
}

/** « 1.1.1.1 » → « 1.1.1.1 (Cloudflare) » */
export function dnsLabel(ip: string | undefined): string {
  const names: Record<string, string> = { '1.1.1.1': 'Cloudflare', '8.8.8.8': 'Google', '127.0.0.11': tr('dns.docker') }
  if (!ip) return '—'
  return names[ip] ? `${ip} (${names[ip]})` : ip
}

/** URL lisible : %C3%A9 → é (le lien garde l'URL d'origine). */
export function readableUrl(url: string): string {
  try { return decodeURI(url) } catch { return url }
}

export function pathOf(url: string): string {
  try {
    const u = new URL(url)
    return decodeURIComponent(u.pathname + u.search) || '/'
  } catch {
    return url
  }
}

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n > 1 ? many : one}`
}

/** Largeur de l'infobulle d'un domaine (Ruche, Favicons), connue d'avance pour la garder dans le cadre. */
export const TIP_WIDTH = 250

/** Typographie française : espace insécable avant « : ; ? ! % » », après « «, et entre un nombre et son unité. Sans effet dans les autres langues. */
export function fr(s: string): string {
  if (curLocale() !== 'fr') return s
  return s
    .replace(/ ([:;?!%»])/g, '\u00a0$1')
    .replace(/« /g, '«\u00a0')
    .replace(/(\d) (ms|s|h|min|j|jours|Ko|Mo|URL)\b/g, '$1\u00a0$2')
}
