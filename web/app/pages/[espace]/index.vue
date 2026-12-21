<script setup lang="ts">
// Tableau de bord de l'administration : en cinq secondes, la collecte fonctionne-t-elle, quels services demandent une
// intervention, quelles URL sont en maintenance. Une seule lecture côté serveur (GET /api/admin/dashboard) porte toutes les
// sections ; les blocs sont des composants du dossier components/dash. Les anomalies présentes passent avant l'historique.
// Les liens du tableau de bord ne préchargent leur destination qu'à l'interaction (prefetch-on) : à la visibilité, les fiches
// d'URL et leurs graphiques (plus de 600 Kio de JavaScript) arrivaient dès l'ouverture, avant toute demande.
const route = useRoute()
const root = computed(() => `/${String(route.params.espace)}`)
const { now } = useLiveState()
useHead({ title: () => `${tr('adm.dash.title')} · ${tr('adx.admin')} · ntwrkperf` })

const board = useAdminDashboard()
onMounted(() => board.refresh())
useLive(() => board.refresh())

// Les chiffres décrivent le présent tant que la collecte est en état. Sans réponse sur la collecte (lecture échouée), on ne le
// suppose pas : « Données anciennes », jamais un bilan rassurant fondé sur des valeurs périmées.
const collection = computed(() => board.data.value?.collection)
const fresh = computed(() => (collection.value ? collection.value.fresh : !board.failed.value.includes('collection')))
provide(dashKey, { data: board.data, failed: board.failed, retrying: board.retrying, now, root, fresh, refresh: board.refresh })

const items = computed(() => board.data.value?.incidents?.items.length ?? 0)
// Quand aucun incident n'est ouvert, les derniers rétablissements prennent la place de la liste (voir DashIncidents).
const recentApart = computed(() => items.value > 0 || !fresh.value)
</script>

<template>
  <div class="dash">
    <div class="head"><DashHeader :loaded-at="board.loadedAt.value" /></div>
    <div v-if="board.failed.value.includes('collection')" class="full"><DashRetry section="collection" :kept="!!collection" /></div>
    <div v-if="collection" class="full warn"><DashWarning /></div>
    <LoadingSpinner v-if="board.loading.value && !board.data.value" class="full" />
    <template v-else>
      <div class="sum"><DashSummary /></div>
      <div class="work"><DashIncidents /></div>
      <div class="side"><DashSide /></div>
      <div class="hist" :class="{ wide: !recentApart }"><DashActivity /></div>
      <div v-if="recentApart" class="rec"><DashRecent /></div>
      <div class="ops"><DashOps /></div>
    </template>
  </div>
</template>

<style scoped>
.dash { display: grid; grid-template-columns: repeat(12, minmax(0, 1fr)); gap: 22px 28px; }
.head, .full, .sum, .ops { grid-column: 1 / -1; }
.work { grid-column: span 8; }
.side { grid-column: span 4; }
.hist { grid-column: span 8; }
.hist.wide { grid-column: 1 / -1; }
.rec { grid-column: span 4; }
@media (max-width: 1100px) {
  .work, .side, .hist, .rec { grid-column: 1 / -1; }
}
/* Mobile : la collecte (en-tête), les incidents et les maintenances d'abord, puis la synthèse. */
@media (max-width: 640px) {
  .head { order: 0; } .full { order: 1; } .work { order: 2; } .side { order: 3; } .sum { order: 4; } .hist { order: 5; } .rec { order: 6; } .ops { order: 7; }
}
</style>
