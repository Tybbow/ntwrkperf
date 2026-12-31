// Ce que le site dit des phases d'une mesure : `npm test`. Rien ne se déduit de la durée, tout vient des états relevés par le moteur.
import { plain, site, tr } from './helpers.ts'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Check, Monitor } from '../app/utils/types.ts'

const { PHASES, PROXY_PHASE, errorAt, failedPhase, failureCause, limitsFor, overLimit, phaseNote, phaseState, phaseText, stoppedAt, unattributedMs, violationLabel }
  = await import('../app/utils/phases.ts')
Object.assign(globalThis, { errorText: (await import('../app/utils/errorText.ts')).errorText })

const check = (more: Partial<Check>): Check => ({
  id: 'c', monitor_id: 'm', checked_at: '2026-12-31T10:00:00Z', success: true, status_code: 200, dns_ms: 5, connect_ms: 10, tls_ms: 20, ttfb_ms: 60, download_ms: 5,
  total_ms: 101, size_bytes: 0, measure_scope: 'path', redirects: 0, ...more,
})
const texts = (c: Check) => PHASES.map(p => plain(phaseText(c, p)))

test('une durée nulle mesurée n\'est pas une phase qui n\'a pas eu lieu', () => {
  const c = check({ dns_ms: 0, connect_ms: 0.02, tls_ms: 0, phase_states: { tls: 'skipped' } })
  assert.deepEqual(texts(c), ['< 0,1 ms', '< 0,1 ms', '—', '60 ms', '5,0 ms'])
  assert.equal(phaseState(c, 'dns'), 'measured')
  assert.equal(phaseNote(c, PHASES[0]!), undefined)
  assert.equal(phaseNote(c, PHASES[2]!), tr('phase.state.skipped'))
  assert.equal(phaseState(c, 'proxy'), 'skipped', 'sans proxy, sa phase n\'a pas eu lieu')
})

test('mesure antérieure à l\'enregistrement des états : 0 reste inconnu, et rien n\'est supposé de l\'échec', () => {
  const old = check({ measure_scope: undefined, redirects: undefined, success: false, status_code: 0, error: 'timeout', dns_ms: 12, connect_ms: 30, tls_ms: 0, ttfb_ms: 0, download_ms: 0 })
  assert.deepEqual(texts(old), ['12 ms', '30 ms', '—', '—', '—'])
  assert.equal(phaseState(old, 'tls'), undefined)
  assert.equal(phaseNote(old, PHASES[2]!), tr('phase.state.unknown'))
  assert.equal(failedPhase(old), null)
  assert.equal(stoppedAt(old), '')
  assert.equal(failureCause(old), 'délai maximum dépassé', 'la dernière phase non nulle (TCP) n\'est pas accusée')
})

test('échec DNS après une redirection : la phase et l\'étape, jamais celles de l\'étape précédente', () => {
  // Étape 1 : 302, toutes ses phases mesurées. Étape 2 : la résolution DNS échoue. Les durées de l'étape 1 restent dans le parcours.
  const c = check({ success: false, status_code: 0, error: 'lookup b.exemple: no such host', redirects: 1, dns_ms: 25, failed_phase: 'dns', failed_step: 2, phase_states: { dns: 'failed' } })
  assert.equal(failedPhase(c), 'dns')
  assert.equal(stoppedAt(c), 'phase DNS, étape 2')
  assert.equal(plain(failureCause(c)), plain(errorAt('lookup b.exemple: no such host', c)))
  assert.ok(failureCause(c).includes('phase DNS, étape 2'))
  assert.equal(phaseState(c, 'dns'), 'failed')
  assert.equal(plain(phaseNote(c, PHASES[0]!)!), plain(tr('phase.state.failed', { ms: '25 ms' })), 'la durée réunit l\'étape réussie et celle en échec')
  assert.equal(phaseState(c, 'tls'), 'measured', 'le TLS de l\'étape 1 a bien eu lieu')
})

