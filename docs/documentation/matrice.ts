// Matrice de suivi de la documentation : node docs/documentation/matrice.ts (Node 22.18 ou plus récent, dépendances de web/ installées).
// Réécrit matrice.md à partir de web/documentation (arborescence, droits des routes, articles) et de suivi.yaml, qui porte les notes
// écrites à la main. Rien n'est servi au public depuis ce dossier.
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { compileDocs } from '../../web/modules/documentation/compile.ts'

const root = new URL('../../', import.meta.url).pathname, here = new URL('./', import.meta.url).pathname
const { parse } = createRequire(`${root}web/package.json`)('yaml')
const LANGS = ['fr', 'en', 'de', 'es', 'pt']
type Note = { essai?: string; tests?: string; verifier?: string; illustrer?: string }

const docs = compileDocs(`${root}web/documentation`, `${root}web/public`)
const notes = parse(readFileSync(`${here}suivi.yaml`, 'utf8')) as Record<string, Note>
const nodes = [...docs.nodes.values()], sections = nodes.filter(n => !n.section), anchors = new Map(docs.addresses.map(a => [a.id, a.anchor]))
for (const id of Object.keys(notes)) if (!docs.nodes.has(id)) throw new Error(`suivi.yaml : aucune page n'a l'identifiant ${id}`)

const cell = (s?: string) => (s ?? '').replace(/\|/g, '\\|').replace(/\s+/g, ' ').trim()
const row = (...cells: Array<string | undefined>) => `| ${cells.map(cell).join(' | ')} |`
const table = (head: string[], rows: string[]) => [row(...head), `|${'---|'.repeat(head.length)}`, ...rows].join('\n')
const source = (id: string, lang: string) => { const f = `${root}web/documentation/articles/${id}/${lang}.md`; return existsSync(f) ? readFileSync(f, 'utf8') : '' }
const path = (id: string) => { const n = docs.nodes.get(id)!; return n.lien ? `/fr${n.lien}` : `/fr/documentation/${n.slug.fr}` }

/** Figures et captures déjà présentes dans le texte français. */
function images(id: string) {
  const text = source(id, 'fr')
  return [...[...text.matchAll(/```figure[\s\S]*?type: (\w+)/g)].map(m => `figure ${m[1]}`), ...[...text.matchAll(/!\[[^\]]*\]\(\/captures\/(?:fr\/)?([\w.-]+)/g)].map(m => `capture ${m[1]}`)].join(', ')
}

// ---------- pages ----------
const pageTables = sections.map((s) => {
  const rows = nodes.filter(n => n.id === s.id || n.section === s.id).map(n => row(
    `\`${n.id}\``, `${n.title.fr}<br>\`${path(n.id)}\``, n.acces ?? 'rubrique', (n.sources ?? []).join('<br>'), anchors.get(n.id) ? `\`#${anchors.get(n.id)}\`` : '',
    LANGS.filter(l => source(n.id, l)).join(', '), images(n.id), notes[n.id]?.essai, notes[n.id]?.tests, notes[n.id]?.verifier, notes[n.id]?.illustrer))
  return `### ${s.title.fr}\n\n${table(['Identifiant', 'Page', 'Public', 'Sources', 'Ancienne section', 'Textes', 'Images', 'Essais', 'Tests', 'À vérifier', 'À illustrer'], rows)}`
})

// ---------- anciennes sections ----------
const uses = new Map<string, string[]>()
for (const n of nodes) for (const s of n.sources ?? []) uses.set(s, [...(uses.get(s) ?? []), n.id])
const from = (prefix: string) => [...uses].filter(([s]) => s.startsWith(prefix)).map(([s, ids]) => [s.slice(prefix.length), ids.map(i => `\`${i}\``).join(', ')] as const)
const oldSections = Object.entries(docs.tree.anciens_liens).map(([anchor, id]) => `### #${anchor}\n\nL’ancien lien mène à « ${docs.nodes.get(id)!.title.fr} » (\`${path(id)}\`).\n\n${table(['Sujet', 'Pages'], from(`site:${anchor}/`).map(([s, p]) => row(s === '(intro)' ? 'Introduction' : s, p)))}`)
const guide = (prefix: string) => table(['Titre', 'Pages'], from(prefix).map(([s, p]) => row(s, p)))

