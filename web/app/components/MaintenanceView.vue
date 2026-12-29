<script setup lang="ts">
// Les maintenances d'une URL : ce qui est en cours, ce qui vient, les programmations et l'historique. Rien de ce qui a
// commencé ne se réécrit : on peut seulement le terminer plus tôt. La même page sert à l'administration et à « Mes URL »
// (`account`) : seuls changent l'API appelée, le retour et le titre.
import type { MaintenancePage, MaintenanceSeries, Occurrence } from '~/utils/types'

const props = defineProps<{ monitorId: string; back: string; backLabel: string; account?: boolean }>()
const { t } = useI18n()
const api = props.account ? accountApi : useAdmin().api
const { data, error, refresh } = props.account
  ? useFetch<MaintenancePage>(() => `/api/monitors/${props.monitorId}/maintenance`, { server: false, lazy: true })
  : useAdminData<MaintenancePage>(() => `monitors/${props.monitorId}/maintenance`)
const { now } = useLiveState()
useLive(refresh)
useHead({ title: computed(() => `${t('maint.title', { name: data.value?.monitor.name ?? '' })}${props.account ? '' : ' · Administration'} · ntwrkperf`) })

const base = computed(() => `monitors/${props.monitorId}/maintenance`)
const seriesById = computed(() => new Map((data.value?.series ?? []).map(s => [s.id, s])))
const zoneOf = (o: Occurrence) => seriesById.value.get(o.series_id)?.timezone ?? Intl.DateTimeFormat().resolvedOptions().timeZone
const recurring = (o: Occurrence) => (seriesById.value.get(o.series_id)?.rule.kind ?? 'once') !== 'once'
const when = (o: Occurrence) => `${fmtZoned(o.starts_at, zoneOf(o))} → ${fmtZoned(o.ends_at, zoneOf(o))} (${zoneOf(o)})`
// Les programmations récurrentes qui ont encore une suite, ou qui sont suspendues.
const programmed = computed(() => (data.value?.series ?? []).filter(s => s.rule.kind !== 'once' && (s.next || s.suspended_at)))
const nothing = computed(() => !!data.value && !data.value.active.length && !data.value.upcoming.length && !programmed.value.length)

// ---- formulaire ----
const creating = ref(false)
const editing = ref<{ series: MaintenanceSeries; occurrence: Occurrence } | null>(null)
const open = computed(() => creating.value || !!editing.value)
function edit(o: Occurrence) {
  const series = seriesById.value.get(o.series_id)
  if (!series) return
  creating.value = false
  editing.value = { series, occurrence: o }
}
function close() {
  creating.value = false
  editing.value = null
}
const { toast } = useToasts()
async function saved() {
  close()
  toast({ kind: 'ok', title: t('maint.saved') })
  await refresh()
}

// ---- actions ----
const busy = ref(false)
const failure = ref('')
async function act(path: string, options: Record<string, unknown>) {
  busy.value = true
  failure.value = ''
  try {
    await api(path, options)
    await refresh()
  } catch (e) {
    failure.value = maintenanceError(apiError(e))
  } finally {
    busy.value = false
  }
}
const stop = (o: Occurrence) => act(`${base.value}/${o.series_id}/stop`, { method: 'POST' })
const skip = (o: Occurrence) => act(`${base.value}/${o.series_id}/occurrences/${Math.floor(Date.parse(o.original_start) / 1000)}`, { method: 'PATCH', body: { skip: true } })
const cancel = (seriesId: string, from?: string) => act(`${base.value}/${seriesId}${from ? `?from=${encodeURIComponent(from)}` : ''}`, { method: 'DELETE' })
const suspend = (s: MaintenanceSeries, on: boolean) => act(`${base.value}/${s.id}/${on ? 'suspend' : 'resume'}`, { method: 'POST' })

// ---- historique, page par page ----
const older = ref<Occurrence[]>([])
const cursor = ref<MaintenancePage['history_next'] | undefined>(undefined)
const next = computed(() => (cursor.value === undefined ? data.value?.history_next : cursor.value))
const history = computed(() => [...(data.value?.history ?? []), ...older.value])
async function more() {
  if (!next.value) return
  busy.value = true
  failure.value = ''
  try {
    const page = await api<MaintenancePage>(base.value, { query: next.value })
    older.value.push(...page.history)
    cursor.value = page.history_next
  } catch (e) {
    failure.value = apiError(e)
  } finally {
    busy.value = false
  }
}
const stateOf = (o: Occurrence) => occurrenceState(o, now.value)
</script>

