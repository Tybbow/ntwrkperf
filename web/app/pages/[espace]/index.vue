<script setup lang="ts">
// Tableau de bord de l'administration : en cinq secondes, la collecte fonctionne-t-elle, quels services demandent une
// intervention, quelles URL sont en maintenance. Une seule lecture côté serveur (GET /api/admin/dashboard) porte toutes les
// sections ; les blocs sont des composants du dossier components/dash. Les anomalies présentes passent avant l'historique. Les listes sont
// dans des volets fermés (DashFold), dont la ligne dit s'il y a quelque chose à voir.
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

</script>

<template>
  <div class="dash">
    <div class="head"><DashHeader :loaded-at="board.loadedAt.value" /></div>
    <div v-if="board.failed.value.includes('collection')" class="full"><DashRetry section="collection" :kept="!!collection" /></div>
    <div v-if="collection" class="full warn"><DashWarning /></div>
    <LoadingSpinner v-if="board.loading.value && !board.data.value" class="full" />
    <template v-else>
      <div class="sum"><DashSummary /></div>
      <div class="folds">
        <DashIncidents />
        <DashSide />
        <DashRecent />
      </div>
      <div class="hist"><DashActivity /></div>
      <div class="ops"><DashOps /></div>
    </template>
  </div>
</template>

<style scoped>
.dash { display: grid; grid-template-columns: minmax(0, 1fr); gap: 22px; }
.head, .full, .sum, .folds, .hist, .ops { grid-column: 1 / -1; }
.folds { display: grid; gap: 10px; min-width: 0; }
/* Mobile : la collecte (en-tête) et les volets (incidents, maintenances) d'abord, puis la synthèse. */
@media (max-width: 640px) {
  .head { order: 0; } .full { order: 1; } .folds { order: 2; } .sum { order: 3; } .hist { order: 4; } .ops { order: 5; }
}
</style>
