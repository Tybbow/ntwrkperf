<script setup lang="ts">
// Incidents à traiter : la zone principale. Les plus graves d'abord (panne avant lenteur), puis les plus anciens, dans un ordre
// stable (le serveur trie). La durée part de l'ouverture de l'incident : le premier échec observé peut être antérieur. Les
// signaux à surveiller (échecs sous le seuil d'ouverture, alertes coupées) sont à part et jamais comptés avec les incidents.
import type { DashIncident, DashWatch } from '~/utils/types'

const { t } = useI18n()
const dash = inject(dashKey)!
const board = computed(() => dash.data.value?.incidents)
const coll = computed(() => dash.data.value?.collection)
const totals = computed(() => (board.value ? openTotals(board.value) : null))
const FIRST = 6
const expanded = ref(false)
const rows = computed(() => (board.value ? (expanded.value ? board.value.items : board.value.items.slice(0, FIRST)) : []))
const hidden = computed(() => Math.max(0, (board.value?.items.length ?? 0) - FIRST))
const truncated = computed(() => !!board.value && !!totals.value && totals.value.total - (board.value.hidden_open ?? 0) > board.value.items.length)
const old = computed(() => !dash.fresh.value)

const summary = computed(() => {
  const n = totals.value?.total ?? 0
  const watch = board.value?.watch_total ?? 0
  const main = !board.value ? (dash.failed.value.includes('incidents') ? t('adm.dash.err.title') : '…')
    : n ? t('adm.dash.fold.incidents', { n: fmtInt(n) }, n)
      : coll.value?.state === 'waiting' ? t('adm.dash.coll.waiting')
        : old.value ? t('adm.dash.oldTag') : t('adm.dash.work.none')
  return [main, watch ? t('adm.dash.fold.watch', { n: fmtInt(watch) }) : ''].filter(Boolean).join(' · ')
})
const tone = computed(() => {
  if (!board.value || old.value) return undefined
  if (board.value.items.some(i => i.state === 'down')) return 'down'
  if (totals.value?.total || board.value.watch_total) return 'degraded'
  return coll.value?.state === 'waiting' ? undefined : 'ok'
})
const stateLabel = (s: 'down' | 'slow') => statusLabel[s === 'slow' ? 'degraded' : 'down']
const dur = (iso: string) => fmtDuration(iso, dash.now.value)
function httpOrError(i: DashIncident | DashWatch): string {
  if (i.status_code && (!i.error || i.error.startsWith('statut'))) return t('adm.dash.work.http', { code: i.status_code })
  return i.error ? errorAt(errorText(i.error), i) : t('adm.dash.work.noFinding')
}
function finding(i: DashIncident): string {
  if (i.kind === 'group') {
    const n = i.hit ?? 0
    const m = i.counted ?? 0
    return t(i.state === 'down' ? 'adm.dash.work.groupDown' : 'adm.dash.work.groupSlow', { n, m }, n)
  }
  if (i.state === 'slow') return i.violations?.length ? t('adm.dash.work.slowPhases', { phases: i.violations.map(v => (v === 'total' ? t('adm.dash.work.total') : violationLabel(v, i.via_proxy))).join(', ') }) : t('adm.dash.work.slowNoPhase')
  return httpOrError(i)
}
const urlTo = (id: string) => `${dash.root.value}/urls/${id}`
const groupTo = (id: string) => ({ path: `${dash.root.value}/groupes`, query: { groupe: id } })
const pendingText = (w: DashWatch) => (w.reason === 'alerts_off' ? t('adm.dash.watch.alertsOff') : t('adm.dash.watch.pending', { streak: w.streak, required: w.required }, w.streak))
</script>

