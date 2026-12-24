// Mise en forme des pourcentages : `npm test`. Audit métrologique (M15) : l'arrondi ne doit pas effacer un échec.
import assert from 'node:assert/strict'
import { test } from 'node:test'

const g = globalThis as unknown as { langTag: () => string }
g.langTag = () => 'fr-FR'
const { bucketParts, bucketStack, bucketStatus, fmtBounds, fmtPct } = await import('../app/utils/format.ts')
const nbsp = (s: string) => s.replace(/[  ]/g, ' ')

test('pourcentages : 100 % et 0 % seulement quand c\'est exact', () => {
  assert.equal(nbsp(fmtPct(100)), '100 %')
  assert.equal(nbsp(fmtPct(0)), '0 %')
  assert.equal(nbsp(fmtPct(100 * 43199 / 43200)), '> 99,99 %')
  assert.equal(nbsp(fmtPct(100 / 43200)), '< 0,01 %')
  assert.equal(nbsp(fmtPct(100 * 10079 / 10080)), '99,99 %')
  assert.equal(nbsp(fmtPct(100 / 10080)), '0,01 %')
  assert.equal(nbsp(fmtPct(87.5)), '87,5 %')
  assert.equal(fmtPct(null), '—')
})

test('bornes d\'une plage : le décalage UTC est écrit seulement quand l\'heure change entre les deux', () => {
  const before = process.env.TZ
  process.env.TZ = 'Europe/Paris'
  try {
    const at = (iso: string) => new Date(iso).getTime()
    // 25 octobre 2026, 3 h → 2 h : « 02:30 » existe deux fois, à une heure d'écart.
    const [a, b] = fmtBounds(at('2026-10-25T00:30:00Z'), at('2026-10-25T01:30:00Z')).map(nbsp)
    assert.equal(a, '25/10/2026 02:30:00 (UTC+2)')
    assert.equal(b, '25/10/2026 02:30:00 (UTC+1)')
    assert.deepEqual(fmtBounds(at('2026-10-26T00:30:00Z'), at('2026-10-26T01:30:00Z')).map(nbsp), ['26/10/2026 01:30:00', '26/10/2026 02:30:00'])
  } finally {
    if (before === undefined) delete process.env.TZ
    else process.env.TZ = before
  }
})

test('barre historique : la maintenance détectée ne reste jamais verte, et chaque contrôle compte une fois', () => {
  const b = (checks: number, successes: number, violations: number, maintenance = 0, planned = 0, planned_fail = 0) => ({ checks, successes, violations, maintenance, planned, planned_fail })
  assert.equal(bucketStack(b(12, 12, 0)), null) // sans maintenance, la couleur unique d'avant
  assert.deepEqual(bucketStack(b(12, 12, 0, 12)), [{ tone: 'maint', from: 0, to: 1 }])
  // Mixte : proportions empilées (maintenance sous les conformes), sans ordre dans le temps.
  assert.deepEqual(bucketStack(b(12, 12, 0, 6)), [{ tone: 'maint', from: 0, to: 0.5 }, { tone: 'up', from: 0.5, to: 1 }])
  // Un seul échec sur 60 reste visible à côté de la maintenance.
  const mixed = bucketStack(b(60, 59, 0, 30))!
  assert.deepEqual(mixed.map(s => s.tone), ['down', 'maint', 'up'])
  assert.ok(mixed[0]!.to - mixed[0]!.from >= 0.15)
  // Une réponse de maintenance lente n'est pas comptée en lenteur en plus.
  assert.deepEqual(bucketParts(b(10, 9, 9, 6)), { failures: 1, maintenance: 6, detected: 6, planned: 0, plannedFailures: 0, slow: 3, ok: 0 })
  // Plage planifiée : ses contrôles sont violets, échecs compris ; les échecs hors plage restent rouges.
  assert.deepEqual(bucketParts(b(60, 44, 0, 0, 15, 15)), { failures: 1, maintenance: 15, detected: 0, planned: 15, plannedFailures: 15, slow: 0, ok: 44 })
  assert.equal(bucketStatus(b(15, 0, 0, 0, 15, 15)), 'maintenance')
  assert.equal(bucketStatus(b(16, 0, 0, 0, 15, 15)), 'down')
})
