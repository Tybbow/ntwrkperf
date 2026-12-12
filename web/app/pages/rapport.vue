<script setup lang="ts">
// Rapport : récupérer les données de l'API (domaines, URL, disponibilité, mesures) et en faire un rapport Power BI.
// Page statique : aucun appel à l'API. Le texte existe en français et en anglais (composants RapportFr et RapportEn) :
// l'allemand, l'espagnol et le portugais affichent la version anglaise avec une phrase qui le dit.
const { locale, t } = useI18n()
const french = computed(() => locale.value === 'fr')

useSeoPage({
  title: () => french.value
    ? 'Rapport : récupérer les données et construire un rapport Power BI · ntwrkperf'
    : 'Report: get the data and build a Power BI report · ntwrkperf',
  description: () => french.value
    ? 'Deux scripts, Python et PowerShell, pour récupérer par l\'API les domaines, les URL, la disponibilité et les mesures de la veille et du mois précédent, en CSV, puis les utiliser dans Power BI.'
    : 'Two scripts, Python and PowerShell, that fetch the domains, URLs, availability and measurements of yesterday and last month through the API as CSV, then use them in Power BI.',
  path: '/rapport',
})
</script>

<template>
  <div>
    <p v-if="locale !== 'fr' && locale !== 'en'" class="muted" :lang="locale" role="note">{{ t('doc.englishOnly') }}</p>
    <RapportFr v-if="french" />
    <RapportEn v-else />
  </div>
</template>
