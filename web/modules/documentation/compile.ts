/// <reference types="node" />
// Construit la documentation à partir de web/documentation : arborescence, droits des routes, textes et articles Markdown.
// Fonction pure (aucune écriture) : le module en fait des fichiers que les pages chargent, et les tests la lisent directement.
// Une erreur de contenu (lien mort, adresse en double, page sans texte, bloc inconnu) est rendue dans `errors` : la construction
// du site s'arrête alors avec la liste.
//
// Markdown des articles : pas de titre « # » (il vient de l'arborescence). Blocs propres à la documentation :
//   > [!NOTE] ou > [!WARNING]         encadré « Remarque » ou « Attention »
//   ```operation                      appel de l'API : son ancre (get-api-monitors), avec sa méthode, son chemin et ses droits
//   ```figure                         figure en YAML (cascade, comparaison, proxy, p95), voir render.ts
//   ```bash titre="…" onglet="…"      code. Des blocs voisins qui ont un onglet forment une série d'onglets.
//   ```python fichier="x.py" repli="…"  fichier du dossier de l'article, avec « Télécharger », replié si « repli » est donné
//   [texte](../<id>/fr.md#ancre)      lien vers une autre page. {etat:down} : la pastille d'un état.
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import MarkdownIt from 'markdown-it'
import type { Token } from 'markdown-it'
import { parse as parseYaml } from 'yaml'
import { type CodeLang, highlight } from '../../app/utils/highlight.ts'
import { escapeHtml as esc, normalize, slugify } from '../../shared/docs/text.ts'
import type { DocsAccess, DocsAddress, DocsHeading, DocsLink, DocsMenuGroup, DocsMenuPage, DocsMenuSection, DocsPage, DocsSearchEntry, DocsSearchIndex } from '../../shared/docs/types.ts'
import { ACTORS, type Figure, figureBlock, type Operation, operationBlock, type Rights, right, type Texts } from './render.ts'

const LANGS = ['fr', 'en', 'de', 'es', 'pt'], TITLED = ['fr', 'en'] as const
type Titled = (typeof TITLED)[number]

interface TreeOperation { ancre: string; fr: string; en: string; methode: string; chemin: string; cle_personnelle?: string; session_requise?: boolean }
interface TreePage { id: string; fr: string; en: string; acces?: DocsAccess; lien?: string; ancres?: string[]; sources?: string[]; alias?: string[]; voir?: string[]; accueil?: string[]; parcours?: string[]; operations?: TreeOperation[] }
interface TreeGroup { groupe: string; en: string; pages: TreePage[] }
interface TreeSection extends TreePage { pages: Array<TreePage | TreeGroup> }
export interface Tree {
  langues: string[]
  rubriques: TreeSection[]
  raccourcis: Array<{ page: string; fr: string; en: string }>
  anciens_liens: Record<string, string>
  intentions: Array<{ requetes: string[]; fr: string; en: string; choix: Array<{ page: string; ancre?: string; fr: string; en: string }> }>
  synonymes: string[][]
}
export interface Route extends Rights { cat: string; exposition?: string; exclue?: string }

interface Node extends TreePage { section?: string; group?: TreeGroup; title: Record<Titled, string>; slug: Record<Titled, string>; ops: Array<TreeOperation & { rights: Rights }> }
interface Part { a: string; t: string; level: number; x: string; op?: boolean }
interface Article { meta: { titre?: string; description: string; tache?: string; synonymes?: string[]; verifie?: string; recherche?: boolean }; html: string; parts: Part[]; text: string }

export interface CompiledDocs {
  errors: string[]
  langs: string[]
  tree: Tree
  routes: Record<string, Route>
  reasons: Record<string, string>
  nodes: Map<string, Node>
  addresses: DocsAddress[]
  menu: Record<string, DocsMenuSection[]>
  pages: Record<string, Record<string, DocsPage>>
  search: Record<string, DocsSearchIndex>
  /** Fichiers à télécharger affichés dans une page : « url-import-csv/importer_urls.py ». */
  files: string[]
}

/** Espaces insécables du français, dans la prose seulement. */
export const typo = (s: string) => s.replace(/« /g, '«\u00a0').replace(/ (»|[:;?!%])/g, '\u00a0$1')
  .replace(/(\d) (\d{3})(?!\d)/g, '$1\u00a0$2').replace(/(\d) (ms|s|min|h|Mio|Kio|Go|octets|jours|heures|minutes|secondes)\b/g, '$1\u00a0$2').replace(/n° /g, 'n°\u00a0')

