// Recherche de la documentation, dans le navigateur : un index par langue, écrit à la construction et chargé à la première
// recherche. Aucun appel à l'API ni à la base.
// La demande est découpée en notions : un mot, ou une expression de la liste « synonymes » de l'arborescence, qui vaut alors pour
// toutes les expressions de sa ligne. Une notion rare compte plus qu'une notion courante. Un mot inconnu prend le mot le plus proche.
import { normalize } from './text.ts'
import type { DocsIntent, DocsSearchEntry, DocsSearchIndex, DocsSearchOp } from './types.ts'

const words = (s: string) => new Set(s.split(' '))
// Les articles ne comptent jamais. Les mots-outils ne comptent que dans une expression : « ne répond plus », « mettre à jour ».
const ARTICLES = words('le la les l un une des de du d au aux a en the an of to')
const TOOL_WORDS = words('dans sur pour par avec sans sous vers contre chez entre parmi selon depuis pendant durant avant apres derriere devant lors hors jusque malgre sauf et ou ni donc mais car si que qu qui quoi dont quand comment pourquoi combien quel quelle quels quelles'
  + ' ce c cet cette ces mon ma mes ton ta tes son sa ses notre nos votre vos leur leurs je j tu t il elle on nous vous ils elles me m moi te se s lui y ne n pas plus tres trop bien tout tous toute toutes toujours encore deja'
  + ' suis es est sommes etes sont soit etait sera seront etre ai as a avons avez ont avait avoir fais fait font faire met mets mettre donner voir va vais vont aller peut peux puis peuvent pouvoir veux veut voudrais vouloir faut dois doit doivent sais savoir e'
  + ' in for with without within into onto from by at on over under above below behind before after during between through against about until via and or but if when while where which who what why how'
  + ' i me my we us our you your he she it its they them their this that these those there is are was were be been am do does did have has had can could should would will may must get not no too very more')
const SUFFIXES = 'issement ement ation ition ateur atrice euse ness ance eur ion ite ing ed ee er ez ir if e i y'.split(' ')

/** Radical commun aux formes d'un mot : « ralentir » et « ralentissement », « certificat » et « certificates ». */
export function stem(word: string) {
  let m = word
  if (m.length > 3 && !m.endsWith('ss')) m = m.replace(/[sx]$/, '')
  m = m.replace(/xion$/, 'ction').replace(/(bilite|bility)$/, 'bl')
  const s = SUFFIXES.find(x => m.endsWith(x) && m.length - x.length >= 4)
  return s ? m.slice(0, -s.length) : m
}
const tokens = (s: string) => normalize(s).split(' ').filter(m => m && !ARTICLES.has(m))
const stems = (s: string) => tokens(s).map(stem).join(' ')

/** Un chemin tapé avec un identifiant réel retrouve l'opération : /api/monitors/7ZUayEpVtQ/poll. */
const asPath = (s: string) => s.toLowerCase().replace(/\{\w+\}/g, '{}').replace(/\/+$/, '')
const typedPath = (q: string) => asPath(q.trim().replace(/^https?:\/\/[^/]+/i, '').replace(/\/(?=[0-9A-Za-z]{10}(\/|$))(?=[^/]*[A-Z0-9])[0-9A-Za-z]{10}/g, '/{}').replace(/\s+/g, ' '))

/** Nombre de lettres ajoutées, retirées, changées ou inversées entre deux mots, sans dépasser max. */
function distance(a: string, b: string, max: number) {
  if (Math.abs(a.length - b.length) > max) return max + 1
  let before: number[] = [], line = Array.from({ length: b.length + 1 }, (_, i) => i)
  for (let i = 1; i <= a.length; i++) {
    const next = [i]
    for (let j = 1; j <= b.length; j++) {
      let d = Math.min(line[j]! + 1, next[j - 1]! + 1, line[j - 1]! + (a[i - 1] !== b[j - 1] ? 1 : 0))
      if (i > 1 && j > 1 && a[i - 1] === b[j - 2] && a[i - 2] === b[j - 1]) d = Math.min(d, before[j - 2]! + 1)
      next[j] = d
    }
    if (Math.min(...next) > max) return max + 1
    before = line
    line = next
  }
  return line[b.length]!
}

/** Une notion de la demande : ce qui est dit, et les expressions équivalentes. */
interface Notion { key: string; said: string; forms: string[] }
interface Indexed extends DocsSearchEntry {
  _title: string; _alias: string[]; _titleKey: string | null; _aliasKeys: Set<string | null>; _titleStems: string; _aliasStems: Set<string>
  _fields: Array<[number, string]>
  _sections: string[]
  _ops: Array<{ title: string; stems: string; call: string }>
}
export interface SearchEngine {
  entries: Indexed[]
  groups: Map<string, { key: string; forms: Set<string> }>
  longest: number
  lexicon: string[]
  intents: Array<{ intent: DocsIntent; keys: Set<string | null> }>
}
export interface SearchResult { entry: DocsSearchEntry; a?: string; op?: DocsSearchOp; section?: string; score: number; all: boolean }
export interface SearchAnswer { intent: DocsIntent | null; results: SearchResult[]; total: number; near: boolean; words: string[] }

