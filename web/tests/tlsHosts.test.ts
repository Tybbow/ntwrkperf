// Fenêtre du certificat : les destinations https d'une URL : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { certState, urlHosts } from '../app/utils/tlsHosts.ts'
import type { DestCert, TlsReport } from '../app/utils/types.ts'

const cert = (step: number, host: string, port = '443'): DestCert =>
  ({ step, host, port, issuer: 'Autorité A', not_after: '2027-02-18T10:00:00Z', sha256: 'AB12', seen_at: '2026-12-18T10:00:00Z' })
const report = { host: 'exemple.fr', port: '443', chain: [], accepted: [], findings: [] } as unknown as TlsReport
const seen = { report, checked_at: '2026-12-18T10:00:00Z', changes: [] }
const never = { report: null, checked_at: null, changes: [] }
/** « hôte:port », avec « → » s'il est atteint par une redirection, « i » s'il a son inspection et « c » son certificat. */
const list = (one: Parameters<typeof urlHosts>[0]) =>
  urlHosts(one).map(h => `${h.redirect ? '→' : ''}${h.host}:${h.port} ${h.report ? 'i' : ''}${h.certificate ? 'c' : ''}`)

test('destinations d\'une URL : son hôte et son inspection, puis ceux de ses redirections', () => {
  const [own, www, sso] = [cert(1, 'exemple.fr'), cert(2, 'www.exemple.fr'), cert(3, 'sso.exemple.fr', '8443')]
  assert.deepEqual(list({ ...seen, destinations: [own, www, sso] }), ['exemple.fr:443 ic', '→www.exemple.fr:443 c', '→sso.exemple.fr:8443 c'])
  // Inspectée, mais pas encore contrôlée ; contrôlée, mais pas encore inspectée.
  assert.deepEqual(list({ ...seen, destinations: [] }), ['exemple.fr:443 i'])
  assert.deepEqual(list({ ...never, destinations: [own, www] }), ['exemple.fr:443 c', '→www.exemple.fr:443 c'])
  // Une adresse en http : seulement les hôtes où elle mène, le sien compris s'il est rejoint en https.
  assert.deepEqual(list({ ...never, destinations: [cert(2, 'exemple.fr'), cert(3, 'www.exemple.fr')] }), ['→exemple.fr:443 c', '→www.exemple.fr:443 c'])
  assert.deepEqual(list({ ...never, destinations: [] }), [])
})

test('état d\'un certificat : la date d\'abord, puis le refus, puis le seuil', () => {
  const now = Date.parse('2027-02-01T00:00:00Z')
  const at = (days: number) => new Date(now + days * 86_400_000).toISOString()
  assert.equal(certState(at(60), 30, now), 'valid')
  assert.equal(certState(at(20), 30, now), 'expiring')
  assert.equal(certState(at(0.5), 30, now), 'expiring')
  assert.equal(certState(at(-0.5), 30, now), 'expired')
  assert.equal(certState(at(60), 30, now, true), 'refused')
  assert.equal(certState(at(20), 30, now, true), 'refused')
  assert.equal(certState(at(-1), 30, now, true), 'expired')
})
