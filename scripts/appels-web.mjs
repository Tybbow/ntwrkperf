// Appels à l'API par écran et par action, comptés dans un vrai navigateur (Chrome sans écran, protocole DevTools, sans
// dépendance) et à l'entrée de l'API (journal de scripts/compteur-api.py, qui voit aussi les appels du rendu serveur, invisibles
// dans le navigateur). Échoue (code 1) si un appel sans consommateur ou un appel en double revient. Lancé par scripts/appels-web.sh.
//
//   node scripts/appels-web.mjs <site> <journal du relais> <fichier de délais> <chrome> [--rapide] [scénario…]
//
// Avec APPELS_EMAIL et APPELS_MOT_DE_PASSE (un compte de la base de test), le parcours « compte » vérifie aussi la connexion,
// la déconnexion et le retour arrière.
//
// --rapide : les tours de l'horloge (30 s) sont simulés au lieu d'être attendus. Les sorties : un tableau par scénario et par
// phase (appels vus par le navigateur et par l'API, octets reçus, délai jusqu'à l'affichage des données), puis les attentes.
import { spawn } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const args = process.argv.slice(2)
const fast = args.includes('--rapide')
const [site, journal, delaisFile, chromePath, ...only] = args.filter(a => a !== '--rapide')
const sleep = ms => new Promise(r => setTimeout(r, ms))
const now = () => Date.now() / 1000
const IGNORE = /\/api\/(settings\/logs|logs\/ingest)/ // le journal du serveur web envoyé à l'API : hors des pages

// ---- Chrome et le protocole DevTools ----
const profile = mkdtempSync(join(tmpdir(), 'appels-web-'))
const chrome = spawn(chromePath, ['--headless', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--no-first-run',
  '--no-default-browser-check', '--window-size=1400,1000', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
const wsUrl = await new Promise((resolve, reject) => {
  let err = ''
  chrome.stderr.on('data', (d) => {
    err += d
    const m = err.match(/DevTools listening on (ws:\/\/\S+)/)
    if (m) resolve(m[1])
  })
  chrome.on('exit', () => reject(new Error(`Chrome s'est arrêté : ${err}`)))
})
const ws = new WebSocket(wsUrl)
await new Promise(r => ws.addEventListener('open', r, { once: true }))
let seq = 0
const waiting = new Map()
const listeners = []
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data)
  if (m.id && waiting.has(m.id)) {
    const { resolve, reject } = waiting.get(m.id)
    waiting.delete(m.id)
    m.error ? reject(new Error(m.error.message)) : resolve(m.result)
  } else for (const l of listeners) l(m)
})
function send(method, params = {}, sessionId) {
  const id = ++seq
  ws.send(JSON.stringify({ id, method, params, sessionId }))
  return new Promise((resolve, reject) => waiting.set(id, { resolve, reject }))
}
const { targetId } = await send('Target.createTarget', { url: 'about:blank' })
const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
const page = (method, params) => send(method, params, sessionId)
await page('Network.enable')
await page('Page.enable')
await page('Runtime.enable')

