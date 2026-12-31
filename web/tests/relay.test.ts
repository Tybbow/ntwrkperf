// Quels appels existent pour quel niveau d'accès : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { allowed, keyAllowed } from '../server/utils/relay.ts'

const MON = 'JQnOb8zykC'
const CHK = 'a1B2c3D4e5'

test('une page gardée se lit par tout visiteur, en mode public aussi', () => {
  const path = `monitors/${MON}/checks/${CHK}/trace`
  assert.equal(allowed('GET', path, 'public'), true)
  assert.equal(allowed('GET', path, 'admin'), true)
  assert.equal(allowed('GET', `monitors/${MON}/checks/12345/trace`, 'public'), false) // pas un identifiant
  assert.equal(allowed('GET', `monitors/${MON}/checks/${CHK}/trace/x`, 'public'), false)
  assert.equal(allowed('POST', path, 'admin'), false)
})

test('la durée de conservation des pages est un réglage d\'administration', () => {
  assert.equal(allowed('GET', 'settings/traces', 'public'), false)
  assert.equal(allowed('GET', 'settings/traces', 'admin'), true)
  assert.equal(allowed('PUT', 'settings/traces', 'public'), false)
  assert.equal(allowed('PUT', 'settings/traces', 'admin'), true)
})

test('les lectures publiques existantes restent ouvertes', () => {
  assert.equal(allowed('GET', `monitors/${MON}/checks`, 'public'), true)
  assert.equal(allowed('GET', `monitors/${MON}`, 'public'), true)
})

test('les connecteurs d\'alerte sont réservés à l\'administration', () => {
  const id = 'a1B2c3D4e5'
  for (const [method, path] of [['GET', 'channels'], ['POST', 'channels'], ['POST', 'channels/test'], ['PATCH', `channels/${id}`], ['DELETE', `channels/${id}`]]) {
    assert.equal(allowed(method!, path!, 'public'), false, `${method} ${path} en public`)
    assert.equal(allowed(method!, path!, 'admin'), true, `${method} ${path} en administration`)
  }
  assert.equal(allowed('PATCH', 'channels/12345', 'admin'), false) // pas un identifiant
  assert.equal(allowed('GET', `channels/${id}`, 'admin'), false)
})

test('les réglages d\'envoi des mails (mot de passe compris) sont réservés à l\'administration', () => {
  for (const [method, path] of [['GET', 'settings/mail'], ['PUT', 'settings/mail'], ['DELETE', 'settings/mail'], ['POST', 'settings/mail/test']]) {
    assert.equal(allowed(method!, path!, 'public'), false, `${method} ${path} en public`)
    assert.equal(allowed(method!, path!, 'admin'), true, `${method} ${path} en administration`)
  }
})

test('les alertes : réglages communs et modification groupée sont réservés à l\'administration', () => {
  for (const [method, path] of [['GET', 'settings/alerts'], ['PUT', 'settings/alerts'], ['DELETE', 'settings/alerts'], ['GET', 'settings/retention'], ['PUT', 'settings/retention'], ['DELETE', 'settings/retention'], ['POST', 'monitors/alerts']]) {
    assert.equal(allowed(method!, path!, 'public'), false, `${method} ${path} en public`)
    assert.equal(allowed(method!, path!, 'admin'), true, `${method} ${path} en administration`)
  }
})

test('groupes : lecture libre, écriture réservée à l\'administration', () => {
  const G = 'AbCdEfGhIj'
  assert.equal(allowed('GET', 'groups', 'public'), true)
  assert.equal(allowed('POST', 'groups', 'public'), false)
  assert.equal(allowed('POST', 'groups', 'admin'), true)
  assert.equal(allowed('PUT', `groups/${G}/domains`, 'public'), false)
  assert.equal(allowed('PUT', `groups/${G}/domains`, 'admin'), true)
  assert.equal(allowed('DELETE', `groups/${G}`, 'public'), false)
  assert.equal(allowed('DELETE', `groups/${G}`, 'admin'), true)
  assert.equal(allowed('DELETE', 'groups/12', 'admin'), false) // un nombre n\'est pas un identifiant
  assert.equal(allowed('PUT', 'groups/12/domains', 'admin'), false)
  assert.equal(allowed('PATCH', `groups/${G}`, 'public'), false)
  assert.equal(allowed('PATCH', `groups/${G}`, 'admin'), true) // renommer
  assert.equal(allowed('PATCH', 'groups/12', 'admin'), false)
  // alertes d'un groupe : l'écriture est réservée à l'administration, la lecture de l'état et des incidents est libre
  assert.equal(allowed('PUT', `groups/${G}/alerts`, 'public'), false)
  assert.equal(allowed('PUT', `groups/${G}/alerts`, 'admin'), true)
  assert.equal(allowed('PUT', 'groups/12/alerts', 'admin'), false)
  for (const p of ['groups/overview', 'groups/series', 'groups/incidents']) {
    assert.equal(allowed('GET', p, 'public'), true)
    assert.equal(allowed('POST', p, 'public'), false)
  }
})

