<script setup lang="ts">
import type { DomainSummary, GroupIncident, Incident, Monitor } from '~/utils/types'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { now } = useLiveState()
const { range, label: rangeLabel, carry } = useRange()
const FILTERS = [
  { value: 'open', label: 'inc.fOpen' },
  { value: 'resolved', label: 'inc.fResolved' },
  { value: '', label: 'inc.fAll' },
]
const status = computed(() => {
  const s = route.query.status
  if (s === 'all') return ''
  return typeof s === 'string' && FILTERS.some(f => f.value === s) ? s : 'open'
})
// Filtre par domaine (?domain=ID) ; la période est celle du sélecteur de l'en-tête.
const { data: domains } = useApi<DomainSummary[]>('/api/domains')
const domainId = computed(() => String(route.query.domain ?? ''))
const { data, error, refresh } = useApi<Incident[]>('/api/incidents', {
  query: computed(() => ({ status: status.value || undefined, domain_id: domainId.value || undefined, range: range.value })), exact: true,
})
// Pannes et lenteurs de groupes entiers (voir Administration > Groupes). Elles ne dépendent pas du filtre de domaine.
const { data: groupData, refresh: refreshGroups } = useApi<GroupIncident[]>('/api/groups/incidents', {
  query: computed(() => ({ status: status.value || undefined, range: range.value })), exact: true,
})
// URL en échec dont l'incident n'est pas encore ouvert (ou dont les alertes sont coupées) : rouges partout ailleurs,
// elles doivent apparaître ici aussi, sinon la page dit « rien » au moment où l'on vient vérifier.
const { data: monitors, refresh: refreshMonitors } = useApi<Monitor[]>('/api/monitors')
const pending = computed(() => status.value === 'resolved' ? [] : (monitors.value ?? [])
  .filter(m => outageStage(m) && (!domainId.value || m.domain_id === domainId.value)))
useLive(refresh, refreshMonitors, refreshGroups)
useSeoPage({
  title: () => t('inc.seoTitle'),
  description: () => t('inc.seoDescription'),
  path: '/incidents',
})

function setStatus(v: string) {
  router.replace({ query: { ...route.query, status: v === 'open' ? undefined : v || 'all' } })
}
function setDomain(e: Event) {
  const v = (e.target as HTMLSelectElement).value
  router.replace({ query: { ...route.query, domain: v || undefined } })
}
function groupDuration(i: GroupIncident) {
  const end = i.resolved_at ? new Date(i.resolved_at).getTime() : now.value
  return fmtDuration(i.started_at, end)
}
// Un incident de lenteur se clôt aussi quand le périmètre de la mesure change : ce n'est pas un retour à la normale constaté.
const stateKey = (i: Incident | GroupIncident) => (!i.resolved_at ? 'inc.stateOpen' : i.closed_reason ? 'inc.stateClosed' : 'inc.stateResolved')
const closedNote = (i: Incident | GroupIncident) => (i.closed_reason ? t(i.closed_reason === 'suspended' ? 'inc.closedSuspended' : 'inc.closedScope') : undefined)
function duration(i: Incident) {
  const end = i.resolved_at ? new Date(i.resolved_at).getTime() : now.value
  return fmtDuration(i.started_at, end)
}
</script>

