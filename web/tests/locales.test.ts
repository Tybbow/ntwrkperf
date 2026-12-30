// Les langues du site : choix selon le navigateur, retrait du préfixe, et fichiers de traduction.
import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { adminProblem } from '../server/utils/adminCore.ts'
import { DEFAULT_LOCALE, isLocale, LOCALE_CODES, pickLocale, stripLocale } from '../shared/locales.ts'

test('langues : cinq langues gérées, le français par défaut', () => {
  assert.deepEqual(LOCALE_CODES, ['fr', 'en', 'de', 'es', 'pt'])
  assert.equal(DEFAULT_LOCALE, 'fr')
  assert.ok(isLocale('pt') && !isLocale('it') && !isLocale(undefined) && !isLocale('EN'))
})

test('langues : pickLocale suit l\'ordre de préférence du navigateur', () => {
  assert.equal(pickLocale('de-DE,de;q=0.9,en;q=0.8'), 'de')
  assert.equal(pickLocale('ja,pt-BR;q=0.8,en;q=0.5'), 'pt')
  assert.equal(pickLocale('en;q=0.3, es;q=0.9'), 'es', 'le poids q l\'emporte sur l\'ordre')
  assert.equal(pickLocale('fr;q=0, en'), 'en', 'q=0 : langue refusée')
  assert.equal(pickLocale('ja,zh-CN;q=0.9'), undefined)
  assert.equal(pickLocale(''), undefined)
  assert.equal(pickLocale(undefined), undefined)
  assert.equal(pickLocale('*'), undefined)
})

test('langues : stripLocale retire le préfixe de langue, et lui seul', () => {
  assert.equal(stripLocale('/en/domaines'), '/domaines')
  assert.equal(stripLocale('/pt'), '/')
  assert.equal(stripLocale('/fr/'), '/')
  assert.equal(stripLocale('/domaines'), '/domaines')
  assert.equal(stripLocale('/english/page'), '/english/page', 'seul un segment entier est un préfixe')
  assert.equal(stripLocale('/'), '/')
})

test('langues : un code de langue ne peut pas servir d\'adresse d\'administration', () => {
  for (const code of LOCALE_CODES) assert.match(adminProblem(`${code}`, 'un-mot-de-passe-solide'), /ADMIN_PATH|caractères/, code)
})

test('traductions : les cinq fichiers ont exactement les mêmes clés, aucune vide', () => {
  const flat = (o: Record<string, unknown>, pre = ''): string[] =>
    Object.entries(o).flatMap(([k, v]) => (v && typeof v === 'object' ? flat(v as Record<string, unknown>, `${pre}${k}.`) : [`${pre}${k}`]))
  const dir = new URL('../i18n/locales/', import.meta.url)
  const files = readdirSync(dir).filter(f => f.endsWith('.json')).sort()
  assert.deepEqual(files, LOCALE_CODES.map(c => `${c}.json`).sort())
  const keys = new Map(files.map(f => [f, flat(JSON.parse(readFileSync(new URL(f, dir), 'utf8'))).sort()]))
  const ref = keys.get('fr.json')!
  assert.ok(ref.length > 0)
  for (const [f, k] of keys) assert.deepEqual(k, ref, `${f} n'a pas les mêmes clés que fr.json`)
  for (const f of files) {
    const text = readFileSync(new URL(f, dir), 'utf8')
    for (const m of text.matchAll(/"([^"]+)":\s*""/g)) assert.fail(`${f} : la clé ${m[1]} est vide`)
  }
})