test('chaque arrêt a un nom, à la première étape comme après une redirection', () => {
  const names: Record<string, string> = {}
  for (const p of ['dns', 'connect', 'proxy', 'tls', 'ttfb', 'download', 'setup', 'send', 'redirect']) names[p] = stoppedAt({ failed_phase: p, failed_step: 1 })
  assert.equal(new Set(Object.values(names)).size, 9)
  assert.deepEqual([names.dns, names.connect, names.ttfb, names.download], ['phase DNS', 'phase TCP', 'phase TTFB', 'phase Téléchargement'])
  assert.equal(stoppedAt({ failed_phase: 'send', failed_step: 3 }), `${names.send}, étape 3`)
  // Le message d'une redirection non suivie la nomme déjà : seule l'étape s'ajoute, à partir de la deuxième.
  const loop = tr('err.redirectLoop')
  assert.equal(plain(errorAt(loop, { failed_phase: 'redirect', failed_step: 10 })), `${loop} (étape 10)`)
  assert.equal(errorAt(loop, { failed_phase: 'redirect', failed_step: 1 }), loop)
  assert.equal(plain(errorAt(tr('err.timeout'), { failed_phase: 'ttfb', failed_step: 3 })), 'délai maximum dépassé (phase TTFB, étape 3)')
})

test('un seuil ne juge que les mesures du même périmètre', () => {
  const m = { follow_redirects: true, measure_scope: 'final', max_dns_ms: null, max_connect_ms: 8, max_tls_ms: null, max_ttfb_ms: 50, max_download_ms: null, max_total_ms: 100 } as Monitor
  const path = check({ redirects: 2 }), final = check({ measure_scope: 'final', redirects: 2 }), direct = check({})
  const over = (c: Check, mon: Monitor) => [...PHASES.map(p => p.key), 'total' as const].filter(k => overLimit(c, k, limitsFor(mon, c)))
  assert.deepEqual(over(path, m), ['connect', 'ttfb', 'total'], 'périmètre jamais modifié : toutes les mesures sont jugées')
  assert.deepEqual(over(path, { ...m, scope_origin: 'path' }), [])
  assert.deepEqual(over(final, { ...m, scope_origin: 'path' }), ['connect', 'ttfb', 'total'])
  assert.deepEqual(over(direct, { ...m, scope_origin: 'path' }), ['connect', 'ttfb', 'total'], 'sans redirection, la durée est la même dans tous les périmètres')
})

test('par un proxy, le seuil de la connexion porte sur la connexion et la réponse du proxy réunies', () => {
  const c = check({ via_proxy: true, connect_ms: 6, proxy_ms: 5 }), limit = (ms: number) => (k: string) => (k === 'connect' ? ms : null)
  assert.deepEqual([overLimit(c, 'connect', limit(10)), overLimit(c, 'proxy', limit(10))], [true, true])
  assert.deepEqual([overLimit(c, 'connect', limit(11)), overLimit(c, 'proxy', limit(11))], [false, false])
  assert.equal(violationLabel('connect', true), tr('phase.connectProxy'))
  assert.equal(violationLabel('connect', false), 'TCP')
  assert.equal(violationLabel('total'), tr('iss.totalTime'))
})

test('sans affichage du proxy, la connexion réunit tout ce qui précède le TLS et ne s\'appelle plus TCP', () => {
  site.value = { proxy_display: 'none' }
  try {
    assert.equal(PHASES[1]!.label, 'Connexion')
    assert.equal(violationLabel('connect', true), 'Connexion')
    assert.equal(stoppedAt({ failed_phase: 'connect' }), 'phase Connexion')
  } finally { site.value = null }
  assert.equal(PHASES[1]!.label, 'TCP')
  assert.equal(PROXY_PHASE.label, tr('phase.proxy.label'))
})

test('le temps non attribué garde son signe', () => {
  assert.equal(unattributedMs(check({})), 1)
  assert.equal(unattributedMs(check({ total_ms: 95.5 })), -4.5, 'un recouvrement ne se corrige pas, il se voit')
  assert.equal(unattributedMs(check({ via_proxy: true, proxy_ms: 0.4 })), 0.6)
})
