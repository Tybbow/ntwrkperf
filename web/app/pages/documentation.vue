<script setup lang="ts">
// Documentation de l'outil : fonctionnement, mesures, lecture des écrans et gestion des URL.
// Page statique : aucun appel à l'API. Le texte existe en français et en anglais (composants DocumentationFr et DocumentationEn) :
// l'allemand, l'espagnol et le portugais affichent la version anglaise avec une phrase qui le dit.
const { locale, t } = useI18n()
const french = computed(() => locale.value === 'fr')

useSeoPage({
  title: () => french.value
    ? 'Documentation : mesures, graphiques et API · ntwrkperf'
    : 'Documentation: measurements, charts and API · ntwrkperf',
  description: () => french.value
    ? 'Comment lire les mesures par phase (DNS, connexion, TLS, TTFB, téléchargement), les états, les incidents et les alertes par mail, et comment utiliser l\'API.'
    : 'How to read the per-phase measurements (DNS, connection, TLS, TTFB, download), the states, incidents and email alerts, and how to use the API.',
  path: '/documentation',
})
</script>

<template>
  <div>
    <p v-if="locale !== 'fr' && locale !== 'en'" class="muted" :lang="locale" role="note">{{ t('doc.englishOnly') }}</p>
    <DocumentationFr v-if="french" />
    <DocumentationEn v-else />
  </div>
</template>
