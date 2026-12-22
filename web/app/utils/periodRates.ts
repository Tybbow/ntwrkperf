// La disponibilité et le p95 de chaque domaine sur la période choisie : un seul objet, lu par la liste, la grille, la ruche, les
// favicons, leurs infobulles et leurs tris. Aucune vue ne lit un champ « _24h » elle-même.
//
//   undefined  la réponse pour cette période n'est pas encore là (« … »)
//   null       la réponse est là, sans mesure, ou la lecture a échoué (« — »). Jamais 0 % ni 100 %
import type { DomainSummary, PeriodStats } from './types'

export interface Rate {
  uptime: number | null | undefined // un domaine : la règle du produit. Un groupe : la part des contrôles réussis de ses domaines
  source: 'home' | 'urls'
  urls: number | null | undefined // moyenne de toutes les URL du domaine
  p95: number | null | undefined
}

/** Sur 24 h, /api/domains porte déjà ces chiffres (même règle, même fenêtre) : rien d'autre à lire. */
export const ratesNow = (domains: readonly DomainSummary[]): Map<string, Rate> => new Map(domains.map(d => [d.id, {
  uptime: d.uptime_24h, source: d.uptime_source, urls: d.uptime_urls_24h, p95: d.p95_total_24h,
}]))

/** Sur une autre période : les taux (stats) arrivent avant le p95, qui demande toutes les mesures (p95). failed : lecture échouée. */
export function ratesOver(domains: readonly DomainSummary[], stats: PeriodStats | undefined, p95: PeriodStats | undefined,
  failed: { stats: boolean; p95: boolean }): Map<string, Rate> {
  const rows = new Map(stats?.domains.map(x => [x.id, x]))
  const tops = new Map(p95?.domains.map(x => [x.id, x.p95_total_ms]))
  const none = failed.stats ? null : undefined
  return new Map(domains.map((d) => {
    const x = rows.get(d.id)
    return [d.id, {
      // Un domaine absent d'une réponse arrivée (créé depuis) n'a pas de mesure sur la période.
      uptime: stats ? x?.uptime_pct ?? null : none,
      source: x?.uptime_source ?? d.uptime_source,
      urls: stats ? x?.uptime_urls_pct ?? null : none,
      p95: p95 ? tops.get(d.id) ?? null : failed.p95 ? null : undefined,
    }]
  }))
}

/** La part des contrôles réussis d'un ensemble de domaines : numérateurs et dénominateurs additionnés avant de diviser. Un domaine
 *  présent deux fois (groupe et sous-groupe) ne compte qu'une fois. */
export function successRate(ids: readonly string[], stats: PeriodStats | undefined, failed: boolean): number | null | undefined {
  if (!stats) return failed ? null : undefined
  const members = new Set(ids)
  let checks = 0, successes = 0
  for (const d of stats.domains) {
    if (!members.has(d.id)) continue
    checks += d.checks
    successes += d.successes
  }
  return checks ? (100 * successes) / checks : null
}

/** « … » tant que la valeur n'est pas arrivée, sinon sa mise en forme (« — » sans mesure). */
export const orWait = (v: number | null | undefined, fmt: (v: number | null) => string): string => (v === undefined ? '…' : fmt(v))
