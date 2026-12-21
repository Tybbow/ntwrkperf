<script setup lang="ts">
// Les derniers incidents résolus (URL et groupes). La durée est celle de l'incident, de son ouverture à sa résolution : les deux
// instants sont enregistrés, rien n'est supposé entre deux sondages.
const { t } = useI18n()
const dash = inject(dashKey)!
const list = computed(() => dash.data.value?.incidents?.recent)
const home = computed(() => useSite().home.value)
const to = (r: { kind: string; target_id: string }) => (r.kind === 'url' ? { path: `/monitors/${r.target_id}` } : { path: home.value, query: { groupe: r.target_id, affichage: 'domaines' } })
const label = (r: { kind: string; name: string; path?: string[] }) => (r.kind === 'group' ? r.path?.join(' › ') ?? r.name : r.name)
</script>

<template>
  <section class="rec" aria-labelledby="rec-h">
    <h3 id="rec-h" class="h">{{ t('adm.dash.recent.title') }}</h3>
    <ul v-if="list?.length">
      <li v-for="r in list" :key="`${r.kind}-${r.target_id}-${r.resolved_at}`">
        <NuxtLinkLocale prefetch-on="interaction" :to="to(r)" class="n">{{ label(r) }}</NuxtLinkLocale>
        <span v-if="r.domain" class="muted small">{{ r.domain }}</span>
        <span class="muted small">{{ t('adm.dash.recent.row', { ago: fmtAgo(r.resolved_at, dash.now.value), duration: fmtDuration(r.started_at, new Date(r.resolved_at).getTime()) }) }}</span>
      </li>
    </ul>
    <p v-else-if="list" class="muted small">{{ t('adm.dash.recent.none') }}</p>
  </section>
</template>

<style scoped>
.rec { min-width: 0; }
.h { margin: 0 0 8px; font: 600 var(--step-0) var(--font); }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
li { display: grid; gap: 0; padding-top: 8px; border-top: 1px solid var(--line-soft); }
.n { font-weight: 500; overflow-wrap: anywhere; }
.small { font-size: var(--step--1); }
</style>
