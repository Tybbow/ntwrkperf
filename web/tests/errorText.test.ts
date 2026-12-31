import { plain } from './helpers.ts'
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const { errorText } = await import('../app/utils/errorText.ts')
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

test('redirection refusée : le motif reconnaît le texte écrit par la sonde', () => {
  const go = readFileSync(new URL('../../internal/probe/redirect.go', import.meta.url), 'utf8')
  const text = go.match(/"(redirection %d vers %s non suivie[^"]+)"/)?.[1]?.replace('%d', '308').replace('%s', 'https://autre.example')
  const line = src.split('\n').find(l => l.includes("'err.redirectBody'"))
  const re = new RegExp(line?.match(/\[\/(.+?)\/,/)?.[1] ?? 'motif introuvable')
  assert.deepEqual(text?.match(re)?.slice(1), ['308', 'https://autre.example'])
  assert.ok(go.includes('"trop de redirections"') && src.includes('/^trop de redirections$/'))
})

test('valeur masquée : le mot du serveur est celui que l’interface traduit', () => {
  const go = readFileSync(new URL('../../internal/redact/redact.go', import.meta.url), 'utf8')
  const mask = go.match(/const Mask = "([^"]+)"/)?.[1]
  assert.ok(mask && src.includes(`replaceAll('${mask}'`))
  for (const lang of ['fr', 'en', 'de', 'es', 'pt']) {
    const tree = JSON.parse(readFileSync(new URL(`../i18n/locales/${lang}.json`, import.meta.url), 'utf8'))
    assert.ok(tree.err.masked && tree.err.redirectBody.includes('{code}') && tree.err.redirectBody.includes('{dest}'), lang)
  }
})

test('causes de lenteur : les motifs reconnaissent le texte du checker', () => {
  const read = (s: string) => plain(errorText(s))
  assert.equal(read("Plus lent que d'habitude : 1,2 s au lieu de 300 ms en général"), 'Temps de réponse inhabituel : 1,2 s au lieu de 300 ms')
  assert.equal(read("Au-delà du seuil : TCP, TTFB (le total est aussi plus lent que d'habitude : 2,0 s au lieu de 400 ms)"),
    'Au-delà du seuil : TCP, TTFB (le total est aussi plus lent que d’habitude : 2,0 s au lieu de 400 ms)')
})

test('causes de lenteur : les noms de phase écrits par le checker, et ceux des versions précédentes', () => {
  // Les noms que le checker écrit aujourd'hui, lus dans son code : chacun doit se traduire.
  const go = readFileSync(new URL('../../internal/model/phases.go', import.meta.url), 'utf8')
  const titles = [...(go.match(/func \(p Phase\) Title\(\)[^}]+\}/)?.[0] ?? '').matchAll(/: "([^"]+)"/g)].map(m => m[1]!)
  assert.deepEqual(titles, ['DNS', 'TCP', 'Proxy', 'TLS', 'TTFB', 'Téléchargement'])
  const names = src.match(/const PHASE_NAMES[^{]+\{([^}]+)\}/)?.[1] ?? ''
  for (const t of [...titles.filter(t => t !== 'Proxy'), 'TCP et proxy']) assert.ok(new RegExp(`(^|[\\s,'])${t}'?:`).test(names), `${t} est traduit`)
  const phases = (s: string) => plain(errorText(`Au-delà du seuil : ${s}`)).replace('Au-delà du seuil : ', '')
  assert.equal(phases('TCP et proxy, Téléchargement'), 'TCP et proxy, Téléchargement')
  assert.equal(phases('Connexion, Download'), 'Connexion, Téléchargement', 'incidents enregistrés avant le nom « TCP »')
  assert.equal(phases('Total'), 'Total', 'un nom inconnu reste tel quel')
})
