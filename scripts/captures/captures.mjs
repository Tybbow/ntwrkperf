// Captures de la documentation et du site, dans un vrai navigateur (Chrome sans écran, protocole DevTools), sur l'instance de
// démonstration lancée par captures.sh. Rien n'est redessiné : chaque image est l'écran tel que le site l'affiche.
//
//   node scripts/captures/captures.mjs <site> <dossier d'administration> <mot de passe> <API> <clé d'API> <chrome> [nom…]
//
// Fenêtre de 1440 × 900, échelle 1, thème sombre (le seul du site), période 24 h, animations coupées, polices chargées.
// Destinations : docs/captures/<nom>.png (français, README et ADMIN.md), docs/captures/en/<nom>.png (anglais, README.en.md et
// la partie anglaise d'ADMIN.md), web/public/captures/<langue>/<nom>.webp (page de présentation et documentation du site).
import { spawn } from 'node:child_process'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const [site, admin, password, api, key, chrome, ...only] = process.argv.slice(2)
const repo = new URL('../../', import.meta.url).pathname
const sleep = ms => new Promise(r => setTimeout(r, ms))
const W = 1440, H = 900

// Ce que chaque image montre. kind : public (site) ou admin ; full : toute la hauteur de la page (sinon le premier écran).
const SHOTS = {
  liste: { kind: 'public', path: L => `/${L}/?vue=liste&affichage=domaines&range=24h` },
  ruche: { kind: 'public', path: L => `/${L}/?vue=ruche&affichage=domaines&range=24h` },
  favicons: { kind: 'public', path: L => `/${L}/?vue=favicons&affichage=domaines&range=24h` },
  // La carte, branches entièrement en ligne réduites (deuxième bouton de la barre de la carte, quelle que soit la langue).
  carte: { kind: 'public', path: L => `/${L}/?vue=carte&affichage=groupes&range=24h`, step: `document.querySelectorAll('.map-tools button')[1].click()` },
  domaine: { kind: 'public', path: (L, ids) => `/${L}/domains/${ids.domain}?range=24h` },
  url: { kind: 'public', path: (L, ids) => `/${L}/monitors/${ids.monitor}?range=24h&data=raw`, wait: 6000 },
  // Le tableau de bord de l'administration : au moment de la capture, l'instance de démonstration a une panne (webmail), une lenteur
  // (wiki), un groupe affecté et une maintenance détectée.
  'tableau-de-bord': { kind: 'admin', path: () => `/${admin}`, full: true, max: 2200 },
  parametres: { kind: 'admin', path: () => `/${admin}/parametres`, full: true },
  sante: { kind: 'admin', path: () => `/${admin}/parametres/systeme/sante`, full: true, max: 2600 },
  journaux: { kind: 'admin', path: () => `/${admin}/parametres/systeme/journaux`, full: true },
  version: { kind: 'admin', path: () => `/${admin}/parametres/systeme/version`, full: true },
}
// Quelles images, dans quelles langues, où.
const JOBS = [
  ...['liste', 'ruche', 'favicons', 'carte', 'domaine', 'url', 'tableau-de-bord', 'parametres', 'sante', 'journaux', 'version'].flatMap(name => [
    { name, lang: 'fr', file: `docs/captures/${name}.png`, format: 'png' },
    { name, lang: 'en', file: `docs/captures/en/${name}.png`, format: 'png' },
  ]),
  ...['fr', 'en', 'de', 'es', 'pt'].flatMap(lang => ['liste', 'ruche', 'favicons', 'parametres'].map(name => (
    { name, lang, file: `web/public/captures/${lang}/${name}.webp`, format: 'webp' }))),
].filter(j => !only.length || only.includes(j.name))
  .filter(j => j.file !== 'docs/captures/favicons.png') // prise sur une vraie installation (docs/captures.md)

async function setLanguage(lang) { // la langue de l'administration est celle du site
  const r = await fetch(`${api}/api/settings/site`, { method: 'PUT', headers: { 'X-API-Key': key, 'Content-Type': 'application/json' }, body: JSON.stringify({ language: lang }) })
  if (!r.ok) throw new Error(`langue ${lang} : ${r.status}`)
}

