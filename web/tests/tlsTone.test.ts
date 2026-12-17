// Couleur du cadenas : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { tlsTone } from '../app/utils/tlsTone.ts'

const now = Date.UTC(2026, 11, 17)
const inDays = (n: number) => new Date(now + n * 86_400_000).toISOString()

test('cadenas : vert, jaune, rouge selon les constats et la fin du certificat', () => {
  assert.equal(tlsTone(null, 30, 7, now), null)
  assert.equal(tlsTone({ worst: '', findings: 0, not_after: inDays(60) }, 30, 7, now), 'ok')
  assert.equal(tlsTone({ worst: '', findings: 0, not_after: inDays(20) }, 30, 7, now), 'warn')
  assert.equal(tlsTone({ worst: '', findings: 0, not_after: inDays(3) }, 30, 7, now), 'crit')
  assert.equal(tlsTone({ worst: 'warn', findings: 1, not_after: inDays(60) }, 30, 7, now), 'warn')
  assert.equal(tlsTone({ worst: 'crit', findings: 1, not_after: inDays(60) }, 30, 7, now), 'crit')
})
