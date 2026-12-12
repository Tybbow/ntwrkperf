// Tests du cœur de sécurité de l'espace d'administration : `npm test` (node --test, aucune dépendance).
import assert from 'node:assert/strict'
import { readdirSync } from 'node:fs'
import { test } from 'node:test'
import {
  adminProblem, clientAddress, deriveSecret, FailureLimiter, isPrivateAddress, MIN_PASSWORD, safeEqual, Sessions, SESSION_SECONDS,
} from '../server/utils/adminCore.ts'

const PASSWORD = 'un-mot-de-passe-solide'

test('configuration : accepte un chemin et un mot de passe corrects', () => {
  assert.equal(adminProblem('gestion-x7k2', PASSWORD), '')
  assert.equal(adminProblem('console_2026', PASSWORD), '')
})

test('configuration : refuse un chemin vide, trop court, mal formé ou réservé', () => {
  assert.match(adminProblem('', PASSWORD), /vide/)
  assert.match(adminProblem('abc', PASSWORD), /6 à 40/)
  assert.match(adminProblem('Gestion-X7K2', PASSWORD), /6 à 40/) // majuscules refusées
  assert.match(adminProblem('a/b/c/d/e/f', PASSWORD), /6 à 40/)
  assert.match(adminProblem('_nuxt-admin', PASSWORD), /6 à 40/) // ne commence pas par un tiret bas
  assert.match(adminProblem('documentation', PASSWORD), /déjà pris/)
  assert.match(adminProblem('rapport', PASSWORD), /déjà pris/) // la page Rapport
  assert.match(adminProblem('api', PASSWORD), /6 à 40|déjà pris/)
})

test('configuration : chaque page du site est une adresse réservée', () => {
  const pages = readdirSync(new URL('../app/pages', import.meta.url))
    .map(f => f.replace(/\.vue$/, ''))
    .filter(f => f !== 'index' && !f.startsWith('['))
  for (const page of pages) assert.notEqual(adminProblem(page, PASSWORD), '', page)
})

test('configuration : refuse un mot de passe trop court', () => {
  assert.match(adminProblem('gestion-x7k2', 'x'.repeat(MIN_PASSWORD - 1)), /au moins/)
  assert.equal(adminProblem('gestion-x7k2', 'x'.repeat(MIN_PASSWORD)), '')
})

test('safeEqual : égalité exacte, quelles que soient les longueurs', async () => {
  assert.ok(await safeEqual(PASSWORD, PASSWORD))
  assert.ok(!await safeEqual(PASSWORD, PASSWORD + 'x'))
  assert.ok(!await safeEqual(PASSWORD, ''))
  assert.ok(!await safeEqual('', PASSWORD))
  assert.ok(await safeEqual('', ''))
})

test('session : un jeton émis est valide, puis expire', async () => {
  const secret = await deriveSecret(PASSWORD, 'cle-api'), s = new Sessions(), t0 = 1_800_000_000_000
  const token = await s.issue(secret, t0)
  assert.ok(await s.verify(secret, token, t0 + 1000))
  assert.ok(await s.verify(secret, token, t0 + (SESSION_SECONDS - 5) * 1000))
  assert.equal(await s.verify(secret, token, t0 + (SESSION_SECONDS + 1) * 1000), null)
})

test('session : refuse un jeton modifié, tronqué, vide ou signé avec un autre secret', async () => {
  const secret = await deriveSecret(PASSWORD, 'cle-api'), s = new Sessions(), t0 = Date.now()
  const token = await s.issue(secret, t0)
  const [v, exp, id, mac] = token.split('.')
  assert.equal(await s.verify(secret, `${v}.${Number(exp) + 3600}.${id}.${mac}`, t0), null) // expiration repoussée
  assert.equal(await s.verify(secret, `${v}.${exp}.autre-id.${mac}`, t0), null)
  assert.equal(await s.verify(secret, `${v}.${exp}.${id}.${mac}x`, t0), null)
  assert.equal(await s.verify(secret, `${v}.${exp}.${id}`, t0), null)
  assert.equal(await s.verify(secret, '', t0), null)
  assert.equal(await s.verify(secret, undefined, t0), null)
  assert.equal(await s.verify(await deriveSecret('un-autre-mot-de-passe', 'cle-api'), token, t0), null)
  assert.equal(await s.verify(await deriveSecret(PASSWORD, 'autre-cle'), token, t0), null) // changer la clé d'API ferme les sessions
})

