// Le zoom horizontal du graphique de latence : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { DRAW_ALL, MAX_ZOOMS, MIN_SPAN, drawnIndices, followZooms, niceAxis, pushZoom, spanBetween, type Span } from '../app/utils/zoom.ts'

const MIN = 60_000, H = 60 * MIN, DAY = 24 * H
const T0 = Date.UTC(2026, 11, 15)
const week: Span = { start: T0, end: T0 + 7 * DAY }

test('7 j → 18 h → 2 h → 17 min → Retour → Retour → Réinitialiser', () => {
  const h18 = spanBetween(T0 + DAY, T0 + DAY + 18 * H, week)
  const h2 = spanBetween(h18.start + 5 * H, h18.start + 7 * H, h18)
  const m17 = spanBetween(h2.start + 10 * MIN, h2.start + 27 * MIN, h2)
  let zooms: readonly Span[] = []
  for (const s of [h18, h2, m17]) zooms = pushZoom(zooms, s, week)
  assert.deepEqual(zooms.map(z => z.end - z.start), [18 * H, 2 * H, 17 * MIN])
  zooms = zooms.slice(0, -1)
  assert.deepEqual(zooms.at(-1), h2, 'Retour rend exactement la plage précédente')
  zooms = zooms.slice(0, -1)
  assert.deepEqual(zooms.at(-1), h18)
  assert.deepEqual(zooms.slice(0, -1), [], 'pile vide : toute la période')
})

test('les deux sens de glissement donnent la même plage, ramenée dans la période', () => {
  assert.deepEqual(spanBetween(T0 + 3 * H, T0 + H, week), spanBetween(T0 + H, T0 + 3 * H, week))
  assert.deepEqual(spanBetween(T0 - DAY, T0 + H, week), { start: T0, end: T0 + H })
  assert.deepEqual(spanBetween(week.end + DAY, week.end - H, week), { start: week.end - H, end: week.end })
})

test('données brutes : bornes en millisecondes entières, et jamais moins d\'une seconde', () => {
  assert.deepEqual(spanBetween(T0 + 10.4, T0 + 5000.6, week), { start: T0 + 10, end: T0 + 5001 })
  const s = spanBetween(T0 + H, T0 + H + 40, week)
  assert.equal(s.end - s.start, MIN_SPAN)
  assert.ok(s.start <= T0 + H && s.end >= T0 + H + 40)
  assert.deepEqual(spanBetween(week.end, week.end - 10, week), { start: week.end - MIN_SPAN, end: week.end })
})

test('mode moyenné : des tranches entières, au moins une', () => {
  const step = 84 * MIN // 7 jours en 120 tranches
  const s = spanBetween(T0 + 100 * MIN, T0 + 400 * MIN, week, step)
  assert.deepEqual(s, { start: T0 + step, end: T0 + 5 * step })
  assert.deepEqual(spanBetween(T0 + 100 * MIN, T0 + 101 * MIN, week, step), { start: T0 + step, end: T0 + 2 * step })
  assert.deepEqual(spanBetween(week.end - MIN, week.end, week, step), { start: week.end - step, end: week.end })
})

test('la plage déjà affichée ne s\'empile pas, et la pile est bornée', () => {
  assert.equal(pushZoom([], week, week).length, 0)
  const s = { start: T0, end: T0 + H }
  const one = pushZoom([], s, week)
  assert.equal(pushZoom(one, { ...s }, week), one)
  let zooms: readonly Span[] = []
  for (let i = 0; i < MAX_ZOOMS + 5; i++) zooms = pushZoom(zooms, { start: T0 + i, end: T0 + H }, week)
  assert.equal(zooms.length, MAX_ZOOMS)
  assert.equal(zooms.at(-1)!.start, T0 + MAX_ZOOMS + 4)
})

test('actualisation : les bornes restent, sont raccourcies, puis disparaissent avec les mesures', () => {
  const zooms = [{ start: T0, end: T0 + 6 * H }, { start: T0 + H, end: T0 + 2 * H }]
  const at = (t: number): Span => ({ start: t, end: t + 7 * DAY })
  // La plage affichée est intacte : seule celle d'en dessous est ramenée dans la période, sans message.
  const a = followZooms(zooms, at(T0 + 30 * MIN))
  assert.deepEqual(a, { zooms: [{ start: T0 + 30 * MIN, end: T0 + 6 * H }, zooms[1]], moved: false, lost: false })
  const same = followZooms(zooms, week)
  assert.equal(same.zooms, zooms, 'rien n\'a bougé : la même pile')
  const b = followZooms(zooms, at(T0 + 90 * MIN))
  assert.deepEqual(b.zooms.at(-1), { start: T0 + 90 * MIN, end: T0 + 2 * H })
  assert.ok(b.moved && !b.lost)
  assert.deepEqual(followZooms(zooms, at(T0 + 2 * H)), { zooms: [], moved: false, lost: true })
  assert.deepEqual(followZooms([], week), { zooms: [], moved: false, lost: false })
})

test('changement d\'heure : la durée reste celle qui s\'est écoulée', () => {
  // Nuit du 25 octobre 2026 en France : de 2 h à 4 h, heure locale, il s'écoule 3 heures.
  const night = { start: Date.UTC(2026, 9, 24, 12), end: Date.UTC(2026, 9, 25, 12) }
  const s = spanBetween(Date.parse('2026-10-25T02:00:00+02:00'), Date.parse('2026-10-25T04:00:00+01:00'), night)
  assert.equal(s.end - s.start, 3 * H)
})

test('axe vertical : un maximum rond, multiple de son pas', () => {
  assert.deepEqual(niceAxis(423), { max: 500, interval: 100 })
  assert.deepEqual(niceAxis(100), { max: 100, interval: 20 })
  assert.deepEqual(niceAxis(10_200), { max: 12_500, interval: 2500 })
  assert.deepEqual(niceAxis(0), { max: 1, interval: 1 })
  for (const v of [0.3, 1.1, 7, 33, 251, 999, 30_000]) assert.ok(niceAxis(v).max >= v, String(v))
})

test('dessin : tous les points, ou l\'enveloppe exacte quand ils sont trop nombreux', () => {
  assert.deepEqual(drawnIndices(3, 7, () => 1), [3, 4, 5, 6])
  assert.equal(drawnIndices(0, DRAW_ALL, () => 1).length, DRAW_ALL)
  assert.deepEqual(drawnIndices(5, 5, () => 1), [])
  const n = 259_200
  const v = Array.from({ length: n }, (_, i): number | null => (i >= 100_000 && i < 110_000 ? null : 50 + (i * 7919) % 97))
  v[200_123] = 30_000 // un pic d'une seule mesure
  v[50_321] = 1
  v[150_000] = null // un échec sans durée, seul : la courbe ne se coupe pas pour lui
  const out = drawnIndices(0, n, i => v[i]!)
  assert.ok(out.length <= 4000 && out.length > 2000)
  assert.ok(out.every((x, i) => !i || x > out[i - 1]!), 'dans l\'ordre, sans doublon')
  assert.ok(out.includes(200_123) && out.includes(50_321), 'aucun pic perdu')
  const holes = out.filter(i => v[i] == null)
  assert.ok(holes.length > 50 && holes.every(i => i >= 100_000 && i < 110_000), 'le trou reste un trou')
})
