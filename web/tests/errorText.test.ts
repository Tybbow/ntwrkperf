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
})

test('parcours arrêté : chaque cause écrite par la sonde a sa phrase', () => {
  const read = (s: string) => plain(errorText(s))
  const file = (p: string) => readFileSync(new URL(`../../internal/${p}`, import.meta.url), 'utf8')
  const go = file('probe/redirect.go'), found = (re: RegExp, from = go) => from.match(re)?.[1] ?? `introuvable : ${re}`
  const limit = found(/Sprintf\("(le serveur a demandé[^"]+)"/), address = found(/errRedirectAddress = &redirectError\{"([^"]+)"\}/)
  const inside = found(/ErrInternal = errors\.New\("([^"]+)"\)/, file('netguard/netguard.go'))
  const after = found(/return "(la redirection mène à une )" \+ cleanErr/, file('probe/probe.go'))
  assert.equal(read(limit.replace('%d', '9').replace('%s', 's')), 'le serveur a demandé une nouvelle redirection alors que la limite de 9 redirections avait été atteinte')
  assert.equal(read(limit.replace('%d', '1').replace('%s', '')), 'le serveur a demandé une nouvelle redirection alors que la limite de 1 redirection avait été atteinte')
  assert.equal(read(found(/errRedirectLoop\s+= &redirectError\{"([^"]+)"\}/)), 'une boucle de redirections a été détectée')
  assert.equal(read(address), 'adresse de redirection invalide')
  assert.equal(read(found(/Sprintf\("(%s : protocole [^"]+)"/).replace('%s', address).replace('%s', 'ftp')), 'adresse de redirection invalide : protocole ftp non pris en charge')
  assert.equal(read(after + inside), 'la redirection mène à une adresse interne ou réservée, refusée pour une URL de compte')
  assert.equal(read(inside), 'adresse interne ou réservée, refusée pour une URL de compte')
  assert.equal(read('timeout'), 'délai maximum dépassé')
  assert.equal(read('lecture du body: timeout'), 'échec de lecture du corps de la réponse : délai maximum dépassé')
  // Les mesures des versions précédentes gardent leur texte.
  assert.equal(read('trop de redirections'), 'trop de redirections')
  assert.equal(read(`Get "http://interne.test/": dial tcp 10.0.0.1:80: ${inside}`), 'adresse interne ou réservée, refusée pour une URL de compte')
  for (const lang of ['fr', 'en', 'de', 'es', 'pt']) {
    const { err } = JSON.parse(readFileSync(new URL(`../i18n/locales/${lang}.json`, import.meta.url), 'utf8'))
    assert.equal(err.redirectLimit.split(' | ').filter((s: string) => s.includes('{n}')).length, 2, lang)
    assert.ok(err.redirectScheme.includes('{scheme}') && err.timeoutOf.includes('{s}'), lang)
  }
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