<template>
  <DashFold id="incidents-a-traiter" :title="t('adm.dash.work.title')" :status="summary" :tone="tone" :old="old && !!totals?.total">
    <template #error><DashRetry section="incidents" :kept="!!board" /></template>
    <p v-if="!board && !dash.failed.value.includes('incidents')" class="muted">…</p>

    <template v-if="board">
      <template v-if="rows.length">
        <p class="note">{{ t('adm.dash.work.since') }}</p>
        <table class="tbl" :class="{ dim: old }">
          <thead>
            <tr>
              <th scope="col">{{ t('adm.dash.work.object') }}</th>
              <th scope="col">{{ t('adm.dash.work.state') }}</th>
              <th scope="col">{{ t('adm.dash.work.finding') }}</th>
              <th scope="col" class="r">{{ t('adm.dash.work.duration') }}</th>
              <th scope="col"><span class="visually-hidden">{{ t('adm.dash.work.action') }}</span></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="i in rows" :key="`${i.kind}-${i.id}`">
              <td class="obj" :data-label="t('adm.dash.work.object')">
                <span class="kind">{{ t(i.kind === 'url' ? 'adm.dash.work.url' : 'adm.dash.work.group') }}</span>
                <strong>{{ i.kind === 'group' ? i.path?.join(' › ') : i.name }}</strong>
                <span v-if="i.kind === 'url' && i.domain" class="muted small">{{ i.domain }}</span>
              </td>
              <td :data-label="t('adm.dash.work.state')"><span class="st" :class="i.state"><span class="dot" aria-hidden="true" />{{ stateLabel(i.state) }}</span></td>
              <td :data-label="t('adm.dash.work.finding')">
                <span class="fnd">
                  {{ finding(i) }}
                  <span v-if="i.kind === 'group' && i.url_incidents" class="muted small">{{ t('adm.dash.work.related', { n: i.url_incidents }, i.url_incidents) }}</span>
                </span>
              </td>
              <td class="r num" :data-label="t('adm.dash.work.duration')" :title="fmtDateTime(i.started_at)">{{ dur(i.started_at) }}</td>
              <td class="act">
                <NuxtLink prefetch-on="interaction" v-if="i.kind === 'url'" :to="urlTo(i.target_id)" :aria-label="t('adm.dash.work.openUrlLabel', { name: i.name })">{{ t('adm.dash.work.openUrl') }}</NuxtLink>
                <NuxtLink prefetch-on="interaction" v-else :to="groupTo(i.target_id)" :aria-label="t('adm.dash.work.openGroupLabel', { name: i.name })">{{ t('adm.dash.work.openGroup') }}</NuxtLink>
              </td>
            </tr>
          </tbody>
        </table>
        <p v-if="hidden" class="more"><button type="button" class="linkish" :aria-expanded="expanded" @click="expanded = !expanded">{{ expanded ? t('adm.dash.work.less') : t('adm.dash.work.more', { n: hidden }) }}</button></p>
        <p v-if="truncated && totals" class="note">{{ t('adm.dash.work.truncated', { n: board.items.length }) }} <NuxtLinkLocale prefetch-on="interaction" :to="{ path: '/incidents', query: { status: 'open' } }">{{ t('adm.dash.inc.see') }}<SiteMark /></NuxtLinkLocale></p>
      </template>
      <template v-else>
        <p v-if="board.hidden_open" class="empty">{{ t('adm.dash.work.hidden', { n: board.hidden_open }, board.hidden_open) }}</p>
        <p v-else-if="coll?.state === 'waiting'" class="empty">{{ t('adm.dash.coll.waiting') }}</p>
        <p v-else-if="dash.fresh.value" class="empty ok"><span class="tick" aria-hidden="true">✓</span> {{ t('adm.dash.work.none') }}</p>
        <p v-else class="empty">{{ t('adm.dash.work.noneOld') }}</p>
      </template>

      <p v-if="rows.length && board.hidden_open" class="note">{{ t('adm.dash.work.hidden', { n: board.hidden_open }, board.hidden_open) }}</p>

      <section v-if="board.watch_total" class="watch" aria-labelledby="watch-h">
        <h3 id="watch-h" class="wh">{{ t('adm.dash.watch.title') }} <span class="num">{{ board.watch_total }}</span></h3>
        <p class="note">{{ t('adm.dash.watch.note') }}</p>
        <ul>
          <li v-for="w in board.watch" :key="w.monitor_id">
            <span class="kind">{{ t('adm.dash.work.url') }}</span>
            <strong>{{ w.name }}</strong>
            <span class="muted small">{{ w.domain }}</span>
            <span class="f">{{ httpOrError(w) }} · {{ pendingText(w) }}</span>
            <span v-if="w.since" class="muted small num" :title="fmtDateTime(w.since)">{{ dur(w.since) }} {{ t('adm.dash.watch.since') }}</span>
            <NuxtLink prefetch-on="interaction" :to="urlTo(w.monitor_id)" :aria-label="t('adm.dash.watch.actionLabel', { name: w.name })" class="a">{{ t('adm.dash.watch.action') }}</NuxtLink>
          </li>
        </ul>
        <p v-if="board.watch_total - (board.watch_hidden ?? 0) > board.watch.length" class="note">{{ t('adm.dash.watch.more', { n: board.watch_total - (board.watch_hidden ?? 0) - board.watch.length }) }}</p>
        <p v-if="board.watch_hidden" class="note">{{ t('adm.dash.watch.hidden', { n: board.watch_hidden }, board.watch_hidden) }}</p>
      </section>
    </template>
  </DashFold>