<template>
  <div>
    <h1 class="headline">{{ t('inc.title') }}</h1>
    <div class="filters">
      <div class="pills" role="group" :aria-label="t('inc.filterLabel')">
        <button v-for="f in FILTERS" :key="f.label" type="button" :aria-pressed="status === f.value" @click="setStatus(f.value)">{{ t(f.label) }}</button>
      </div>
      <select class="domain" :aria-label="t('inc.filterDomain')" :value="domainId || ''" @change="setDomain">
        <option value="">{{ t('inc.allDomains') }}</option>
        <option v-for="d in domains" :key="d.id" :value="d.id">{{ d.name }}</option>
      </select>
    </div>

    <section v-if="pending.length" class="pending" aria-labelledby="pending-title">
      <h2 id="pending-title" class="pending-title">{{ t('inc.pendingTitle', { n: pending.length }, pending.length) }}</h2>
      <ul>
        <li v-for="m in pending" :key="m.id">
          <NuxtLinkLocale :to="{ path: `/monitors/${m.id}`, query: carry }" class="iname">{{ m.name }}</NuxtLinkLocale>
          <span class="muted small">{{ m.domain }}</span>
          <span class="down-t small">{{ failureCause(m.last_check) }}</span>
          <span class="muted small">{{ outageStage(m) }}</span>
        </li>
      </ul>
    </section>

    <section v-if="groupData?.length" class="groups" aria-labelledby="groups-title">
      <h2 id="groups-title" class="groups-title">{{ t('inc.groups') }}</h2>
      <table class="grid-table stack nohead">
        <thead><tr><th>{{ t('inc.colGroup') }}</th><th>{{ t('inc.colType') }}</th><th>{{ t('inc.colAffected') }}</th><th :title="t('inc.colStartHint')">{{ t('inc.colStart') }}</th><th class="r" :title="t('inc.colDurationHint')">{{ t('inc.colDuration') }}</th><th>{{ t('inc.colState') }}</th></tr></thead>
        <tbody>
          <tr v-for="g in groupData" :key="g.id">
            <td class="main-cell"><NuxtLinkLocale :to="{ path: '/domaines', query: { ...carry, groupe: g.group_id, affichage: 'domaines' } }" class="iname">{{ g.group_name }}</NuxtLinkLocale></td>
            <td class="nowrap"><span :class="g.kind === 'slow' ? 'deg-t' : 'down-t'">{{ g.kind === 'slow' ? t('dom.incidentSlow') : t('dom.incidentDown') }}</span></td>
            <td class="wide">{{ g.detail }}</td>
            <td class="muted nowrap half" :data-label="t('inc.colStart')"><LocalTime :iso="g.started_at" /></td>
            <td class="r num" :data-label="t('inc.colDuration')"><ClientOnly>{{ groupDuration(g) }}</ClientOnly></td>
            <td :data-label="t('inc.colState')"><span class="state" :class="g.resolved_at ? 'done' : 'live'" :title="closedNote(g)">{{ t(stateKey(g)) }}</span></td>
          </tr>
        </tbody>
      </table>
    </section>

    <LoadError v-if="error" :error="error" />
    <LoadingSpinner v-else-if="!data" />
    <table v-else-if="data.length" class="grid-table stack nohead">
      <thead><tr><th>URL</th><th>{{ t('inc.colType') }}</th><th>{{ t('inc.colDetail') }}</th><th :title="t('inc.colStartHint')">{{ t('inc.colStart') }}</th><th class="r" :title="t('inc.colDurationHint')">{{ t('inc.colDuration') }}</th><th>{{ t('inc.colState') }}</th></tr></thead>
      <tbody>
        <tr v-for="i in data" :key="i.id">
          <td class="main-cell">
            <NuxtLinkLocale :to="{ path: `/monitors/${i.monitor_id}`, query: carry }" class="iname">{{ i.monitor_name }}</NuxtLinkLocale>
            <div class="muted small">{{ i.domain }}</div>
          </td>
          <td class="nowrap"><span :class="i.kind === 'slow' ? 'deg-t' : 'down-t'">{{ i.kind === 'slow' ? t('dom.incidentSlow') : t('dom.incidentDown') }}</span></td>
          <td class="wide">{{ errorText(i.last_error) }}</td>
          <td class="muted nowrap half" :data-label="t('inc.colStart')"><LocalTime :iso="i.started_at" /></td>
          <td class="r num" :data-label="t('inc.colDuration')"><ClientOnly>{{ duration(i) }}</ClientOnly></td>
          <td :data-label="t('inc.colState')"><span class="state" :class="i.resolved_at ? 'done' : 'live'" :title="closedNote(i)">{{ t(stateKey(i)) }}</span></td>
        </tr>
      </tbody>
    </table>
    <!-- « Aucun incident » seulement si rien n'est affiché au-dessus (pannes en attente, incidents de groupe) -->
    <div v-else-if="!pending.length && !groupData?.length" class="empty">
      <strong>{{ t(status === 'open' ? (domainId ? 'inc.emptyOpenDomain' : 'inc.emptyOpen') : (domainId ? 'inc.emptyAllDomain' : 'inc.emptyAll'), { range: rangeLabel }) }}</strong>
      {{ t('inc.emptyHelp') }}
    </div>
  </div>
</template>

<style scoped>
.filters { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px; margin: 24px 0 32px; }
.pills { display: flex; gap: 8px; }
.domain {
  font: inherit; font-size: var(--step--1); color: var(--ink); background: var(--surface);
  border: 1px solid var(--line); border-radius: 999px; padding: 5px 12px; cursor: pointer;
}
.domain:hover { border-color: var(--ink-2); }
.filters button {
  font: inherit; font-size: var(--step--1); background: none; color: var(--ink-2);
  border: 1px solid var(--line); border-radius: 999px; padding: 5px 14px; cursor: pointer;
}
.pills button[aria-pressed='true'] { background: var(--ink); border-color: var(--ink); color: var(--paper); }
.groups { margin: 0 0 32px; }
.groups-title { margin: 0 0 12px; font-size: var(--step-0); font-weight: 600; }
.pending { margin: 0 0 32px; padding: 16px 20px; border: 1px solid color-mix(in srgb, var(--down) 45%, var(--line)); border-radius: var(--radius); background: var(--down-soft); }
.pending-title { margin: 0 0 12px; font-size: var(--step-0); font-weight: 600; }
.pending ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 12px; }
.pending li { display: grid; gap: 2px; }
.iname { font-weight: 600; text-decoration: none; }
.iname:hover { text-decoration: underline; }
.small { font-size: var(--step--1); }
.down-t { color: var(--down); font-weight: 600; }
.deg-t { color: var(--degraded); font-weight: 600; }
.nowrap { white-space: nowrap; }
.state { font-weight: 600; }
.state.live { color: var(--down); }
.state.done { color: var(--up); }
/* Téléphone et tablette : les trois filtres se partagent la largeur, le choix du domaine dessous, sur les mêmes bords. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .filters { flex-direction: column; align-items: stretch; gap: 8px; margin: 16px 0 20px; }
  .pills { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .filters .pills button { min-height: 44px; padding: 4px 6px; }
  .domain { width: 100%; min-width: 0; min-height: 44px; text-align: center; text-align-last: center; }
  .groups, .pending { margin-bottom: 20px; }
  .stack td.half { grid-column: span 2; white-space: normal; }
  /* Le type a la moitié de la largeur : « Verlangsamung » tient sur un écran de 320 px. */
  .grid-table.stack td.main-cell { grid-column: 1 / span 2; }
  .grid-table.stack td.main-cell + td { grid-column: 3 / -1; text-align: right; }
  .empty { padding: 16px 0; margin: 0 auto; text-align: center; }
}
</style>