test('dépendances entre groupes : lecture libre (limitée au périmètre par l\'API), écriture réservée à l\'administration', () => {
  const D = 'a1B2c3D4e5'
  assert.equal(allowed('GET', 'groups/dependencies', 'public'), true)
  assert.equal(allowed('GET', 'groups/dependencies', 'user'), true)
  for (const access of ['public', 'user', 'none'] as const) {
    assert.equal(allowed('POST', 'groups/dependencies', access), false, access)
    assert.equal(allowed('PATCH', `groups/dependencies/${D}`, access), false, access)
    assert.equal(allowed('DELETE', `groups/dependencies/${D}`, access), false, access)
  }
  assert.equal(allowed('POST', 'groups/dependencies', 'admin'), true)
  assert.equal(allowed('PATCH', `groups/dependencies/${D}`, 'admin'), true)
  assert.equal(allowed('DELETE', `groups/dependencies/${D}`, 'admin'), true)
  assert.equal(allowed('DELETE', 'groups/dependencies/12', 'admin'), false) // un nombre n\'est pas un identifiant
})

test('tableau de bord : la synthèse est réservée à l\'administration', () => {
  assert.equal(allowed('GET', 'admin/dashboard', 'public'), false)
  assert.equal(allowed('GET', 'admin/dashboard', 'user'), false)
  assert.equal(allowed('GET', 'admin/dashboard', 'none'), false)
  assert.equal(allowed('GET', 'admin/dashboard', 'admin'), true)
  assert.equal(allowed('POST', 'admin/dashboard', 'admin'), false)
})

test('proxy de sortie : réglages et essai réservés à l\'administration', () => {
  assert.equal(allowed('GET', 'settings/proxy', 'public'), false)
  assert.equal(allowed('GET', 'settings/proxy', 'admin'), true)
  assert.equal(allowed('PUT', 'settings/proxy', 'public'), false)
  assert.equal(allowed('PUT', 'settings/proxy', 'admin'), true)
  assert.equal(allowed('DELETE', 'settings/proxy', 'admin'), true)
  assert.equal(allowed('POST', 'settings/proxy/test', 'public'), false)
  assert.equal(allowed('POST', 'settings/proxy/test', 'admin'), true)
})

test('journaux : réglages, aperçu et archive réservés à l\'administration, la réception des lignes à personne', () => {
  for (const p of ['settings/logs', 'logs/preview', 'logs/download']) {
    assert.equal(allowed('GET', p, 'public'), false)
    assert.equal(allowed('GET', p, 'admin'), true)
  }
  assert.equal(allowed('PUT', 'settings/logs', 'public'), false)
  assert.equal(allowed('PUT', 'settings/logs', 'admin'), true)
  assert.equal(allowed('DELETE', 'settings/logs', 'admin'), true)
  // Le serveur web envoie ses lignes avec la clé d'API : aucune route du relais ne l'expose.
  assert.equal(allowed('POST', 'logs/ingest', 'admin'), false)
  assert.equal(allowed('POST', 'logs/ingest', 'public'), false)
})

test('alertes par groupe : destinataires et abonnés réservés à l\'administration', () => {
  assert.equal(allowed('GET', 'groups/alerts', 'public'), false)
  assert.equal(allowed('GET', 'groups/alerts', 'admin'), true)
})

test('abonnés : seule l\'administration les lit, les autorise et les retire', () => {
  for (const [method, path] of [['GET', 'subscribers'], ['PATCH', `subscribers/${MON}`], ['DELETE', `subscribers/${MON}`]] as const) {
    for (const access of ['none', 'public', 'user'] as const) assert.equal(allowed(method, path, access), false, `${access} ${method} ${path}`)
    assert.equal(allowed(method, path, 'admin'), true, `${method} ${path}`)
  }
  assert.equal(allowed('PATCH', 'subscribers/12', 'admin'), false) // un nombre n'est pas un identifiant
  assert.equal(allowed('POST', 'subscriptions', 'admin'), true) // l'administration abonne une adresse par son propre relais
})