const browserCalls = []
const inflight = new Set()
let loaded = false
listeners.push((m) => {
  if (m.sessionId !== sessionId) return
  if (m.method === 'Page.loadEventFired') loaded = true
  if (m.method === 'Network.requestWillBeSent') {
    const u = new URL(m.params.request.url)
    if (u.origin === new URL(site).origin && u.pathname.startsWith('/api/') && !IGNORE.test(u.pathname)) {
      browserCalls.push({ t: now(), p: u.pathname + u.search })
      inflight.add(m.params.requestId)
    }
  }
  if (m.method === 'Network.loadingFinished' || m.method === 'Network.loadingFailed') inflight.delete(m.params.requestId)
})
async function idle(quiet = 800, max = 20000) {
  const end = Date.now() + max
  let calm = Date.now()
  while (Date.now() < end) {
    if (inflight.size) calm = Date.now()
    else if (Date.now() - calm >= quiet) return
    await sleep(50)
  }
}
async function evaluate(expression) {
  const r = await page('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text)
  return r.result.value
}
// Ouvre une adresse ; shown : l'expression qui dit que les données sont affichées (délai mesuré depuis la navigation).
let shownMs = null
async function goto(path, shown) {
  loaded = false
  shownMs = null
  inflight.clear() // une requête de la page quittée ne finira jamais ici
  const start = Date.now()
  await page('Page.navigate', { url: new URL(path, site).href })
  for (let i = 0; i < 800 && (!loaded || (shown && shownMs === null)); i++) {
    if (shown && shownMs === null && await evaluate(`!!(${shown})`).catch(() => false)) shownMs = Date.now() - start
    await sleep(25)
  }
  await idle(1500)
}
async function click(text) {
  const ok = await evaluate(`(() => { const t = ${JSON.stringify(text)}; const el = [...document.querySelectorAll('button, a')].find(e => e.textContent.trim() === t); if (!el) return false; el.click(); return true })()`)
  if (!ok) throw new Error(`bouton introuvable : ${text}`)
}
// Le menu des périodes de l'en-tête : le bouton, puis l'option.
async function pickRange(value) {
  const opened = await evaluate(`(() => { const b = document.querySelector('header .range-pick button[aria-haspopup=listbox]'); b?.click(); return !!b })()`)
  if (opened) await sleep(150)
  const ok = opened && await evaluate(`(() => { const o = document.querySelector('header .range-pick [data-value="${value}"]'); o?.click(); return !!o })()`)
  if (!ok) throw new Error(`période introuvable : ${value}`)
}
// Un tour de l'horloge commune (useLiveClock) : attendu (30 s) ou simulé (--rapide, même effet : la même valeur avance).
async function cycles(n) {
  if (!fast) { // fenêtre fixe : n tours de 30 s et le temps que les réponses du dernier arrivent, jamais un tour de plus
    await sleep(n * 30_000 + 4000)
    return
  }
  for (let i = 0; i < n; i++) {
    await evaluate(`(() => { document.querySelector('#__nuxt').__vue_app__.$nuxt.payload.state['$slive-tick']++ })()`)
    await idle(1200)
  }
}
const delays = map => writeFileSync(delaisFile, JSON.stringify(map))

// ---- comptes par phase ----
const norm = (p) => {
  const u = new URL(p, 'http://x')
  const q = [...u.searchParams].filter(([k]) => k !== 'tz').sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => `${k}=${v}`).join('&')
  return u.pathname.replace(/\/[0-9A-Za-z]{10}(?=\/|$)/g, '/{id}') + (q ? `?${q}` : '')
}
const apiCalls = (t0, t1) => readFileSync(journal, 'utf8').split('\n').filter(Boolean).map(l => JSON.parse(l))
  .filter(x => x.t >= t0 && x.t <= t1 && !IGNORE.test(x.p))
