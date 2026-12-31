// Les deux scripts d'import d'URL (documentation, « Importer des URL depuis un fichier CSV »), lancés pour de vrai contre une
// API simulée qui répond comme le site : mêmes messages, mêmes créations, rien d'écrit en simulation, reprise sans doublon.
// Un interpréteur absent (python3, pwsh) fait sauter ses essais.
import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type Server, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, beforeEach, test } from 'node:test'

const read = (name: string) => readFileSync(new URL(`../documentation/articles/url-import-csv/${name}`, import.meta.url), 'utf8')
const has = (cmd: string) => spawnSync(cmd, ['--version']).status === 0
const LANGS = (['python', 'powershell'] as const).filter(l => has(l === 'python' ? 'python3' : 'pwsh'))
type Lang = typeof LANGS[number]
const some = { skip: !LANGS.length && 'python3 ou pwsh est nécessaire' }

// ------------------------------------------------------------------------------------------------ API simulée
const KEY = 'cle-secrete-de-l-installation'
let list: Array<Record<string, string>> = []
let posts: Array<Record<string, unknown>> = []
let gets = 0
/** Adresse → ce que fait le serveur à la place d'une création normale. */
let special = new Map<string, 'conflict' | 'invalid' | 'denied' | 'personal' | 'lostAfter' | 'lostBefore' | 'gone' | '503after' | 'late'>()
let listDown = false
let server: Server, base = '', dir = ''

const json = (res: ServerResponse, code: number, body: unknown) => { res.writeHead(code, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)) }
const error = (res: ServerResponse, statusCode: number, statusMessage: string) => json(res, statusCode, { error: true, statusCode, statusMessage, message: statusMessage })
const row = (url: string, more = {}) => ({ id: 'AbCdEf0123', url, name: url, method: 'GET', body: '', target_ip: '', ip_version: '', ...more })

