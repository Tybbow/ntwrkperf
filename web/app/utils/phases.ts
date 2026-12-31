// Les cinq phases d'une requête HTTP, dans l'ordre où elles se produisent, et la phase du proxy quand une requête en a un.
// Les cinq forment une séquence : une seule teinte, du plus clair au plus profond. Le proxy a sa propre couleur.
import type { Bucket, Check, Monitor, PhaseKey, PhaseState, SiteInfo } from './types'
import { curveBucket, fmtMillis, fmtMs } from './format'
import { comparable, scopeOf } from './measureScope'

export interface Phase {
  key: PhaseKey
  label: string
  hint: string
  color: string // variable CSS
  check: (c: Check) => number
  bucket: (b: Bucket) => number | null
  limit: (m: Monitor) => number | null
}

/**
 * Le nom d'une phase. « TCP » désigne l'ouverture de la connexion, et rien d'autre. Quand l'administration a choisi de ne pas montrer
 * le proxy (Paramètres > Surveillance > Proxy, « Aucun »), l'API range aussi ses échanges dans cette phase : elle s'appelle « Connexion ».
 */
const nameOf = (key: PhaseKey) => {
  if (key !== 'connect') return key
  try { return useState<SiteInfo | null>('site').value?.proxy_display === 'none' ? 'connection' : key } catch { return key }
}

// label et hint sont lus à l'affichage (getters) : ils suivent la langue de la page.
const phase = (key: PhaseKey, color: string, rest: Pick<Phase, 'check' | 'bucket' | 'limit'>): Phase => ({
  key, color, ...rest,
  get label() { return tr(`phase.${nameOf(key)}.label`) },
  get hint() { return tr(`phase.${nameOf(key)}.hint`) },
})

export const PHASES: Phase[] = [
  phase('dns', 'var(--phase-dns)', { check: c => c.dns_ms, bucket: b => b.avg_dns_ms, limit: m => m.max_dns_ms }),
  phase('connect', 'var(--phase-connect)', { check: c => c.connect_ms, bucket: b => b.avg_connect_ms, limit: m => m.max_connect_ms }),
  phase('tls', 'var(--phase-tls)', { check: c => c.tls_ms, bucket: b => b.avg_tls_ms, limit: m => m.max_tls_ms }),
  phase('ttfb', 'var(--phase-ttfb)', { check: c => c.ttfb_ms, bucket: b => b.avg_ttfb_ms, limit: m => m.max_ttfb_ms }),
  phase('download', 'var(--phase-download)', { check: c => c.download_ms, bucket: b => b.avg_download_ms, limit: m => m.max_download_ms }),
]

/**
 * La phase du proxy : sa réponse à la demande CONNECT, entre la connexion et le TLS. Selon l'affichage choisi dans l'administration
 * (Paramètres > Surveillance > Proxy), elle réunit aussi la connexion au proxy (« Proxy »), ou n'existe pas (voir nameOf).
 * Elle ne figure dans un graphique ou un tableau que si les données ont un temps de proxy.
 */
export const PROXY_PHASE: Phase = phase('proxy', 'var(--phase-proxy)', { check: c => c.proxy_ms ?? 0, bucket: b => b.avg_proxy_ms ?? null, limit: () => null })

/** Les phases à montrer : les cinq, plus le proxy quand les données en ont un. */
export function phasesWith(proxy: boolean): Phase[] {
  return proxy ? [PHASES[0]!, PHASES[1]!, PROXY_PHASE, ...PHASES.slice(2)] : PHASES
}
export const checksUseProxy = (cs: Check[]) => cs.some(c => (c.proxy_ms ?? 0) > 0)
export const bucketsUseProxy = (bs: Bucket[]) => bs.some(b => (curveBucket(b).avg_proxy_ms ?? 0) > 0)

/** Les noms des courbes du graphique de latence : la légende et le graphique doivent s'accorder, dans la langue de la page. */
export const SERIES = {
  get min() { return tr('mon.min') },
  get max() { return tr('mon.max') },
  get trim() { return tr('chart.trim') },
  p95: 'p95',
}

/** Lit la valeur calculée d'une variable CSS (pour ECharts, qui ne comprend pas var()). */
export function cssVar(name: string): string {
  if (import.meta.server) return '#888'
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim() || '#888'
}

/**
 * L'état d'une phase, tel que le moteur de mesure l'a relevé. undefined : mesure antérieure à cet enregistrement. Son état est alors
 * inconnu et ne se devine pas de sa durée.
 */
export function phaseState(c: Check, key: PhaseKey): PhaseState | undefined {
  if (!c.measure_scope) return undefined
  if (key === 'proxy' && !c.via_proxy) return 'skipped'
  return c.phase_states?.[key] ?? 'measured'
}

/** La phase où la requête s'est arrêtée ; null si sa réponse a été lue jusqu'au bout, ou si la mesure ne le dit pas. */
export const failedPhase = (c: Check | null | undefined): string | null => c?.failed_phase ?? null

/** Durée d'une phase à afficher. « — » : elle n'a pas eu lieu, ou sa durée n'est pas connue (voir phaseNote). */
export function phaseText(c: Check, p: Phase): string {
  const state = phaseState(c, p.key), v = p.check(c)
  if (state === 'skipped' || state === 'unavailable' || (!state && v <= 0)) return '—'
  return v > 0 ? fmtMs(v) : `${fmtMillis(0)}\u00a0ms`
}