const table = []
async function phase(scenario, name, fn) {
  const t0 = now()
  const before = browserCalls.length
  await fn()
  await sleep(300)
  const calls = {}
  for (const c of browserCalls.slice(before)) (calls[norm(c.p)] ??= { browser: 0, api: 0 }).browser++
  let bytes = 0, work = 0, first = Infinity, last = 0
  for (const c of apiCalls(t0, now())) {
    work += c.ms // travail cumulé : la somme des durées des appels
    first = Math.min(first, c.t)
    last = Math.max(last, c.t + c.ms / 1000) // durée réelle : du premier départ à la dernière réponse (appels parallèles)
    const entry = calls[norm(c.p)] ??= { browser: 0, api: 0 }
    entry.api++
    entry.who ??= new Set()
    entry.who.add(c.who.startsWith('compte:') ? 'compte' : c.who)
    bytes += c.bytes
  }
  const span = last ? Math.round((last - first) * 1000) : 0
  const row = { scenario, phase: name, calls, bytes, shownMs, workMs: Math.round(work), spanMs: span }
  table.push(row)
  const total = k => Object.values(calls).reduce((n, c) => n + c[k], 0)
  console.log(`\n[${scenario}] ${name} : ${total('browser')} appels du navigateur, ${total('api')} à l'API, ${(bytes / 1024).toFixed(1)} Kio, ` +
    `travail de l'API ${Math.round(work)} ms (de bout en bout ${span} ms)` + (shownMs !== null ? `, données affichées en ${shownMs} ms` : ''))
  for (const [p, n] of Object.entries(calls).sort()) console.log(`  ${String(n.browser).padStart(3)} navigateur  ${String(n.api).padStart(3)} API   ${p}`)
  return calls
}
const count = (calls, prefix, k) => Object.entries(calls).filter(([p]) => p.startsWith(prefix)).reduce((n, [, c]) => n + c[k], 0)
const exact = (calls, path, k) => calls[path]?.[k] ?? 0
const failures = []
function expect(ok, what) {
  console.log(`  ${ok ? 'ok   ' : 'ÉCHEC'} ${what}`)
  if (!ok) failures.push(what)
}

