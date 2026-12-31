// Morceaux de page que le Markdown ne sait pas écrire : opérations de l'API et figures. Ils donnent du HTML, sans aucun script :
// les figures changent d'affichage avec leurs cases à cocher (assets/css/documentation.css).
import { duration, escapeHtml as esc } from '../../shared/docs/text.ts'

export type Texts = (key: string, vars?: Record<string, string>) => string
export const ACTORS = ['visiteur', 'compte', 'personnelle', 'installation'] as const
export type Rights = Record<(typeof ACTORS)[number], string>
export interface Operation { id: string; title: string; method: string; path: string; rights: Rights }

export const right = (who: string, value: string, t: Texts) => (value === 'non' ? t('droit_non') : t(`${who}_${value}`))

/** Une opération : titre lié à son ancre, méthode, chemin et droits vérifiés (routes.yaml). */
export function operationBlock(o: Operation, t: Texts, anchor: string) {
  const rows = ACTORS.map(a => `<div><dt>${esc(t(`qui_${a}`))}</dt><dd class="${o.rights[a] === 'non' ? 'no' : 'yes'}">${esc(right(a, o.rights[a], t))}</dd></div>`).join('')
  return `<h2 id="${o.id}">${esc(o.title)}${anchor}</h2>
<div class="operation"><p class="call"><span class="method">${o.method}</span> <code>${esc(o.path).replace(/\//g, '/<wbr>')}</code></p>
<p class="rights-title" id="d-${o.id}">${esc(t('droits'))}</p><dl class="rights" aria-labelledby="d-${o.id}">${rows}</dl></div>`
}

// ---------- figures ----------
const PHASES = ['dns', 'connect', 'connection', 'proxy', 'tls', 'ttfb', 'download'] as const // connection : TCP et proxy réunis
type Phase = (typeof PHASES)[number]
interface Cascade { titre?: string; phases: Partial<Record<Phase, number>>; total: number; seuils?: Partial<Record<Phase, number>>; interrompue?: Phase }
export type Figure = { legende: string } & (({ type: 'cascade' | 'proxy' } & Cascade) | { type: 'comparaison'; avant: Cascade; apres: Cascade } | { type: 'p95' })

function cascade(f: Cascade, scale: number, t: Texts, lang: string, cls = '') {
  let start = 0, over = false, notes = 0
  const rows = PHASES.filter(p => f.phases[p] !== undefined).map((p) => {
    const v = f.phases[p]!, blocked = f.interrompue === p, missing = over
    if (blocked) over = true
    const threshold = f.seuils?.[p], above = !!threshold && v > threshold
    const note = blocked ? t('interrompue') : missing ? '' : above ? t('auDela', { v: duration(threshold, lang) }) : threshold ? t('seuil', { v: duration(threshold, lang) }) : ''
    if (note) notes++
    const bar = missing || !v ? '' : `<span style="left:${(start / scale * 100).toFixed(2)}%;width:max(2px,${(v / scale * 100).toFixed(2)}%);background:var(--phase-${p === 'connection' ? 'connect' : p})"></span>`
    if (!missing) start += v
    return `<tr${above || blocked ? ' class="mark"' : ''}><th scope="row">${esc(t(`phase_${p}`))}</th><td class="track" aria-hidden="true">${bar}</td><td class="num">${missing ? '—' : duration(v, lang)}</td><td class="word">${esc(note)}</td></tr>`
  }).join('')
  return `<table class="cascade ${cls}${notes ? '' : ' no-word'}">${f.titre ? `<caption>${esc(f.titre)}</caption>` : ''}<tbody>${rows}</tbody><tfoot><tr><th scope="row">${esc(t('total'))}</th><td class="track" aria-hidden="true"></td><td class="num">${duration(f.total, lang)}</td><td class="word"></td></tr></tfoot></table>`
}

