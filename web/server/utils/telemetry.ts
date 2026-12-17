// Autosurveillance du serveur web : les appels qu'il relaie vers l'API (volume, erreurs, délais dépassés, durée), par minute
// sur les 15 dernières minutes (mémoire bornée), et ses ressources. Ajouté à GET admin/platform par la route de
// l'administration : le serveur web est un autre processus, l'API ne voit pas ce qu'il a échoué à lui transmettre.
// Aucune adresse ni aucun chemin n'est gardé : des nombres.

interface Minute { at: number; count: number; failed: number; timeouts: number; upstream5xx: number; sumMs: number; maxMs: number }

// Le processus Node, sans dépendre des types de Node (absents du typage du projet).
const proc = (globalThis as unknown as { process: { memoryUsage(): { rss: number; heapUsed: number }; uptime(): number } }).process
const GEN = crypto.randomUUID().slice(0, 12)
const STARTED = new Date().toISOString()
const KEEP = 15
const minutes: Minute[] = []
let total = { count: 0, failed: 0, timeouts: 0, upstream5xx: 0 }

function bucket(now: number): Minute {
  const at = Math.floor(now / 60_000) * 60_000
  let m = minutes[minutes.length - 1]
  if (!m || m.at !== at) {
    m = { at, count: 0, failed: 0, timeouts: 0, upstream5xx: 0, sumMs: 0, maxMs: 0 }
    minutes.push(m)
    while (minutes.length > KEEP) minutes.shift()
  }
  return m
}

export type RelayOutcome = 'ok' | 'failed' | 'timeout' | 'upstream5xx'

/** Note un appel relayé fini. failed : l'API n'a pas répondu (refus, coupure) ; timeout : délai dépassé ; upstream5xx : elle a répondu en erreur. */
export function countRelay(outcome: RelayOutcome, ms: number, now = Date.now()) {
  const m = bucket(now)
  m.count++
  m.sumMs += ms
  m.maxMs = Math.max(m.maxMs, ms)
  total.count++
  if (outcome === 'failed') { m.failed++; total.failed++ }
  if (outcome === 'timeout') { m.timeouts++; total.timeouts++ }
  if (outcome === 'upstream5xx') { m.upstream5xx++; total.upstream5xx++ }
}

/** L'état du serveur web, et son jugement sur les 5 dernières minutes (mêmes états que l'API : voir internal/telemetry). */
export function webTelemetry(now = Date.now()) {
  const recent = minutes.filter(m => m.at >= now - 5 * 60_000)
  const sum = (k: keyof Minute) => recent.reduce((n, m) => n + (m[k] as number), 0)
  const count = sum('count'), failed = sum('failed'), timeouts = sum('timeouts')
  let state = 'normal', reason = '', hint = ''
  if (count >= 20 && (failed + timeouts) / count > 0.05) { state = 'degraded'; reason = 'relay_errors'; hint = 'api_logs' }
  else if (timeouts > 0) { state = 'degraded'; reason = 'relay_timeouts'; hint = 'api_logs' }
  const mem = proc.memoryUsage()
  return {
    gen: GEN, started: STARTED, at: new Date(now).toISOString(),
    totals: { ...total },
    last5min: { count, failed, timeouts, upstream_5xx: sum('upstream5xx'), avg_ms: count ? sum('sumMs') / count : null },
    resources: { rss_bytes: mem.rss, heap_bytes: mem.heapUsed, uptime_seconds: proc.uptime() },
    component: { id: 'web', state, reason: reason || undefined, hint: hint || undefined, params: reason ? { count, failed, timeouts } : undefined },
  }
}

/** Pour les tests. */
export function resetWebTelemetry() { minutes.length = 0; total = { count: 0, failed: 0, timeouts: 0, upstream5xx: 0 } }
