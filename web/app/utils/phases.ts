// Les cinq phases d'une requête HTTP, dans l'ordre où elles se produisent, et la phase du proxy quand une requête en a un.
// Les cinq forment une séquence : une seule teinte, du plus clair au plus profond. Le proxy a sa propre couleur.
import type { Bucket, Check, Monitor } from './types'
import { curveBucket, fmtMs } from './format'

export interface Phase {
  key: 'dns' | 'connect' | 'proxy' | 'tls' | 'ttfb' | 'download'
  label: string
  hint: string
  color: string // variable CSS
  check: (c: Check) => number
  bucket: (b: Bucket) => number | null
  limit: (m: Monitor) => number | null
}

// label et hint sont lus à l'affichage (getters) : ils suivent la langue de la page.
const phase = (key: Phase['key'], color: string, rest: Pick<Phase, 'check' | 'bucket' | 'limit'>): Phase => ({
  key, color, ...rest,
  get label() { return tr(`phase.${key}.label`) },
  get hint() { return tr(`phase.${key}.hint`) },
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
 * (Paramètres > Surveillance > Proxy), elle réunit aussi la connexion au proxy (« Proxy »), ou n'existe pas (tout est dans
 * « Connexion »). Elle ne figure dans un graphique ou un tableau que si les données ont un temps de proxy.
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
 * Requête sans réponse HTTP (délai dépassé, connexion refusée…) : la dernière phase atteinte,
 * c'est-à-dire celle où elle s'est arrêtée. null si la requête a obtenu une réponse.
 */
export function stalledPhase(c: Check): Phase['key'] | null {
  if (c.status_code) return null
  let last: Phase['key'] | null = null
  for (const p of phasesWith(true)) if (p.check(c) > 0) last = p.key
  return last
}

/** Durée d'une phase à afficher : « — » pour une phase jamais atteinte par une requête sans réponse. */
export function phaseText(c: Check, p: Phase): string {
  const v = p.check(c)
  return !c.status_code && v <= 0 ? '—' : fmtMs(v)
}

/**
 * Cause lisible d'un échec, pour dire où chercher : l'étape où la requête s'est arrêtée, ou ce que signifie le code
 * reçu quand toutes les phases ont abouti (le réseau et le chiffrement vont bien, c'est le serveur qui répond mal).
 */
export function failureCause(c: Check | null | undefined): string {
  if (!c) return tr('fail.noResult')
  const st = stalledPhase(c)
  if (st) return tr('fail.stalled', { error: errorText(c.error) || tr('fail.noResponse'), phase: phasesWith(true).find(p => p.key === st)!.label })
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
