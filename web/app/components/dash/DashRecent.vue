<script setup lang="ts">
// Les derniers incidents résolus (URL et groupes). La durée est celle de l'incident, de son ouverture à sa résolution : les deux
// instants sont enregistrés, rien n'est supposé entre deux sondages.
const { t } = useI18n()
const dash = inject(dashKey)!
const list = computed(() => dash.data.value?.incidents?.recent)
const to = (r: { kind: string; target_id: string }) => (r.kind === 'url' ? `${dash.root.value}/urls/${r.target_id}` : { path: `${dash.root.value}/groupes`, query: { groupe: r.target_id } })
const summary = computed(() => {
  if (!list.value) return dash.failed.value.includes('incidents') ? t('adm.dash.err.title') : '…'
  return list.value[0] ? t('adm.dash.fold.recent', { ago: fmtAgo(list.value[0].resolved_at, dash.now.value) }) : t('adm.dash.fold.recentNone')
})
const label = (r: { kind: string; name: string; path?: string[] }) => (r.kind === 'group' ? r.path?.join(' › ') ?? r.name : r.name)
</script>

<template>
  <DashFold id="retablissements" :title="t('adm.dash.recent.title')" :status="summary">
    <ul v-if="list?.length">
      <li v-for="r in list" :key="`${r.kind}-${r.target_id}-${r.resolved_at}`">
        <NuxtLink prefetch-on="interaction" :to="to(r)" class="n">{{ label(r) }}</NuxtLink>
        <span v-if="r.domain" class="muted small">{{ r.domain }}</span>
        <span class="muted small">{{ t('adm.dash.recent.row', { ago: fmtAgo(r.resolved_at, dash.now.value), duration: fmtDuration(r.started_at, new Date(r.resolved_at).getTime()) }) }}</span>
      </li>
    </ul>
    <p v-else-if="list" class="muted small">{{ t('adm.dash.recent.none') }}</p>
  </DashFold>
</template>

<style scoped>
ul { list-style: none; margin: 8px 0 0; padding: 0; display: grid; gap: 8px; }
li { display: grid; gap: 0; padding-top: 8px; border-top: 1px solid var(--line-soft); }
.n { font-weight: 500; overflow-wrap: anywhere; }
.small { font-size: var(--step--1); }
</style>
