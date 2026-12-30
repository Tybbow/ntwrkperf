/// <reference types="node" />
// Documentation : ce module lit web/documentation à la construction et en fait des fichiers que les pages chargent à la demande
// (menu, une page par article, index de recherche). Rien n'est lu ni calculé pendant une visite.
import { join } from 'node:path'
import { addTemplate, addTypeTemplate, defineNuxtModule, useLogger } from 'nuxt/kit'
import { compileDocs } from './compile.ts'

export default defineNuxtModule({
  meta: { name: 'documentation' },
  setup(_, nuxt) {
    const dir = join(nuxt.options.rootDir, 'documentation')
    const { errors, langs, tree, addresses, menu, pages, search } = compileDocs(dir, join(nuxt.options.rootDir, 'public'))
    if (errors.length) {
      const report = `Documentation : ${errors.length} erreur(s)\n- ${errors.join('\n- ')}`
      // Pendant l'écriture (nuxt dev), la page reste visible. Une erreur arrête la construction du site.
      if (!nuxt.options.dev && !nuxt.options._prepare) throw new Error(report)
      useLogger('documentation').warn(report)
    }
    nuxt.options.watch.push(dir)

    const json = (filename: string, data: unknown) => { addTemplate({ filename, write: true, getContents: () => `export default ${JSON.stringify(data)}\n` }) }
    const loader = (file: string) => `() => import('./${file}').then(m => m.default)`
    for (const lang of langs) {
      json(`documentation/${lang}/menu.mjs`, menu[lang])
      json(`documentation/${lang}/search.mjs`, search[lang])
      for (const [id, page] of Object.entries(pages[lang]!)) json(`documentation/${lang}/pages/${id}.mjs`, page)
    }
    addTemplate({
      filename: 'documentation/index.mjs', write: true,
      getContents: () => `export const langs = ${JSON.stringify(langs)}
export const addresses = ${JSON.stringify(addresses)}
export const oldAnchors = ${JSON.stringify(tree.anciens_liens)}
export const menus = { ${langs.map(l => `${l}: ${loader(`${l}/menu.mjs`)}`).join(', ')} }
export const searches = { ${langs.map(l => `${l}: ${loader(`${l}/search.mjs`)}`).join(', ')} }
export const pages = { ${langs.map(l => `${l}: {\n${Object.keys(pages[l]!).map(id => `  '${id}': ${loader(`${l}/pages/${id}.mjs`)}`).join(',\n')}\n}`).join(', ')} }
`,
    })
    // Types : à côté du fichier, sinon TypeScript les déduirait du contenu (et des seules langues présentes).
    addTemplate({
      filename: 'documentation/index.d.mts', write: true,
      getContents: () => `import type { DocsAddress, DocsMenuSection, DocsPage, DocsSearchIndex } from '../../shared/docs/types'
export const langs: string[]
export const addresses: DocsAddress[]
export const oldAnchors: Record<string, string>
export const menus: Record<string, () => Promise<DocsMenuSection[]>>
export const searches: Record<string, () => Promise<DocsSearchIndex>>
export const pages: Record<string, Record<string, () => Promise<DocsPage>>>
`,
    })
    addTypeTemplate({
      filename: 'types/documentation.d.ts',
      getContents: () => `declare module '#documentation/sitemap' {
  /** Chaque page de la documentation : son chemin dans les langues où elle existe. */
  const list: Array<Record<string, string>>
  export default list
}
`,
    }, { nuxt: true, nitro: true })

    // Rien n'est chargé d'avance : sinon chaque page du site, même de supervision, chargerait tous les articles, la recherche, la mise en
    // page et l'ancienne page anglaise. Dans le manifeste, un fichier écrit ici porte un nom encodé : « …/documentation%2Ffr%2Fpages%2Fp95.mjs ».
    nuxt.hook('build:manifest', (manifest) => {
      for (const [file, chunk] of Object.entries(manifest)) if (/\bdocumentation(\/|%2F).+\.mjs$|^(layouts\/documentation|middleware\/docs|components\/DocumentationEn)\.(vue|ts)$/.test(file)) chunk.prefetch = false
    })

    // Le plan du site (server/routes/sitemap.xml.ts) lit les adresses des articles.
    const list = addresses.map(a => langs.map(l => pages[l]![a.id]).find(Boolean)?.paths ?? {})
    nuxt.hook('nitro:config', (config) => {
      config.virtual ??= {}
      config.virtual['#documentation/sitemap'] = `export default ${JSON.stringify(list)}`
    })
  },
})
