// Les statistiques d'une plage choisie sur le graphique : `npm test`. Les valeurs de référence viennent de PostgreSQL 17
// (percentile_cont, avg) sur les mêmes durées.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Check } from '../app/utils/types.ts'
import { firstFrom, gapsAfter, mergeChecks, percentileCont, selectionStats } from '../app/utils/selectionStats.ts'

const T0 = Date.UTC(2026, 11, 21, 8)
let n = 0
const check = (at: number | string, total: number, more: Partial<Check> = {}): Check => ({
  id: `c${n++}`, monitor_id: 'm', checked_at: typeof at === 'string' ? at : new Date(at).toISOString(), success: true, status_code: 200,
  dns_ms: 0, connect_ms: 0, tls_ms: 0, ttfb_ms: 0, download_ms: 0, total_ms: total, size_bytes: 0, ...more,
})
const all = () => true
const run = (checks: Check[], from: number, to: number, keep: (code: number) => boolean = all) =>
  selectionStats(checks, checks.map(c => Date.parse(c.checked_at)), from, to, keep)

test('10, 20, 30, 40 et 100 ms : moyenne 40, médiane 30, p95 88', () => {
  const s = run([40, 10, 100, 20, 30].map((v, i) => check(T0 + i * 1000, v)), T0, T0 + 5000)
  assert.equal(s.mean, 40)
  assert.equal(s.median, 30)
  assert.ok(Math.abs(s.p95! - 88) < 1e-9)
  assert.deepEqual([s.min, s.max, s.checks, s.matching, s.latencies], [10, 100, 5, 5, 5])
})

test('une seule valeur vaut pour tous les indicateurs, aucune valeur donne « — »', () => {
  const s = run([check(T0, 12.345)], T0, T0 + 1)
  assert.deepEqual([s.min, s.mean, s.max, s.median, s.p95], [12.345, 12.345, 12.345, 12.345, 12.345])
  const none = run([check(T0, 12)], T0 + 1, T0 + 1000)
  assert.deepEqual(none, { checks: 0, matching: 0, failures: 0, latencies: 0, excluded: 0, first: null, last: null, min: null, mean: null, max: null, median: null, p95: null })
  assert.equal(percentileCont([], 0.5), null)
})

test('bornes : début inclus, fin exclue, à la microseconde près', () => {
  const checks = [
    check('2026-12-21T07:59:59.999999Z', 1), check('2026-12-21T08:00:00Z', 2), check('2026-12-21T08:00:00.000999Z', 3),
    check('2026-12-21T08:00:59.999999Z', 4), check('2026-12-21T08:01:00Z', 5),
  ]
  const s = run(checks, T0, T0 + 60_000)
  assert.deepEqual([s.checks, s.min, s.max], [3, 2, 4])
  assert.equal(s.first, '2026-12-21T08:00:00Z')
  assert.equal(s.last, '2026-12-21T08:00:59.999999Z')
})

test('les échecs et les maintenances se comptent, sans entrer dans les durées', () => {
  const checks = [
    check(T0, 100), check(T0 + 1, 5, { success: false, status_code: 503 }), check(T0 + 2, 3, { maintenance: true }), // maintenance en HTTP 200
    check(T0 + 3, 10_000, { success: false, status_code: 0, error: 'timeout' }), check(T0 + 4, 200), check(T0 + 5, 300, { status_code: 404 }), // 404 attendu : réussi
  ]
  const s = run(checks, T0, T0 + 10)
  assert.deepEqual([s.checks, s.matching, s.failures, s.latencies], [6, 6, 2, 3])
  assert.deepEqual([s.min, s.mean, s.max], [100, 200, 300])
})

test('filtre par code : contrôles de la plage, retenus et durées restent distincts', () => {
  const checks = [check(T0, 100), check(T0 + 1, 50, { success: false, status_code: 503 }), check(T0 + 2, 60, { success: false, status_code: 502 })]
  const s = run(checks, T0, T0 + 10, code => code >= 500)
  assert.deepEqual([s.checks, s.matching, s.failures, s.latencies], [3, 2, 2, 0])
  assert.deepEqual([s.min, s.mean, s.p95], [null, null, null], 'que des échecs : aucune durée de réussite')
})

