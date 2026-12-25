// Le zoom horizontal du graphique de latence : une pile de plages de temps, sans copie des mesures ni lecture de l'API.
//
// Une plage est un couple d'instants absolus (millisecondes UTC), début inclus et fin exclue, comme les bornes de l'API. Un
// changement d'heure ne la déplace pas. La dernière plage de la pile est affichée, « Retour » la retire, une pile vide montre
// toute la période.
export interface Span { start: number; end: number }

/** Au-delà, la plus ancienne plage est oubliée : « Retour » passe alors directement à la période complète. */
export const MAX_ZOOMS = 20
/** Une plage plus courte ne contient rien de lisible : elle est élargie. */
export const MIN_SPAN = 1000

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))

/**
 * La plage choisie entre deux instants, dans un sens ou dans l'autre, ramenée dans `domain`.
 *
 * step : durée d'une tranche en mode moyenné, 0 en données brutes. Les bornes tombent alors sur celles des tranches : une moyenne
 * ne se coupe pas en deux.
 */
export function spanBetween(a: number, b: number, domain: Span, step = 0): Span {
  let start = Math.round(clamp(Math.min(a, b), domain.start, domain.end))
  let end = Math.round(clamp(Math.max(a, b), domain.start, domain.end))
  if (step > 0) {
    const count = Math.max(1, Math.round((domain.end - domain.start) / step))
    let first = Math.round((start - domain.start) / step)
    let last = Math.round((end - domain.start) / step)
    if (last <= first) { // moins d'une demi-tranche : celle sous le milieu de la sélection
      first = clamp(Math.floor(((start + end) / 2 - domain.start) / step), 0, count - 1)
      last = first + 1
    }
    return { start: domain.start + first * step, end: domain.start + last * step }
  }
  if (end - start < MIN_SPAN) {
    start = clamp(Math.round((start + end - MIN_SPAN) / 2), domain.start, Math.max(domain.start, domain.end - MIN_SPAN))
    end = Math.min(domain.end, start + MIN_SPAN)
  }
  return { start, end }
}

const same = (a: Span | undefined, b: Span | undefined) => a?.start === b?.start && a?.end === b?.end

/** La partie du cadre saisie sur la barre d’historique : sa borne de gauche, son centre ou sa borne de droite. */
export type Part = 'start' | 'move' | 'end'

/** Le temps que couvre un déplacement de `px` sur une piste de `width` pixels qui montre `domain`. */
export const dragDelta = (px: number, domain: Span, width: number): number =>
  (width > 0 ? Math.round((px * (domain.end - domain.start)) / width) : 0)

/**
 * La plage `from` après un geste de `delta` millisecondes, compté depuis le début du geste (les arrondis ne s'accumulent pas).
 * Déplacée, elle garde exactement sa durée et s'arrête aux bords de `domain`. Étirée, seule la borne saisie change : elle reste
 * dans `domain` et à `min` au moins de l'autre, les deux ne se croisent donc jamais. Les instants ne sont pas arrondis aux tranches.
 */
export function dragSpan(from: Span, part: Part, domain: Span, delta: number, min = MIN_SPAN): Span {
  if (part === 'start') return { start: Math.max(domain.start, Math.min(from.start + delta, from.end - min)), end: from.end }
  if (part === 'end') return { start: from.start, end: Math.min(domain.end, Math.max(from.end + delta, from.start + min)) }
  const duration = from.end - from.start
  const start = Math.max(domain.start, Math.min(from.start + delta, domain.end - duration))
  return { start, end: start + duration }
}

/** Ajoute une plage. Celle déjà affichée, ou toute la période, n'ajoute rien : « Retour » ne serait qu'un clic sans effet. */
export function pushZoom(zooms: readonly Span[], span: Span, domain: Span): readonly Span[] {
  if (same(span, zooms.at(-1) ?? domain)) return zooms
  return [...zooms, span].slice(-MAX_ZOOMS)
}

/**
 * La pile après une actualisation : la période globale avance, les plages restent où elles sont tant qu'elles sont dedans.
 *
 * moved : la plage affichée a été raccourcie, ses mesures les plus anciennes viennent de sortir de la période.
 * lost : il n'en reste rien, la période complète revient.
 */
export function followZooms(zooms: readonly Span[], domain: Span): { zooms: readonly Span[]; moved: boolean; lost: boolean } {
  const top = zooms.at(-1)
  if (!top) return { zooms, moved: false, lost: false }
  const cut = (s: Span): Span => ({ start: clamp(s.start, domain.start, domain.end), end: clamp(s.end, domain.start, domain.end) })
  const now = cut(top)
  if (now.end <= now.start) return { zooms: [], moved: false, lost: true }
  const kept: Span[] = []
  for (const z of zooms.map(cut)) if (!same(z, kept.at(-1) ?? domain)) kept.push(z)
  // Les plages intactes gardent la même pile : rien à redessiner.
  const intact = kept.length === zooms.length && kept.every((z, i) => same(z, zooms[i]))
  return { zooms: intact ? zooms : kept, moved: !same(now, top), lost: false }
}

/** Au-delà, plusieurs points tombent dans chaque pixel : seule leur enveloppe est dessinée. */
export const DRAW_ALL = 4000

/**
 * Les indices à dessiner dans [lo, hi[. Trop nombreux, il en reste deux par colonne : la plus petite et la plus grande valeur, donc
 * de vraies mesures, et tous les pics. Une colonne sans valeur garde un point vide, qui coupe la courbe. Les statistiques, elles,
 * se calculent toujours sur toutes les mesures.
 */
export function drawnIndices(lo: number, hi: number, value: (i: number) => number | null, all = DRAW_ALL): number[] {
  const count = Math.max(0, hi - lo)
  if (count <= all) return Array.from({ length: count }, (_, k) => lo + k)
  const out: number[] = [], columns = Math.floor(all / 2)
  for (let c = 0; c < columns; c++) {
    const from = lo + Math.floor((c * count) / columns), to = lo + Math.floor(((c + 1) * count) / columns)
    let min = -1, max = -1, low = Infinity, high = -Infinity
    for (let i = from; i < to; i++) {
      const v = value(i)
      if (v == null) continue
      if (v < low) { low = v; min = i }
      if (v > high) { high = v; max = i }
    }
    if (min < 0) out.push(from)
    else if (min === max) out.push(min)
    else out.push(Math.min(min, max), Math.max(min, max))
  }
  return out
}

/** Un maximum d'axe lisible, et le pas de ses graduations : 0 à 500 par 100, 0 à 1,2 par 0,2. */
export function niceAxis(max: number, ticks = 5): { max: number; interval: number } {
  if (!(max > 0)) return { max: 1, interval: 1 }
  const rough = max / ticks
  const power = 10 ** Math.floor(Math.log10(rough))
  const interval = [1, 2, 2.5, 5, 10].map(f => f * power).find(v => v >= rough * (1 - 1e-9))!
  return { max: interval * Math.ceil(max / interval - 1e-9), interval }
}
