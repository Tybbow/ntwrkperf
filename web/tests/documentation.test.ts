// La documentation (web/documentation) : `npm test`. Le contenu se construit sans erreur, la référence suit les routes du serveur
// et le filtre du site, les demandes courantes trouvent leur page, et les anciens liens mènent toujours quelque part.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { test } from 'node:test'
import { compileDocs } from '../modules/documentation/compile.ts'
import { allowed, keyAllowed } from '../server/utils/relay.ts'
import { prepareSearch, search } from '../shared/docs/search.ts'

const at = (p: string) => fileURLToPath(new URL(p, import.meta.url)), read = (p: string) => readFileSync(at(p), 'utf8')
const docs = compileDocs(at('../documentation'), at('../public'))
const sections = (file: string) => [...read(file).matchAll(/<section id="([^"]+)"/g)].map(m => m[1]!)

// Texte absent, lien mort, ancre inconnue, titre de lien différent de celui de la page, image absente, règle de rédaction :
// la construction du site s'arrête aussi sur ces erreurs.
test('le contenu se construit sans erreur', () => assert.deepEqual(docs.errors, []))

test('chaque page a son propre titre et sa propre description', () => {
  const pages = Object.values(docs.pages.fr!)
  for (const list of [pages.map(p => p.tab ?? p.title), pages.map(p => p.description)]) assert.deepEqual(list.filter((x, i) => list.indexOf(x) !== i), [])
})

test('référence de l’API : chaque route du serveur a une page ou une raison de ne pas en avoir', () => {
  const served = [...read('../../internal/httpapi/server.go').matchAll(/"((?:GET|POST|PUT|PATCH|DELETE) \/[^"]*)"/g)].map(m => m[1]!)
  assert.ok(served.length > 100, `${served.length} routes relevées`)
  assert.deepEqual(Object.keys(docs.routes).sort(), [...new Set(served)].sort())
})

test('référence de l’API : les droits affichés sont ceux du filtre du site', () => {
  for (const [call, r] of Object.entries(docs.routes)) {
    const [method, path] = call.split(' ') as [string, string]
    const p = path.replace(/^\/api\//, '').replace('{start}', '1767052800').replace(/\{\w+\}/g, 'a1B2c3D4e5')
    assert.deepEqual(
      { visiteur: allowed(method, p, 'public'), compte: allowed(method, p, 'user'), personnelle: keyAllowed(method, p), installation: allowed(method, p, 'admin') },
      { visiteur: !['non', 'port', 'pages'].includes(r.visiteur), compte: !['non', 'inutile', 'pages'].includes(r.compte), personnelle: ['lecture', 'oui'].includes(r.personnelle), installation: ['oui', 'jeton'].includes(r.installation) },
      call,
    )
  }
})

test('les fichiers à télécharger sont affichés sans un caractère de différence', () => {
  assert.ok(docs.files.length >= 3, docs.files.join(', '))
  for (const f of docs.files) {
    const text = docs.pages.fr![f.split('/')[0]!]!.html!.replace(/<[^>]+>/g, '').replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&#39;/g, '\'').replace(/&amp;/g, '&')
    assert.ok(text.includes(read(`../documentation/articles/${f}`).replace(/^\ufeff/, '').trimEnd()), f)
  }
})

// Le fichier docker-compose.yml fait foi : un défaut changé là-bas doit l'être aussi dans la page.
test('variables d’environnement : les valeurs par défaut sont celles de docker-compose.yml', () => {
  const page = read('../documentation/articles/variables-env/fr.md'), compose = read('../../docker-compose.yml')
  const defaults = new Map([...compose.matchAll(/\$\{(\w+):-([^}]+)\}/g)].map(m => [m[1]!, m[2]!]))
  assert.ok(defaults.size >= 8, [...defaults.keys()].join(', '))
  for (const [name, value] of defaults) assert.ok(page.includes(`| \`${name}\` | \`${value}\` |`), `${name} : ${value}`)
  for (const [, name] of compose.matchAll(/\$\{(\w+):\?/g)) assert.match(page, new RegExp(`^\\| \`${name}\` \\|`, 'm'), name)
})

const engine = prepareSearch(docs.search.fr!)
const found = (q: string) => { const a = search(engine, q); return { pages: a.results.slice(0, 3).map(r => r.entry.id), choices: a.intent?.choices.map(c => c.path) ?? [] } }

// La bonne page dans les trois premières réponses, avec les mots de quelqu'un qui ne connaît pas ceux de ntwrkperf.
test('recherche : chaque demande de la liste trouve sa page', () => {
  const list = read('./fixtures/recherches.txt').split('\n').filter(l => l && !l.startsWith('#')).map(l => l.split(' | '))
  const missed = list.flatMap(([query, wanted]) => { const { pages } = found(query!); return wanted!.split(' ').some(w => pages.includes(w)) ? [] : [`${query} : ${pages.join(', ')}`] })
  assert.deepEqual(missed, [])
})

// Une opération qui change de page garde trois accès : le menu, la recherche et une adresse directe.
test('référence de l’API : chaque opération a son ancre, sa ligne de menu et sa réponse dans la recherche', () => {
  const menu = new Map(docs.menu.fr!.flatMap(s => s.items.flatMap(x => ('group' in x ? x.pages : [x]))).map(p => [p.id, p]))
  for (const [id, n] of docs.nodes) for (const o of n.ops) {
    const call = `${o.methode} ${o.chemin}`, first = search(engine, call).results[0]
    assert.ok(docs.pages.fr![id]!.html!.includes(` id="${o.ancre}"`), `${id} : ${o.ancre}`)
    assert.ok(menu.get(id)?.ops?.some(x => x.id === o.ancre), `${call} absent du menu`)
    assert.deepEqual([first?.entry.id, first?.a], [id, o.ancre], call)
  }
})

test('recherche : une demande ambiguë propose un choix', () => {
  const { choices } = found('importer des données')
  for (const id of ['url-import-csv', 'api-masse']) assert.ok(choices.some(c => c.startsWith(docs.pages.fr![id]!.path)), `${id} : ${choices.join(', ')}`)
  assert.ok(choices.includes('/fr/rapport#powerbi'), choices.join(', '))
})

test('anciens liens : chaque section de l’ancienne page, et du rapport, garde une destination', () => {
  assert.deepEqual(Object.keys(docs.tree.anciens_liens), sections('../app/components/DocumentationFr.vue'))
  assert.deepEqual(docs.nodes.get('rapport')!.ancres, sections('../app/components/RapportFr.vue'))
  // Les langues pas encore reprises : la section de la page anglaise où mène l'adresse d'un article.
  const english = sections('../app/components/DocumentationEn.vue')
  for (const a of docs.addresses) assert.ok(!a.anchor || english.includes(a.anchor), `${a.id} : ${a.anchor}`)
})