test('périmètre : une mesure qui ne se compare pas est comptée à part, sans sortir de la disponibilité', () => {
  const checks = [
    check(T0, 500, { measure_scope: 'path', redirects: 2 }), check(T0 + 1, 100, { measure_scope: 'final', redirects: 2 }), check(T0 + 2, 120, { measure_scope: 'final', redirects: 2 }),
    check(T0 + 3, 700, { measure_scope: 'path', redirects: 2, success: false, status_code: 503 }), check(T0 + 4, 900, { measure_scope: 'path', redirects: 2, maintenance: true }),
  ]
  const s = selectionStats(checks, checks.map(c => Date.parse(c.checked_at)), T0, T0 + 10, all, c => c.measure_scope === 'final')
  assert.deepEqual([s.checks, s.matching, s.failures, s.latencies, s.excluded], [5, 5, 1, 2, 1], 'ni l\'échec ni la maintenance ne sont des durées écartées')
  assert.deepEqual([s.min, s.mean, s.max], [100, 110, 120])
  assert.equal(run(checks, T0, T0 + 10).excluded, 0)
})

test('doublons de pagination écartés, contrôles de même instant gardés', () => {
  const a = check(T0, 10), b = check(T0, 20), c = check(T0 + 1000, 30)
  const merged = mergeChecks([a, b], [b, c, a], T0)
  assert.deepEqual(merged.map(x => x.id), [a.id, b.id, c.id])
  assert.equal(run(merged, T0, T0 + 1).checks, 2)
  assert.deepEqual(mergeChecks([c], [a, b], T0).map(x => x.id), [a.id, b.id, c.id], 'remis dans l\'ordre du temps')
  assert.deepEqual(mergeChecks([a, b], [c], T0 + 1).map(x => x.id), [c.id], 'ce qui sort de la période disparaît')
})

test('référence PostgreSQL : 1 000 durées', () => {
  // SELECT avg(v), percentile_cont(0.5) WITHIN GROUP (ORDER BY v), percentile_cont(0.95) WITHIN GROUP (ORDER BY v)
  // FROM (SELECT ((i * 7919) % 10007) / 7.0::float8 AS v FROM generate_series(1, 1000) i) x
  const s = run(Array.from({ length: 1000 }, (_, i) => check(T0 + i, (((i + 1) * 7919) % 10007) / 7)), T0, T0 + 1000)
  const near = (got: number | null, want: number) => assert.ok(Math.abs(got! - want) < 1e-6, `${got} ≠ ${want}`)
  near(s.mean, 715.7891428571438)
  near(s.median, 715.4285714285713)
  near(s.p95, 1358.0714285714284)
})

test('recherche dichotomique', () => {
  const t = [1, 3, 3, 5]
  assert.deepEqual([0, 1, 2, 3, 4, 5, 6].map(x => firstFrom(t, x)), [0, 0, 1, 1, 3, 3, 4])
})

test('trous de mesure : la courbe s\'y coupe, pas aux changements de fréquence ni aux délais dépassés', () => {
  const MIN = 60_000
  const run = (...waits: number[]) => [...gapsAfter(waits.reduce<number[]>((t, w) => [...t, t.at(-1)! + w * MIN], [0]), MIN, 10_000)]
  assert.deepEqual(run(1, 1, 1), [])
  assert.deepEqual(run(1, 1, 180, 1, 1), [3])
  assert.deepEqual(run(1, 1, 90, 90, 1, 1), [3, 4], 'une mesure isolée au milieu du trou reste isolée')
  assert.deepEqual(run(5, 5, 5, 5), [], 'l\'ancienne fréquence était de 5 minutes')
  assert.deepEqual(run(1, 3.1, 1), [], 'deux contrôles manqués')
  assert.deepEqual(run(120), [1], 'deux mesures seulement, à deux heures d\'écart')
  assert.deepEqual(gapsAfter([], MIN, 0), new Set())
})

test('un échec pendant une maintenance planifiée n’est ni un échec ni une durée', () => {
  const checks = [check(T0, 100), check(T0 + 1, 5, { success: false, status_code: 503, planned_id: 'm1' }), check(T0 + 2, 200, { planned_id: 'm1' })]
  const s = run(checks, T0, T0 + 10)
  assert.deepEqual([s.checks, s.matching, s.failures, s.latencies], [3, 3, 0, 2])
  assert.deepEqual([s.min, s.max], [100, 200])
})