const LINK_ICON = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6.500 9.500 9.500 6.500M7 4.500l1.600-1.600a3 3 0 0 1 4.300 4.300L11.300 8.800M9 11.500l-1.600 1.600a3 3 0 0 1-4.300-4.300L4.700 7.200"/></svg>'
const CODE_NAMES: Record<string, string> = { python: 'Python', powershell: 'PowerShell', bash: 'Shell', json: 'JSON', ini: 'INI', csv: 'CSV', dax: 'DAX', text: '' }
const COLORED = new Set(['python', 'powershell', 'bash', 'json', 'ini', 'dax'])
const STATES = new Set(['up', 'degraded', 'down', 'maintenance', 'nodata', 'paused'])

/** Largeur et hauteur d'une image WebP : la page garde sa place avant son chargement. */
export function webpSize(b: Buffer): [number, number] | undefined {
  const kind = b.toString('latin1', 12, 16)
  if (kind === 'VP8X') return [1 + b.readUIntLE(24, 3), 1 + b.readUIntLE(27, 3)]
  if (kind === 'VP8L') { const n = b.readUInt32LE(21); return [1 + (n & 0x3fff), 1 + ((n >> 14) & 0x3fff)] }
  if (kind === 'VP8 ') return [b.readUInt16LE(26) & 0x3fff, b.readUInt16LE(28) & 0x3fff]
}

