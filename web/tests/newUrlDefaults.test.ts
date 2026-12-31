import './helpers.ts'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import type { MonitorDefaults } from '../app/utils/types.ts'

const { ORIGINAL_DEFAULTS, alertFormFrom, alertPayload } = await import('../app/utils/alertForm.ts')

test('valeurs d\'origine d\'une nouvelle URL : le site et l\'API partent des mêmes', () => {
  // Le fichier vient de Go (TestOriginalDefaultsAreShared, internal/httpapi/monitors_test.go).
  const api = JSON.parse(readFileSync(new URL('./fixtures/defaults.json', import.meta.url), 'utf8'))
  assert.deepEqual(ORIGINAL_DEFAULTS, api)
  assert.deepEqual([api.follow_redirects, api.measure_scope, api.max_redirects], [true, 'path', 9])
})

test('alertes d\'une nouvelle URL : les valeurs enregistrées remplacent celles d\'origine, sans se perdre à l\'envoi', () => {
  const alerts = ({ alert_enabled, alert_slow, failure_threshold, max_dns_ms, max_connect_ms, max_tls_ms, max_ttfb_ms, max_download_ms, max_total_ms }: Omit<MonitorDefaults, 'stored'>) =>
    ({ alert_enabled, alert_slow, failure_threshold, max_dns_ms, max_connect_ms, max_tls_ms, max_ttfb_ms, max_download_ms, max_total_ms })
  assert.deepEqual(alertPayload(alertFormFrom()), alerts(ORIGINAL_DEFAULTS))
  const saved = { ...ORIGINAL_DEFAULTS, alert_enabled: false, alert_slow: true, failure_threshold: 7, max_dns_ms: 12.5, max_total_ms: 900 }
  assert.deepEqual(alertPayload(alertFormFrom(saved)), alerts(saved))
})
