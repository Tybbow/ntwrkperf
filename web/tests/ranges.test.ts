// Les périodes du sélecteur : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { DEFAULT_RANGE, RANGES, rangeMs, rangeOf } from '../app/utils/ranges.ts'

const H = 3600_000

test('13 périodes : cinq principales, puis les autres, dans l\'ordre du menu', () => {
  assert.deepEqual(RANGES.filter(r => r.main).map(r => r.value), ['1h', '6h', '24h', '7d', '30d'])
  assert.deepEqual(RANGES.filter(r => !r.main).map(r => r.value), ['15m', '30m', '2h', '4h', '12h', '48h', '72h', '14d'])
  assert.equal(new Set(RANGES.map(r => r.value)).size, 13)
})

test('durées exactes', () => {
  const want: Record<string, number> = {
    '15m': H / 4, '30m': H / 2, '1h': H, '2h': 2 * H, '4h': 4 * H, '6h': 6 * H, '12h': 12 * H, '24h': 24 * H, '48h': 48 * H, '72h': 72 * H,
    '7d': 168 * H, '14d': 336 * H, '30d': 720 * H,
  }
  for (const r of RANGES) assert.equal(rangeMs(r.value), want[r.value], r.value)
})

test('une période absente, inconnue ou répétée dans l\'adresse donne 24 h', () => {
  assert.equal(DEFAULT_RANGE, '24h')
  for (const q of [undefined, null, '', '3d', '24H', '365d', ['7d', '1h'], { a: 1 }]) assert.equal(rangeOf(q).value, '24h', String(q))
  assert.equal(rangeOf('7d').value, '7d') // un ancien lien partagé
})
