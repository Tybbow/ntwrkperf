// Disponibilité et p95 de la période choisie, dans toutes les vues de la liste : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { orWait, ratesNow, ratesOver, successRate } from '../app/utils/periodRates.ts'
import type { DomainSummary, PeriodDomain, PeriodStats } from '../app/utils/types.ts'

// Le domaine de contrôle : 24 réussites sur 24 aujourd'hui, 132 sur 168 en 7 jours (sa page d'accueil).
const day = (id: string, more: Partial<DomainSummary>) => ({ id, uptime_24h: null, uptime_source: 'urls', uptime_urls_24h: null, p95_total_24h: null, ...more }) as DomainSummary
const row = (id: string, more: Partial<PeriodDomain>): PeriodDomain => ({ id, checks: 0, successes: 0, uptime_pct: null, uptime_source: 'urls', uptime_urls_pct: null, p95_total_ms: null, ...more })
const stats = (...domains: PeriodDomain[]) => ({ domains }) as unknown as PeriodStats
const list = [day('accueil', { uptime_24h: 100, uptime_source: 'home', uptime_urls_24h: 90, p95_total_24h: 120 }), day('vide', {}), day('zero', { uptime_24h: 0 })]
const week = stats(
  row('accueil', { checks: 178, successes: 133, uptime_pct: 100 * 132 / 168, uptime_source: 'home', uptime_urls_pct: 44.3, p95_total_ms: 480 }),
  row('vide', {}), row('zero', { checks: 10, successes: 0, uptime_pct: 0 }))
const ok = { stats: false, p95: false }
const fmt = (v: number | null) => (v == null ? '—' : `${v.toFixed(2)} %`)

test('24 h → 7 j → 24 h : chaque période a ses chiffres', () => {
  const today = ratesNow(list).get('accueil')!
  assert.deepEqual([today.uptime, today.p95, today.source], [100, 120, 'home'])
  const over = ratesOver(list, week, week, ok).get('accueil')!
  assert.equal(fmt(over.uptime!), '78.57 %')
  assert.deepEqual([over.p95, over.urls], [480, 44.3])
  assert.deepEqual(ratesNow(list).get('accueil'), today)
})

test('pendant la lecture, ni la valeur d\'avant ni un zéro : « … »', () => {
  const r = ratesOver(list, undefined, undefined, ok).get('accueil')!
  assert.deepEqual([r.uptime, r.p95, r.urls], [undefined, undefined, undefined])
  assert.equal(orWait(r.uptime, fmt), '…')
  // Les taux arrivent avant le p95 : l'un s'affiche sans attendre l'autre.
  const half = ratesOver(list, week, undefined, ok).get('accueil')!
  assert.ok(half.uptime != null && half.p95 === undefined)
})

test('une lecture en échec donne « — », pas les chiffres de 24 h', () => {
  const r = ratesOver(list, undefined, undefined, { stats: true, p95: true }).get('accueil')!
  assert.deepEqual([r.uptime, r.p95], [null, null])
})

test('aucune mesure donne « — », aucune réussite donne 0 %', () => {
  const r = ratesOver(list, week, week, ok)
  assert.equal(orWait(r.get('vide')!.uptime, fmt), '—')
  assert.equal(orWait(r.get('zero')!.uptime, fmt), '0.00 %')
  assert.equal(ratesOver([day('nouveau', {})], week, week, ok).get('nouveau')!.uptime, null, 'créé depuis la réponse')
})

test('groupe : contrôles additionnés avant de diviser, chaque domaine une fois', () => {
  const s = stats(row('a', { checks: 1, successes: 1 }), row('b', { checks: 9, successes: 0 }), row('c', { checks: 90, successes: 90 }))
  assert.equal(successRate(['a', 'b'], s, false), 10) // et non 50, la moyenne des deux taux
  assert.equal(successRate(['a', 'b', 'a', 'b'], s, false), 10, 'membre d\'un groupe et de son sous-groupe')
  assert.equal(successRate(['vide'], s, false), null)
  assert.equal(successRate(['a'], undefined, false), undefined)
  assert.equal(successRate(['a'], undefined, true), null)
})