export function prepareSearch({ entries, synonyms, intents }: Pick<DocsSearchIndex, 'entries' | 'synonyms' | 'intents'>): SearchEngine {
  const pad = (s: string) => ` ${s} `, field = (l: string[]) => pad(l.map(stems).join(' | '))
  const list: Indexed[] = entries.map(e => ({
    ...e, _title: normalize(e.title), _alias: e.alias.map(normalize), _titleKey: null, _aliasKeys: new Set(), _titleStems: stems(e.title), _aliasStems: new Set(e.alias.map(stems)),
    _fields: [[22, pad(stems(e.title))], [14, field(e.alias)], [12, pad(stems(e.task))], [8, field([...e.sections.map(s => s.t), ...e.ops.map(o => o.t)])], [3, field([e.text, ...e.sections.map(s => s.x), ...e.ops.map(o => o.x)])]],
    _sections: e.sections.map(s => pad(stems(s.t))),
    _ops: e.ops.map(o => ({ title: pad(stems(o.t)), stems: field([o.t, o.x]), call: asPath(`${o.m} ${o.c}`) })),
  }))
  const groups: SearchEngine['groups'] = new Map(), lexicon = new Set(list.flatMap(p => p._fields.flatMap(([, s]) => s.split(' '))))
  synonyms.forEach((l, n) => {
    const forms = [...new Set(l.map(stems))]
    for (const f of forms) {
      const g = groups.get(f) ?? { key: `#${n}`, forms: new Set<string>() }
      forms.forEach(x => g.forms.add(x))
      groups.set(f, g)
      f.split(' ').forEach(m => lexicon.add(m))
    }
  })
  const engine: SearchEngine = { entries: list, groups, longest: Math.max(1, ...[...groups.keys()].map(f => f.split(' ').length)), lexicon: [...lexicon].filter(m => m.length > 1), intents: [] }
  // Clés des titres, des mots-clés et des intentions : deux formulations équivalentes ont la même clé.
  const keyOf = (s: string) => { const x = split(engine, s, false); return x.rest && x.notions.length < 2 ? null : x.key }
  for (const p of list) { p._titleKey = keyOf(p.title); p._aliasKeys = new Set(p.alias.map(keyOf)) }
  engine.intents = intents.map(intent => ({ intent, keys: new Set(intent.queries.flatMap(r => [stems(r), keyOf(r)])) }))
  return engine
}

function split(engine: SearchEngine, query: string, correct = true) {
  const bare = tokens(query), js = bare.map(stem), notions: Notion[] = []
  let rest = false
  if (correct) bare.forEach((m, i) => {
    if (TOOL_WORDS.has(m) || js[i]!.length < 4 || /\d/.test(m) || engine.lexicon.some(x => x.startsWith(js[i]!))) return
    let max = js[i]!.length > 7 ? 2 : 1, best: string | null = null
    for (const x of engine.lexicon) { const d = distance(js[i]!, x, max); if (d <= max && (!best || d < max)) { best = x; max = d } }
    if (best) js[i] = best
  })
  for (let i = 0; i < js.length;) {
    let n = Math.min(engine.longest, js.length - i)
    while (n && !engine.groups.has(js.slice(i, i + n).join(' '))) n--
    const said = js.slice(i, i + (n || 1)).join(' '), g = n ? engine.groups.get(said) : undefined
    if (!g && TOOL_WORDS.has(bare[i]!)) rest = true
    else if (!notions.some(x => x.key === (g?.key ?? said))) notions.push({ key: g?.key ?? said, said, forms: g ? [...g.forms].filter(f => f !== said) : [] })
    i += n || 1
  }
  if (!notions.length) notions.push(...js.map(m => ({ key: m, said: m, forms: [] })))
  return { notions, rest, stems: js.join(' '), key: notions.map(x => x.key).sort().join('+') }
}

/** Une notion dans un texte : 1 pour les mots tapés, 0,6 pour une expression équivalente ou un début de mot. */
const presence = (text: string, n: Notion) => text.includes(` ${n.said} `) ? 1 : n.forms.some(f => text.includes(` ${f} `)) || (n.said.length > 2 && text.includes(` ${n.said}`)) ? 0.6 : 0