before(async () => {
  dir = mkdtempSync(join(tmpdir(), 'import-'))
  // Délais raccourcis : l'attente d'une réponse et la pause avant de relire la liste.
  writeFileSync(join(dir, 'importer.py'), read('importer_urls.py').replace('DELAI = 75', 'DELAI = 1').replace('time.sleep(2)', 'time.sleep(0.1)'))
  writeFileSync(join(dir, 'importer.ps1'), '\uFEFF' + read('importer_urls.ps1').replace('$delai = 75', '$delai = 1').replace('-Seconds 2', '-Milliseconds 100'))
  server = createServer((req, res) => {
    if (req.url === '/ailleurs/api/monitors') { res.writeHead(301, { location: `${base}/api/monitors` }); return res.end() }
    if (req.url !== '/api/monitors') return error(res, 404, 'Introuvable')
    if (req.headers['x-api-key'] !== KEY) return error(res, 401, 'Clé d\'API invalide.')
    if (req.method === 'GET') { gets++; return listDown ? error(res, 503, 'Service momentanément indisponible') : json(res, 200, list) }
    let raw = ''
    req.on('data', c => { raw += c }).on('end', () => {
      const body = JSON.parse(raw) as Record<string, string>
      posts.push(body)
      const url = body.url!, what = special.get(url)
      if (what === 'conflict') return error(res, 409, `Cette URL est déjà surveillée : « ${url} » (n° AbCdEf0123)`)
      if (what === 'invalid') return error(res, 400, 'url invalide (http:// ou https:// et un hôte requis)')
      if (what === 'denied') return error(res, 401, 'Clé d\'API invalide.')
      if (what === 'personal') return error(res, 403, 'Une clé personnelle permet seulement de lire les domaines, les URL et leurs mesures.')
      if (what === 'lostBefore') return void req.socket.destroy()
      list.push(row(url))
      if (what === 'gone') { listDown = true; return void req.socket.destroy() }
      if (what === 'lostAfter') return void req.socket.destroy()
      if (what === '503after') return error(res, 503, 'Service momentanément indisponible')
      if (what === 'late') return void setTimeout(() => json(res, 200, row(url)), 1500)
      json(res, 200, row(url))
    })
  })
  await new Promise<void>(ok => server.listen(0, '127.0.0.1', ok))
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`
})
after(() => { server.closeAllConnections(); server.close(); rmSync(dir, { recursive: true, force: true }) })
beforeEach(() => { list = []; posts = []; gets = 0; special = new Map(); listDown = false })

function run(lang: Lang, csv: string | Buffer, mode?: 'verifier' | 'creer', env: Record<string, string> = {}, onLine?: (text: string, kill: () => void) => void) {
  const file = join(dir, `${lang}.csv`)
  writeFileSync(file, csv)
  const option = mode && (lang === 'python' ? `--${mode}` : mode === 'creer' ? '-Creer' : '-Verifier')
  const args = lang === 'python' ? [join(dir, 'importer.py'), file] : ['-NoProfile', '-File', join(dir, 'importer.ps1'), file]
  const child = spawn(lang === 'python' ? 'python3' : 'pwsh', option ? [...args, option] : args,
    { env: { ...process.env, NTWRKPERF_URL: base, API_KEY: KEY, PYTHONIOENCODING: 'utf-8', ...env } })
  let out = ''
  child.stdout.setEncoding('utf8').on('data', (t: string) => { out += t; onLine?.(out, () => child.kill('SIGKILL')) })
  child.stderr.setEncoding('utf8').on('data', (t: string) => { out += t })
  return new Promise<{ code: number | null, out: string }>(ok => child.on('close', code => {
    assert.ok(!out.includes(KEY), 'la clé ne s\'affiche jamais')
    ok({ code, out: out.replaceAll('\r\n', '\n').replace(/^(\s*Aucune réponse lisible de ).*$/gm, '$1…') }) // la cause exacte dépend du langage
  }))
}
/** Le même essai dans chaque langage, depuis le même état ; les sorties et les créations doivent être identiques. */
async function same(csv: string | Buffer, mode: 'verifier' | 'creer' | undefined, prepare: () => void = () => {}, env = {}) {
  const runs = []
  for (const lang of LANGS) {
    list = []; posts = []; gets = 0; special = new Map(); listDown = false
    prepare()
    runs.push({ ...await run(lang, csv, mode, env), posts, gets })
  }
  for (const r of runs.slice(1)) assert.deepEqual(r, runs[0])
  return runs[0]!
}

test('import : le modèle CSV est lisible, accents et virgule entre guillemets compris', some, async () => {
  const r = await same(read('urls.csv'), 'creer')
  assert.equal(r.code, 0, r.out)
  assert.deepEqual(r.posts, [{ url: 'https://www.example.org/', name: 'Accueil' }, { url: 'https://api.example.org/health', name: 'API, état' }])
  assert.match(r.out, /Import terminé\.\nCréées : 2\. Déjà surveillées : 0\. Ignorées : 0\. En échec : 0\.\n$/)
})

test('import : la vérification ne contacte pas le site et la simulation n\'écrit rien', some, async () => {
  const csv = 'nom,url\nA,https://a.example\nB,https://b.example/x?jeton=secret\nA bis,HTTPS://A.example/#haut\n'
  const check = await same(csv, 'verifier', undefined, { NTWRKPERF_URL: '', API_KEY: '' })
  assert.equal(check.gets, 0)
  assert.equal(check.out, 'Ligne 4 : ignorée, même adresse que la ligne 2.\nVérification terminée. Valides : 2. Ignorées : 1. À corriger : 0.\n')
  const dry = await same(csv, undefined, () => {
    list = [row('https://A.example/'), row('https://b.example/x?jeton=secret', { target_ip: '192.0.2.1' }), row('https://b.example/x?jeton=secret', { space_id: 'Rv9iL2xTd1' })]
  })
  assert.deepEqual([dry.code, dry.gets, dry.posts.length], [0, 1, 0])
  assert.match(dry.out, /Ligne 2 : déjà surveillée, https:\/\/a\.example\nLigne 3 : à créer, https:\/\/b\.example\/x\?…\n/)
  assert.match(dry.out, /À créer : 1\. Déjà surveillées : 1\. Ignorées : 1\.\n$/)
  assert.doesNotMatch(dry.out, /secret/)
})

test('import : une ligne à corriger bloque toute création, avec la même explication', some, async () => {
  const csv = '\uFEFFNom;URL;Fréquence;frequence;\r\n"Dire ""bonjour""";https://b.example/a;;60;\r\n#1 du mois;https://b.example/b;;;\r\n\r\nVide;;;;\r\nFichier;ftp://b.example;;;\r\n'
    + 'Identifiant;https://u:p@b.example/;;;\r\nRapide;https://b.example/c;;1;\r\nTrop;https://b.example/d;;;;x\r\n"Mal fermé;https://b.example/e;;;\r\n'
  const r = await same(csv, 'creer')
  assert.deepEqual([r.code, r.gets, r.posts.length], [1, 0, 0])
  assert.deepEqual([...r.out.matchAll(/^Ligne (\d+)/gm)].map(m => m[1]), ['5', '6', '7', '8', '9', '10'])
  assert.match(r.out, /^Colonnes non lues : fréquence\.\n/)
  assert.match(r.out, /Aucune URL n’a été créée\. Lignes à corriger : 6\.\n$/)
  assert.doesNotMatch(r.out, /u:p/)
  for (const [bad, text] of [['', 'colonne « url »'], ['nom,adresse\n', 'colonne « url »'], [Buffer.from('nom,url\nCaf\xe9,https://b.example\n', 'latin1'), 'UTF-8']] as const) {
    const e = await same(bad, 'creer')
    assert.deepEqual([e.code, e.posts.length], [2, 0], e.out)
    assert.ok(e.out.includes(text), e.out)
  }
  assert.match((await same('nom,url\n', 'creer')).out, /Créées : 0\./)
})

test('import : la colonne « redirections » est facultative, une valeur vide laisse décider le site', some, async () => {
  const r = await same('nom,url,redirections\nSuivie,https://b.example/a,oui\nPremière réponse,https://b.example/b,NON\nPar défaut,https://b.example/c,\n', 'creer')
  assert.equal(r.code, 0, r.out)
  assert.deepEqual(r.posts, [
    { url: 'https://b.example/a', name: 'Suivie', follow_redirects: true },
    { url: 'https://b.example/b', name: 'Première réponse', follow_redirects: false },
    { url: 'https://b.example/c', name: 'Par défaut' },
  ])
  assert.doesNotMatch(r.out, /Colonnes non lues/)
  assert.deepEqual((await same('nom,url\nA,https://b.example/a\n', 'creer')).posts, [{ url: 'https://b.example/a', name: 'A' }])
  const bad = await same('url;redirections\nhttps://b.example/a;true\nhttps://b.example/b;oui\n', 'creer')
  assert.deepEqual([bad.code, bad.posts.length], [1, 0], bad.out)
  assert.match(bad.out, /^Ligne 2 : suivi des redirections à corriger\. Indiquez oui ou non\.\n/)
})

test('import : 100 lignes, puis une reprise après une interruption, sans doublon', some, async () => {
  const csv = `nom,url,frequence\n${Array.from({ length: 100 }, (_, i) => `Page ${i + 1},https://b.example/${i + 1},${i % 2 ? '' : 300}`).join('\n')}\n`
  const full = await same(csv, 'creer')
  assert.deepEqual([full.code, full.posts.length], [0, 100])
  assert.deepEqual(full.posts.slice(0, 2), [{ url: 'https://b.example/1', name: 'Page 1', interval_seconds: 300 }, { url: 'https://b.example/2', name: 'Page 2' }])
  assert.match(full.out, /Créées : 100\./)
  for (const lang of LANGS) {
    list = []; posts = []
    await run(lang, csv, 'creer', {}, (text, kill) => { if (/Ligne 40 /.test(text)) kill() })
    const done = posts.length
    assert.ok(done >= 39 && done < 100, `${lang} : ${done} créations avant l'arrêt`)
    const again = await run(lang, csv, 'creer')
    assert.equal(again.code, 0, again.out)
    assert.equal(posts.length, 100, `${lang} : seules les lignes absentes repartent`)
    assert.equal(new Set(list.map(m => m.url)).size, 100)
    assert.match(again.out, new RegExp(`Créées : ${100 - done}\\. Déjà surveillées : ${done}\\.`))
  }
})