/** Ce que la durée seule ne dit pas : pourquoi « — », ou comment la phase s'est terminée. undefined : mesurée normalement. */
export function phaseNote(c: Check, p: Phase): string | undefined {
  const state = phaseState(c, p.key), v = p.check(c)
  if (state === 'measured' || (!state && v > 0)) return undefined
  return tr(`phase.state.${state ?? 'unknown'}`, { ms: phaseText(c, p) })
}

/** Ce que la somme des phases n'explique pas dans la durée : préparation et envoi de la requête, intervalles entre deux phases. */
export const unattributedMs = (c: Check): number =>
  Math.round((c.total_ms - c.dns_ms - c.connect_ms - (c.proxy_ms ?? 0) - c.tls_ms - c.ttfb_ms - c.download_ms) * 1000) / 1000

/**
 * La phase dépasse-t-elle son seuil ? Par un proxy, celui de la connexion porte sur la connexion au proxy et sa réponse réunies, comme pour
 * les alertes (Monitor.Violations, internal/model/status.go) : leurs deux cases sont alors marquées.
 */
export function overLimit(c: Check, key: PhaseKey | 'total', limitOf: (key: PhaseKey | 'total') => number | null): boolean {
  const v = key === 'total' ? c.total_ms : phasesWith(true).find(p => p.key === key)!.check(c)
  if (key !== 'connect' && key !== 'proxy') return v > (limitOf(key) ?? Infinity)
  return v > 0 && c.connect_ms + (c.proxy_ms ?? 0) > (limitOf('connect') ?? Infinity)
}

/** Les seuils d'une URL pour une de ses mesures. Ils ne jugent pas une mesure d'un autre périmètre. */
export function limitsFor(m: Monitor, c: Check): (key: PhaseKey | 'total') => number | null {
  if (!comparable(c, scopeOf(m), m.scope_origin)) return () => null
  return key => (key === 'total' ? m.max_total_ms : PHASES.find(p => p.key === key)?.limit(m) ?? null)
}

/** Le nom d'un seuil dépassé. Par un proxy, celui de la connexion porte sur la connexion au proxy et sa réponse réunies. */
export function violationLabel(key: string, viaProxy?: boolean): string {
  if (key === 'connect' && viaProxy && nameOf('connect') === 'connect') return tr('phase.connectProxy')
  return PHASES.find(p => p.key === key)?.label ?? tr('iss.totalTime')
}

type Stop = Pick<Check, 'failed_phase' | 'failed_step'> | null | undefined

/** L'étape du parcours où la requête s'est arrêtée, à partir de la deuxième : « étape 3 ». */
const stopStep = (c: Stop): string => ((c?.failed_step ?? 1) > 1 ? tr('phase.at.step', { step: c!.failed_step }) : '')

/** Où la requête s'est arrêtée : « phase DNS », et l'étape du parcours après une redirection. '' si la mesure ne le dit pas. */
export function stoppedAt(c: Stop): string {
  const stop = c?.failed_phase
  if (!stop) return ''
  const phase = phasesWith(true).find(p => p.key === stop)
  return [phase ? tr('phase.at.phase', { phase: phase.label }) : tr(`phase.at.${stop}`), stopStep(c)].filter(Boolean).join(', ')
}

/** Un message d'erreur suivi de l'endroit où la requête s'est arrêtée, s'il est connu. Celui d'une redirection non suivie la nomme déjà. */
export function errorAt(error: string, c: Stop): string {
  const at = c?.failed_phase === 'redirect' ? stopStep(c) : stoppedAt(c)
  return at ? tr('fail.stopped', { error, at }) : error
}

/**
 * Cause lisible d'un échec, pour dire où chercher : la phase où la requête s'est arrêtée, ou ce que signifie le code
 * reçu quand la réponse a été lue (le réseau et le chiffrement vont bien, c'est le serveur qui répond mal).
 */
export function failureCause(c: Check | null | undefined): string {
  if (!c) return tr('fail.noResult')
  if (failedPhase(c)) return errorAt(errorText(c.error) || tr('fail.noResponse'), c)
  const code = c.status_code
  const byStatus = !c.error || c.error.startsWith('statut')
  if (code && byStatus) {
    if (code === 401 || code === 403 || code === 429) {
      return tr('fail.refused', { code })
    }
    if (code >= 500) return tr('fail.serverError', { code })
    if (code === 404) return tr('fail.notFound')
  }
  return errorText(c.error) || (code ? tr('fail.response', { code }) : tr('fail.failure'))
}

/**
 * URL en échec dont l'incident n'est pas (encore) ouvert : le checker attend N échecs de suite avant d'ouvrir un
 * incident et d'envoyer le mail. '' quand l'URL n'est pas en panne ou que son incident est ouvert.
 */
export function outageStage(m: Monitor): string {
  if (m.status !== 'down') return ''
  if (!m.alert_enabled) return tr('outage.alertsOff')
  const n = Math.max(1, m.failure_threshold)
  if (m.fail_streak >= n) return ''
  return tr('outage.pending', { streak: m.fail_streak, n }, m.fail_streak)
}
