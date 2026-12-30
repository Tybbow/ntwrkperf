<script setup lang="ts">
import { DEFAULT_LOCALE } from '#shared/locales'

// Langue de la page (attribut lang), lien canonique et alternatives par langue (hreflang) pour les moteurs de recherche.
// Les adresses doivent être absolues : on les complète avec l'adresse publique du site (PUBLIC_URL) quand elle est connue.
const head = useLocaleHead({ dir: false, seo: true })
const base = String(useRuntimeConfig().public.siteUrl ?? '').trim().replace(/\/+$/, '')
const absolute = (href?: string) => (href && base && href.startsWith('/') ? `${base}${href}` : href)
const failed = usePageFailed()
// Un article de la documentation n'existe pas dans toutes les langues, et son adresse change avec elles : il donne ses alternatives.
const route = useRoute()
const page = usePagePaths()
const paths = computed(() => (page.value?.path === route.path ? page.value.paths : undefined))
const own = (tag = '') => paths.value?.[tag === 'x-default' ? DEFAULT_LOCALE : tag.split(/[-_]/)[0]!]
useHead(() => ({
  htmlAttrs: { lang: head.value.htmlAttrs?.lang },
  link: (failed() ? [] : head.value.link ?? []).filter(l => l.rel !== 'alternate' || !paths.value || own(l.hreflang))
    .map(l => (l.rel === 'alternate' ? { ...l, href: absolute(own(l.hreflang) ?? l.href) } : l.rel === 'canonical' ? { ...l, href: absolute(l.href) } : l)),
  meta: (head.value.meta ?? []).filter(m => m.property !== 'og:locale:alternate' || !paths.value || own(m.content)).map(m => (m.property === 'og:url' ? { ...m, content: absolute(m.content) } : m)),
}))
</script>

<template>
  <NuxtLayout>
    <NuxtPage />
  </NuxtLayout>
  <ToastStack />
</template>