test('les comptes et leurs groupes sont réservés à l\'administration', () => {
  const ID = 'AbCdEfGhIj'
  for (const [method, path] of [
    ['GET', 'users'], ['POST', 'users'], ['PATCH', `users/${ID}`], ['DELETE', `users/${ID}`], ['POST', `users/${ID}/invite`],
    ['GET', 'user-groups'], ['POST', 'user-groups'], ['PATCH', `user-groups/${ID}`], ['DELETE', `user-groups/${ID}`],
  ] as const) {
    assert.equal(allowed(method, path, 'admin'), true, `${method} ${path} : admin`)
    assert.equal(allowed(method, path, 'public'), false, `${method} ${path} : public`)
  }
  // La connexion n'est pas relayée : elle a ses propres routes (cookie, limite des essais).
  for (const path of ['auth/login', 'auth/me', 'auth/invite']) assert.equal(allowed('GET', path, 'public'), false)
  assert.equal(allowed('POST', 'auth/login', 'public'), false)
})

test('mode privé : un visiteur anonyme ne voit que le mode du site et les liens des mails', () => {
  assert.equal(allowed('GET', 'site', 'none'), true)
  assert.equal(allowed('GET', 'subscription', 'none'), true)
  assert.equal(allowed('POST', 'subscription/confirm', 'none'), true)
  for (const path of ['domains', 'overview', 'incidents', 'monitors', 'groups', `monitors/AbCdEfGhIj/stats`, `domains/AbCdEfGhIj/icon`]) {
    assert.equal(allowed('GET', path, 'none'), false, path)
  }
  assert.equal(allowed('POST', 'subscriptions', 'none'), false) // créer un abonnement demande d'être connecté ou d'avoir accès
  assert.equal(allowed('GET', 'users', 'none'), false)
})

test('espace d\'un compte : seul un compte connecté ajoute, modifie et invite', () => {
  const ID = 'AbCdEfGhIj'
  for (const [method, path] of [
    ['POST', 'monitors'], ['PATCH', `monitors/${ID}`], ['DELETE', `monitors/${ID}`], ['POST', `monitors/${ID}/poll`],
    ['PATCH', `domains/${ID}`], ['GET', 'spaces'], ['GET', `spaces/${ID}/members`], ['POST', `spaces/${ID}/members`],
    ['PATCH', `spaces/${ID}/members/${ID}`], ['DELETE', `spaces/${ID}/members/${ID}`],
  ] as const) {
    assert.equal(allowed(method, path, 'user'), true, `${method} ${path} : user`)
    assert.equal(allowed(method, path, 'public'), false, `${method} ${path} : public`)
    assert.equal(allowed(method, path, 'none'), false, `${method} ${path} : none`)
  }
  assert.equal(allowed('GET', 'domains', 'user'), true) // un compte lit aussi comme un visiteur
  // Un compte teste une URL (l'API lui impose les restrictions d'un espace) ; la recherche d'icône reste à l'administration.
  assert.equal(allowed('POST', 'probe', 'user'), true)
  assert.equal(allowed('POST', 'probe', 'public'), false)
  assert.equal(allowed('GET', `monitors/${ID}/settings`, 'user'), true)
  assert.equal(allowed('GET', `monitors/${ID}/settings`, 'public'), false)
  assert.equal(allowed('POST', 'favicon', 'user'), false)
  assert.equal(allowed('GET', 'users', 'user'), false)
})

test('inscription et mon compte', () => {
  const ID = 'AbCdEfGhIj'
  assert.equal(allowed('GET', 'settings/accounts', 'admin'), true)
  assert.equal(allowed('PUT', 'settings/accounts', 'admin'), true)
  assert.equal(allowed('GET', 'settings/accounts', 'public'), false)
  assert.equal(allowed('PUT', 'settings/accounts', 'user'), false) // les réglages restent à l'administration
  assert.equal(allowed('GET', 'auth/account', 'user'), true)
  assert.equal(allowed('POST', 'auth/password', 'user'), true)
  assert.equal(allowed('POST', 'auth/preferences', 'user'), true)
  assert.equal(allowed('POST', 'auth/preferences', 'public'), false)
  assert.equal(allowed('DELETE', 'auth/account', 'user'), true)
  for (const [m, p] of [['GET', 'auth/account'], ['POST', 'auth/password'], ['DELETE', 'auth/account']] as const) assert.equal(allowed(m, p, 'public'), false, p)
  // L'inscription et la connexion par un fournisseur ont leurs propres routes (cookie, limites), pas le relais.
  for (const p of ['auth/register', 'auth/oidc/start', 'auth/oidc/callback', `users/${ID}`]) assert.equal(allowed('POST', p, 'public'), false, p)
})

