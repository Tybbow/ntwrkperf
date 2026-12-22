<script setup lang="ts">
// Langue de la page (attribut lang), lien canonique et alternatives par langue (hreflang) pour les moteurs de recherche.
// Les adresses doivent être absolues : on les complète avec l'adresse publique du site (PUBLIC_URL) quand elle est connue.
const head = useLocaleHead({ dir: false, seo: true })
const base = String(useRuntimeConfig().public.siteUrl ?? '').trim().replace(/\/+$/, '')
const absolute = (href?: string) => (href && base && href.startsWith('/') ? `${base}${href}` : href)
const failed = usePageFailed()
useHead(() => ({
  htmlAttrs: { lang: head.value.htmlAttrs?.lang },
  link: (failed() ? [] : head.value.link ?? []).map(l => (l.rel === 'canonical' || l.rel === 'alternate' ? { ...l, href: absolute(l.href) } : l)),
  meta: (head.value.meta ?? []).map(m => (m.property === 'og:url' ? { ...m, content: absolute(m.content) } : m)),
}))
</script>

<template>
  <NuxtLayout>
    <NuxtPage />
  </NuxtLayout>
  <ToastStack />
</template>