test('import : conflit, refus d\'une ligne et réponses perdues', some, async () => {
  const names = ['conflict', 'invalid', 'lostAfter', '503after', 'late', 'lostBefore', 'ok'] as const
  const csv = `nom,url\n${names.map(n => `${n},https://b.example/${n}`).join('\n')}\n`
  const r = await same(csv, 'creer', () => { special = new Map(names.filter(n => n !== 'ok').map(n => [`https://b.example/${n}`, n])) })
  assert.equal(r.code, 1, r.out)
  assert.equal(r.posts.length, names.length, 'aucune création n\'est rejouée')
  assert.match(r.out, /Ligne 2 : déjà surveillée, .*conflict\n/)
  assert.match(r.out, /Ligne 3 : en échec, .*invalid\n {4}Réponse 400 : url invalide/)
  assert.match(r.out, /Ligne 4 : créée \(confirmée par la liste\), .*lostAfter\n/)
  assert.match(r.out, /Ligne 5 : créée \(confirmée par la liste\), .*503after\n/)
  assert.match(r.out, /Ligne 6 : créée \(confirmée par la liste\), .*late\n/)
  assert.match(r.out, /Ligne 7 : en échec, .*lostBefore\n {4}Aucune réponse lisible/)
  assert.match(r.out, /Créées : 4\. Déjà surveillées : 1\. Ignorées : 0\. En échec : 2\.\nLignes à reprendre : 3, 7\.\n$/)
})

