// Pages de la documentation : la mise en page, les adresses d'une autre langue et les liens de l'ancienne page.
// La documentation découpée en pages n'existe que dans les langues de l'arborescence (web/documentation). Dans les autres, l'ancienne
// page en anglais reste affichée : un lien vers un article y mène à la section qui traite du sujet.
import { addresses, langs } from '#build/documentation/index.mjs'

export default defineNuxtRouteMiddleware((to) => {
  const lang = to.path.split('/')[1] ?? '', open = langs.includes(lang), slug = String(to.params.article ?? '')
  const page = slug ? addresses.find(a => a.slugs[lang] === slug) ?? addresses.find(a => Object.values(a.slugs).includes(slug)) : undefined
  if (slug && !open) return navigateTo({ path: `/${lang}/documentation`, hash: page?.anchor ? `#${page.anchor}` : '' }, { replace: true })
  if (page && page.slugs[lang] !== slug) return navigateTo({ path: `/${lang}/documentation/${page.slugs[lang]}`, hash: to.hash }, { replace: true })
  // Ancien lien suivi dans le site. Le serveur ne reçoit pas l'ancre d'une adresse ouverte directement : la page déjà rendue s'affiche,
  // puis pages/documentation/index.vue suit le lien.
  const target = open && !useNuxtApp().isHydrating && to.path.endsWith('/documentation') ? docsOldAnchor(to.hash, lang) : undefined
  if (target) return navigateTo(target, { replace: true })
  setPageLayout(open ? 'documentation' : 'default')
})
