// Le tableau de bord de l'administration, côté navigateur : ce qui n'a pas besoin de la page pour être juste et testé. Les
// calculs métier (états, groupes, incidents, santé) restent côté serveur (voir internal/httpapi/dashboard.go) ; ici, on range
// les réponses, on choisit le ton de l'avertissement de collecte et on prépare l'histogramme des 24 heures.
import type { CollectionState, DashActivity, DashCollection, DashIncidents, DashSection, Dashboard } from './types'

/** Les sections du tableau de bord, dans l'ordre du serveur (model.DashSections). */
export const DASH_SECTIONS: DashSection[] = ['site', 'collection', 'urls', 'groups', 'incidents', 'maintenance', 'activity', 'ops']

/** L'instant du calcul (ms) de chaque section affichée : une réponse plus ancienne ne remplace jamais une plus récente. */
export type SectionClock = Partial<Record<DashSection, number>>

export interface Merged { data: Dashboard; clock: SectionClock; applied: DashSection[]; ignored: DashSection[]; failed: DashSection[] }

/**
 * Range une réponse dans l'état affiché. Une section absente de la réponse (non demandée) ou non lue (unavailable) laisse la
 * valeur précédente : le dernier état exploitable reste à l'écran. Une section plus ancienne que celle déjà affichée est
 * ignorée (deux lectures qui se croisent).
 */
export function mergeDashboard(prev: Dashboard | null, clock: SectionClock, next: Dashboard): Merged {
  const at = Date.parse(next.at)
  const data: Dashboard = { ...(prev ?? { at: next.at, unavailable: [] }), unavailable: [] }
  const out: Merged = { data, clock: { ...clock }, applied: [], ignored: [], failed: [...(next.unavailable ?? [])] }
  for (const name of DASH_SECTIONS) {
    const value = next[name]
    if (value === undefined) continue
    if (at < (clock[name] ?? 0)) { out.ignored.push(name); continue }
    ;(data as unknown as Record<string, unknown>)[name] = value
    out.clock[name] = at
    out.applied.push(name)
  }
  data.at = new Date(Math.max(at, Date.parse(prev?.at ?? next.at) || 0)).toISOString()
  return out
}

export type Tone = 'ok' | 'info' | 'warn' | 'bad'

export interface CollectionView {
  tone: Tone
  /** Clé de texte (adm.dash.coll.<état>) : l'état en toutes lettres, pour l'en-tête. */
  headline: CollectionState
  /** Les chiffres décrivent le présent. Faux : « Données anciennes », aucun bilan rassurant. */
  fresh: boolean
  /** Un avertissement pleine largeur est nécessaire (collecte interrompue, données anciennes ou réponse partielle). */
  warning: boolean
  /** L'avertissement propose la page Santé de la plateforme. */
  health: boolean
}

const TONES: Record<CollectionState, Tone> = { ok: 'ok', idle: 'info', waiting: 'info', degraded: 'warn', late: 'warn', stale: 'warn', stopped: 'bad', unknown: 'bad' }

export function collectionView(c: DashCollection | undefined): CollectionView {
  // Sans réponse : ni rassurant ni alarmant, l'en-tête dit seulement qu'on attend.
  if (!c) return { tone: 'info', headline: 'unknown', fresh: false, warning: false, health: false }
  const tone = TONES[c.state] ?? 'warn'
  return { tone, headline: c.state, fresh: c.fresh, warning: c.state !== 'ok' && c.state !== 'idle', health: c.state !== 'waiting' }
}

/** Le stock d'incidents ouverts (URL et groupes), jamais mêlé aux 24 dernières heures ni aux signaux à surveiller. */
export function openTotals(i: DashIncidents) {
  const url = i.open_url_down + i.open_url_slow
  const group = i.open_group_down + i.open_group_slow
  return { url, group, total: url + group, down: i.open_url_down + i.open_group_down, slow: i.open_url_slow + i.open_group_slow, opened24h: i.opened_24h_url + i.opened_24h_group }
}

export interface Bar { at: string; total: number; url: number; group: number; known: boolean; partial: boolean; ratio: number }

/** L'histogramme : une barre par heure, proportionnelle au plus grand total (au moins 1). Une heure inconnue n'a pas de hauteur. */
export function activityBars(a: DashActivity): { bars: Bar[]; max: number; total: number; known: number } {
  let max = 1
  let total = 0
  let known = 0
  for (const h of a.hours) {
    if (!h.known) continue
    known++
    total += h.url + h.group
    max = Math.max(max, h.url + h.group)
  }
  const bars = a.hours.map((h, i) => ({
    at: h.at, url: h.url, group: h.group, total: h.known ? h.url + h.group : 0, known: h.known, partial: i === a.hours.length - 1,
    ratio: h.known ? (h.url + h.group) / max : 0,
  }))
  return { bars, max, total, known }
}
