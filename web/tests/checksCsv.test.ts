// Le CSV assemblé par la page d'une URL a les colonnes de l'export de l'API : `npm test`.
import './helpers.ts'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import type { Check } from '../app/utils/types.ts'

const { checksCsv } = await import('../app/utils/checksCsv.ts')
const go = readFileSync(new URL('../../internal/httpapi/export.go', import.meta.url), 'utf8')
const header = [...go.slice(go.indexOf('var exportHeader = []string{'), go.indexOf('}', go.indexOf('var exportHeader = []string{'))).matchAll(/"(\w+)"/g)].map(m => m[1])
const base = { id: 'c', monitor_id: 'm', checked_at: '2026-12-31T10:00:00.123456Z', dns_ms: 5, connect_ms: 10, tls_ms: 20.5, ttfb_ms: 60, download_ms: 5, size_bytes: 1200, ip: '203.0.113.7', dns_server: '1.1.1.1' }
const lines = (...cs: Partial<Check>[]) => checksCsv(cs.map(c => ({ ...base, ...c }) as Check)).trimEnd().split('\n')

test('mêmes colonnes que l\'API, dans le même ordre', () => {
  assert.ok(header.length > 20)
  assert.equal(lines()[0], header.join(','))
})

test('mesure avec redirections, échec, et mesure antérieure à l\'enregistrement du périmètre', () => {
  const [, ok, ko, old, direct] = lines(
    { success: true, status_code: 200, total_ms: 500, measure_scope: 'path', redirects: 2, redirect_ms: 400, path_ms: 500, final_ms: 100 },
    { success: false, status_code: 0, error: '=lookup, échec', total_ms: 200, measure_scope: 'path', redirects: 1, redirect_ms: 150, path_ms: 200, final_ms: 50, failed_phase: 'dns', failed_step: 2, phase_states: { tls: 'skipped', dns: 'failed' } },
    { success: true, status_code: 200, total_ms: 101 },
    { success: true, status_code: 301, total_ms: 101, measure_scope: 'first_response', redirects: 0, redirect_ignored: true },
  )
  assert.equal(ok, '2026-12-31T10:00:00.123456Z,true,200,,5,10,20.5,60,5,500,1200,203.0.113.7,1.1.1.1,0,false,2,400,500,100,path,,,')
  assert.equal(ko, '2026-12-31T10:00:00.123456Z,false,0,"\'=lookup, échec",5,10,20.5,60,5,200,1200,203.0.113.7,1.1.1.1,0,false,1,150,200,50,path,dns=failed tls=skipped,dns,2')
  assert.equal(old, '2026-12-31T10:00:00.123456Z,true,200,,5,10,20.5,60,5,101,1200,203.0.113.7,1.1.1.1,0,false,,,,,,,,', 'rien n\'est inventé pour elle')
  assert.equal(direct, '2026-12-31T10:00:00.123456Z,true,301,,5,10,20.5,60,5,101,1200,203.0.113.7,1.1.1.1,0,false,0,,101,101,first_response,,,')
})
