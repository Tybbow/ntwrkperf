// Le relais de l'administration (/<adresse>/_api) : rien sans sa session, et la liste des URL sans ce qui ne sert qu'au formulaire.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { hideSecrets } from '../server/utils/relay.ts'

// Les fonctions que Nitro importe toutes seules : ici, la session s'ouvre et se ferme à la main, et l'API répond toujours la même URL.
let session = false
const calls: string[] = []
const secret = () => ({ id: 'JQnOb8zykC', name: 'Paiement', space_id: 'a1B2c3D4e5', headers: { 'X-Cle': 'S3cret' }, body: 'S3cret', target_ip: '192.0.2.1', credential_id: 'b1B2c3D4e5' })
Object.assign(globalThis, {
  hideSecrets,
  defineEventHandler: (f: unknown) => f,
  adminConfig: async () => ({ path: 'adresse-secrete' }),
  hasSession: async () => session,
  sameOrigin: () => true,
  setResponseHeaders: () => {},
  getRouterParam: (e: any, name: string) => e[name],
  createError: (o: object) => Object.assign(new Error('refus'), o),
  relay: async (_: unknown, path: string, access: string) => { calls.push(`${access} ${path}`); return path === 'monitors' ? [secret()] : secret() },
})
const handler = (await import('../server/routes/[espace]/_api/[...path].ts')).default as unknown as (e: object) => Promise<any>
const get = (path: string, espace = 'adresse-secrete') => handler({ method: 'GET', espace, path })
const READS = ['monitors', 'domains', 'groups', 'groups/dependencies', 'site', 'domains/a1B2c3D4e5/icon']

test('connaître l’adresse ne suffit pas : sans session d’administration, aucune lecture', async () => {
  session = false
  for (const path of READS) await assert.rejects(get(path), { statusCode: 401 }, path)
  for (const path of READS) await assert.rejects(get(path, 'autre-adresse'), { statusCode: 404 }, path)
  assert.deepEqual(calls, [])
})

test('avec la session, les six lectures passent au niveau administration', async () => {
  session = true
  for (const path of READS) await get(path)
  assert.deepEqual(calls, READS.map(p => `admin ${p}`))
})

test('la liste des URL arrive sans secret, la fiche d’une URL garde ce que son formulaire modifie', async () => {
  session = true
  const [row] = await get('monitors')
  assert.deepEqual(row, { id: 'JQnOb8zykC', name: 'Paiement', space_id: 'a1B2c3D4e5' })
  assert.equal((await get('monitors/JQnOb8zykC')).body, 'S3cret')
})