test('import : une clé refusée, une redirection ou un site muet arrêtent tout', some, async () => {
  const csv = 'nom,url\nA,https://b.example/a\nB,https://b.example/b\nC,https://b.example/c\n'
  const wrong = await same(csv, 'creer', undefined, { API_KEY: 'autre' })
  assert.deepEqual([wrong.code, wrong.posts.length], [2, 0])
  assert.match(wrong.out, /Réponse 401 : Clé d'API invalide\./)
  assert.match((await same(csv, 'creer', undefined, { API_KEY: '' })).out, /API_KEY est vide/)
  assert.match((await same(csv, undefined, undefined, { API_KEY: 'clé é' })).out, /caractère interdit/)
  for (const [what, text] of [['denied', 'Réponse 401'], ['personal', 'Réponse 403 : Une clé personnelle permet seulement de lire']] as const) {
    const r = await same(csv, 'creer', () => { special.set('https://b.example/b', what) })
    assert.deepEqual([r.code, r.posts.length], [2, 2], r.out)
    assert.match(r.out, new RegExp(`Ligne 3 : non créée, https://b\\.example/b\\n${text}`))
    assert.match(r.out, /Import arrêté\.\nCréées : 1\. .*\nLignes non traitées : 2\./)
  }
  const gone = await same(csv, 'creer', () => { special.set('https://b.example/b', 'gone') })
  assert.deepEqual([gone.code, gone.posts.length], [2, 2], gone.out)
  assert.match(gone.out, /Ligne 3 : résultat inconnu, https:\/\/b\.example\/b\nRéponse 503/)
  const moved = await same(csv, 'creer', undefined, { NTWRKPERF_URL: `${base}/ailleurs/` })
  assert.deepEqual([moved.code, moved.gets, moved.posts.length], [2, 0, 0])
  assert.match(moved.out, /Réponse 301\. Le site redirige vers une autre adresse/)
  const nowhere = await same(csv, 'creer', undefined, { NTWRKPERF_URL: 'http://127.0.0.1:9' })
  assert.equal(nowhere.code, 2, nowhere.out)
})
