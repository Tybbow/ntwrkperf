// Mise en forme des pourcentages : `npm test`. Audit métrologique (M15) : l'arrondi ne doit pas effacer un échec.
import assert from 'node:assert/strict'
import { test } from 'node:test'

const g = globalThis as unknown as { langTag: () => string }
g.langTag = () => 'fr-FR'
const { fmtPct } = await import('../app/utils/format.ts')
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
