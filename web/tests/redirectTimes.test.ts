// La part des redirections dans une mesure, telle que l'infobulle de l'historique la donne. `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Check } from '../app/utils/types.ts'
import { plain } from './helpers.ts'

const { redirectSummary, redirectTimes } = await import('../app/utils/redirectTimes.ts')

const base: Check = {
  id: 'a', monitor_id: 'm', checked_at: '2026-12-31T10:00:00Z', success: true, status_code: 200,
  dns_ms: 0, connect_ms: 0, tls_ms: 0, ttfb_ms: 0, download_ms: 0, total_ms: 0, size_bytes: 0,
}
/** Le parcours de l'exemple : 401,32 ms de redirections, puis 100,57 ms pour la requête finale. */
const path: Check = { ...base, total_ms: 501.89, redirects: 2, redirect_ms: 401.32, measure_scope: 'path' }
const final: Check = { ...path, total_ms: 100.57, measure_scope: 'final' }
const near = (got: number | null | undefined, want: number) => assert.ok(got != null && Math.abs(got - want) < 1e-6, `${got} au lieu de ${want}`)
const tip = (c: Check) => {
  const s = redirectSummary(c)
  return s && [...s.rows.map(r => r.map(plain).join(' = ')), ...s.notes.map(plain)]
}

test('redirections : les deux périmètres donnent les mêmes trois durées', () => {
  for (const c of [path, final]) {
    const d = redirectTimes(c)!
    near(d.redirect, 401.32)
    near(d.last, 100.57)
    near(d.path, 501.89)
  }
})

test('redirections : les durées et les parts sont calculées avant l\'arrondi', () => {
  assert.deepEqual(tip(path), ['2 redirections = 401 ms (80 %)', 'Requête finale = 101 ms (20 %)', 'Durée totale = 502 ms', 'Périmètre mesuré : parcours complet'])
  assert.deepEqual(tip(final), ['2 redirections = 401 ms (80 %)', 'Requête finale = 101 ms (20 %)', 'Durée totale = 502 ms', 'Périmètre mesuré : requête finale uniquement'])
  // 1 004,4 + 0,4 : des durées déjà arrondies donneraient une requête finale nulle et 100 % de redirections.
  assert.deepEqual(tip({ ...path, total_ms: 1004.8, redirect_ms: 1004.4 })!.slice(0, 3), ['2 redirections = 1,00 s (99,96 %)', 'Requête finale = 0,4 ms (0,04 %)', 'Durée totale = 1,00 s'])
})

test('redirections : rien à montrer sans redirection suivie, ni pour une mesure qui ne le dit pas', () => {
  assert.equal(redirectSummary({ ...base, total_ms: 120, redirects: 0, measure_scope: 'path' }), null)
  assert.equal(redirectSummary({ ...base, total_ms: 120, redirects: 0, measure_scope: 'first_response', redirect_ignored: true }), null)
  assert.equal(redirectSummary({ ...base, total_ms: 120 }), null, 'mesure antérieure à l\'enregistrement des redirections')
})

test('redirections : une information absente s\'écrit « — » et n\'est jamais déduite', () => {
  const { measure_scope: _, ...noScope } = path
  assert.deepEqual(tip(noScope), ['2 redirections = 401 ms', 'Requête finale = —', 'Durée totale = —', 'Périmètre mesuré : non enregistré'])
  assert.deepEqual(tip({ ...path, redirect_ms: undefined }), ['2 redirections = —', 'Requête finale = —', 'Durée totale = 502 ms', 'Périmètre mesuré : parcours complet'])
  assert.deepEqual(tip({ ...final, redirect_ms: undefined }), ['2 redirections = —', 'Requête finale = 101 ms', 'Durée totale = —', 'Périmètre mesuré : requête finale uniquement'])
})

test('redirections : une durée totale nulle ne donne aucune part', () => {
  assert.deepEqual(tip({ ...path, redirects: 1, total_ms: 0, redirect_ms: 0 })!.slice(0, 3), ['1 redirection = 0,0 ms', 'Requête finale = 0,0 ms', 'Durée totale = 0,0 ms'])
})

test('redirections : une requête interrompue n\'est pas présentée comme une réponse', () => {
  // La destination de la première redirection ne répond pas : rien ne dit que le parcours s'arrêtait là.
  const dns: Check = { ...path, success: false, status_code: 0, redirects: 1, total_ms: 200, redirect_ms: 150, failed_phase: 'dns', failed_step: 2 }
  assert.deepEqual(tip(dns), ['1 redirection = 150 ms (75 %)', 'Dernière tentative = 50 ms (25 %)', 'Durée totale = 200 ms', 'Arrêt : phase DNS, étape 2', 'Périmètre mesuré : parcours complet'])
  // Le corps s'interrompt après le code 200 : le code reçu ne fait pas une réponse complète.
  const body: Check = { ...final, success: false, failed_phase: 'download', failed_step: 3 }
  assert.deepEqual(tip(body)!.slice(1, 4), ['Dernière tentative = 101 ms (20 %)', 'Durée totale = 502 ms', 'Arrêt : phase Téléchargement, étape 3'])
  // La réponse demande une redirection de trop : elle a bien été reçue, le parcours s'arrête au moment de la suivre.
  assert.ok(tip({ ...path, success: false, status_code: 302, redirects: 9, failed_phase: 'redirect', failed_step: 10 })!.includes('Arrêt : redirection, étape 10'))
  // Sans réponse et sans phase connue, l'arrêt n'est pas inventé.
  assert.deepEqual(tip({ ...path, success: false, status_code: 0 })!.slice(1), ['Dernière tentative = 101 ms (20 %)', 'Durée totale = 502 ms', 'Périmètre mesuré : parcours complet'])
})

test('redirections : une réponse en erreur reste la requête finale, elle a été reçue', () => {
  assert.equal(tip({ ...path, success: false, status_code: 503, error: 'statut 503' })![1], 'Requête finale = 101 ms (20 %)')
})
