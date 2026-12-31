// Pour essayer dans node un module de app/utils écrit pour Nuxt : ses imports n'ont pas d'extension, et `tr`, `langTag`… sont importés
// tout seuls. À importer en premier ; le module testé l'est ensuite avec `await import(…)`.
import { readFileSync } from 'node:fs'
import { registerHooks } from 'node:module'

registerHooks({
  resolve: (name, context, next) => next(/^\.\/\w+$/.test(name) && context.parentURL?.includes('/app/utils/') ? `${name}.ts` : name, context),
})

type Tree = { [k: string]: string | Tree }
const fr = JSON.parse(readFileSync(new URL('../i18n/locales/fr.json', import.meta.url), 'utf8')) as Tree

/** Un texte français du site, avec ses valeurs ; un nombre en troisième choisit le singulier ou le pluriel. Une clé absente est une erreur. */
export function tr(key: string, values: Record<string, unknown> = {}, count?: number): string {
  const text = key.split('.').reduce<string | Tree | undefined>((t, k) => (typeof t === 'object' ? t[k] : undefined), fr)
  if (typeof text !== 'string') throw new Error(`texte absent : ${key}`)
  const forms = text.split(' | ')
  return (forms.length > 1 ? forms[count !== undefined && Math.abs(count) < 2 ? 0 : 1]! : text).replace(/\{(\w+)\}/g, (_, k: string) => {
    if (!(k in values)) throw new Error(`${key} : valeur {${k}} absente`)
    return String(values[k])
  })
}

export const site = { value: null as { proxy_display?: string } | null }
Object.assign(globalThis, { tr, langTag: () => 'fr-FR', curLocale: () => 'fr', useState: () => site })

/** Espaces insécables ramenées à des espaces, pour comparer un texte. */
export const plain = (s: string) => s.replace(/[\u00a0\u202f]/g, ' ')