/** La même requête dans les trois affichages du proxy (Paramètres > Surveillance > Proxy). */
function proxy(f: Cascade, t: Texts, lang: string, id: string) {
  const { connect = 0, proxy: px = 0, ...rest } = f.phases, sum = connect + px
  const views = { detailed: f.phases, proxy: { ...rest, proxy: sum }, none: { ...rest, connection: sum } }
  const names = { detailed: t('detaille'), proxy: t('phase_proxy'), none: t('aucunProxy') }
  const keys = Object.keys(views) as Array<keyof typeof views>
  return `<fieldset class="choice"><legend>${esc(t('affichage'))}</legend>${keys.map(k => `<label><input type="radio" name="${id}" value="${k}"${k === 'proxy' ? ' checked' : ''}><span>${esc(names[k])}</span></label>`).join('')}</fieldset>`
    + keys.map(k => cascade({ ...f, phases: views[k] }, f.total, t, lang, `v-${k}`)).join('')
}

// 40 durées d'exemple, triées. Les formules sont celles du produit (internal/db/series.go) : percentile interpolé et moyenne
// tronquée des n - floor(n / 20) requêtes les plus rapides.
export const SAMPLE = [148, 152, 155, 158, 160, 163, 165, 168, 170, 172, 175, 177, 180, 182, 185, 187, 190, 193, 196, 199, 202, 205, 209, 212, 216, 220, 224, 229, 234, 239, 245, 251, 258, 266, 275, 286, 300, 330, 380, 430]
export const SPIKE = 900
const MAX = 1000
export function indicators(v: number[]) {
  const p = (q: number) => { const x = q * (v.length - 1), i = Math.floor(x); return v[i]! + (x - i) * ((v[i + 1] ?? v[i]!) - v[i]!) }
  const mean = (a: number[]) => a.reduce((s, x) => s + x, 0) / a.length
  return { mediane: p(0.5), moyenneTronquee: mean(v.slice(0, v.length - Math.floor(v.length / 20))), moyenne: mean(v), p95: p(0.95), p99: p(0.99), maximum: v.at(-1)! }
}
function p95(t: Texts, lang: string) {
  const without = indicators(SAMPLE), all = [...SAMPLE, SPIKE], withSpike = indicators(all)
  const label = (k: string) => (k === 'p95' || k === 'p99' ? k : t(k))
  const ref = (v: number, c: string) => `<span class="ref ${c}" style="bottom:${v / MAX * 100}%"><span>p95 ${duration(v, lang)}</span></span>`
  return `<label class="toggle"><input type="checkbox"><span>${esc(t('pic'))}</span></label>
<div class="graph" role="img" aria-label="${esc(t('axeP95'))}. p95 ${duration(without.p95, lang)}."><div class="axis" aria-hidden="true">${[1000, 750, 500, 250, 0].map(v => `<span style="bottom:${v / 10}%">${duration(v, lang)}</span>`).join('')}</div>
<div class="bars">${all.map((v, i) => `<i${i === SAMPLE.length ? ' class="spike"' : ''} style="--h:${v / 10}%;--x:${((i + 0.5) / all.length * 100).toFixed(1)}%" data-tip="${esc(t('rang', { n: String(i + 1) }))} · ${duration(v, lang)}"></i>`).join('')}${ref(without.p95, 'without')}${ref(withSpike.p95, 'with')}</div></div>
<p class="axis-x" aria-hidden="true">${esc(t('axeP95'))}</p>
<table class="measures"><thead><tr><th scope="col">${esc(t('indicateur'))}</th><th scope="col">${esc(t('sansPic'))}</th><th scope="col" class="with">${esc(t('avecPic'))}</th></tr></thead><tbody>${(Object.keys(without) as Array<keyof typeof without>).map(k => `<tr><th scope="row">${esc(label(k))}</th><td class="num">${duration(without[k], lang)}</td><td class="num with">${duration(withSpike[k], lang)}</td></tr>`).join('')}</tbody></table>`
}

export function figureBlock(f: Figure, t: Texts, lang: string, id: string, typo: (s: string) => string) {
  const drawing = f.type === 'p95' ? p95(t, lang) : f.type === 'proxy' ? proxy(f, t, lang, id)
    : f.type === 'comparaison' ? [f.avant, f.apres].map(x => cascade(x, Math.max(f.avant.total, f.apres.total), t, lang)).join('')
      : f.type === 'cascade' ? cascade(f, f.total, t, lang) : undefined
  if (!drawing) throw new Error(`figure inconnue : ${(f as { type: string }).type}`)
  return `<figure class="figure fig-${f.type}">${drawing}<figcaption><strong>${esc(t('donneesExemple'))}.</strong> ${esc(typo(f.legende))}</figcaption></figure>`
}
