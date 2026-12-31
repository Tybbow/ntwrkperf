// Les statistiques d'une plage choisie sur le graphique, calculées dans le navigateur sur les mesures brutes déjà chargées. Mêmes
// populations et même percentile que l'API (internal/db/populations.go, percentile_cont), pour que la même plage donne le même
// chiffre des deux côtés.
import type { Check } from './types'

export interface SelectionStats {
  checks: number // contrôles enregistrés dans la plage
  matching: number // dont ceux que le filtre par code HTTP retient
  failures: number // dont ceux en échec
  latencies: number // dont ceux qui comptent dans les durées : réussis, hors maintenance, de périmètre comparable
  excluded: number // réussis hors maintenance, écartés des durées : leur périmètre ne se compare pas (voir measureScope.ts)
  first: string | null // premier et dernier contrôle retenus par le filtre, distincts des bornes de la plage
  last: string | null
  min: number | null
  mean: number | null
  max: number | null
  median: number | null
  p95: number | null
}

/** Le premier indice dont l'instant est à `t` ou après (recherche dichotomique, instants croissants). */
export function firstFrom(times: ArrayLike<number>, t: number): number {
  let lo = 0, hi = times.length
  while (lo < hi) {
    const mid = (lo + hi) >>> 1
    if (times[mid]! < t) lo = mid + 1
    else hi = mid
  }
  return lo
}

/** percentile_cont : interpolation linéaire au rang (n − 1) × p. `sorted` est trié par ordre croissant. */
export function percentileCont(sorted: ArrayLike<number>, p: number): number | null {
  if (!sorted.length) return null
  const rank = (sorted.length - 1) * p
  const lo = Math.floor(rank), hi = Math.ceil(rank)
  return sorted[lo]! + (sorted[hi]! - sorted[lo]!) * (rank - lo)
}

/**
 * checks : du plus ancien au plus récent, sans doublon (voir mergeChecks). times : leurs instants, en millisecondes.
 * La plage est [from, to[ : un contrôle fait exactement à `to` appartient à la suivante. compares : sa durée couvre-t-elle la même chose ?
 */
export function selectionStats(checks: readonly Check[], times: ArrayLike<number>, from: number, to: number,
  keep: (statusCode: number) => boolean, compares: (c: Check) => boolean = () => true): SelectionStats {
  const lo = firstFrom(times, from), hi = firstFrom(times, to)
  const durations = new Float64Array(hi - lo)
  let matching = 0, failures = 0, excluded = 0, n = 0, sum = 0
  let first: string | null = null, last: string | null = null
  for (let i = lo; i < hi; i++) {
    const c = checks[i]!
    if (!keep(c.status_code)) continue
    matching++
    first ??= c.checked_at
    last = c.checked_at
    if (!c.success) { if (!c.planned_id) failures++ } // un échec pendant une maintenance planifiée compte en maintenance
    else if (!c.maintenance) {
      if (!compares(c)) { excluded++; continue }
      durations[n++] = c.total_ms
      sum += c.total_ms
    }
  }
  const sorted = durations.subarray(0, n).sort() // un tableau à part : les mesures gardent leur ordre
  return {
    checks: hi - lo, matching, failures, latencies: n, excluded, first, last,
    min: n ? sorted[0]! : null, mean: n ? sum / n : null, max: n ? sorted[n - 1]! : null,
    median: percentileCont(sorted, 0.5), p95: percentileCont(sorted, 0.95),
  }
}

/**
 * Les indices des mesures qui suivent un trou (URL en pause, service de collecte arrêté) : la courbe s'y coupe au lieu de relier ses
 * deux bords. Un trou dure plus de trois contrôles. La fréquence a pu changer : l'écart des mesures voisines compte aussi.
 */
export function gapsAfter(times: ArrayLike<number>, intervalMs: number, timeoutMs: number): Set<number> {
  const gaps = new Set<number>()
  for (let i = 1; i < times.length; i++) {
    const wait = times[i]! - times[i - 1]!
    if (wait <= 3 * intervalMs + timeoutMs) continue
    const before = i > 1 ? times[i - 1]! - times[i - 2]! : Infinity
    const after = i + 1 < times.length ? times[i + 1]! - times[i]! : Infinity
    const usual = Math.min(before, after)
    if (usual === Infinity || wait > 3 * usual + timeoutMs) gaps.add(i)
  }
  return gaps
}

/** Ajoute des mesures à celles déjà connues : une seule fois chacune (deux pages peuvent se recouvrir), dans l'ordre du temps.
 *  Deux contrôles différents faits au même instant restent deux contrôles. */
export function mergeChecks(known: readonly Check[], more: readonly Check[], from: number): Check[] {
  const seen = new Set<string>()
  const out: Check[] = []
  for (const list of [known, more]) {
    for (const c of list) {
      if (seen.has(c.id) || Date.parse(c.checked_at) < from) continue
      seen.add(c.id)
      out.push(c)
    }
  }
  for (let i = 1; i < out.length; i++) { // presque toujours déjà en ordre : ne trier que s'il le faut
    if (Date.parse(out[i]!.checked_at) < Date.parse(out[i - 1]!.checked_at)) {
      return out.sort((a, b) => Date.parse(a.checked_at) - Date.parse(b.checked_at))
    }
  }
  return out
}