// ---- scénarios ----
const monitorId = (await (await fetch(new URL('/api/monitors', site))).json())[0]?.id
const groupCount = (await (await fetch(new URL('/api/groups', site))).json()).length
if (!monitorId || !groupCount) throw new Error('il faut au moins une URL et un groupe visibles par un visiteur')
// Les données sont affichées : des tranches dans une bande d'historique (listes, page d'un domaine) ; sur la fiche, aussi un
// indicateur chiffré.
const LIST_SHOWN = `document.querySelectorAll('.strip .seg').length > 0`
const FICHE_SHOWN = `${LIST_SHOWN} && [...document.querySelectorAll('.metric dd')].some(d => /[0-9]/.test(d.textContent))`
const domainId = (await (await fetch(new URL('/api/domains', site))).json()).sort((a, b) => b.monitors - a.monitors)[0].id
const scenarios = {
  // Chaque écran ouvert à 7 et 30 jours : appels, octets, travail de l'API et délai jusqu'à l'affichage des données.
  async ecrans() {
    for (const r of ['7d', '30d']) {
      for (const [name, path, shown] of [
        ['liste des domaines', `/?vue=liste&affichage=domaines&range=${r}`, LIST_SHOWN],
        ['liste des groupes', `/?vue=liste&affichage=groupes&range=${r}`, LIST_SHOWN],
        ['page d\'un domaine', `/domains/${domainId}?range=${r}`, LIST_SHOWN],
        ['fiche d\'une URL', `/monitors/${monitorId}?range=${r}`, FICHE_SHOWN],
      ]) {
        await phase('écrans', `${name}, ${r}`, () => goto(path, shown))
        expect(shownMs !== null, `écrans : ${name} (${r}) affiche ses données`)
      }
    }
  },
  async carteGroupes() {
    const s = 'carte par groupe'
    const load = await phase(s, 'ouverture directe de /?affichage=groupes&vue=carte', () => goto('/?affichage=groupes&vue=carte', `document.querySelector('.map-scroll')`))
    const tick = await phase(s, 'deux cycles d\'actualisation', () => cycles(2))
    for (const [name, c] of [['ouverture', load], ['actualisation', tick]]) {
      expect(count(c, '/api/domains/series', 'api') === 0, `${s}, ${name} : aucune série des domaines (rien ne l'affiche)`)
      expect(count(c, '/api/groups/series', 'api') === 0, `${s}, ${name} : aucune série des groupes (la carte n'en montre pas)`)
    }
    expect(count(load, '/api/domains', 'api') >= 1, `${s} : les domaines sont lus (l'arbre en a besoin)`)
    expect(count(load, '/api/monitors', 'api') === count(load, '/api/monitors', 'browser'), `${s} : les URL ne sont pas lues pendant le rendu serveur en plus du navigateur`)
    expect(count(tick, '/api/monitors', 'api') === 2 && count(tick, '/api/groups/overview', 'api') === 2, `${s} : URL et état des groupes relus une fois par cycle`)
  },
  async groupes7a30() {
    const s = 'groupes, 7 j puis 30 j'
    await phase(s, 'ouverture de /?affichage=groupes&vue=liste&range=7d', () => goto('/?affichage=groupes&vue=liste&range=7d', LIST_SHOWN))
    const c = await phase(s, 'choix de 30 j', async () => { await pickRange('30d'); await idle(1500) })
    expect(count(c, '/api/groups/series', 'api') === 1, `${s} : une seule lecture de la série des groupes`)
    expect(count(c, '/api/groups/overview', 'api') === 0, `${s} : l'état des groupes (indépendant de la période) n'est pas relu`)
    expect(count(c, '/api/domains/series', 'api') === 0, `${s} : aucune série des domaines (rien ne l'affiche)`)
    expect(count(c, '/api/domains/stats', 'api') === 1, `${s} : une seule lecture des disponibilités de la période, pour tous les groupes`)
  },
  async entete() {
    const s = 'en-tête et liste'
    const c = await phase(s, 'ouverture de / (l\'en-tête et la liste lisent /api/groups)', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    expect(exact(c, '/api/groups', 'api') === 1, `${s} : /api/groups lu une seule fois (rendu serveur, partagé)`)
  },
  async bascules() {
    const s = 'bascules d\'affichage'
    await phase(s, 'ouverture (liste)', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    const grid = await phase(s, 'grille', async () => { await click('Grille'); await idle(1200) })
    const map = await phase(s, 'carte', async () => { await click('Carte'); await idle(1200) })
    const tick = await phase(s, 'un cycle d\'actualisation sur la carte', () => cycles(1))
    const back = await phase(s, 'retour à la liste', async () => { await click('Liste'); await idle(1200) })
    expect(Object.keys(grid).length === 0, `${s} : la grille réutilise les données de la liste`)
    expect(count(map, '/api/monitors', 'api') === 1, `${s} : la carte lit les URL une fois`)
    expect(count(tick, '/api/domains/series', 'api') === 0, `${s} : la carte ne relit pas les séries des domaines`)
    expect(count(back, '/api/domains/series', 'api') === 1, `${s} : revenue à la liste, la série est relue tout de suite`)
  },
  async rapides() {
    const s = 'périodes rapides'
    await phase(s, 'ouverture (liste, 24 h)', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    delays({ 'range=7d': 2500 })
    try {
      await phase(s, '7 j puis 30 j aussitôt (réponse de 7 j retardée de 2,5 s)', async () => {
        await pickRange('7d'); await sleep(150); await pickRange('30d'); await sleep(3500); await idle(1500)
      })
    } finally {
      delays({})
    }
    const shown = await evaluate(`document.querySelector('.strip').querySelectorAll('.seg').length`)
    const want = await evaluate(`(async () => (await (await fetch('/api/domains/series?range=30d&points=48&fields=counts')).json())[0].buckets.length)()`)
    expect(shown === want, `${s} : la liste montre 30 j (${shown} tranches affichées, ${want} attendues), pas la réponse tardive de 7 j`)
  },
  async ficheBrute() {
    const s = 'fiche en données brutes'
    const c = await phase(s, 'ouverture directe de /monitors/{id}?data=raw&range=7d', () => goto(`/monitors/${monitorId}?data=raw&range=7d`, FICHE_SHOWN))
    const reads = Object.entries(c).filter(([p]) => /\/checks\?.*from=/.test(p))
    expect(reads.length > 0 && reads.every(([, n]) => n.api === n.browser), `${s} : chaque lecture des mesures est faite une fois, par le navigateur (pas aussi pendant le rendu serveur)`)
  },
  // Une panne de la série des domaines pendant deux cycles, puis son retour : pas de relance en boucle, pas de page cassée. Une
  // lecture en échec est retentée une fois par le navigateur et une fois par le serveur web (ofetch, sur 5xx) : ce sont des
  // reprises après erreur, gardées telles quelles.
  async reprise() {
    const s = 'panne et reprise'
    await phase(s, 'ouverture (liste)', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    delays({ '/api/domains/series': '503' })
    let down
    try {
      down = await phase(s, 'deux cycles, la série répond 503', () => cycles(2))
    } finally {
      delays({})
    }
    const up = await phase(s, 'un cycle après le retour', () => cycles(1))
    expect(count(down, '/api/domains/series', 'browser') <= 4 && count(down, '/api/domains/series', 'api') <= 8,
      `${s} : pendant la panne, une lecture par cycle et ses reprises seulement (${count(down, '/api/domains/series', 'browser')} du navigateur, ${count(down, '/api/domains/series', 'api')} à l'API en deux cycles)`)
    expect(count(up, '/api/domains/series', 'api') === 1, `${s} : relue au cycle suivant le retour`)
    expect(await evaluate(LIST_SHOWN) && !await evaluate(`!!document.querySelector('[role=alert]')`), `${s} : les historiques sont revenus, sans message d'erreur`)
  },
  // Compte connecté : ses droits passent à l'API, l'en-tête rendu par le serveur est déjà le sien, la déconnexion efface tout.
  async compte() {
    const email = process.env.APPELS_EMAIL, password = process.env.APPELS_MOT_DE_PASSE
    if (!email || !password) return console.log('\n[compte] ignoré : APPELS_EMAIL et APPELS_MOT_DE_PASSE non fournis')
    const s = 'compte connecté'
    await goto('/fr/connexion')
    const status = await evaluate(`fetch('/api/auth/login', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: ${JSON.stringify(email)}, password: ${JSON.stringify(password)} }) }).then(r => r.status)`)
    expect(status === 200, `${s} : connexion (${status})`)
    const c = await phase(s, 'ouverture de / connecté', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    const html = await evaluate(`fetch('/fr').then(r => r.text())`)
    expect(html.includes('class="who"') && !html.includes('Se connecter'), `${s} : le HTML du serveur montre déjà le compte (pas de « Se connecter » fugace)`)
    expect(Object.entries(c).filter(([p]) => p !== '/api/site').every(([, n]) => !n.who || !n.who.has('visiteur')), `${s} : chaque lecture part avec le compte, pas en visiteur`)
    expect(count(c, '/api/domains/series', 'api') === 1 && exact(c, '/api/groups', 'api') === 1, `${s} : mêmes lectures qu'un visiteur, une fois chacune`)
    expect(exact(c, '/api/auth/me', 'api') === 1, `${s} : la session est vérifiée une fois pour la page (${exact(c, '/api/auth/me', 'api')}), pas une fois par appel`)
    const tick = await phase(s, 'un cycle d\'actualisation connecté', () => cycles(1))
    expect(exact(tick, '/api/auth/me', 'api') === 0 && Object.entries(tick).every(([, n]) => !n.who || !n.who.has('visiteur')), `${s} : l'actualisation garde le compte, sans revérifier la session`)
    await phase(s, 'page Incidents', () => goto('/incidents'))
    const back = await phase(s, 'retour arrière', async () => { await evaluate('history.back()'); await sleep(500); await idle(1500) })
    expect(Object.entries(back).filter(([p]) => p !== '/api/site').every(([, n]) => n.api <= 1), `${s} : au retour arrière, chaque adresse est lue au plus une fois`)
    expect(await evaluate(LIST_SHOWN), `${s} : au retour arrière, la liste et ses historiques sont là`)
    const out = await evaluate(`fetch('/api/auth/logout', { method: 'POST' }).then(r => r.status)`)
    const after = await phase(s, 'après la déconnexion, ouverture de /', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    const html2 = await evaluate(`fetch('/fr').then(r => r.text())`)
    expect(out < 300 && html2.includes('Se connecter') && !html2.includes('class="who"'), `${s} : déconnecté, le HTML ne montre plus le compte`)
    expect(Object.entries(after).filter(([p]) => p !== '/api/site').every(([, n]) => !n.who || !n.who.has('compte')), `${s} : après la déconnexion, plus aucune lecture avec le compte`)
    // Un cookie de session que l'API ne connaît pas (session fermée ailleurs, ou expirée) : lecture en visiteur, cookie effacé.
    await page('Network.setCookie', { name: 'ntwrkperf_session', value: 'jeton-inconnu-du-banc-0123456789', url: site, path: '/' })
    const exp = await evaluate(`fetch('/api/monitors/${monitorId}/export?range=1h').then(r => r.status)`)
    const gone = await phase(s, 'session refusée par l\'API, ouverture de /', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    const { cookies } = await page('Network.getCookies', { urls: [site] })
    expect(exp === 200, `${s} : session refusée, l'export (réponse en flux) se lit en visiteur (${exp})`)
    expect(!!shownMs && !cookies.some(k => k.name === 'ntwrkperf_session') && count(gone, '/api/domains', 'api') >= 1,
      `${s} : session refusée, la page s'affiche en visiteur et le cookie est effacé`)
  },
  // Ce que lisent les moteurs de recherche : le code HTTP, l'adresse canonique et robots, dans le HTML du serveur puis dans la page.
  async referencement() {
    const s = 'référencement'
    const head = `({ canonical: document.querySelectorAll('link[rel=canonical]').length, robots: document.querySelector('meta[name=robots]')?.content ?? '' })`
    for (const [name, path, status, canonical, robots] of [
      ['un domaine', `/fr/domains/${domainId}`, 200, true, ''], ['un domaine inconnu', '/fr/domains/AAAAAAAAAA', 404, false, ''],
      ['une URL', `/fr/monitors/${monitorId}`, 200, true, 'noindex'], ['une URL inconnue', '/fr/monitors/AAAAAAAAAA', 404, false, 'noindex'],
    ]) {
      const res = await fetch(new URL(path, site)), html = await res.text()
      expect(res.status === status, `${s} : ${name} répond ${status} (${res.status})`)
      expect(html.includes('rel="canonical"') === canonical, `${s} : ${name}, HTML du serveur ${canonical ? 'avec' : 'sans'} adresse canonique`)
      await goto(path)
      const seen = await evaluate(head)
      expect((seen.canonical > 0) === canonical && seen.robots === robots, `${s} : ${name}, dans le navigateur (${JSON.stringify(seen)})`)
    }
  },
  async liste() {
    const s = 'liste des domaines'
    await phase(s, 'ouverture de /', () => goto('/?vue=liste&affichage=domaines', LIST_SHOWN))
    const c = await phase(s, 'deux cycles d\'actualisation', () => cycles(2))
    for (const p of ['/api/overview', '/api/domains', '/api/groups', '/api/domains/series?fields=counts&points=48&range=24h'])
      expect(exact(c, p, 'api') === 2, `${s} : ${p} lu une fois par cycle (${exact(c, p, 'api')} en deux cycles)`)
  },
}
try {
  for (const [name, fn] of Object.entries(scenarios)) if (!only.length || only.includes(name)) await fn()
} finally {
  writeFileSync(journal.replace(/\.jsonl$/, '') + '-tableau.json', JSON.stringify(table, null, 1))
  ws.close()
  chrome.kill()
  await sleep(300)
  rmSync(profile, { recursive: true, force: true })
}
console.log(failures.length ? `\n${failures.length} attente(s) non tenue(s)` : '\nToutes les attentes sont tenues')
process.exit(failures.length ? 1 : 0)
