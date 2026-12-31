import { test } from 'node:test'
import assert from 'node:assert/strict'
import { connectorMoved, sameMailAccount, sameProxyAccount } from '../app/utils/savedPassword.ts'
import type { ChannelKind } from '../app/utils/types.ts'

// Les mêmes cas que TestSameAccount (internal/proxy et internal/mail) : le formulaire et l'API demandent la saisie au même moment.

test('proxy : le mot de passe enregistré vaut pour un protocole, un hôte, un port et un identifiant', () => {
  const saved = { url: 'http://proxy.example', user: 'ana' }
  for (const [url, user, same] of [
    ['http://proxy.example', 'ana', true],
    [' HTTP://Proxy.Example:80/ ', ' ana ', true],
    ['http://proxy.example:3128', 'ana', false],
    ['https://proxy.example:80', 'ana', false],
    ['http://autre.proxy.example', 'ana', false],
    ['http://proxy.example', 'Ana', false],
    ['http://proxy.example', '', false],
    ['', 'ana', false],
    ['proxy.example', 'ana', false],
  ] as const) assert.equal(sameProxyAccount({ url, user }, saved), same, `${url} (${user})`)
  assert.equal(sameProxyAccount({ user: 'ana' }, { user: 'ana' }), false, 'sans adresse, aucun compte')
})

test('mails : le mot de passe enregistré vaut pour un serveur, un port et un identifiant', () => {
  const saved = { host: 'smtp.example', port: 465, user: 'n@exemple.fr' }
  for (const [host, port, user, same] of [
    ['smtp.example', 465, 'n@exemple.fr', true],
    [' SMTP.example ', '', ' n@exemple.fr ', true], // champ du port vidé : 465, comme dans l'envoi
    ['smtp.example', 587, 'n@exemple.fr', false],
    ['smtp.autre.example', 465, 'n@exemple.fr', false],
    ['smtp.example', 465, 'N@exemple.fr', false],
    ['smtp.example', 465, '', false],
  ] as const) assert.equal(sameMailAccount({ host, port, user }, saved), same, `${host}:${port} (${user})`)
})

test('connecteurs : le secret est à saisir dès qu’un champ qui désigne la destination ou le compte est rempli', () => {
  const vide = { url: '', user: '', chat_id: '', project: '', table: '' }
  const champs = Object.keys(vide) as (keyof typeof vide)[]
  const attendus: Record<ChannelKind, string[]> = {
    webhook: ['url'], ntfy: ['url'], telegram: ['chat_id'], jira: ['url', 'user', 'project'], servicenow: ['url', 'user', 'table'],
    slack: [], discord: [], teams: [], // leur adresse est leur seul secret
  }
  for (const kind of Object.keys(attendus) as ChannelKind[]) {
    assert.equal(connectorMoved(kind, vide), false, `${kind} : rien de changé`)
    assert.equal(connectorMoved(kind, { ...vide, url: '  ' }), false, `${kind} : des espaces ne changent rien`)
    assert.deepEqual(champs.filter(f => connectorMoved(kind, { ...vide, [f]: 'x' })).sort(), attendus[kind].sort(), kind)
  }
})
