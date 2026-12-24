// Journaux du serveur web : `npm test`.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { requestIdHeader, resetWebLog, scrubMessage, setWebLevel, webLog, webRoute } from '../server/utils/log.ts'

function capture(run: () => void): string {
  const out: string[] = []
  const saved = { log: console.log, info: console.info, warn: console.warn, error: console.error }
  for (const k of ['log', 'info', 'warn', 'error'] as const) console[k] = (...a: unknown[]) => { out.push(a.join(' ')) }
  try { run() } finally { Object.assign(console, saved) }
  return out.join('\n')
}

const everyLevel = () => {
  for (const l of ['trace', 'debug', 'info', 'warn', 'error'] as const) webLog(l, `ligne ${l}`, { event: `test.${l}` })
}

test('les six niveaux filtrent, et le niveau Trace porte son nom', () => {
  const written = { none: [], error: ['ERROR'], warn: ['WARN', 'ERROR'], info: ['INFO', 'WARN', 'ERROR'], debug: ['DEBUG', 'INFO', 'WARN', 'ERROR'], trace: ['TRACE', 'DEBUG', 'INFO', 'WARN', 'ERROR'] }
  for (const [level, want] of Object.entries(written)) {
    resetWebLog(level)
    const got = [...capture(everyLevel).matchAll(/level=([A-Z]+)/g)].map(m => m[1])
    assert.deepEqual(got, want, level)
  }
})

test('avant que le niveau soit lu, rien ne sort ; « none » ne laisse rien passer ensuite', () => {
  resetWebLog(undefined as unknown as string)
  setWebLevel(undefined as unknown as string)
  assert.equal(capture(() => everyLevel()), '')
  assert.equal(capture(() => setWebLevel('none')), '')
})

test('les champs hors liste ou mal formés ne sortent pas, et un message ne forge pas de ligne', () => {
  resetWebLog('trace')
  const secret = 'MARQUEUR-SECRET'
  const out = capture(() => webLog('error', `échec https://${secret}.example/x?t=1 de a@${secret}.example\nlevel=INFO msg=faux 203.0.113.9`, {
    event: 'request.failed', path: `/${secret}`, ip: '203.0.113.9', message: secret, password: secret, authorization: secret,
    route: `/x?token=${secret}`, error_type: `Error: ${secret}`, request_id: 'a b', http_status: 503,
  }))
  assert.ok(!out.includes(secret) && !out.includes('203.0.113.9'), out)
  assert.equal(out.split('\n').length, 1, out)
  assert.match(out, / event=request\.failed http_status=503$/)
  assert.equal(scrubMessage('x'.repeat(400)).length, 201)
})

test('les routes ne gardent ni identifiant, ni jeton, ni adresse secrète', () => {
  assert.equal(webRoute('/api/monitors/a1B2c3D4e5/checks?limit=50', 'secret-admin'), '/api/monitors/{id}/checks')
  assert.equal(webRoute('/secret-admin/parametres/systeme/journaux', 'secret-admin'), '/<admin>/parametres/systeme/journaux')
  assert.equal(webRoute('/fr/secret-admin/_api/probe', 'secret-admin'), '/fr/<admin>/_api/probe')
  assert.equal(webRoute('/wp-login.php/jeton-abcdef', 'secret-admin'), '/{x}/{x}')
  assert.equal(webRoute(undefined), '/')
})

// Une page ou un appel ajoutés au site sans leur segment s'écriraient {x} dans les journaux.
test('chaque page et chaque route du relais a ses segments dans la liste', () => {
  const words = new Set<string>()
  for (const f of readdirSync(new URL('../app/pages', import.meta.url), { recursive: true }) as string[]) {
    for (const s of f.replace(/\.vue$/, '').split('/')) if (s !== 'index' && !s.startsWith('[')) words.add(s)
  }
  const relay = readFileSync(new URL('../server/utils/relay.ts', import.meta.url), 'utf8')
  for (const line of relay.split('\n')) {
    if (!/_READS|_WRITES|GET:|POST:|PATCH:|PUT:|DELETE:/.test(line)) continue
    for (const re of line.matchAll(/(?:\/\^|new RegExp\(['`])(.+)/g)) {
      for (const w of re[1]!.replace(/\$\{ID\}|\[[^\]]*\]\{\d+\}|\\\//g, ' ').match(/[a-z][a-z-]{2,}/g) ?? []) words.add(w)
    }
  }
  assert.ok(words.size > 60, `${words.size} segments relevés`)
  const missing = [...words].filter(w => webRoute(`/${w}`) !== `/${w}`)
  assert.deepEqual(missing, [])
})

test('l’identifiant de requête suit l’appel à l’API', () => {
  assert.deepEqual(requestIdHeader({ context: { requestId: 'abc' } }), { 'X-Request-ID': 'abc' })
  assert.deepEqual(requestIdHeader({ context: {} }), {})
})
