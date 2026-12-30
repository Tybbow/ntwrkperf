<script setup lang="ts">
// Accueil de la documentation : la recherche, les tâches fréquentes et les rubriques (web/documentation, voir modules/documentation).
// Page statique : aucun appel à l'API. Dans les langues que la documentation ne couvre pas encore, l'ancienne page en anglais reste
// affichée. L'allemand, l'espagnol et le portugais ajoutent une phrase qui le dit.
import { pages } from '#build/documentation/index.mjs'

definePageMeta({ middleware: 'docs' })
useDocsFocus()
const { locale, t } = useI18n()
const home = shallowRef(await pages[locale.value]?.accueil?.())
const search = useDocsSearch()

useSeoPage({
  title: () => home.value ? 'Documentation · ntwrkperf' : 'Documentation: measurements, charts and API · ntwrkperf',
  description: () => home.value?.description
    ?? 'How to read the per-phase measurements (DNS, connection, TLS, TTFB, download), the states, incidents and email alerts, and how to use the API.',
  path: '/documentation',
})

// Ancien lien ouvert directement (/fr/documentation#gestion) : l'adresse est remplacée, l'historique ne gagne pas d'étape.
const route = useRoute()
onMounted(() => {
  const target = home.value && docsOldAnchor(route.hash, locale.value)
  if (target) void navigateTo(target, { replace: true })
})
</script>

<template>
  <main v-if="home" id="contenu" class="docs-main docs-home">
    <h1 ref="title" tabindex="-1">{{ home.title }}</h1>
    <p class="docs-lead">{{ home.description }}</p>
    <button type="button" class="docs-search-btn" aria-haspopup="dialog" @click="search = true"><DocsIcon name="search" /><span>{{ t('docs.search') }}</span><kbd>/</kbd></button>
    <h2>{{ t('docs.tasks') }}</h2>
    <ul class="docs-tasks"><li v-for="p in home.tasks" :key="p.path"><NuxtLink :to="p.path">{{ p.title }}</NuxtLink></li></ul>
    <h2>{{ t('docs.sections') }}</h2>
    <div class="docs-grid">
      <section v-for="s in home.sections" :key="s.path">
        <h3><NuxtLink :to="s.path">{{ s.title }}</NuxtLink></h3>
        <p>{{ s.description }}</p>
        <ul><li v-for="p in s.pages" :key="p.path"><NuxtLink :to="p.path">{{ p.title }}</NuxtLink></li></ul>
      </section>
    </div>
  </main>
  <div v-else>
    <p v-if="locale !== 'en'" class="muted" :lang="locale" role="note">{{ t('doc.englishOnly') }}</p>
    <LazyDocumentationEn />
  </div>
</template>
