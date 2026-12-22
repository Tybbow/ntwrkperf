// Mise en forme des pourcentages : `npm test`. Audit métrologique (M15) : l'arrondi ne doit pas effacer un échec.
import assert from 'node:assert/strict'
import { test } from 'node:test'

const g = globalThis as unknown as { langTag: () => string }
g.langTag = () => 'fr-FR'
const { fmtBounds, fmtPct } = await import('../app/utils/format.ts')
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