test('la santé de la plateforme et son réglage sont réservés à l\'administration', () => {
  for (const access of ['none', 'public', 'user'] as const) {
    assert.equal(allowed('GET', 'admin/platform', access), false)
    assert.equal(allowed('GET', 'admin/usage', access), false)
    assert.equal(allowed('GET', 'admin/hidden-urls', access), false)
    assert.equal(allowed('GET', 'settings/platform', access), false)
    assert.equal(allowed('PUT', 'settings/platform', access), false)
  }
  assert.equal(allowed('GET', 'admin/platform', 'admin'), true)
  assert.equal(allowed('GET', 'admin/usage', 'admin'), true)
  assert.equal(allowed('GET', 'admin/hidden-urls', 'admin'), true)
  assert.equal(allowed('POST', 'admin/usage', 'admin'), false)
  for (const access of ['none', 'public', 'user'] as const) assert.equal(allowed('PUT', 'admin/spaces/0123456789/suspension', access), false)
  assert.equal(allowed('PUT', 'admin/spaces/0123456789/suspension', 'admin'), true)
  assert.equal(allowed('GET', 'settings/platform', 'admin'), true)
  assert.equal(allowed('PUT', 'settings/platform', 'admin'), true)
  assert.equal(allowed('DELETE', 'settings/platform', 'admin'), false)
  assert.equal(allowed('POST', 'admin/platform', 'admin'), false)
})

test('les indicateurs d\'une période se lisent par tout visiteur, en une adresse pour tous les domaines', () => {
  for (const path of ['domains/stats', `domains/${MON}/stats`]) {
    assert.equal(allowed('GET', path, 'public'), true, path)
    assert.equal(allowed('POST', path, 'admin'), false, path)
  }
  assert.equal(allowed('GET', 'domains/stats/x', 'public'), false)
})

test('maintenance planifiée : administration et comptes (l’API vérifie qu’ils gèrent l’URL), jamais un visiteur', () => {
  const mon = 'AbCdEfGhIj', series = 'KlMnOpQrSt', base = `monitors/${mon}/maintenance`
  const calls: [string, string][] = [
    ['GET', base], ['GET', 'maintenance/next'], ['POST', base], ['POST', `${base}/preview`],
    ['PATCH', `${base}/${series}`], ['DELETE', `${base}/${series}`], ['PATCH', `${base}/${series}/occurrences/1800000000`],
    ['POST', `${base}/${series}/suspend`], ['POST', `${base}/${series}/resume`], ['POST', `${base}/${series}/stop`],
  ]
  for (const [method, path] of calls) {
    assert.equal(allowed(method, path, 'admin'), true, `${method} ${path}`)
    assert.equal(allowed(method, path, 'user'), path !== 'maintenance/next', `user ${method} ${path}`)
    for (const access of ['public', 'none'] as const) assert.equal(allowed(method, path, access), false, `${access} ${method} ${path}`)
  }
  assert.equal(allowed('POST', `${base}/${series}/delete`, 'user'), false)
  assert.equal(allowed('POST', `${base}/${series}/delete`, 'admin'), false)
  assert.equal(allowed('PATCH', `${base}/${series}/occurrences/x`, 'admin'), false)
})

test('clés d’API : gérées par un compte connecté seulement, et une clé personnelle ne fait que lire', () => {
  const id = 'a1B2c3D4e5'
  for (const [method, path] of [['GET', 'auth/keys'], ['POST', 'auth/keys'], ['DELETE', `auth/keys/${id}`]] as const) {
    assert.equal(allowed(method, path, 'user'), true, `${method} ${path} connecté`)
    for (const access of ['public', 'none', 'admin'] as const) assert.equal(allowed(method, path, access), false, `${method} ${path} ${access}`)
  }
  for (const path of ['domains', `domains/${id}`, `monitors/${id}`, `monitors/${id}/stats`, `monitors/${id}/export`]) {
    assert.equal(keyAllowed('GET', path), true, path)
    assert.equal(keyAllowed('POST', path), false, `POST ${path}`)
    assert.equal(keyAllowed('DELETE', path), false, `DELETE ${path}`)
  }
  for (const path of ['auth/keys', 'auth/account', 'spaces', 'users', 'settings/mail', 'subscribers', 'subscription', `monitors/${id}/settings`, `monitors/${id}/maintenance`]) {
    assert.equal(keyAllowed('GET', path), false, path)
  }
})
