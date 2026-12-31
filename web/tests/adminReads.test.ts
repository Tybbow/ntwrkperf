// L'administration lit par son propre relais (/<adresse>/_api), qui exige sa session. Le relais public répond selon le visiteur ou le
// compte connecté dans le même navigateur : la page serait vide, ou incomplète sans le dire.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const app = process.env.APP ?? new URL('../app/', import.meta.url).pathname
const files = [
  ...readdirSync(join(app, 'pages/[espace]'), { recursive: true }).map(f => join('pages/[espace]', String(f))),
  ...readdirSync(join(app, 'components')).filter(f => /^Admin.*\.vue$/.test(f)).map(f => join('components', f)),
].filter(f => f.endsWith('.vue'))

test('aucune page d’administration ne lit par le relais public', () => {
  assert.ok(files.length > 25, `${files.length} fichiers lus`)
  const found = files.filter((f) => {
    const code = readFileSync(join(app, f), 'utf8').replace(/^\s*\/\/.*$/gm, '')
    return /\buseApi\b/.test(code) || /\$fetch[^(\n]*\(\s*['"`]\/api\//.test(code) || /['"`]\/api\/(?!auth\/oidc)/.test(code)
  })
  assert.deepEqual(found, [])
})