</template>

<style scoped>
.note { margin: 2px 0 10px; font-size: var(--step--1); color: var(--ink-3); text-wrap: pretty; }
.small { font-size: var(--step--1); }
.tbl { width: 100%; border-collapse: collapse; }
.tbl.dim { opacity: .7; }
.tbl th { text-align: left; font: 500 var(--step--1) var(--font); color: var(--ink-3); padding: 6px 12px 6px 0; border-bottom: 1px solid var(--line); }
.tbl td { padding: 9px 12px 9px 0; border-bottom: 1px solid var(--line-soft); vertical-align: top; }
.tbl .r { text-align: right; white-space: nowrap; }
.tbl .obj > * { display: block; } /* la cellule reste une cellule : ses filets suivent ceux de la ligne */
.tbl .obj { width: 30%; min-width: 150px; overflow-wrap: break-word; }
.tbl .obj strong { font-weight: 600; }
.fnd { display: grid; gap: 1px; }
.kind { font-size: 0.72rem; font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--ink-3); }
.st { display: inline-flex; align-items: center; gap: 7px; white-space: nowrap; font-weight: 500; }
.st .dot { width: 9px; height: 9px; border-radius: 50%; background: var(--c); }
.st.down { --c: var(--down); color: var(--down); }
.st.slow { --c: var(--degraded); color: var(--degraded); }
.st.down .dot { box-shadow: var(--glow-down); }
.act { white-space: nowrap; text-align: right; padding-right: 0; }
.more { margin: 8px 0 0; }
.linkish { padding: 0; border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
.linkish:hover { color: var(--ink); }
.empty { margin: 8px 0 0; padding: 0; text-align: left; font-size: var(--step-0); color: var(--ink-2); }
.empty.ok { color: var(--ink); font-weight: 500; }
.tick { color: var(--up); font-weight: 700; margin-right: 4px; }
.watch { margin-top: 22px; padding: 12px 14px; border: 1px dashed var(--line); border-radius: var(--radius); }
.wh { margin: 0; font: 600 var(--step-0) var(--font); display: flex; gap: 8px; align-items: baseline; }
.wh .num { color: var(--ink-3); font-family: var(--font-mono); }
.watch ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.watch li { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 10px; padding-top: 8px; border-top: 1px solid var(--line-soft); }
.watch .f { color: var(--degraded); font-size: var(--step--1); }
.watch .a { margin-left: auto; font-size: var(--step--1); }
@media (max-width: 760px) {
  .tbl thead { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); }
  .tbl, .tbl tbody, .tbl tr, .tbl td { display: block; }
  .tbl tr { padding: 10px 0; border-bottom: 1px solid var(--line-soft); }
  .tbl td { border: 0; padding: 2px 0; display: flex; gap: 10px; justify-content: space-between; text-align: left; }
  .tbl td.obj { display: grid; }
  .fnd { text-align: right; }
  .tbl td[data-label]:not(.obj)::before { content: attr(data-label); color: var(--ink-3); font-size: var(--step--1); flex: none; }
  .tbl .r, .tbl .act { text-align: left; }
}
</style>