// ---------- routes ----------
const where = new Map(nodes.flatMap(n => n.ops.map(o => [`${o.methode} ${o.chemin}`, `\`${n.id}\`, \`#${o.ancre}\``] as const)))
const routes = Object.entries(docs.routes)
const routeRows = routes.map(([r, x]) => row(`\`${r}\``, x.cat, x.exclue ? 'exclue' : 'documentée', where.get(r) ?? `raison « ${x.exclue} »`))
const count = (f: (r: [string, (typeof docs.routes)[string]]) => boolean) => routes.filter(f).length

const articles = nodes.filter(n => n.section)
const written = (l: string) => nodes.filter(n => source(n.id, l)).length
writeFileSync(`${here}matrice.md`, `# Matrice de suivi de la documentation

Fichier produit par \`node docs/documentation/matrice.ts\` à partir de \`web/documentation\` et de [suivi.yaml](suivi.yaml). Ne le modifiez pas
à la main. Les codes E1, E2… renvoient à [ecarts.md](ecarts.md), la suite du chantier est dans [passation.md](passation.md).

- **Pages** : ${sections.length} rubriques, ${articles.length - 1} articles et la page Rapport, qui garde son adresse. Textes écrits : ${LANGS.map(l => `${l} ${written(l)}`).join(', ')}.
- **Langues ouvertes** : ${docs.langs.join(', ')}. Les autres gardent l’ancienne page à \`/<langue>/documentation\`. L’adresse d’un article y mène à la section indiquée dans la colonne « Ancienne section ».
- **Images** : ${nodes.filter(n => images(n.id)).length} pages en ont, ${Object.values(notes).filter(n => n.illustrer).length} propositions pour l’étape 3.
- **Routes** : ${routes.length}, dont ${count(([, x]) => !x.exclue)} documentées et ${count(([, x]) => !!x.exclue)} exclues avec leur raison (${['publique', 'authentifiee', 'administrative', 'interne'].map(c => `${c} ${count(([, x]) => x.cat === c)}`).join(', ')}).

Colonnes : « Public » indique à qui la page s’adresse, sans exprimer un droit. Les droits de chaque appel sont dans \`routes.yaml\`.
« Sources » reprend les préfixes de l’arborescence : \`site:\` pour l’ancienne page, \`admin:\` pour ADMIN.md, \`install:\` pour INSTALL.md.
« Essais » ne cite que ce qui a été exécuté ou mesuré, en plus de la comparaison de chaque texte avec le code. « Tests » ne cite que
les tests propres à une page : \`web/tests/documentation.test.ts\` contrôle toutes les pages, leurs liens et la liste des routes.

## Pages

${pageTables.join('\n\n')}

## Anciennes sections de la page unique

${oldSections.join('\n\n')}

## Titres d’ADMIN.md et d’INSTALL.md

Ces deux guides restent dans le dépôt. Les pages du site reprennent leurs sujets et y renvoient pour le reste.

### ADMIN.md

${guide('admin:')}

### INSTALL.md

${guide('install:')}

## Routes de l’API

${table(['Route', 'Catégorie', 'Statut', 'Page et ancre, ou raison'], routeRows)}

### Raisons des exclusions

${table(['Raison', 'Explication'], Object.entries(docs.reasons).map(([k, v]) => row(k, v)))}
`)
console.log(`matrice.md : ${nodes.length} pages, ${uses.size} sources, ${routes.length} routes${docs.errors.length ? `\n${docs.errors.length} erreur(s) de contenu :\n${docs.errors.join('\n')}` : ''}`)
