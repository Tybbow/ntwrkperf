// Tableau de bord de l'administration, côté navigateur : rangement des réponses, ton de l'avertissement de collecte, totaux
// d'incidents et histogramme des 24 heures. Les calculs métier sont testés côté Go (internal/httpapi/dashboard_test.go).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { activityBars, collectionView, mergeDashboard, openTotals } from '../app/utils/dashboard.ts'
import type { DashActivity, DashCollection, DashIncidents, Dashboard } from '../app/utils/types.ts'

const counts = { up: 150, degraded: 0, down: 2, nodata: 0, paused: 1 }
const urls = (total: number) => ({ total, active: total - 1, paused: 1, domains: 107, by_status: counts, maintenance: 0 })
const board = (at: string, extra: Partial<Dashboard> = {}): Dashboard => ({ at, unavailable: [], ...extra })

test('rangement : une section absente ou en échec garde sa dernière valeur', () => {
  const first = mergeDashboard(null, {}, board('2026-12-21T12:00:00Z', { urls: urls(153) }))
  assert.deepEqual(first.applied, ['urls'])
  assert.equal(first.data.urls?.total, 153)
  // La lecture suivante n'a pas pu lire « urls » : la valeur reste, et la section est signalée en échec.
  const second = mergeDashboard(first.data, first.clock, board('2026-12-21T12:00:30Z', { unavailable: ['urls'] }))
  assert.equal(second.data.urls?.total, 153)
  assert.deepEqual(second.failed, ['urls'])
  assert.deepEqual(second.applied, [])
  // Nouvelle tentative d'une seule section : les autres ne bougent pas.
  const third = mergeDashboard(second.data, second.clock, board('2026-12-21T12:01:00Z', { urls: urls(154) }))
  assert.equal(third.data.urls?.total, 154)
  assert.deepEqual(third.failed, [])
})

test('rangement : une réponse plus ancienne ne remplace jamais une plus récente', () => {
  const recent = mergeDashboard(null, {}, board('2026-12-21T12:00:30Z', { urls: urls(160) }))
  const late = mergeDashboard(recent.data, recent.clock, board('2026-12-21T12:00:00Z', { urls: urls(153) })) // arrivée en retard
  assert.equal(late.data.urls?.total, 160)
  assert.deepEqual(late.ignored, ['urls'])
  assert.equal(late.data.at, '2026-12-21T12:00:30.000Z')
})

test('collecte : le ton et la fraîcheur selon l\'état, jamais rassurant sur des chiffres anciens', () => {
  const c = (state: DashCollection['state'], fresh: boolean): DashCollection => ({ state, fresh, beat_at: null, last_check_at: null, checks_24h: 0, coverage: null, overall: 'normal', components: [] })
  assert.deepEqual(collectionView(c('ok', true)), { tone: 'ok', headline: 'ok', fresh: true, warning: false, health: true })
  const stopped = collectionView(c('stopped', false))
  assert.equal(stopped.tone, 'bad')
  assert.ok(stopped.warning && !stopped.fresh && stopped.health)
  assert.equal(collectionView(c('late', false)).tone, 'warn')
  const waiting = collectionView(c('waiting', true))
  assert.ok(waiting.warning && waiting.fresh && !waiting.health, 'le démarrage informe sans renvoyer à la santé')
  assert.ok(!collectionView(c('idle', true)).warning, 'aucune URL active : rien à signaler')
  assert.equal(collectionView(undefined).fresh, false, 'sans réponse, rien n\'est dit de la fraîcheur')
})

test('incidents : le stock ouvert est à part des 24 dernières heures', () => {
  const i = { open_url_down: 2, open_url_slow: 1, open_group_down: 1, open_group_slow: 0, opened_24h_url: 40, opened_24h_group: 6 } as DashIncidents
  assert.deepEqual(openTotals(i), { url: 3, group: 1, total: 4, down: 3, slow: 1, opened24h: 46 })
})

test('activité : une heure inconnue n\'est pas une heure à zéro', () => {
  const hour = (n: number, known: boolean, url = 0, group = 0) => ({ at: new Date(Date.UTC(2026, 11, 21, n)).toISOString(), known, checks: known ? 60 : 0, url, group })
  const a: DashActivity = { from: hour(0, true).at, hours: [hour(0, true, 2, 1), hour(1, false), hour(2, true), hour(3, true, 1, 0)] }
  const v = activityBars(a)
  assert.equal(v.max, 3)
  assert.equal(v.total, 4)
  assert.equal(v.known, 3)
  assert.deepEqual(v.bars.map(b => b.known), [true, false, true, true])
  assert.equal(v.bars[1]!.ratio, 0)
  assert.ok(v.bars[3]!.partial && !v.bars[0]!.partial, 'la dernière heure est partielle')
  assert.equal(v.bars[0]!.ratio, 1)
  // Aucun incident sur aucune heure connue : le maximum reste 1, pas de division par zéro.
  assert.equal(activityBars({ from: '', hours: [hour(0, true), hour(1, false)] }).max, 1)
})