export function search(engine: SearchEngine, query: string, limit = 12): SearchAnswer {
  const q = normalize(query), results: SearchResult[] = []
  if (!q) return { intent: null, results, total: 0, near: false, words: [] }
  const { notions, stems: s, key } = split(engine, query)
  const intent = engine.intents.find(x => x.keys.has(s) || x.keys.has(key))?.intent ?? null
  const path = query.includes('/') ? typedPath(query) : ''
  if (path) for (const e of engine.entries) e._ops.forEach(({ call }, i) => {
    const bare = call.slice(call.indexOf(' ') + 1)
    const v = path === call || path === bare ? 300 : call.startsWith(path) || bare.startsWith(path) ? 200 : call.includes(path) ? 150 : 0
    if (v) results.push({ entry: e, a: e.ops[i]!.a, op: e.ops[i]!, score: v - bare.length / 100, all: true })
  })
  // Pour chaque notion : le meilleur champ, plus une petite part des autres. Une page qui en parle partout passe avant une page qui la cite.
  const marks = engine.entries.map(e => notions.map((n) => { const v = e._fields.map(([weight, text]) => weight * presence(text, n)), m = Math.max(...v); return m + 0.2 * (v.reduce((a, b) => a + b, 0) - m) }))
  const rare = notions.map((_, i) => { const nb = marks.filter(x => x[i]).length; return Math.log(1 + engine.entries.length / (nb || 1)) }), sum = rare.reduce((a, b) => a + b, 0)
  engine.entries.forEach((e, k) => {
    const part = marks[k]!.reduce((a, x, i) => a + (x ? rare[i]! : 0), 0) / sum
    if (!part || (path && results.some(r => r.entry === e))) return
    // Mêmes lettres, puis mêmes radicaux, puis mêmes notions : « CONNECT » n'est pas « connexion ».
    const exact = e._title === q ? 110 : e._alias.includes(q) ? 95 : e._titleStems === s ? 80 : e._aliasStems.has(s) ? 75 : e._titleKey === key ? 70 : e._aliasKeys.has(key) ? 60
      : q.length > 3 && e._title.includes(q) ? 45 : q.length > 3 && e._alias.some(a => a.includes(q)) ? 30 : 0
    // À pertinence égale, un guide passe avant la référence de l'API.
    const score = (exact + marks[k]!.reduce((a, x, i) => a + x * rare[i]!, 0) * part) * (e.ops.length ? 0.8 : 1)
    // La section ou l'opération qui répond le mieux : seulement si elle contient toutes les notions, et plus que le titre de la page.
    const count = (text: string) => notions.filter(n => presence(text, n)).length
    const result: SearchResult = { entry: e, score, all: part > 0.999 || exact > 0 }
    if (count(e._fields[0]![1]) < notions.length) {
      const inTitle = e._ops.findIndex(x => count(x.title) === notions.length), o = inTitle < 0 ? e._ops.findIndex(x => count(x.stems) === notions.length) : inTitle, x = o < 0 ? e._sections.findIndex(t => count(t) === notions.length) : -1
      if (o >= 0) Object.assign(result, { a: e.ops[o]!.a, op: e.ops[o]! })
      else if (x >= 0) Object.assign(result, { a: e.sections[x]!.a, section: e.sections[x]!.t })
    }
    results.push(result)
  })
  results.sort((a, b) => b.score - a.score)
  const near = !!results.length && !results.some(r => r.all)
  const kept = results.filter(r => r.all || r.score >= results[0]!.score * 0.4)
  return { intent, results: kept.slice(0, limit), total: kept.length, near, words: notions.flatMap(n => [...n.said.split(' ').filter(m => !TOOL_WORDS.has(m)), ...n.forms.filter(f => !f.includes(' '))]) }
}

/** Un mot de l'extrait répond-il à la demande ? Il est alors souligné. */
export const matches = (word: string, wanted: string[]) => { const n = normalize(word), r = stem(n); return !!n && wanted.some(x => r === x || (x.length > 2 && n.startsWith(x)) || n === x) }
/** Un texte découpé en mots et séparateurs, chacun avec sa réponse à la demande. */
export const highlightParts = (text: string, wanted: string[]) => text.split(/([^\p{L}\p{N}]+)/u).filter(Boolean).map(part => ({ part, on: matches(part, wanted) }))

/** Un extrait autour du premier mot trouvé, sinon le début du texte. */
export function excerpt(texts: string[], wanted: string[], length = 150) {
  for (const t of texts) {
    let i = 0, seen = -1
    for (const m of t.split(/([^\p{L}\p{N}]+)/u)) { if (/[\p{L}\p{N}]/u.test(m) && matches(m, wanted)) { seen = i; break } i += m.length }
    if (seen < 0) continue
    if (t.length <= length) return t
    const start = seen > length * 0.6 ? t.lastIndexOf(' ', seen - 40) + 1 : 0, end = t.lastIndexOf(' ', start + length)
    return (start ? '… ' : '') + t.slice(start, end > start ? end : start + length) + (end < t.length ? ' …' : '')
  }
  const t = texts[0] ?? ''
  return t.length > length ? `${t.slice(0, t.lastIndexOf(' ', length))} …` : t
}