test('session : la déconnexion révoque le jeton tout de suite', async () => {
  const secret = await deriveSecret(PASSWORD, 'cle-api'), s = new Sessions(), t0 = Date.now()
  const a = await s.issue(secret, t0), b = await s.issue(secret, t0)
  await s.revoke(secret, a, t0)
  assert.equal(await s.verify(secret, a, t0), null)
  assert.ok(await s.verify(secret, b, t0), 'les autres sessions restent ouvertes')
  await s.revoke(secret, 'n-importe-quoi', t0) // sans effet ni erreur
})

test('session : deux jetons émis à la suite sont différents', async () => {
  const secret = await deriveSecret(PASSWORD, 'cle-api'), s = new Sessions()
  assert.notEqual(await s.issue(secret), await s.issue(secret))
})

test('limiteur : bloque après le maximum d’échecs, puis libère quand le plus ancien expire', () => {
  const l = new FailureLimiter(3, 60_000), t0 = 1_000_000
  assert.equal(l.wait('ip', t0), 0)
  l.fail('ip', t0); l.fail('ip', t0 + 1000); assert.equal(l.wait('ip', t0 + 2000), 0)
  l.fail('ip', t0 + 2000)
  assert.equal(l.wait('ip', t0 + 3000), 57) // le plus ancien échec date de 3 s : 57 s à attendre
  assert.equal(l.wait('autre', t0 + 3000), 0, 'une autre adresse n’est pas touchée')
  assert.equal(l.wait('ip', t0 + 60_001), 0)
})

test('limiteur : une réussite remet la clé à zéro', () => {
  const l = new FailureLimiter(2, 60_000)
  l.fail('ip', 1); l.fail('ip', 2)
  assert.ok(l.wait('ip', 3) > 0)
  l.reset('ip')
  assert.equal(l.wait('ip', 3), 0)
})

test('limiteur : la mémoire reste bornée', () => {
  const l = new FailureLimiter(5, 60_000, 100)
  for (let i = 0; i < 1000; i++) l.fail(`ip-${i}`, 1000 + i)
  // @ts-expect-error accès au détail interne, pour vérifier la borne
  assert.ok(l.hits.size <= 100)
})

test('adresse du visiteur : X-Forwarded-For ignoré sans serveur devant', () => {
  // Visiteur d'Internet connecté directement : il ne choisit pas son adresse en ajoutant l'en-tête.
  assert.equal(clientAddress('203.0.113.7', '198.51.100.1'), '203.0.113.7')
  assert.equal(clientAddress('::ffff:203.0.113.7', '198.51.100.1'), '::ffff:203.0.113.7')
  assert.equal(clientAddress('2001:db8::7', '198.51.100.1'), '2001:db8::7')
  assert.equal(clientAddress('203.0.113.7', undefined), '203.0.113.7')
})

test('adresse du visiteur : derrière nginx ou Docker, la dernière valeur de X-Forwarded-For', () => {
  // nginx ($proxy_add_x_forwarded_for) garde ce que le visiteur a envoyé et ajoute la vraie adresse à la fin.
  assert.equal(clientAddress('127.0.0.1', '1.2.3.4, 203.0.113.7'), '203.0.113.7')
  assert.equal(clientAddress('::ffff:172.18.0.1', '203.0.113.7'), '203.0.113.7')
  assert.equal(clientAddress('::1', ' 203.0.113.7 '), '203.0.113.7')
  assert.equal(clientAddress('10.0.0.2', ''), '10.0.0.2')
  assert.equal(clientAddress('192.168.1.10', ' , '), '192.168.1.10')
})

test('adresses privées', () => {
  for (const ip of ['127.0.0.1', '10.1.2.3', '172.16.0.1', '172.31.255.255', '192.168.0.1', '::1', 'fd00::1', 'fe80::1', '::ffff:127.0.0.1'])
    assert.equal(isPrivateAddress(ip), true, ip)
  for (const ip of ['8.8.8.8', '172.32.0.1', '172.15.0.1', '192.169.0.1', '2001:db8::1', '::ffff:8.8.8.8', 'inconnue', ''])
    assert.equal(isPrivateAddress(ip), false, ip)
})
