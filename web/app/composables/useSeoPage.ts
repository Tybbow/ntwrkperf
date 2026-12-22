import type { MaybeRefOrGetter } from 'vue'

/**
 * Balises de référencement d'une page publique : titre, description, adresse canonique (sans les paramètres d'affichage
 * ?vue=, ?range=, ?page=… qui créeraient des doublons) et aperçu de partage (Open Graph, Twitter).
 * L'adresse absolue vient de PUBLIC_URL ; sans adresse publique (essai local), canonique et adresses de partage sont omises.
 */
export function useSeoPage(page: { title: MaybeRefOrGetter<string>; description: MaybeRefOrGetter<string>; path: MaybeRefOrGetter<string> }) {
  // Lue ici, au démarrage du composant : les balises <head> sont évaluées plus tard, hors du contexte de Nuxt.
  const config = useRuntimeConfig()
  const { localeProperties } = useI18n()
  const localePath = useLocalePath()
  const failed = usePageFailed()
  const origin = computed(() => {
    const u = String(config.public.siteUrl ?? '').trim().replace(/\/+$/, '')
    return /^https?:\/\//.test(u) && !/localhost|127\.0\.0\.1/.test(u) ? u : ''
  })
  // L'adresse d'une page est celle de sa langue (/fr/…, /en/…) : chaque langue a sa canonique, reliées entre elles par hreflang.
  const abs = (p: string) => (origin.value ? `${origin.value}${localePath(p)}` : undefined)
  const title = () => toValue(page.title)
  const description = () => toValue(page.description)
  useSeoMeta({
    title, description,
    ogTitle: title, ogDescription: description, ogType: 'website', ogSiteName: 'ntwrkperf', ogLocale: () => localeProperties.value.language?.replace('-', '_'),
    ogUrl: () => abs(toValue(page.path)), ogImage: () => (origin.value ? `${origin.value}/og.png` : undefined),
    twitterCard: 'summary_large_image', twitterTitle: title, twitterDescription: description, twitterImage: () => (origin.value ? `${origin.value}/og.png` : undefined),
  })
  useHead(() => ({ link: origin.value && !failed() ? [{ rel: 'canonical', href: abs(toValue(page.path))! }] : [] }))
}