// Chaque clé de traduction écrite en toutes lettres dans le code existe dans fr.json (une faute de frappe afficherait la
// clé telle quelle à l'écran). Les clés composées (`help.${key}.what`) ne se lisent pas ici : le rendu les couvre.
test('traductions : toutes les clés citées dans le code existent', () => {
  const fr = JSON.parse(readFileSync(new URL('../i18n/locales/fr.json', import.meta.url), 'utf8')) as Record<string, unknown>
  const has = (key: string) => {
    let node: unknown = fr
    for (const part of key.split('.')) {
      if (!node || typeof node !== 'object' || !(part in (node as object))) return false
      node = (node as Record<string, unknown>)[part]
    }
    return typeof node === 'string'
  }
  const namespaces = new Set(Object.keys(fr))
  const walk = (dir: URL): URL[] => readdirSync(dir, { withFileTypes: true }).flatMap(e =>
    e.isDirectory() ? (e.name === 'node_modules' ? [] : walk(new URL(`${e.name}/`, dir))) : /\.(vue|ts)$/.test(e.name) ? [new URL(e.name, dir)] : [])
  const missing: string[] = []
  for (const file of [...walk(new URL('../app/', import.meta.url)), ...walk(new URL('../server/', import.meta.url))]) {
    const code = readFileSync(file, 'utf8')
    for (const m of code.matchAll(/(['"`])([a-z]\w*(?:\.\w+)+)\1/g)) {
      const key = m[2]!
      if (namespaces.has(key.split('.')[0]!) && !has(key)) missing.push(`${file.pathname.split('/web/')[1]} : ${key}`)
    }
  }
  assert.deepEqual(missing, [])
})

// Plus aucun texte français écrit en dur dans l'interface publique : tout passe par les fichiers de langue. Les fichiers
// de la liste ci-dessous n'ont pas encore été traduits (documentation, rapport, pages juridiques) ou portent du français par nature (motifs
// des erreurs de mesure) ; elle ne doit que raccourcir.
const NOT_YET = [
  /apiScripts\.ts$/, /utils\/legal\.ts$/, /utils\/errorText\.ts$/, /utils\/maintenance\.ts$/, /pages\/(documentation\/ancienne-version|rapport|cgu|confidentialite|mentions-legales)\.vue$/, /components\/(Documentation|Rapport)(Fr|En)\.vue$/,
  /utils\/types\.ts$/, /utils\/highlight\.ts$/, /server\//,
]
test('traductions : aucun texte français en dur dans l\'interface publique', () => {
  const walk = (dir: URL): URL[] => readdirSync(dir, { withFileTypes: true }).flatMap(e =>
    e.isDirectory() ? walk(new URL(`${e.name}/`, dir)) : /\.(vue|ts)$/.test(e.name) ? [new URL(e.name, dir)] : [])
  const stripComments = (code: string) => code
    .replace(/<!--[\s\S]*?-->/g, '').replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:'"`])\/\/.*$/gm, '$1')
  const hits: string[] = []
  for (const file of walk(new URL('../app/', import.meta.url))) {
    if (NOT_YET.some(rx => rx.test(file.pathname))) continue
    const lines = stripComments(readFileSync(file, 'utf8')).split('\n')
    lines.forEach((l, i) => { if (/[éèêàùçôîÉÀ]/.test(l)) hits.push(`${file.pathname.split('/app/')[1]}:${i + 1} ${l.trim().slice(0, 90)}`) })
  }
  assert.deepEqual(hits, [])
})

// Une traduction garde les variables de la phrase française ({name}, {n}…) : sinon une valeur disparaîtrait de l'écran. Le
// nombre de formes de pluriel (« | »), lui, dépend de la langue (« lente | lentes », mais « slow ») : il n'est pas comparé.
test('traductions : mêmes variables dans les cinq langues', () => {
  const flat = (o: Record<string, unknown>, pre = ''): Array<[string, string]> =>
    Object.entries(o).flatMap(([k, v]) => (v && typeof v === 'object' ? flat(v as Record<string, unknown>, `${pre}${k}.`) : [[`${pre}${k}`, String(v)] as [string, string]]))
  const read = (c: string) => new Map(flat(JSON.parse(readFileSync(new URL(`../i18n/locales/${c}.json`, import.meta.url), 'utf8'))))
  const vars = (s: string) => [...new Set([...s.matchAll(/\{(\w+)\}/g)].map(m => m[1]))].sort().join(',')
  const fr = read('fr')
  const problems: string[] = []
  for (const code of LOCALE_CODES.filter(c => c !== 'fr')) {
    for (const [k, v] of read(code)) {
      const ref = fr.get(k) ?? ''
      if (vars(v) !== vars(ref)) problems.push(`${code} ${k} : {${vars(v)}} au lieu de {${vars(ref)}}`)
    }
  }
  assert.deepEqual(problems, [])
})
