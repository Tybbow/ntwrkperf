// Les deux scripts de rapport, lancés pour de vrai contre une API simulée : mêmes fichiers, même résumé, reprise d'un
// langage à l'autre, et aucune archive perdue. Un interpréteur absent (python3, pwsh) fait sauter ses essais.
import assert from 'node:assert/strict'
import { spawn, spawnSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, request, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { fileURLToPath } from 'node:url'

const SCRIPTS = fileURLToPath(new URL('../app/assets/scripts/', import.meta.url))
const has = (cmd: string) => spawnSync(cmd, ['--version']).status === 0
const LANGS = (['python', 'powershell'] as const).filter(l => has(l === 'python' ? 'python3' : 'pwsh'))
const both = { skip: LANGS.length < 2 && 'python3 et pwsh sont nécessaires' }

// ------------------------------------------------------------------------------------------------ API simulée
interface Url { id: string; name: string; rows: number }
interface Domain { id: string; name: string; urls: Url[] }
const DOMAINS: Domain[] = [
  { id: 'DomAllo001', name: 'allocine.fr', urls: [
    { id: 'UrlAcc0001', name: 'Accueil', rows: 3 },
    { id: 'UrlRec0002', name: 'Recherche, « films »', rows: 2 },
    { id: 'urlrec0002', name: '', rows: 1 },   // identifiants qui ne diffèrent que par la casse
  ] },
  { id: 'DomExem002', name: 'exemple.fr', urls: [{ id: 'UrlExe0004', name: 'Accueil', rows: 2 }, { id: 'UrlExe0005', name: 'Sans mesure', rows: 0 }] },
  { id: 'DomVide003', name: 'vide.fr', urls: [] },
  { id: 'DomExem004', name: 'exemple.fr', urls: [{ id: 'UrlDup0006', name: 'Autre espace', rows: 1 }] },
  { id: 'DomCon0005', name: 'con', urls: [{ id: 'UrlCon0007', name: 'Accueil', rows: 1 }] },
]
const HEADER = 'heure_utc,succes,code,erreur,dns_ms,connexion_ms,tls_ms,ttfb_ms,download_ms,total_ms,taille_octets,ip,serveur_dns,proxy_ms,via_proxy,'
  + 'redirections,redirections_ms,parcours_ms,requete_finale_ms,perimetre,etats_phases,phase_echec,etape_echec'

const fail = new Map<string, 'stats' | 'export' | 'cut' | 'purged'>()   // identifiant d'URL → défaut simulé
const rescoped = new Set<string>()                                      // URL dont le périmètre a changé pendant la période
const hidden = new Set<string>()                                        // URL retirées de la liste
let calls: string[] = []
let hold: { match: string; release: Promise<void> } | null = null
let domainsDelay: Promise<void> | null = null

const paris = (d: Date) => new Intl.DateTimeFormat('en-CA', { timeZone: 'Europe/Paris', year: 'numeric', month: '2-digit', day: '2-digit' }).format(d)
const midnight = (day: string) => {
  const off = new Intl.DateTimeFormat('en-US', { timeZone: 'Europe/Paris', timeZoneName: 'longOffset' }).formatToParts(new Date(`${day}T00:00:00Z`))
    .find(p => p.type === 'timeZoneName')!.value.replace('GMT', '')
  return `${day}T00:00:00${off || '+00:00'}`
}
const today = paris(new Date())
const addDays = (day: string, n: number) => new Date(Date.parse(`${day}T12:00:00Z`) + n * 86400000).toISOString().slice(0, 10)
const firstOfMonth = `${today.slice(0, 7)}-01`
const YESTERDAY = addDays(today, -1)
const MONTH = addDays(firstOfMonth, -1).slice(0, 7)
const BOUNDS: Record<string, [string, string]> = {
  yesterday: [midnight(YESTERDAY), midnight(today)],
  last_month: [midnight(`${MONTH}-01`), midnight(firstOfMonth)],
}

function exportRows(u: Url, range: string): string[] {
  const day = range === 'yesterday' ? YESTERDAY : `${MONTH}-15`
  return Array.from({ length: u.rows }, (_, i) => i === 0
    ? `${day}T10:00:0${i}Z,false,503,"statut 503, erreur ""serveur""\nsur deux lignes",8,15,25,143.3,10,153.4,40000,203.0.113.7,1.1.1.1,0,false,0,,153.4,153.4,final,,,`
    : `${day}T10:00:0${i}Z,true,200,,8,15,25,121.6,10,179.6,40000,203.0.113.7,1.1.1.1,0,false,2,143.7,179.6,35.9,path,dns=skipped,,`)
}

let server: Server
let base = ''
before(async () => {
  server = createServer(async (req, res) => {
    const url = new URL(req.url!, 'http://x')
    calls.push(url.pathname + (url.searchParams.get('range') ? `:${url.searchParams.get('range')}` : ''))
    if (hold && url.pathname.includes(hold.match)) await hold.release
    const json = (code: number, body: unknown) => { res.writeHead(code, { 'Content-Type': 'application/json' }); res.end(JSON.stringify(body)) }
    // Le refus tel que le répond l'interface : « error » y est un booléen, le motif est dans « message ».
    if (req.headers['x-api-key'] === 'cle-revoquee') return json(401, { error: true, statusCode: 401, message: 'Clé d’API invalide.' })
    const parts = url.pathname.split('/').slice(2)
    if (parts[0] === 'domains' && !parts[1]) {
      if (domainsDelay) await domainsDelay
      return json(200, DOMAINS.map(d => ({ id: d.id, name: d.name, monitors: d.urls.length })))
    }
    if (parts[0] === 'domains') {
      const d = DOMAINS.find(x => x.id === parts[1])!
      return json(200, { id: d.id, name: d.name, urls: d.urls.filter(u => !hidden.has(u.id))
        .map(u => ({ id: u.id, name: u.name, url: `https://${d.name}/${u.id}?jeton=secret`, is_home: u.name === 'Accueil' })) })
    }
    const u = DOMAINS.flatMap(d => d.urls).find(x => x.id === parts[1])!
    const range = url.searchParams.get('range')!
    const bug = fail.get(u.id)
    if (parts[2] === 'stats') {
      if (bug === 'stats') return json(500, { error: 'erreur interne' })
      const ok = Math.max(0, u.rows - 1)
      return json(200, {
        since: BOUNDS[range]![0], until: BOUNDS[range]![1], checks: u.rows, successes: ok,
        uptime_pct: u.rows ? (100 * ok) / u.rows : null, avg_dns_ms: u.rows ? 8 : null, avg_connect_ms: u.rows ? 15.5 : null,
        avg_tls_ms: u.rows ? 25 : null, avg_ttfb_ms: u.rows ? 121.6 : null, avg_download_ms: u.rows ? 10 : null,
        avg_total_ms: u.rows ? 179.6 : null, p95_total_ms: u.rows ? 179.6 : null, max_total_ms: u.rows ? 179.6 : null,
        ...(rescoped.has(u.id) ? { measure_scope: 'final', excluded_checks: 1, scope_changes: [{ at: '2026-12-10T08:00:00Z', from: 'final', to: 'path' }, { at: '2026-12-11T09:30:00.123456Z', from: 'path', to: 'final' }] } : {}),
        coverage: { resolutions: bug === 'purged' && range === 'last_month' ? ['daily', 'raw'] : ['raw'] },
      })
    }
    if (bug === 'export') return json(500, { error: 'export impossible' })
    let rows = exportRows(u, range)
    if (bug === 'purged' && range === 'last_month') rows = rows.slice(1)
    res.writeHead(200, { 'Content-Type': 'text/csv; charset=utf-8' })
    if (bug === 'cut') { res.write(`${HEADER}\n${rows[1] ?? ''}\n`); return void setTimeout(() => res.destroy(), 30) }
    res.end([HEADER, ...rows, ''].join('\n'))
  })
  await new Promise<void>(r => server.listen(0, '127.0.0.1', r))
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`
})
after(() => { server.close(); for (const d of dirs) rmSync(d, { recursive: true, force: true }) })

// ------------------------------------------------------------------------------------------------ outils
const dirs: string[] = []
interface Ini { filter?: string; layout?: string; progress?: string; timeout?: number }
function workspace(ini: Ini = {}): string {
  const dir = mkdtempSync(join(tmpdir(), 'rapport-'))
  dirs.push(dir)
  for (const f of ['rapport_ntwrkperf.py', 'rapport_ntwrkperf.ps1']) copyFileSync(SCRIPTS + f, join(dir, f))
  configure(dir, ini)
  return dir
}
function configure(dir: string, ini: Ini) {
  writeFileSync(join(dir, 'config.ini'), `[server]\nurl=${base}\ntimezone=Europe/Paris\n[filter]\n${ini.filter ?? ''}\n`
    + `[output]\nfolder=rapport\nlayout=${ini.layout ?? 'domain'}\nprogress=${ini.progress ?? 'true'}\n[network]\ntimeout=${ini.timeout ?? 30}\n`)
}
interface Run { code: number; out: string; err: string; json: any }
function start(dir: string, lang: 'python' | 'powershell', quiet = false) {
  const [cmd, args] = lang === 'python'
    ? ['python3', [join(dir, 'rapport_ntwrkperf.py'), ...(quiet ? ['--quiet'] : [])]]
    : ['pwsh', ['-NoProfile', '-File', join(dir, 'rapport_ntwrkperf.ps1'), ...(quiet ? ['-Quiet'] : [])]]
  const child = spawn(cmd as string, args as string[], { env: { ...process.env, NO_COLOR: '1' } })
  const state = { out: '', err: '' }
  child.stdout.on('data', d => { state.out += d })
  child.stderr.on('data', d => { state.err += d })
  const done = new Promise<Run>(resolve => child.on('close', (code) => {
    let json: any = null
    if (state.out.trim()) json = JSON.parse(state.out)   // la sortie standard ne contient que le JSON
    resolve({ code: code!, out: state.out, err: state.err, json })
  }))
  return { state, done, kill: () => child.kill('SIGINT') }
}
const run = (dir: string, lang: 'python' | 'powershell', quiet = false) => { calls = []; return start(dir, lang, quiet).done }

function parseCsv(text: string): string[][] {
  const rows: string[][] = []
  let row: string[] = [], cell = '', quoted = false
  const t = text.replace(/^\uFEFF/, '')
  for (let i = 0; i < t.length; i++) {
    const c = t[i]!
    if (quoted) {
      if (c === '"' && t[i + 1] === '"') { cell += '"'; i++ } else if (c === '"') quoted = false
      else cell += c
    } else if (c === '"') quoted = true
    else if (c === ',') { row.push(cell); cell = '' }
    else if (c === '\n') { row.push(cell.replace(/\r$/, '')); rows.push(row); row = []; cell = '' }
    else cell += c
  }
  return rows
}
const csv = (dir: string, path: string) => parseCsv(readFileSync(join(dir, 'rapport', path), 'utf8'))
function tree(dir: string): string[] {
  const root = join(dir, 'rapport')
  return (readdirSync(root, { recursive: true, withFileTypes: true }) as any[]).filter(e => e.isFile())
    .map(e => join(e.parentPath, e.name).slice(root.length + 1).replaceAll('\\', '/')).sort()
}
const count = (re: RegExp) => calls.filter(c => re.test(c)).length
const reset = () => { fail.clear(); rescoped.clear(); hidden.clear(); hold = null; domainsDelay = null }
const D = (name: string) => [`${name}/disponibilite_${MONTH}.csv`, `${name}/disponibilite_${YESTERDAY}.csv`, `${name}/dossier.json`,
  `${name}/manifeste_${MONTH}.json`, `${name}/manifeste_${YESTERDAY}.json`, `${name}/mesures_${MONTH}.csv`, `${name}/mesures_${YESTERDAY}.csv`]
const ALL = [...D('allocine.fr'), ...D('exemple.fr~DomExem002'), ...D('exemple.fr~DomExem004'), ...D('_con'), 'urls.csv'].sort()

// ------------------------------------------------------------------------------------------------ essais
test('rapport : les deux scripts écrivent les mêmes fichiers et le même résumé', both, async () => {
  reset()
  const results: Record<string, { files: string[]; data: unknown; json: any }> = {}
  for (const lang of LANGS) {
    const dir = workspace()
    const r = await run(dir, lang)
    assert.equal(r.code, 0, r.err)
    assert.deepEqual(tree(dir), ALL, lang)
    // Un appel pour la liste, un par domaine, puis les statistiques et l'export de chaque URL pour chaque période.
    assert.equal(count(/^\/api\/domains$/), 1)
    assert.equal(count(/^\/api\/domains\/\w+$/), 5)
    assert.equal(count(/stats:/), 14)
    assert.equal(count(/export:/), 14)
    assert.match(r.err, /ntwrkperf — Export des rapports/)
    assert.match(r.err, /\[1\/5\] allocine\.fr — Récupération des URL…/)
    assert.match(r.err, /Terminé en .* · 5 domaines examinés · 4 retenus · 7 URL retenues/)
    assert.ok(!r.err.includes('jeton=secret'), 'aucun paramètre d’adresse dans les messages')
    const mesures = csv(dir, `allocine.fr/mesures_${YESTERDAY}.csv`)
    assert.equal(mesures.length, 1 + 6)
    assert.equal(mesures[0]!.join(','), `domaine_id,url_id,${HEADER}`)
    assert.equal(mesures[1]![5], 'statut 503, erreur "serveur"\nsur deux lignes')
    assert.ok(mesures.slice(1).every(l => l[0] === 'DomAllo001'))
    const vide = csv(dir, `exemple.fr~DomExem002/disponibilite_${MONTH}.csv`)
    assert.equal(vide[2]![vide[0]!.indexOf('disponibilite_pct')], '', 'pas de 0 % sans mesure')
    results[lang] = {
      files: tree(dir), json: { ...r.json, dossier: '' },
      data: tree(dir).filter(f => f.endsWith('.csv')).map(f => [f, csv(dir, f).map(l => l.map(v => /^-?\d+(\.\d+)?$/.test(v) ? Number(v).toPrecision(12) : v))]),
    }
  }
  assert.deepEqual(results.powershell!.data, results.python!.data)
  assert.deepEqual(results.powershell!.json, results.python!.json)
  const j = results.python!.json
  assert.deepEqual(Object.keys(j), ['acces', 'fuseau', 'periodes', 'dossier'])
  assert.deepEqual(Object.keys(j.periodes.yesterday.domaines), ['allocine.fr', 'exemple.fr (DomExem002)', 'exemple.fr (DomExem004)', 'con'])
})

test('rapport : un changement de périmètre se lit dans les deux fichiers, et s’annonce même en silence', both, async () => {
  const files: Record<string, string[][]> = {}
  for (const lang of LANGS) {
    reset()
    rescoped.add('UrlRec0002')
    const dir = workspace({ filter: 'domainIds=DomAllo001' })
    const r = await run(dir, lang, true)
    assert.equal(r.code, 0, r.err)
    const said = r.err.trim().split('\n')
    assert.equal(said.length, 2, 'une fois par période, pour la seule URL concernée')
    for (const l of said) assert.match(l, /ATTENTION : allocine\.fr · Recherche, « films » : le périmètre de la mesure a changé pendant la période, les durées portent sur la requête finale \(1 contrôle écarté\)/)
    const dispo = csv(dir, `allocine.fr/disponibilite_${YESTERDAY}.csv`), last = (l: string[]) => l.slice(-3)
    assert.deepEqual(last(dispo[0]!), ['exclues', 'perimetre', 'perimetre_depuis'])
    assert.deepEqual(last(dispo.find(l => l.includes('UrlRec0002'))!), ['1', 'final', '2026-12-11T09:30:00.123456Z'], lang)
    assert.deepEqual(last(dispo.find(l => l.includes('UrlAcc0001'))!), ['', '', ''], 'un serveur qui ne le dit pas ne se devine pas')
    const mesures = csv(dir, `allocine.fr/mesures_${YESTERDAY}.csv`)
    assert.deepEqual(mesures[2]!.slice(-8), ['2', '143.7', '179.6', '35.9', 'path', 'dns=skipped', '', ''])
    files[lang] = [...dispo, ...mesures]
  }
  assert.deepEqual(files.powershell, files.python)
})

test('rapport : un mois déjà écrit est repris par l’autre langage sans le télécharger de nouveau', both, async () => {
  reset()
  for (const [first, second] of [['python', 'powershell'], ['powershell', 'python']] as const) {
    const dir = workspace()
    const a = await run(dir, first)
    const month = readFileSync(join(dir, 'rapport', `allocine.fr/mesures_${MONTH}.csv`))
    const b = await run(dir, second)
    assert.equal(b.code, 0, b.err)
    assert.equal(count(/export:last_month/), 0, b.err)
    assert.equal(count(/stats:last_month/), 1, 'une seule requête, pour connaître le mois')
    assert.equal(count(/export:yesterday/), 7)
    assert.equal(b.json.periodes.last_month.note, 'mois déjà écrit, fichiers non refaits')
    assert.deepEqual(b.json.periodes.last_month.domaines, a.json.periodes.last_month.domaines)
    assert.deepEqual(readFileSync(join(dir, 'rapport', `allocine.fr/mesures_${MONTH}.csv`)), month)
  }
})

test('rapport : mode silencieux, la sortie reste un JSON seul', both, async () => {
  reset()
  for (const lang of LANGS) {
    const r = await run(workspace(), lang, true)
    assert.equal(r.code, 0)
    assert.equal(r.err.trim(), '', lang)
    assert.equal(r.json.fuseau, 'Europe/Paris')
    const s = await run(workspace({ progress: 'false' }), lang)
    assert.equal(s.err.trim(), '', lang)
  }
})

test('rapport : une URL en erreur n’arrête pas les autres domaines et ne publie pas de paire partielle', both, async () => {
  for (const lang of LANGS) {
    for (const bug of ['export', 'stats', 'cut'] as const) {
      reset()
      fail.set('UrlRec0002', bug)
      const dir = workspace()
      const r = await run(dir, lang, true)
      assert.equal(r.code, 1, `${lang} ${bug}`)
      assert.match(r.err, /ERREUR : allocine\.fr · .* · (mesures|disponibilité) · UrlRec0002 : /)
      assert.deepEqual(tree(dir).filter(f => f.startsWith('allocine.fr/')), ['allocine.fr/dossier.json'], `${lang} ${bug}`)
      assert.ok(existsSync(join(dir, 'rapport', `_con/mesures_${MONTH}.csv`)), 'les domaines suivants sont exportés')
      assert.equal(r.json.echecs.length, 2)
      assert.ok(!('allocine.fr' in r.json.periodes.yesterday.domaines))
    }
  }
})

test('rapport : un changement de filtre ne détruit aucune archive', both, async () => {
  for (const lang of LANGS) {
    reset()
    const dir = workspace({ filter: 'urlIds=UrlAcc0001,UrlRec0002' })
    assert.equal((await run(dir, lang)).code, 0)
    const month = readFileSync(join(dir, 'rapport', `allocine.fr/mesures_${MONTH}.csv`))
    // Filtre resserré : l'archive couvre déjà la demande.
    configure(dir, { filter: 'urlIds=UrlAcc0001' })
    const narrow = await run(dir, lang)
    assert.equal(count(/export:/), 0, narrow.err)
    assert.equal(narrow.json.periodes.yesterday.domaines['allocine.fr'].urls.length, 1)
    // Filtre remplacé : ni l'ancien ni le nouveau ne contient l'autre, les nouveaux fichiers vont à part.
    configure(dir, { filter: 'urlIds=UrlAcc0001,urlrec0002' })
    const other = await run(dir, lang)
    assert.equal(other.code, 0, other.err)
    assert.deepEqual(readFileSync(join(dir, 'rapport', `allocine.fr/mesures_${MONTH}.csv`)), month)
    const spare = tree(dir).filter(f => f.startsWith('_secours/allocine.fr/') && f.endsWith(`mesures_${MONTH}.csv`))
    assert.equal(spare.length, 1, other.err)
    // La relance retrouve la copie à part au lieu d'en faire une autre.
    const again = await run(dir, lang)
    assert.equal(count(/export:last_month/), 0, again.err)
    // Filtre élargi, mois entier disponible : la paire est remplacée par une plus complète.
    configure(dir, { filter: 'domainIds=DomAllo001' })
    assert.equal((await run(dir, lang)).code, 0)
    assert.equal(csv(dir, `allocine.fr/mesures_${MONTH}.csv`).length, 1 + 6)
  }
})

test('rapport : une URL ajoutée après le mois, sans mesure, ne refait pas l’archive', both, async () => {
  for (const lang of LANGS) {
    reset()
    hidden.add('UrlExe0005')
    const dir = workspace({ filter: 'domainIds=DomExem002' })
    assert.equal((await run(dir, lang)).code, 0)
    hidden.clear()
    const r = await run(dir, lang)
    assert.equal(count(/export:last_month/), 0, r.err)
    assert.equal(r.json.periodes.last_month.domaines['exemple.fr (DomExem002)'].urls.length, 2)
  }
})

test('rapport : mesures purgées signalées, archive abîmée mise de côté', both, async () => {
  for (const lang of LANGS) {
    reset()
    fail.set('UrlAcc0001', 'purged')
    const dir = workspace({ filter: 'domainIds=DomAllo001' })
    const r = await run(dir, lang)
    assert.equal(r.code, 0, r.err)
    assert.match(r.err, /ne sont plus conservées/)
    const manifest = JSON.parse(readFileSync(join(dir, 'rapport', `allocine.fr/manifeste_${MONTH}.json`), 'utf8'))
    assert.equal(manifest.complet, false)
    assert.equal((await run(dir, lang)).code, 0)
    assert.equal(count(/export:last_month/), 0, 'les mesures purgées ne reviendront pas')

    reset()
    writeFileSync(join(dir, 'rapport', `allocine.fr/mesures_${MONTH}.csv`), 'domaine_id\n')
    const repaired = await run(dir, lang)
    assert.equal(repaired.code, 0, repaired.err)
    assert.match(repaired.err, /mis de côté/)
    assert.ok(tree(dir).some(f => f.startsWith(`_secours/allocine.fr/${MONTH}_ancien_`) && f.endsWith(`mesures_${MONTH}.csv`)))
    assert.equal(csv(dir, `allocine.fr/mesures_${MONTH}.csv`).length, 1 + 6)
  }
})

test('rapport : un arrêt entre les deux renommages remet la version précédente', both, async () => {
  for (const lang of LANGS) {
    reset()
    const dir = workspace({ filter: 'domainIds=DomAllo001' })
    assert.equal((await run(dir, lang)).code, 0)
    const at = (f: string) => join(dir, 'rapport', 'allocine.fr', f)
    const month = readFileSync(at(`mesures_${MONTH}.csv`))
    copyFileSync(at(`mesures_${MONTH}.csv`), at(`.precedent-mesures_${MONTH}.csv`))
    writeFileSync(at(`mesures_${MONTH}.csv`), 'à moitié')
    assert.equal((await run(dir, lang)).code, 0)
    assert.deepEqual(readFileSync(at(`mesures_${MONTH}.csv`)), month)
    assert.ok(!existsSync(at(`.precedent-mesures_${MONTH}.csv`)))
  }
})

test('rapport : disposition « flat », les anciens fichiers communs', both, async () => {
  reset()
  const results: unknown[] = []
  for (const lang of LANGS) {
    const dir = workspace({ layout: 'flat' })
    mkdirSync(join(dir, 'rapport'), { recursive: true })
    const r = await run(dir, lang)
    assert.equal(r.code, 0, r.err)
    assert.deepEqual(tree(dir), [`disponibilite_${MONTH}.csv`, `disponibilite_${YESTERDAY}.csv`, `manifeste_${MONTH}.json`,
      `manifeste_${YESTERDAY}.json`, `mesures_${MONTH}.csv`, `mesures_${YESTERDAY}.csv`, 'urls.csv'].sort())
    assert.equal(csv(dir, `mesures_${MONTH}.csv`).length, 1 + 10)
    results.push(csv(dir, `mesures_${MONTH}.csv`))
    // Un fichier du mois écrit par l'ancienne version, sans manifeste, reste intouché.
    rmSync(join(dir, 'rapport', `manifeste_${MONTH}.json`))
    writeFileSync(join(dir, 'rapport', `mesures_${MONTH}.csv`), 'ancien')
    const again = await run(dir, lang)
    assert.equal(again.code, 0, again.err)
    assert.equal(count(/export:last_month/), 0)
    assert.equal(readFileSync(join(dir, 'rapport', `mesures_${MONTH}.csv`), 'utf8'), 'ancien')
    // Un échec ne publie pas de fichier commun partiel.
    fail.set('UrlAcc0001', 'export')
    const before = readFileSync(join(dir, 'rapport', `mesures_${YESTERDAY}.csv`))
    assert.equal((await run(dir, lang)).code, 1)
    assert.deepEqual(readFileSync(join(dir, 'rapport', `mesures_${YESTERDAY}.csv`)), before)
    reset()
  }
  assert.deepEqual(results[1], results[0])
})

test('rapport : premier message avant la réponse, premier domaine lisible avant la fin du suivant', both, async () => {
  for (const lang of LANGS) {
    reset()
    const dir = workspace()
    let releaseList!: () => void, releaseSecond!: () => void
    domainsDelay = new Promise<void>(r => { releaseList = r })
    hold = { match: 'UrlExe0004', release: new Promise<void>(r => { releaseSecond = r }) }
    const child = start(dir, lang)
    const until = async (ok: () => boolean) => {
      for (let i = 0; i < 300 && !ok(); i++) await new Promise(r => setTimeout(r, 50))
      assert.ok(ok(), child.state.err)
    }
    await until(() => child.state.err.includes('Récupération de la liste des domaines…'))
    releaseList()
    await until(() => child.state.err.includes('[2/5] exemple.fr') && child.state.err.includes('Récupération de la disponibilité'))
    await until(() => existsSync(join(dir, 'rapport', `allocine.fr/manifeste_${MONTH}.json`)))
    assert.ok(!existsSync(join(dir, 'rapport', 'urls.csv')))
    releaseSecond()
    assert.equal((await child.done).code, 0)
  }
})

test('rapport : liste des domaines refusée, clé révoquée, dossier inaccessible, filtre introuvable', both, async () => {
  for (const lang of LANGS) {
    reset()
    const dir = workspace({ filter: 'urlIds=Inconnu000' })
    const none = await run(dir, lang)
    assert.equal(none.code, 1)
    assert.equal(none.out.trim(), '')
    assert.match(none.err, /Aucune URL à lire\. Vérifiez les identifiants/)
    writeFileSync(join(dir, 'fichier'), '')
    configure(dir, {})
    writeFileSync(join(dir, 'config.ini'), readFileSync(join(dir, 'config.ini'), 'utf8').replace('folder=rapport', 'folder=fichier/sous'))
    calls = []
    const denied = await run(dir, lang)
    assert.equal(denied.code, 1)
    assert.equal(calls.length, 0)
    assert.match(denied.err, /dossier de destination inaccessible/)
    writeFileSync(join(dir, 'config.ini'), readFileSync(join(dir, 'config.ini'), 'utf8').replace(base, 'http://127.0.0.1:1'))
    writeFileSync(join(dir, 'config.ini'), readFileSync(join(dir, 'config.ini'), 'utf8').replace('folder=fichier/sous', 'folder=rapport'))
    const down = await run(dir, lang)
    assert.equal(down.code, 1)
    assert.match(down.err, /liste des domaines : connexion impossible/)
    const revoked = workspace({})
    writeFileSync(join(revoked, 'config.ini'), readFileSync(join(revoked, 'config.ini'), 'utf8').replace(`url=${base}`, `url=${base}\napiKey=cle-revoquee`))
    const refused = await run(revoked, lang)
    assert.equal(refused.code, 1)
    assert.match(refused.err, /liste des domaines : le serveur a répondu 401 \(Clé d’API invalide\.\)/, lang)
  }
})

test('rapport : un arrêt en pleine collecte (Ctrl+C) ne laisse ni fichier de travail ni paire partielle', both, async () => {
  for (const lang of LANGS) {
    reset()
    const dir = workspace()
    let release!: () => void
    // La 2e URL du 2e domaine ne répond pas : le script est arrêté pendant que ses fichiers de travail sont ouverts.
    hold = { match: 'UrlExe0005', release: new Promise<void>(r => { release = r }) }
    const child = start(dir, lang)
    for (let i = 0; i < 300 && !child.state.err.includes('Sans mesure — Récupération'); i++) await new Promise(r => setTimeout(r, 50))
    assert.ok(child.state.err.includes('Sans mesure — Récupération'), child.state.err)
    const stopped = Date.now()
    child.kill()
    const end = await child.done
    assert.equal(end.code, 130, lang)
    assert.ok(Date.now() - stopped < 5000, `${lang} : arrêt trop lent`)
    release()
    const files = tree(dir)
    assert.ok(files.includes(`allocine.fr/manifeste_${MONTH}.json`), 'le domaine terminé reste')
    assert.deepEqual(files.filter(f => f.startsWith('exemple.fr~DomExem002/')), ['exemple.fr~DomExem002/dossier.json'],
      `${lang} : ${files.join(' ')}`)
    reset()
    assert.equal((await run(dir, lang)).code, 0)
    assert.ok(!tree(dir).some(f => f.includes('.tmp-') || f.includes('.precedent-')))
  }
})

test('rapport : une réponse qui ne vient pas est abandonnée après le délai, les autres domaines continuent', both, async () => {
  for (const lang of LANGS) {
    reset()
    let release!: () => void
    hold = { match: 'UrlExe0004', release: new Promise<void>(r => { release = r }) }
    const dir = workspace({ timeout: 2 })
    const r = await run(dir, lang)
    release()
    assert.equal(r.code, 1, r.err)
    assert.match(r.err, /ERREUR : exemple\.fr · .*disponibilité · UrlExe0004 : /)
    assert.ok(tree(dir).includes(`_con/manifeste_${MONTH}.json`), 'les domaines suivants sont exportés')
  }
})

test('rapport : proxy avec authentification et clé d’API', both, async () => {
  const seen: { auth?: string; key?: string }[] = []
  const proxy = createServer((req, res) => {
    const auth = req.headers['proxy-authorization']
    if (!auth) return void res.writeHead(407, { 'Proxy-Authenticate': 'Basic realm="essai"', 'Content-Length': '0' }).end()
    seen.push({ auth, key: req.headers['x-api-key'] as string })
    const target = new URL(req.url!)   // un proxy reçoit l'adresse complète
    request(base + target.pathname + target.search, (up) => { res.writeHead(up.statusCode!, up.headers); up.pipe(res) }).end()
  })
  await new Promise<void>(r => proxy.listen(0, '127.0.0.1', r))
  try {
    for (const lang of LANGS) {
      reset()
      seen.length = 0
      const dir = workspace({ filter: 'domainIds=DomCon0005' })
      const ini = readFileSync(join(dir, 'config.ini'), 'utf8')
        .replace(`url=${base}`, 'url=http://ntwrkperf.invalid\napiKey=cle-d-essai')   // ce nom n'existe que pour le proxy
        + `proxy=http://127.0.0.1:${(proxy.address() as AddressInfo).port}/\nproxyUser=agent\nproxyPassword=secret-du-proxy\n`
      writeFileSync(join(dir, 'config.ini'), ini)
      const r = await run(dir, lang)
      assert.equal(r.code, 0, `${lang} : ${r.err}`)
      assert.equal(r.json.acces, 'cle_api')
      assert.ok(seen.length >= 6, lang)
      assert.ok(seen.every(c => c.auth === `Basic ${Buffer.from('agent:secret-du-proxy').toString('base64')}` && c.key === 'cle-d-essai'), lang)
      assert.ok(!r.err.includes('secret-du-proxy') && !r.err.includes('cle-d-essai'), 'aucun secret dans les messages')
    }
  } finally { proxy.close() }
})
