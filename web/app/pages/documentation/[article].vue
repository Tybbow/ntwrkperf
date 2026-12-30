<script setup lang="ts">
// Une page de la documentation : un article, une rubrique, ou « Page introuvable » (code 404). Le texte est écrit à la construction
// (modules/documentation) et chargé seul : une page ne porte ni le menu complet, ni les autres articles.
import { addresses, pages } from '#build/documentation/index.mjs'

definePageMeta({ middleware: 'docs' })
useDocsFocus()
const route = useRoute()
const { locale, t } = useI18n()
const lang = locale.value, slug = String(route.params.article)
const id = addresses.find(a => a.slugs[lang] === slug)?.id
const page = await pages[lang]?.[id ?? '']?.()

if (!page && import.meta.server) setResponseStatus(useRequestEvent()!, 404)
if (!page && import.meta.client) { // pas d'adresse canonique (voir usePageFailed)
  const failed = useState('page-failed', () => false)
  failed.value = true
  onScopeDispose(() => { failed.value = false })
}
useSeoPage({ title: `${page?.tab ?? page?.title ?? t('docs.notFound')} · ntwrkperf`, description: page?.description ?? t('docs.notFoundText'), path: `/documentation/${slug}` })
// Le choix d'une autre langue garde l'adresse de l'article : middleware/docs.ts mène à la même page dans cette langue.
usePagePaths().value = { path: route.path, paths: page?.paths ?? {} }

const search = useDocsSearch(), toc = page?.toc ?? [], active = useDocsActive(toc)
</script>

<template>
  <main id="contenu" class="docs-main" :class="page?.kind === 'article' ? 'docs-article' : 'docs-wide'">
    <template v-if="page">
      <nav :aria-label="t('docs.breadcrumb')">
        <ol class="docs-crumbs">
          <li><NuxtLink :to="`/${lang}/documentation`">{{ t('nav.documentation') }}</NuxtLink></li>
          <li v-for="c in page.crumbs" :key="c.path"><NuxtLink :to="c.path">{{ c.title }}</NuxtLink></li>
          <li v-if="page.group">{{ page.group }}</li>
        </ol>
      </nav>
      <h1 ref="title" tabindex="-1">{{ page.title }}</h1>
    </template>

    <template v-if="page?.kind === 'article'">
      <p class="docs-info"><span v-if="page.access">{{ t('docs.for') }} <b>{{ t(`docs.access.${page.access}`) }}</b></span><span>{{ t('docs.checked', { v: page.checked }) }}</span></p>
      <details v-if="toc.length > 1" class="docs-toc-inline"><summary>{{ t('docs.onThisPage') }}</summary><DocsToc :toc="toc" :active="active" /></details>
      <DocsProse :html="page.html!" />
      <section v-if="page.see?.length" class="docs-see"><h2>{{ t('docs.seeAlso') }}</h2><ul><li v-for="p in page.see" :key="p.path"><NuxtLink :to="p.path">{{ p.title }}</NuxtLink></li></ul></section>
      <nav class="docs-next" :aria-label="`${t('docs.prev')}, ${t('docs.next')}`">
        <NuxtLink v-if="page.prev" :to="page.prev.path"><small>{{ t('docs.prev') }}</small>{{ page.prev.title }}</NuxtLink>
        <NuxtLink v-if="page.next" :to="page.next.path" class="after"><small>{{ t('docs.next') }}</small>{{ page.next.title }}</NuxtLink>
      </nav>
    </template>

    <template v-else-if="page">
      <p class="docs-lead">{{ page.description }}</p>
      <button v-if="page.search" type="button" class="docs-search-btn" aria-haspopup="dialog" @click="search = true"><DocsIcon name="search" /><span>{{ t('docs.search') }}</span><kbd>/</kbd></button>
      <DocsProse v-if="page.html" :html="page.html" />
      <template v-if="page.start?.length">
        <h2>{{ t('docs.start') }}</h2>
        <ol><li v-for="p in page.start" :key="p.path"><NuxtLink :to="p.path">{{ p.title }}</NuxtLink></li></ol>
        <h2>{{ t('docs.articles') }}</h2>
      </template>
      <template v-for="(list, i) in page.lists" :key="i">
        <h2 v-if="list.title">{{ list.title }}</h2>
        <ul class="docs-list"><li v-for="p in list.pages" :key="p.path"><NuxtLink :to="p.path">{{ p.title }}</NuxtLink><p>{{ p.description }}</p></li></ul>
      </template>
    </template>

    <template v-else>
      <h1 ref="title" tabindex="-1">{{ t('docs.notFound') }}</h1>
      <p class="docs-lead">{{ t('docs.notFoundText') }}</p>
      <button type="button" class="btn" aria-haspopup="dialog" @click="search = true">{{ t('docs.search') }}</button>
    </template>
  </main>
  <aside v-if="page?.kind === 'article' && toc.length > 1" class="docs-toc">
    <nav aria-labelledby="docs-toc-title"><h2 id="docs-toc-title">{{ t('docs.onThisPage') }}</h2><DocsToc :toc="toc" :active="active" /></nav>
  </aside>
</template>