const profile = mkdtempSync(join(tmpdir(), 'captures-'))
const proc = spawn(chrome, ['--headless', '--remote-debugging-port=0', `--user-data-dir=${profile}`, '--hide-scrollbars', '--force-color-profile=srgb', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
const wsUrl = await new Promise((resolve) => { let e = ''; proc.stderr.on('data', (d) => { e += d; const m = e.match(/DevTools listening on (ws:\/\/\S+)/); if (m) resolve(m[1]) }) })
const ws = new WebSocket(wsUrl)
await new Promise(r => ws.addEventListener('open', r, { once: true }))
let seq = 0
const waiting = new Map()
const problems = []
ws.addEventListener('message', (e) => {
  const m = JSON.parse(e.data)
  if (m.id && waiting.has(m.id)) { const w = waiting.get(m.id); waiting.delete(m.id); m.error ? w.reject(new Error(m.error.message)) : w.resolve(m.result) }
  if (m.method === 'Runtime.exceptionThrown') problems.push(m.params.exceptionDetails.text)
  if (m.method === 'Runtime.consoleAPICalled' && m.params.type === 'error') problems.push(m.params.args.map(a => a.value ?? a.description).join(' '))
})
const send = (method, params = {}, sessionId) => new Promise((resolve, reject) => { const id = ++seq; waiting.set(id, { resolve, reject }); ws.send(JSON.stringify({ id, method, params, sessionId })) })
const { targetId } = await send('Target.createTarget', { url: 'about:blank' })
const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true })
const page = (m, p) => send(m, p, sessionId)
await page('Page.enable')
await page('Runtime.enable')
await page('Emulation.setDeviceMetricsOverride', { width: W, height: H, deviceScaleFactor: 1, mobile: false })
await page('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-reduced-motion', value: 'reduce' }, { name: 'prefers-color-scheme', value: 'dark' }] })
// Ni animation, ni transition, ni curseur clignotant ; les notifications éventuelles sont masquées.
await page('Page.addScriptToEvaluateOnNewDocument', { source: `document.addEventListener('DOMContentLoaded', () => { const s = document.createElement('style'); s.textContent = '*,*::before,*::after{animation:none!important;transition:none!important;caret-color:transparent!important}.toasts{display:none!important}'; document.head.append(s) })` })
const evaluate = async expr => (await page('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true })).result.value
const go = async (path, wait = 3500) => {
  await page('Page.navigate', { url: new URL(path, site).href })
  await sleep(wait)
  await evaluate('document.fonts.ready.then(() => true)')
  await evaluate('document.activeElement?.blur?.(); window.scrollTo(0, 0); true')
  await sleep(300)
}

// Session d'administration, puis les identifiants du domaine et de l'URL montrés (boutique.example, son accueil).
await go('/robots.txt', 300)
const login = await evaluate(`fetch('/${admin}/_api/login', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ password: ${JSON.stringify(password)} }) }).then(r => r.status)`)
if (login !== 200 && login !== 204) throw new Error(`connexion à l'administration : ${login}`)
const ids = await evaluate(`Promise.all([fetch('/api/domains').then(r => r.json()), fetch('/api/monitors').then(r => r.json())]).then(([d, m]) => ({
  domain: d.find(x => x.name === 'boutique.example')?.id, monitor: m.find(x => x.url === 'https://boutique.example/')?.id }))`)
if (!ids.domain || !ids.monitor) throw new Error('données de démonstration absentes : boutique.example')

let lang = ''
const done = []
try {
  for (const j of [...JOBS].sort((a, b) => a.lang.localeCompare(b.lang))) {
    const s = SHOTS[j.name]
    if (j.lang !== lang) { await setLanguage(j.lang); lang = j.lang }
    problems.length = 0
    await go(s.path(j.lang, ids), s.wait ?? 3500)
    if (s.step) { await evaluate(s.step); await sleep(800) }
    // Page entière : au moins la hauteur du menu des paramètres en entier (23 entrées), pour qu'il ne défile pas.
    const height = s.full ? Math.min(s.max ?? 4000, await evaluate(`Math.max(document.documentElement.scrollHeight, (document.querySelector('.side')?.scrollHeight ?? 0) + 140)`)) : H
    // Page entière : la fenêtre prend la hauteur de la page, pour que les zones à la hauteur de l'écran (menu des paramètres)
    // soient montrées en entier, comme sur un grand écran.
    if (s.full) {
      await page('Emulation.setDeviceMetricsOverride', { width: W, height, deviceScaleFactor: 1, mobile: false })
      await sleep(600)
      await evaluate(`document.querySelector('.side')?.scrollTo(0, 0); window.scrollTo(0, 0); true`)
      await sleep(200)
    }
    const { data } = await page('Page.captureScreenshot', { format: j.format, quality: j.format === 'webp' ? 86 : undefined, clip: { x: 0, y: 0, width: W, height, scale: 1 } })
    if (s.full) await page('Emulation.setDeviceMetricsOverride', { width: W, height: H, deviceScaleFactor: 1, mobile: false })
    const out = join(repo, j.file)
    mkdirSync(join(out, '..'), { recursive: true })
    writeFileSync(out, Buffer.from(data, 'base64'))
    done.push(j.file)
    console.log(`${j.file} (${W} × ${height})${problems.length ? `  console : ${problems.join(' | ')}` : ''}`)
  }
} finally {
  await setLanguage('fr')
  ws.close()
  proc.kill()
  await sleep(300)
  rmSync(profile, { recursive: true, force: true })
}
console.log(`${done.length} images`)
