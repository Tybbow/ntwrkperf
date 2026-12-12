import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// errorText lit sa langue dans le contexte Nuxt : on vérifie ici les motifs et les clés, sans le démarrer.
const src = readFileSync(new URL('../app/utils/errorText.ts', import.meta.url), 'utf8')
const fr = JSON.parse(readFileSync(new URL('../i18n/locales/fr.json', import.meta.url), 'utf8'))

test('causes de lenteur : chaque motif a ses traductions dans les cinq langues', () => {
  for (const key of ['err.slowUsual', 'err.slowOver', 'err.slowOverTotal']) {
    assert.ok(src.includes(`'${key}'`), `${key} est utilisée`)
    for (const lang of ['fr', 'en', 'de', 'es', 'pt']) {
      const tree = JSON.parse(readFileSync(new URL(`../i18n/locales/${lang}.json`, import.meta.url), 'utf8'))
      assert.ok(tree.err?.[key.slice(4)], `${key} manque en ${lang}`)
    }
  }
  assert.match(fr.err.slowUsual, /\{now\}.*\{usual\}/)
})

test('causes de lenteur : les motifs reconnaissent le texte du checker', () => {
  const usual = /^Plus lent que d'habitude : (.+) au lieu de (.+) en général$/
  assert.ok(usual.test("Plus lent que d'habitude : 1,2 s au lieu de 300 ms en général"))
  const over = /^Au-delà du seuil : ([^()]+?) \(le total est aussi plus lent que d'habitude : (.+) au lieu de (.+)\)$/
  const m = "Au-delà du seuil : Connexion, TTFB (le total est aussi plus lent que d'habitude : 2,0 s au lieu de 400 ms)".match(over)
  assert.deepEqual(m?.slice(1), ['Connexion, TTFB', '2,0 s', '400 ms'])
})
