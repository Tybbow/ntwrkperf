// Autosurveillance du serveur web : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { countRelay, resetWebTelemetry, webTelemetry } from '../server/utils/telemetry.ts'

test('le serveur web juge ses 5 dernières minutes, en mémoire bornée', () => {
  resetWebTelemetry()
  const now = Date.parse('2026-12-18T10:00:30Z')
  for (let i = 29; i >= 0; i--) countRelay('ok', 20, now - i * 60_000) // 30 minutes, dans l'ordre : seules les 15 dernières sont gardées
  let w = webTelemetry(now)
  assert.equal(w.component.state, 'normal')
  assert.equal(w.last5min.count, 5)
  assert.equal(w.totals.count, 30)
  for (let i = 0; i < 25; i++) countRelay(i < 3 ? 'failed' : 'ok', 30, now)
  w = webTelemetry(now)
  assert.equal(w.component.state, 'degraded')
  assert.equal(w.component.reason, 'relay_errors')
  resetWebTelemetry()
  countRelay('timeout', 70000, now)
  w = webTelemetry(now)
  assert.equal(w.component.reason, 'relay_timeouts')
  assert.equal(w.last5min.avg_ms, 70000)
  // Des nombres seulement : aucun chemin, aucune adresse.
  assert.doesNotMatch(JSON.stringify(w), /\/api\/|https?:/)
})