export function compileDocs(dir: string, publicDir: string): CompiledDocs {
  const errors: string[] = [], refuse = (m: string) => { if (!errors.includes(m)) errors.push(m) }
  const read = (f: string) => readFileSync(join(dir, f), 'utf8')
  const tree = parseYaml(read('arborescence.yaml')) as Tree
  const { raisons: reasons, routes } = parseYaml(read('routes.yaml')) as { raisons: Record<string, string>; routes: Record<string, Route> }
  const texts = parseYaml(read('textes.yaml')) as Record<string, string[]>
  const textsOf = (lang: string): Texts => (key, vars = {}) => {
    const line = texts[key]
    if (!line) throw new Error(`textes.yaml : « ${key} » absent`)
    return (line[LANGS.indexOf(lang)] ?? line[1]!).replace(/\{(\w+)\}/g, (_, k: string) => vars[k] ?? '')
  }

  // ---------- arborescence ----------
  const nodes = new Map<string, Node>(), slugs = { fr: new Map<string, string>(), en: new Map<string, string>() }
  const split = (s: string) => { const i = s.lastIndexOf(' | '); return [s.slice(0, i), s.slice(i + 3)] as const }
  function add(p: TreePage, section?: string, group?: TreeGroup) {
    if (nodes.has(p.id)) refuse(`identifiant en double : ${p.id}`)
    const [fr, en] = [split(p.fr), split(p.en)]
    for (const [l, [, slug]] of [['fr', fr], ['en', en]] as const) {
      if (slug !== slugify(slug)) refuse(`${p.id} : adresse à écrire en minuscules, sans accent (${slug})`)
      if (!p.lien && slugs[l].has(slug)) refuse(`adresse en double (${l}) : ${slug}`)
      if (!p.lien) slugs[l].set(slug, p.id)
    }
    const ops = (p.operations ?? []).map((o) => {
      const route = `${o.methode} ${o.chemin}`, r = routes[route]
      if (!r) { refuse(`${p.id} : route sans droits (${route})`); return { ...o, rights: { visiteur: 'non', compte: 'non', personnelle: 'non', installation: 'non' } } }
      if (r.exclue) refuse(`${p.id} : route documentée et exclue (${route})`)
      if (o.ancre !== slugify(route)) refuse(`${p.id} : l’ancre ${o.ancre} ne suit pas ${route}`)
      if ((o.cle_personnelle === 'lecture') !== ['lecture', 'oui'].includes(r.personnelle)) refuse(`${p.id} : cle_personnelle contredit routes.yaml (${route})`)
      if (!!o.session_requise !== (r.visiteur === 'non' && r.compte !== 'non' && ['non', 'port'].includes(r.installation))) refuse(`${p.id} : session_requise contredit routes.yaml (${route})`)
      return { ...o, rights: Object.fromEntries(ACTORS.map(a => [a, r[a]])) as Rights }
    })
    nodes.set(p.id, { ...p, section, group, title: { fr: fr[0], en: en[0] }, slug: { fr: fr[1], en: en[1] }, ops })
  }
  for (const s of tree.rubriques) {
    add(s)
    for (const x of s.pages) if ('groupe' in x) x.pages.forEach(p => add(p, s.id, x)); else add(x, s.id)
  }
  const documented = new Map<string, string>()
  for (const n of nodes.values()) for (const o of n.ops) {
    const route = `${o.methode} ${o.chemin}`
    if (documented.has(route)) refuse(`route documentée deux fois : ${route}`)
    documented.set(route, n.id)
  }
  for (const [route, r] of Object.entries(routes)) {
    if (!documented.has(route) && !r.exclue) refuse(`route sans page ni raison : ${route}`)
    if (r.exclue && !reasons[r.exclue]) refuse(`${route} : raison inconnue (${r.exclue})`)
  }
  const wanted = [...[...nodes.values()].flatMap(n => [...(n.voir ?? []), ...(n.accueil ?? []), ...(n.parcours ?? [])].map(p => [n.id, p] as const)),
    ...Object.entries(tree.anciens_liens).map(([a, p]) => [`anciens_liens, ${a}`, p] as const), ...tree.raccourcis.map(r => ['raccourcis', r.page] as const),
    ...tree.intentions.flatMap(i => i.choix.map(c => ['intentions', c.page] as const))]
  for (const [where, p] of wanted) if (!nodes.has(p)) refuse(`${where} : page absente (${p})`)
  const said = new Map<string, string>()
  for (const line of tree.synonymes) for (const x of line) { const k = normalize(x); if (said.has(k)) refuse(`synonyme en double : « ${x} »`); said.set(k, x) }

  // Section de l'ancienne page (une par langue) qui traitait du sujet : c'est là que mènent les langues pas encore reprises.
  const sectionAnchor = Object.fromEntries(Object.entries(tree.anciens_liens).map(([a, id]) => [nodes.get(id)?.section ?? id, a]))
  const addresses: DocsAddress[] = [...nodes.values()].filter(n => !n.lien).map(n => ({
    id: n.id, slugs: n.slug, anchor: n.sources?.map(s => s.match(/^site:(\w+)\//)?.[1]).find(Boolean) ?? sectionAnchor[n.section ?? n.id] ?? '',
  }))

  // ---------- articles ----------
  const folders = readdirSync(join(dir, 'articles'))
  for (const f of folders) if (f !== 'accueil' && !nodes.has(f)) refuse(`articles/${f} : aucune page n’a cet identifiant`)
  const files = new Set<string>()
  const langs = tree.langues, articles: Record<string, Map<string, Article>> = {}
  const pathOf = (id: string, lang: string) => { const n = nodes.get(id); return n?.lien ? `/${lang}${n.lien}` : `/${lang}/documentation${n ? `/${n.slug[lang as Titled]}` : ''}` }
  const links: Array<[string, string, string, string | undefined]> = []

  function compileArticle(id: string, lang: string): Article | undefined {
    const file = `articles/${id}/${lang}.md`
    if (!existsSync(join(dir, file))) { refuse(`${file} : texte absent`); return }
    const m = read(file).match(/^---\n([\s\S]*?)\n---\n?([\s\S]*)$/)
    if (!m) { refuse(`${file} : en-tête absent`); return }
    const meta = parseYaml(m[1]!) as Article['meta'], node = nodes.get(id), t = textsOf(lang), say = (x: string) => refuse(`${file} : ${x}`)
    const prose = lang === 'fr' ? typo : (s: string) => s
    for (const k of node && !node.lien && node.section ? ['description', 'tache', 'synonymes', 'verifie'] as const : ['description'] as const) if (!meta[k]) say(`« ${k} » absent de l’en-tête`)
    const md = new MarkdownIt({ html: false }), tokens = md.parse(m[2]!, {}), R = md.renderer.rules
    const title = (tk: Token) => tk.content.replace(/[`*]/g, '')
    const anchorButton = (a: string, text: string) => `<button type="button" class="anchor" data-link="${a}" aria-label="${esc(t('lienSection', { t: prose(text) }))}">${LINK_ICON}</button>`
    // Sous une opération, un titre de niveau 3 (« Paramètres », « Erreurs ») prend l'ancre de l'opération : elle reste unique.
    const headings = new Map<Token, string>()
    let operation = ''
    tokens.forEach((k, i) => {
      if (k.type === 'fence' && k.info === 'operation') operation = k.content.trim()
      else if (k.type === 'heading_open') { if (k.tag === 'h2') operation = ''; headings.set(k, (operation ? `${operation}-` : '') + slugify(title(tokens[i + 1]!))) }
    })
    const code = (content: string, l: string, label: string, name?: string) => `<div class="code"><div class="bar"><span>${esc(label || CODE_NAMES[l] || '')}</span>${name ? `<button type="button" data-download="${esc(name)}">${esc(t('telecharger'))}</button>` : ''}<button type="button" data-copy>${esc(t('copier'))}</button></div><pre tabindex="0"><code>${highlight(content.replace(/^\ufeff/, '').replace(/\n$/, ''), (COLORED.has(l) ? l : 'text') as CodeLang)}</code></pre></div>`

    R.text = (tk, i) => esc(prose(tk[i]!.content)).replace(/\{etat:(\w+)\} ?/g, (_, s: string) => { if (!STATES.has(s)) say(`état inconnu : ${s}`); return `<span class="state ${s}" aria-hidden="true"></span>\u00a0` })
    // Une longue adresse passe à la ligne après un séparateur, pas au milieu d'un mot.
    R.code_inline = (tk, i) => { const s = tk[i]!.content; return `<code>${(s.length > 20 ? s.split(/(?<=[/._=?&])(?=[\w{<])/) : [s]).map(esc).join('<wbr>')}</code>` }
    R.softbreak = () => '\n'
    R.table_open = (tk, i) => { let n = 0; for (let j = i; tk[j]!.type !== 'thead_close'; j++) if (tk[j]!.type === 'th_open') n++; return `<div class="table"><table class="c${Math.min(n, 4)}">` }
    R.table_close = () => '</table></div>'
    R.th_open = () => '<th scope="col">'
    R.heading_open = (tk, i) => `<${tk[i]!.tag} id="${headings.get(tk[i]!)}">`
    R.heading_close = (tk, i) => { const open = tk[i - 2]!; return `${anchorButton(headings.get(open)!, title(tk[i - 1]!))}</${tk[i]!.tag}>` }
    R.link_open = (tk, i) => {
      const href = String(tk[i]!.attrGet('href')), x = href.match(/^\.\.\/([\w-]+)\/(\w+)\.md(?:#([\w-]+))?$/)
      if (x) {
        const [, to, l, a] = x as unknown as [string, string, string, string | undefined], target = nodes.get(to), label = tk[i + 1]?.content ?? ''
        if (l !== lang) say(`lien vers une autre langue (${href})`)
        if (!target) say(`lien vers une page absente (${to})`)
        else if (!a && /^[A-ZÀ-Ý]/.test(label) && label !== target.title[lang as Titled]) say(`le lien « ${label} » ne reprend pas le titre « ${target.title[lang as Titled]} »`)
        links.push([file, to, lang, a])
        return `<a href="${pathOf(to, lang)}${a ? `#${a}` : ''}">`
      }
      if (href.startsWith('#')) { links.push([file, id, lang, href.slice(1)]); return `<a href="${pathOf(id, lang)}${href}">` }
      if (!/^https:\/\//.test(href)) say(`lien non pris en charge (${href})`)
      return `<a href="${esc(href)}" target="_blank" rel="noopener">`
    }
    R.image = (tk, i) => {
      const src = String(tk[i]!.attrGet('src')), caption = String(tk[i]!.attrGet('title') ?? ''), f = join(publicDir, src), size = src.startsWith('/') && existsSync(f) ? webpSize(readFileSync(f)) : undefined
      if (!size) say(`image absente de public/ ou qui n’est pas en WebP (${src})`)
      if (!tk[i]!.content) say(`image sans description (${src})`)
      return `<figure class="image"><img src="${esc(src)}" alt="${esc(prose(tk[i]!.content))}" width="${size?.[0]}" height="${size?.[1]}" loading="lazy" decoding="async">${caption ? `<figcaption>${esc(prose(caption))}</figcaption>` : ''}</figure>`
    }
    R.blockquote_open = (tk, i) => {
      const kind = tk[i + 2]?.content.match(/^\[!(NOTE|WARNING)\]\n?/)?.[1]
      if (!kind) say('citation sans [!NOTE] ni [!WARNING]')
      return `<div class="callout${kind === 'WARNING' ? ' warning' : ''}"><p class="callout-title">${esc(t(kind === 'WARNING' ? 'attention' : 'remarque'))}</p>`
    }
    R.blockquote_close = () => '</div>'
    let figures = 0
    const attrs = (info: string) => Object.fromEntries([...info.matchAll(/(\w+)="([^"]*)"/g)].map(x => [x[1]!, x[2]!])) as { titre?: string; onglet?: string; fichier?: string; repli?: string }
    R.fence = (tk, i) => {
      const kind = tk[i]!.info.trim().split(/\s+/)[0]!, { titre = '', onglet, fichier, repli } = attrs(tk[i]!.info)
      if (kind === 'figure') return figureBlock(parseYaml(tk[i]!.content) as Figure, t, lang, `f-${id}-${++figures}`, prose)
      if (kind === 'operation') {
        const o = node?.ops.find(x => x.ancre === tk[i]!.content.trim())
        if (!o) { say(`opération inconnue (${tk[i]!.content.trim()})`); return '' }
        const op: Operation = { id: o.ancre, title: prose(o[lang as Titled]), method: o.methode, path: o.chemin, rights: o.rights }
        return operationBlock(op, t, anchorButton(o.ancre, o[lang as Titled]))
      }
      if (!(kind in CODE_NAMES)) { say(`bloc inconnu (${kind})`); return '' }
      let block: string
      if (fichier) {
        const f = `articles/${id}/${fichier}`
        if (!existsSync(join(dir, f))) { say(`fichier absent (${fichier})`); return '' }
        files.add(`${id}/${fichier}`)
        block = code(read(f), kind, fichier, fichier)
      } else block = code(tk[i]!.content, kind, prose(titre))
      if (repli) block = `<details class="fold"><summary>${esc(prose(repli))}</summary>${block}</details>`
      if (!onglet) return block
      const tab = (j: number) => (tk[j]?.type === 'fence' ? attrs(tk[j]!.info).onglet : undefined)
      if (tab(i - 1)) return `<div class="panel" role="tabpanel" hidden>${block}</div>${tab(i + 1) ? '' : '</div>'}`
      const names: string[] = []
      for (let j = i; tab(j); j++) names.push(tab(j)!)
      return `<div class="tabs"><div class="tab-list" role="tablist">${names.map((n, k) => `<button type="button" role="tab" aria-selected="${!k}"${k ? ' tabindex="-1"' : ''}>${esc(n)}</button>`).join('')}</div><div class="panel" role="tabpanel">${block}</div>${names.length > 1 ? '' : '</div>'}`
    }

    // Sections (sommaire et recherche) et règles de rédaction.
    const parts: Part[] = [], intro: string[] = []
    let current: Part | undefined
    tokens.forEach((k, i) => {
      if (k.type === 'heading_open') {
        if (k.tag === 'h1') say('le titre vient de l’arborescence, retirez le « # »')
        const a = headings.get(k)!, text = title(tokens[i + 1]!)
        if (parts.some(p => p.a === a)) say(`ancre en double (${a})`)
        if (current?.op && k.tag !== 'h2') { current.x += `${prose(text)}. `; return }
        parts.push(current = { a, t: prose(text), level: Number(k.tag[1]), x: '' })
      } else if (k.type === 'fence' && k.info === 'operation') {
        const o = node?.ops.find(x => x.ancre === k.content.trim())
        if (o) parts.push(current = { a: o.ancre, t: prose(o[lang as Titled]), level: 2, x: '', op: true })
      } else if (k.type === 'inline' && tokens[i - 1]?.type !== 'heading_open') {
        const free = (k.children ?? []).filter(c => c.type === 'text' || c.type === 'code_inline' || c.type === 'softbreak').map(c => (c.type === 'softbreak' ? ' ' : c.content)).join('').replace(/^\[!\w+\]/, '').replace(/\{etat:\w+\}\s*/g, '')
        if (current) current.x += `${prose(free)} `; else intro.push(prose(free))
        if (lang === 'fr') for (const c of k.children ?? []) if (c.type === 'text') frenchRules(c.content, say)
      }
    })
    const html = md.renderer.render(tokens, md.options, {}).replace(/<p>(\[!\w+\])\n?/g, '<p>').replace(/<p>(<figure[\s\S]*?<\/figure>)<\/p>/g, '$1')
      // Les cellules reçoivent l'intitulé de leur colonne : sur téléphone, un tableau de trois colonnes devient une suite de fiches.
      .replace(/<table class="c[34]">[\s\S]*?<\/table>/g, (table) => {
        const heads = [...table.matchAll(/<th scope="col">([\s\S]*?)<\/th>/g)].map(x => x[1]!.replace(/<[^>]+>/g, ''))
        let n = 0
        return table.replace(/<tr>|<td[^>]*>|<\/td>/g, x => (x === '<tr>' ? (n = 0, x) : x === '</td>' ? '</div></td>' : `<td data-label="${heads[n++]}"><div>`))
      })
    for (const p of parts) p.x = p.x.trim()
    if (node) for (const o of node.ops) if (!parts.some(p => p.a === o.ancre)) say(`opération non décrite (${o.ancre})`)
    return { meta: { ...meta, description: prose(meta.description) }, html, parts, text: intro.join(' ') }
  }

  const menu: CompiledDocs['menu'] = {}, pages: CompiledDocs['pages'] = {}, search: CompiledDocs['search'] = {}
  for (const lang of langs) {
    const l = lang as Titled
    if (!TITLED.includes(l)) { refuse(`langue sans titres dans l’arborescence : ${lang}`); continue }
    const list = articles[lang] = new Map<string, Article>()
    for (const id of ['accueil', ...nodes.keys()]) { const a = compileArticle(id, lang); if (a) list.set(id, a) }
  }
  for (const lang of langs) for (const i of tree.intentions) for (const c of i.choix) if (c.ancre) links.push(['intentions', c.page, lang, c.ancre])
  for (const [file, id, lang, a] of links) {
    const target = articles[lang]?.get(id)
    if (a && target && !nodes.get(id)?.ancres?.includes(a) && !target.html.includes(` id="${a}"`)) refuse(`${file} : ancre absente (${id}#${a})`)
  }

  for (const lang of langs) {
    const l = lang as Titled, list = articles[lang], t = textsOf(lang), fix = lang === 'fr' ? typo : (s: string) => s
    if (!list) continue
    const has = (id: string) => list.has(id), title = (id: string) => fix(nodes.get(id)!.title[l]), link = (id: string): DocsLink => ({ title: title(id), path: pathOf(id, lang) })
    const linksOf = (ids: string[] | undefined) => (ids ?? []).filter(has).map(link)
    const menuPage = (p: TreePage): DocsMenuPage => {
      const ops = nodes.get(p.id)!.ops.map(o => ({ id: o.ancre, title: fix(o[l]), method: o.methode }))
      return { id: p.id, ...link(p.id), ...(ops.length ? { ops } : {}) }
    }
    const groupId = (s: TreeSection, g: TreeGroup) => `${s.id}-${slugify(g.groupe)}`
    menu[lang] = tree.rubriques.filter(s => has(s.id)).map(s => ({
      id: s.id, ...link(s.id), items: s.pages.flatMap((x): Array<DocsMenuPage | DocsMenuGroup> => {
        if (!('groupe' in x)) return has(x.id) ? [menuPage(x)] : []
        const kept = x.pages.filter(p => has(p.id)).map(menuPage)
        return kept.length ? [{ id: groupId(s, x), group: fix(l === 'fr' ? x.groupe : x.en), pages: kept }] : []
      }),
    }))
    const order = menu[lang].flatMap(s => [s.id, ...s.items.flatMap(x => ('group' in x ? x.pages.map(p => p.id) : [x.id]))])
    const out: Record<string, DocsPage> = pages[lang] = {}
    const described = (id: string) => ({ ...link(id), description: list.get(id)!.meta.description })
    for (const [id, a] of list) {
      const n = nodes.get(id), i = order.indexOf(id)
      if (n?.lien) continue // la page existe déjà dans le site
      const base = { id, title: n ? title(id) : a.meta.titre ?? 'Documentation', description: a.meta.description, path: pathOf(id, lang),
        paths: Object.fromEntries(langs.filter(x => articles[x]?.has(id)).map(x => [x, pathOf(id, x)])) }
      if (!n) {
        out[id] = { ...base, kind: 'home', crumbs: [], tasks: tree.raccourcis.filter(r => has(r.page)).map(r => ({ title: fix(r[l]), path: pathOf(r.page, lang) })),
          sections: tree.rubriques.filter(s => has(s.id)).map(s => ({ ...described(s.id), pages: linksOf(s.accueil) })) }
      } else if (!n.section) {
        const s = tree.rubriques.find(x => x.id === id)!, lists: NonNullable<DocsPage['lists']> = []
        for (const x of s.pages) {
          const pagesOf = ('groupe' in x ? x.pages : [x]).filter(p => has(p.id)).map(p => described(p.id))
          if (!pagesOf.length) continue
          if ('groupe' in x) lists.push({ title: fix(l === 'fr' ? x.groupe : x.en), pages: pagesOf })
          else if (lists.at(-1) && !lists.at(-1)!.title) lists.at(-1)!.pages.push(...pagesOf)
          else lists.push({ pages: pagesOf })
        }
        out[id] = { ...base, kind: 'section', crumbs: [], html: a.html, start: linksOf(n.parcours), lists, search: a.meta.recherche }
      } else {
        const toc: DocsHeading[] = a.parts.filter(p => p.level < 4).map(p => ({ id: p.a, title: p.t, ...(p.level === 3 ? { sub: true } : {}) }))
        out[id] = { ...base, ...(n.ops.length ? { tab: `${title(id)} · ${title(n.section)}` } : {}), kind: 'article', crumbs: [link(n.section)], group: n.group ? fix(l === 'fr' ? n.group.groupe : n.group.en) : undefined,
          access: n.acces, checked: a.meta.verifie, html: a.html, toc, see: linksOf(n.voir), prev: i > 0 ? link(order[i - 1]!) : undefined, next: i < order.length - 1 ? link(order[i + 1]!) : undefined }
      }
    }
    // La référence de l'API s'affiche avec le droit de la clé personnelle, celui qu'un script de lecture veut connaître.
    const entries: DocsSearchEntry[] = order.map((id) => {
      const n = nodes.get(id)!, a = list.get(id)!, group = n.group ? fix(l === 'fr' ? n.group.groupe : n.group.en) : ''
      return { id, title: title(id), path: pathOf(id, lang), where: [n.section ? title(n.section) : '', group].filter(Boolean).join(' › '), task: a.meta.tache ?? '',
        alias: [...new Set([...(n.alias ?? []), ...(a.meta.synonymes ?? []).map(String)])], text: `${a.meta.description} ${a.text}`.trim(),
        sections: a.parts.filter(p => !p.op).map(({ a: anchor, t: name, x }) => ({ a: anchor, t: name, x })),
        ops: n.ops.map(o => ({ a: o.ancre, t: fix(o[l]), m: o.methode, c: o.chemin, d: `${t('qui_personnelle')}${lang === 'fr' ? '\u00a0' : ''}: ${right('personnelle', o.rights.personnelle, t)}`, x: a.parts.find(p => p.a === o.ancre)?.x ?? '' })) }
    })
    search[lang] = { entries, synonyms: tree.synonymes, shortcuts: tree.raccourcis.filter(r => has(r.page)).map(r => ({ title: fix(r[l]), path: pathOf(r.page, lang) })),
      intents: tree.intentions.map(i => ({ queries: i.requetes, question: fix(i[l]), choices: i.choix.filter(c => has(c.page)).map(c => ({ label: fix(c[l]), page: title(c.page), path: `${pathOf(c.page, lang)}${c.ancre ? `#${c.ancre}` : ''}` })) })) }
  }
  return { errors, langs, tree, routes, reasons, nodes, addresses, menu, pages, search, files: [...files] }
}

/** Les règles de la charte que l'on peut vérifier : ponctuation et mots du français. */
function frenchRules(s: string, say: (m: string) => void) {
  const near = (i: number) => `« ${s.slice(Math.max(0, i - 25), i + 35).trim()} »`
  const rules: Array<[RegExp, string]> = [
    [/;/, 'point-virgule'], [/\p{L}'\p{L}/u, 'apostrophe droite'], [/(?<!e-)\bmails?\b/i, '« e-mail », jamais « mail »'],
    [/\b(?:checker|sonde)s?\b/i, '« service de collecte », jamais « checker » ni « sonde »'], [/\.\.\./, 'points de suspension en trois points'],
  ]
  for (const [re, name] of rules) { const m = re.exec(s); if (m && !/« [^»]*$/.test(s.slice(0, m.index))) say(`${name} dans ${near(m.index)}`) }
}