<template>
  <div>
    <BackLink :to="back" :label="backLabel" />
    <p v-if="error" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <header class="head">
        <div>
          <h1 class="headline">{{ t('maint.title', { name: data.monitor.name }) }}</h1>
          <p class="muted target"><span class="method">{{ data.monitor.method }}</span> {{ readableUrl(data.monitor.url) }}</p>
          <p v-if="!data.monitor.enabled" class="paused-note">{{ t('maint.pausedNote') }}</p>
        </div>
        <button v-if="!open" type="button" class="btn primary" @click="creating = true">{{ t('maint.create') }}</button>
      </header>

      <p v-if="failure" class="err" role="alert">{{ failure }}</p>
      <MaintenanceForm
        v-if="open" :key="editing ? `${editing.series.id}-${editing.occurrence.original_start}` : 'new'" :monitor-id="data.monitor.id" :account="account"
        :target="`${data.monitor.method} ${readableUrl(data.monitor.url)}`" :edit="editing" @saved="saved" @cancel="close"
      />

      <p v-if="nothing && !open" class="empty"><strong>{{ t('maint.empty') }}</strong></p>

      <section v-if="data.active.length" aria-labelledby="h-active">
        <h2 id="h-active" class="section-title">{{ t('maint.active') }}</h2>
        <ul class="list">
          <li v-for="o in data.active" :key="`${o.series_id}-${o.original_start}`" class="item live">
            <div class="what">
              <p class="name"><span class="sq" aria-hidden="true" />{{ o.name }}</p>
              <p>{{ t(`maint.mode.${o.mode}`) }}</p>
              <p class="muted">{{ t('maint.endsAt', { time: fmtZoned(o.ends_at, zoneOf(o)), zone: zoneOf(o) }) }}</p>
              <p v-if="o.note" class="note">{{ o.note }}</p>
            </div>
            <div class="acts">
              <ConfirmAction :ask="t('maint.stopAsk')" :confirm="t('maint.stop')" :disabled="busy" @confirm="stop(o)">{{ t('maint.stop') }}</ConfirmAction>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="data.upcoming.length" aria-labelledby="h-next">
        <h2 id="h-next" class="section-title">{{ t('maint.upcoming') }}</h2>
        <ul class="list">
          <li v-for="o in data.upcoming" :key="`${o.series_id}-${o.original_start}`" class="item">
            <div class="what">
              <p class="name">{{ o.name }}<span v-if="recurring(o)" class="tag">{{ t('maint.form.recurring') }}</span></p>
              <p class="num">{{ when(o) }}</p>
              <p class="muted">{{ t(`maint.mode.${o.mode}`) }}</p>
              <p v-if="o.note" class="note">{{ o.note }}</p>
            </div>
            <div class="acts">
              <button type="button" class="btn" :disabled="busy" @click="edit(o)">{{ adminLabels.urls.edit }}</button>
              <ConfirmAction v-if="recurring(o)" :ask="t('maint.skipAsk')" :confirm="t('maint.skip')" :disabled="busy" @confirm="skip(o)">{{ t('maint.skip') }}</ConfirmAction>
              <ConfirmAction v-else :ask="t('maint.cancelAsk')" :confirm="t('maint.cancel')" :disabled="busy" @confirm="cancel(o.series_id)">{{ t('maint.cancel') }}</ConfirmAction>
              <ConfirmAction v-if="recurring(o)" :ask="t('maint.cancelFromAsk')" :confirm="t('maint.cancelFrom')" :disabled="busy" @confirm="cancel(o.series_id, o.original_start)">{{ t('maint.cancelFrom') }}</ConfirmAction>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="programmed.length" aria-labelledby="h-series">
        <h2 id="h-series" class="section-title">{{ t('maint.series') }}</h2>
        <ul class="list">
          <li v-for="s in programmed" :key="s.id" class="item">
            <div class="what">
              <p class="name">{{ s.name }}<span v-if="s.suspended_at" class="tag">{{ t('maint.suspended') }}</span></p>
              <p>{{ ruleText(s.rule) }} <span class="muted">({{ s.timezone }})</span></p>
              <p class="muted">{{ t(`maint.mode.${s.mode}`) }}</p>
            </div>
            <div class="acts">
              <button v-if="s.suspended_at" type="button" class="btn" :disabled="busy" @click="suspend(s, false)">{{ t('maint.resume') }}</button>
              <ConfirmAction v-else :ask="t('maint.suspendAsk')" :confirm="t('maint.suspend')" :disabled="busy" @confirm="suspend(s, true)">{{ t('maint.suspend') }}</ConfirmAction>
              <ConfirmAction :ask="t('maint.cancelSeriesAsk')" :confirm="t('maint.cancelSeries')" :disabled="busy" @confirm="cancel(s.id)">{{ t('maint.cancelSeries') }}</ConfirmAction>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="history.length" aria-labelledby="h-history">
        <h2 id="h-history" class="section-title">{{ t('maint.history') }}</h2>
        <div class="scroll">
          <table class="grid-table stack nohead">
            <thead>
              <tr><th>{{ t('maint.col.name') }}</th><th>{{ t('maint.col.start') }}</th><th>{{ t('maint.col.end') }}</th><th>{{ t('maint.col.state') }}</th><th class="r">{{ t('maint.col.checks') }}</th></tr>
            </thead>
            <tbody>
              <tr v-for="o in history" :key="`${o.series_id}-${o.original_start}`">
                <td class="main-cell">{{ o.name }}<div class="muted small">{{ t(`maint.mode.${o.mode}`) }}</div></td>
                <td class="num half" :data-label="t('maint.col.start')">{{ fmtZoned(o.starts_at, zoneOf(o)) }}</td>
                <td class="num half" :data-label="t('maint.col.end')">
                  {{ fmtZoned(o.ended_at ?? o.ends_at, zoneOf(o)) }}
                  <div v-if="o.ended_at" class="muted small">{{ t('maint.plannedEnd', { time: fmtZoned(o.ends_at, zoneOf(o)) }) }}</div>
                </td>
                <td :data-label="t('maint.col.state')">{{ t(`maint.state.${stateOf(o)}`) }}</td>
                <td class="r num" :data-label="t('maint.col.checks')">
                  <span v-if="o.status !== 'planned'" class="muted">—</span>
                  <span v-else-if="o.checks < 0" class="muted">{{ t('maint.purged') }}</span>
                  <template v-else-if="o.checks">{{ o.checks }}<span v-if="o.failures" class="down-t"> · {{ t('maint.failures', { n: o.failures }, o.failures) }}</span></template>
                  <span v-else class="muted">{{ t('maint.noMeasure') }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="next" class="more"><button type="button" class="btn" :disabled="busy" @click="more">{{ t('maint.more') }}</button></p>
      </section>
    </template>
  </div>
</template>

<style scoped>
.head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 16px 32px; margin-bottom: 24px; }
.head > div { min-width: 0; }
.target { margin: 10px 0 0; overflow-wrap: anywhere; }
.method { font-family: var(--font-mono); }
.paused-note { margin: 8px 0 0; color: var(--ink-2); font-size: var(--step--1); }
section { margin-bottom: 36px; }
.section-title { margin: 0 0 8px; }
.list { margin: 0; padding: 0; list-style: none; border-top: 1px solid var(--line); }
.item { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 12px 24px; padding: 14px 0; border-bottom: 1px solid var(--line-soft); }
.item.live { padding-left: 14px; box-shadow: inset 3px 0 0 var(--maint); }
.what { flex: 1 1 320px; min-width: 0; font-size: var(--step--1); }
.what p { margin: 0 0 2px; overflow-wrap: anywhere; }
.name { font-weight: 600; font-size: var(--step-0); }
.note { color: var(--ink-2); white-space: pre-line; }
.sq { display: inline-block; width: 10px; height: 10px; margin-right: 8px; border-radius: 2px; background: var(--maint); }
.tag { margin-left: 8px; padding: 0 8px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); font-weight: 400; color: var(--ink-2); white-space: nowrap; }
.acts { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; }
.acts:has(:deep(.confirm-box)) { flex: 1 1 100%; justify-content: flex-start; }
.acts :deep(.confirm-box) { order: 1; } /* la question sous les autres boutons, qui restent groupés */
.scroll { overflow-x: auto; }
.small { font-size: var(--step--1); }
.more { margin: 12px 0 0; }
.err { color: var(--down); font-weight: 600; }
/* Téléphone et tablette : une fiche par intervention (voir .stack). */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) { .grid-table.stack td.half { grid-column: span 2; } }
.down-t { color: var(--down); }
</style>
