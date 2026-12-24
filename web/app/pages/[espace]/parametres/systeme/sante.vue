<script setup lang="ts">
// Santé de la plateforme : ntwrkperf se surveille lui-même. En haut, l'état de chaque composant (checker, collecte, base,
// tâches de fond, envois, API, serveur web), l'âge des données et la raison d'un état dégradé, avec une piste de vérification.
// En dessous, le détail, les tendances et la chronologie. Relu toutes les 15 secondes. Voir ADMIN.md, « Santé de la plateforme ».
import type { PlatformComponent, PlatformReport, PlatformState } from '~/utils/types'

const { t, te } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.sante.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { api } = useAdmin()
const { now } = useLiveState()

const WINDOWS = ['1h', '24h', '7d', '14d'] as const
const win = ref<(typeof WINDOWS)[number]>('24h')
const { data, error, refresh, status } = useAdminData<PlatformReport>(() => `admin/platform?window=${win.value}`)
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => { timer = setInterval(() => { if (!document.hidden) refresh() }, 15_000) })
onBeforeUnmount(() => clearInterval(timer))

const STATE_CLASS: Record<PlatformState, string> = { normal: 'sp-ok', degraded: 'sp-warn', stopped: 'sp-bad', unknown: 'muted', stale: 'sp-warn' }
const stateText = (s: PlatformState) => t(`adx.sante.state.${s}`)
const compName = (id: string) => t(`adx.sante.comp.${id}`)
const fmtNum = (v: number | null | undefined, digits = 0) => (v == null ? '—' : v.toLocaleString(langTag(), { maximumFractionDigits: digits }))
const pct = (v: number | null | undefined) => (v == null ? '—' : fmtPct(v * 100))
const ms = (v: number | null | undefined) => (v == null ? t('adx.sante.notMeasured') : fmtMs(v))
const bytes = (v: number | null | undefined) => (v == null ? t('adx.sante.notMeasured') : fmtBytes(v))
const ago = (iso: string | null | undefined) => (iso ? fmtAgo(iso, now.value) : '—')
const secs = (s: number) => fmtSeconds(Math.round(s))

// La valeur qui choisit la forme du pluriel, pour les raisons qui en ont une (« Une requête a… », « 3 requêtes ont… »).
const PLURAL_PARAM: Record<string, string> = { write_failed: 'count', errors: 'errors', timeouts: 'count', channel_failing: 'waiting', relay_timeouts: 'timeouts' }

// La phrase de la raison : ses valeurs mises en forme (durées en ms, pourcentages) avant la traduction.
function reasonText(c: PlatformComponent): string {
  if (!c.reason) return ''
  const key = `adx.sante.reason.${c.reason}`
  if (!te(key)) return c.reason
  const p: Record<string, string | number> = {}
  for (const [k, v] of Object.entries(c.params ?? {})) {
    if (typeof v !== 'number') p[k] = k === 'task' ? taskName(String(v)) : k === 'kind' ? String(v) : v
    else if (k.endsWith('_ms') || k === 'ms') p[k] = fmtMs(v)
    else if (k === 'pct') p[k] = fmtPct(v)
    else p[k] = fmtNum(v)
  }
  const n = c.params?.[PLURAL_PARAM[c.reason] ?? '']
  return typeof n === 'number' ? t(key, p, n) : t(key, p)
}
const hintText = (c: PlatformComponent) => (c.hint && te(`adx.sante.hint.${c.hint}`) ? t(`adx.sante.hint.${c.hint}`) : '')
const taskName = (k: string) => (te(`adx.sante.task.${k}`) ? t(`adx.sante.task.${k}`) : k)
const eventText = (k: string) => (te(`adx.sante.event.${k}`) ? t(`adx.sante.event.${k}`) : k)
function eventDetail(e: { detail?: Record<string, unknown> }) {
  const d = e.detail ?? {}
  if (typeof d.task === 'string') return taskName(d.task)
  if (Array.isArray(d.symptoms)) return (d.symptoms as string[]).join(', ')
  if (typeof d.minutes === 'number') return t('adx.sante.minutes', { n: d.minutes })
  if (typeof d.delivered === 'boolean') return t(d.delivered ? 'adx.sante.delivered' : 'adx.sante.notDelivered')
  return ''
}

const cw = computed(() => data.value?.checker_window ?? null)
const ck = computed(() => data.value?.checker ?? null)
const targetFailures = computed(() => Object.entries(cw.value?.results ?? {}).filter(([k]) => k !== 'ok' && k !== 'maintenance').reduce((n, [, v]) => n + v, 0))
const tasks = computed(() => Object.entries(ck.value?.tasks ?? {}).sort(([a], [b]) => a.localeCompare(b)))
const channels = computed(() => Object.entries(ck.value?.channels ?? {}).sort(([a], [b]) => a.localeCompare(b)))
const routes = computed(() => Object.entries(data.value?.api.routes ?? {}).sort(([, a], [, b]) => b.count - a.count))
const failureCats = ['timeout', 'dns', 'connect', 'tls', 'proxy', 'http', 'other']

// Tendances : une valeur par tranche ; une tranche de redémarrage ou sans mesure laisse une coupure.
const trend = computed(() => {
  const c = data.value?.trends.checker ?? []
  const a = data.value?.trends.api ?? []
  const v = <T>(list: T[], f: (x: T) => number | null) => list.map(f)
  return [
    { key: 'coverage', values: v(c, p => (p.restart || p.coverage == null ? null : p.coverage * 100)), fmt: (x: number) => fmtPct(x) },
    { key: 'missed', values: v(c, p => (p.restart ? null : p.missed)), fmt: (x: number) => fmtNum(x) },
    { key: 'late', values: v(c, p => p.late_p95_ms), fmt: (x: number) => fmtMs(x) },
    { key: 'write', values: v(c, p => p.write_p95_ms), fmt: (x: number) => fmtMs(x) },
    { key: 'writeFailed', values: v(c, p => (p.restart ? null : p.write_failed)), fmt: (x: number) => fmtNum(x) },
    { key: 'targets', values: v(c, p => (p.restart ? null : p.target_failures)), fmt: (x: number) => fmtNum(x) },
    { key: 'apiP95', values: v(a, p => p.p95_ms), fmt: (x: number) => fmtMs(x) },
    { key: 'api5xx', values: v(a, p => (p.restart ? null : p.server_errors)), fmt: (x: number) => fmtNum(x) },
    { key: 'rss', values: v(c, p => (p.rss_bytes == null ? null : p.rss_bytes / 1048576)), fmt: (x: number) => `${fmtNum(x, 1)} ${t('unit.mb')}` },
  ].map(r => {
    const nums = r.values.filter((x): x is number => x != null)
    return { ...r, last: nums.length ? r.fmt(nums[nums.length - 1]!) : '—', max: nums.length ? r.fmt(Math.max(...nums)) : '—' }
  })
})
const restarts = computed(() => (data.value?.trends.checker ?? []).filter(p => p.restart).length)

// Alertes internes : coupées, en observation (chronologie et journaux, par défaut), ou envoyées aux alertes du système.
const mode = ref<'off' | 'observe' | 'notify'>('observe')
watch(() => data.value?.alert_mode, (m) => { if (m) mode.value = m }, { immediate: true })
const saving = ref(false)
const { message, failed } = useFeedback()
async function saveMode() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/platform', { method: 'PUT', body: { alert_mode: mode.value } })
    message.value = S.saved
    refresh()
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="t('adx.sante.title')" :intro="t('adx.sante.intro')" :help="settingsHelp.sante">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <!-- 1. L'état de chaque composant -->
      <section class="sp-card" aria-labelledby="h-states">
        <div class="sp-card-head">
          <h2 id="h-states" class="h">{{ t('adx.sante.states') }}</h2>
          <span :class="STATE_CLASS[data.overall]">{{ stateText(data.overall) }}</span>
        </div>
        <ul class="sp-card-body comps" aria-live="polite">
          <li v-for="c in data.components" :key="c.id" class="comp">
            <span class="cname">{{ compName(c.id) }}</span>
            <span class="cstate" :class="STATE_CLASS[c.state]"><span class="dot" aria-hidden="true" />{{ stateText(c.state) }}</span>
            <PlatformWhy :reason="reasonText(c)" :age="c.age_seconds != null ? t('adx.sante.age', { age: secs(c.age_seconds) }) : ''" :hint="hintText(c)" />
          </li>
        </ul>
      </section>

      <!-- 2. La collecte : le parcours des créneaux -->
      <section class="sp-card" aria-labelledby="h-coll">
        <div class="sp-card-head"><h2 id="h-coll" class="h">{{ t('adx.sante.collection') }}</h2></div>
        <div class="sp-card-body">
          <p v-if="!ck" class="sp-note pad">{{ t('adx.sante.noTelemetry') }}</p>
          <p v-else-if="ck.monitors === 0" class="pad">{{ t('adx.sante.nothingExpected') }}</p>
          <template v-else-if="cw">
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.window') }}</span><span class="sp-value"><ClientOnly>{{ cw.since_boot ? t('adx.sante.sinceBoot', { ago: ago(ck.started) }) : t('adx.sante.fromTo', { from: fmtDateTime(cw.from), to: fmtDateTime(cw.to) }) }}</ClientOnly></span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.coverage') }}</span><span class="sp-value">{{ pct(cw.coverage) }}<span class="sp-note">{{ t('adx.sante.coverageNote') }}</span></span></div>
            <div class="sp-row">
              <span class="sp-label">{{ t('adx.sante.slots') }}</span>
              <div class="sp-value">
                <table class="mini">
                  <tbody>
                    <tr><th scope="row">{{ t('adx.sante.slot.eligible') }}</th><td class="num">{{ fmtNum(cw.slots.eligible) }}</td></tr>
                    <tr><th scope="row">{{ t('adx.sante.slot.missed') }}</th><td class="num" :class="{ 'sp-warn': cw.slots.missed }">{{ fmtNum(cw.slots.missed) }}</td></tr>
                    <tr v-if="cw.slots.suspended"><th scope="row">{{ t('adx.sante.slot.suspended') }}</th><td class="num">{{ fmtNum(cw.slots.suspended) }}</td></tr>
                    <tr><th scope="row">{{ t('adx.sante.slot.started') }}</th><td class="num">{{ fmtNum(cw.slots.started) }}</td></tr>
                    <tr><th scope="row" class="sub">{{ t('adx.sante.slot.persisted') }}</th><td class="num">{{ fmtNum(cw.slots.persisted) }}</td></tr>
                    <tr><th scope="row" class="sub">{{ t('adx.sante.slot.ignored') }}</th><td class="num">{{ fmtNum(cw.slots.ignored_network) }}</td></tr>
                    <tr><th scope="row" class="sub">{{ t('adx.sante.slot.writeFailed') }}</th><td class="num" :class="{ 'sp-bad': cw.slots.write_failed }">{{ fmtNum(cw.slots.write_failed) }}</td></tr>
                    <tr><th scope="row" class="sub">{{ t('adx.sante.slot.cancelled') }}</th><td class="num">{{ fmtNum(cw.slots.cancelled_reconfig + cw.slots.cancelled_shutdown) }}</td></tr>
                    <tr><th scope="row" class="sub">{{ t('adx.sante.slot.inFlight') }}</th><td class="num">{{ fmtNum(cw.slots.in_flight) }}</td></tr>
                  </tbody>
                </table>
                <span class="sp-note" :class="cw.reconciled ? '' : 'sp-bad'">{{ t(cw.reconciled ? 'adx.sante.reconciled' : 'adx.sante.notReconciled') }}</span>
              </div>
            </div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.targetFailures') }}</span><span class="sp-value">{{ fmtNum(targetFailures) }}<span class="sp-note">{{ t('adx.sante.targetFailuresNote') }}</span></span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.lateness') }}</span><span class="sp-value num">p50 {{ ms(cw.lateness.p50_ms) }} · p95 {{ ms(cw.lateness.p95_ms) }} · max {{ ms(cw.lateness.max_ms) }}</span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.writeLatency') }}</span><span class="sp-value num">p50 {{ ms(cw.write.p50_ms) }} · p95 {{ ms(cw.write.p95_ms) }} · max {{ ms(cw.write.max_ms) }}</span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.lastWrite') }}</span><span class="sp-value"><ClientOnly>{{ ago(ck.last_write) }}</ClientOnly><span class="sp-note">{{ t('adx.sante.lastSync', { ago: ago(ck.last_sync) }) }}</span></span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.sante.manual') }}</span><span class="sp-value">{{ fmtNum(data.api.manual_polls) }}<span class="sp-note">{{ t('adx.sante.manualNote') }}</span></span></div>
          </template>
        </div>
      </section>

      <!-- 3. Réseau de la sonde -->
      <section v-if="ck" class="sp-card" aria-labelledby="h-net">
        <div class="sp-card-head"><h2 id="h-net" class="h">{{ t('adx.sante.network') }}</h2></div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ t('adx.sante.guard') }}</span><span class="sp-value" :class="ck.network.down ? 'sp-warn' : ''">{{ !ck.network.enabled ? t('adx.sante.guardOff') : !ck.network.known ? t('adx.sante.guardInactive') : ck.network.down ? t('adx.sante.guardDown') : t('adx.sante.guardUp') }}<span class="sp-note">{{ t('adx.sante.transitions', { n: ck.network.transitions }, ck.network.transitions) }}<ClientOnly v-if="ck.network.last_recovery"> · {{ t('adx.sante.lastRecovery', { ago: ago(ck.network.last_recovery) }) }}</ClientOnly></span></span></div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.sante.dnsFallbacks') }}</span><span class="sp-value">{{ fmtNum(ck.network.dns_fallbacks) }}</span></div>
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.sante.failureCats') }}</span>
            <span class="sp-value cats"><span v-for="k in failureCats" :key="k">{{ t(`adx.sante.cat.${k}`) }} <strong class="num">{{ fmtNum(ck.results[k] ?? 0) }}</strong></span></span>
          </div>
        </div>
      </section>

      <!-- 4. Base de données -->
      <section class="sp-card" aria-labelledby="h-db">
        <div class="sp-card-head"><h2 id="h-db" class="h">{{ t('adx.sante.database') }}</h2></div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ t('adx.sante.ping') }}</span><span class="sp-value">{{ data.database.reachable ? ms(data.database.ping_ms) : t('adx.sante.unreachable') }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.sante.partitions') }}</span><span class="sp-value">{{ fmtNum(data.database.partitions) }}<span v-if="data.database.last_partition_day" class="sp-note">{{ t('adx.sante.partitionsUntil', { day: data.database.last_partition_day.slice(0, 10) }) }}</span></span></div>
          <div class="table-scroll">
            <table class="mini wide">
              <caption class="sr-only">{{ t('adx.sante.pool') }}</caption>
              <thead><tr><th scope="col">{{ t('adx.sante.pool') }}</th><th scope="col">{{ t('adx.sante.poolOpen') }}</th><th scope="col">{{ t('adx.sante.poolInUse') }}</th><th scope="col">{{ t('adx.sante.poolWaits') }}</th><th scope="col">{{ t('adx.sante.poolWaitMs') }}</th></tr></thead>
              <tbody>
                <tr v-if="ck"><th scope="row">{{ compName('checker') }}</th><td class="num">{{ ck.db.open }}<span v-if="ck.db.max_open"> / {{ ck.db.max_open }}</span></td><td class="num">{{ ck.db.in_use }}</td><td class="num">{{ fmtNum(ck.db.wait_count) }}</td><td class="num">{{ fmtMs(ck.db.wait_ms) }}</td></tr>
                <tr><th scope="row">{{ compName('api') }}</th><td class="num">{{ data.api.db.open }}<span v-if="data.api.db.max_open"> / {{ data.api.db.max_open }}</span></td><td class="num">{{ data.api.db.in_use }}</td><td class="num">{{ fmtNum(data.api.db.wait_count) }}</td><td class="num">{{ fmtMs(data.api.db.wait_ms) }}</td></tr>
              </tbody>
            </table>
          </div>
        </div>
      </section>

      <!-- 5. Tâches de fond -->
      <section v-if="tasks.length" class="sp-card" aria-labelledby="h-tasks">
        <div class="sp-card-head"><h2 id="h-tasks" class="h">{{ t('adx.sante.tasks') }}</h2></div>
        <div class="sp-card-body table-scroll">
          <table class="mini wide">
            <thead><tr><th scope="col">{{ t('adx.sante.task.name') }}</th><th scope="col">{{ t('adx.sante.task.every') }}</th><th scope="col">{{ t('adx.sante.task.last') }}</th><th scope="col">{{ t('adx.sante.task.success') }}</th><th scope="col">{{ t('adx.sante.task.failures') }}</th><th scope="col">{{ t('adx.sante.task.duration') }}</th></tr></thead>
            <tbody>
              <tr v-for="[k, s] in tasks" :key="k">
                <th scope="row">{{ taskName(k) }}<span v-if="s.running" class="sp-note block">{{ t('adx.sante.task.running') }}</span></th>
                <td>{{ secs(s.every_seconds) }}</td>
                <td><ClientOnly>{{ ago(s.last_end) }}</ClientOnly></td>
                <td><ClientOnly>{{ s.errors_tracked ? ago(s.last_success) : t('adx.sante.task.untracked') }}</ClientOnly></td>
                <td class="num" :class="{ 'sp-bad': s.errors_tracked && s.last_failure && (!s.last_success || s.last_failure > s.last_success) }">{{ s.errors_tracked ? fmtNum(s.failures) : '—' }}</td>
                <td class="num">{{ ms(s.last_duration_ms) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 6. Envois -->
      <section v-if="ck" class="sp-card" aria-labelledby="h-send">
        <div class="sp-card-head"><h2 id="h-send" class="h">{{ t('adx.sante.sending') }}</h2></div>
        <div class="sp-card-body table-scroll">
          <p v-if="!channels.length" class="sp-note pad">{{ t('adx.sante.noSending') }}</p>
          <table v-else class="mini wide">
            <thead><tr><th scope="col">{{ t('adx.sante.channel') }}</th><th scope="col">{{ t('adx.sante.sent') }}</th><th scope="col">{{ t('adx.sante.failed') }}</th><th scope="col">{{ t('adx.sante.waiting') }}</th></tr></thead>
            <tbody>
              <tr v-for="[k, c] in channels" :key="k">
                <th scope="row">{{ k }}</th><td class="num">{{ fmtNum(c.sent) }}</td><td class="num" :class="{ 'sp-warn': c.failed }">{{ fmtNum(c.failed) }}</td>
                <td><span :class="{ 'sp-warn': c.waiting }">{{ fmtNum(c.waiting) }}</span><ClientOnly v-if="c.oldest_waiting"><span class="sp-note">{{ t('adx.sante.waitingSince', { ago: ago(c.oldest_waiting) }) }}</span></ClientOnly></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 7. API et serveur web -->
      <section class="sp-card" aria-labelledby="h-api">
        <div class="sp-card-head"><h2 id="h-api" class="h">{{ t('adx.sante.apiWeb') }}</h2></div>
        <div class="sp-card-body table-scroll">
          <table class="mini wide">
            <thead><tr><th scope="col">{{ t('adx.sante.route') }}</th><th scope="col">{{ t('adx.sante.requests') }}</th><th scope="col">{{ t('adx.sante.err4xx') }}</th><th scope="col">{{ t('adx.sante.err5xx') }}</th><th scope="col">{{ t('adx.sante.timeouts') }}</th><th scope="col">{{ t('adx.sante.avg') }}</th></tr></thead>
            <tbody>
              <tr v-for="[g, r] in routes" :key="g">
                <th scope="row">{{ g }}</th><td class="num">{{ fmtNum(r.count) }}</td><td class="num">{{ fmtNum(r.client_errors) }}</td>
                <td class="num" :class="{ 'sp-bad': r.server_errors }">{{ fmtNum(r.server_errors) }}</td><td class="num" :class="{ 'sp-warn': r.timeouts }">{{ fmtNum(r.timeouts) }}</td>
                <td class="num">{{ r.count ? fmtMs(r.sum_ms / r.count) : '—' }}</td>
              </tr>
            </tbody>
          </table>
          <p v-if="data.web" class="sp-note pad">{{ t('adx.sante.webRelay', { count: fmtNum(data.web.last5min.count), failed: fmtNum(data.web.last5min.failed), timeouts: fmtNum(data.web.last5min.timeouts) }) }}</p>
        </div>
      </section>

      <!-- 8. Ressources de chaque processus -->
      <section class="sp-card" aria-labelledby="h-res">
        <div class="sp-card-head"><h2 id="h-res" class="h">{{ t('adx.sante.resources') }}</h2></div>
        <div class="sp-card-body table-scroll">
          <table class="mini wide">
            <thead><tr><th scope="col">{{ t('adx.sante.process') }}</th><th scope="col">{{ t('adx.sante.rss') }}</th><th scope="col">{{ t('adx.sante.heap') }}</th><th scope="col">{{ t('adx.sante.goroutines') }}</th><th scope="col">{{ t('adx.sante.gc') }}</th><th scope="col">{{ t('adx.sante.cpu') }}</th><th scope="col">{{ t('adx.sante.limits') }}</th><th scope="col">{{ t('adx.sante.uptime') }}</th></tr></thead>
            <tbody>
              <tr v-for="[name, r] in ([['checker', ck?.resources], ['api', data.api.resources]] as const)" :key="name">
                <template v-if="r">
                  <th scope="row">{{ compName(name) }}</th>
                  <td class="num">{{ bytes(r.rss_bytes) }}</td><td class="num">{{ bytes(r.heap_bytes) }}</td><td class="num">{{ fmtNum(r.goroutines) }}</td>
                  <td class="num">{{ fmtNum(r.num_gc) }} · {{ fmtMs(r.gc_pause_ms) }}</td>
                  <td class="num">{{ r.cpu_seconds == null ? t('adx.sante.notMeasured') : `${fmtNum(r.cpu_seconds, 1)} s` }}</td>
                  <td>{{ r.mem_limit == null && r.cpu_limit == null ? t('adx.sante.noLimit') : [r.mem_limit != null ? bytes(r.mem_limit) : '', r.cpu_limit != null ? t('adx.sante.cores', { n: fmtNum(r.cpu_limit, 2) }, r.cpu_limit) : ''].filter(Boolean).join(' · ') }}</td>
                  <td>{{ secs(r.uptime_seconds) }}</td>
                </template>
              </tr>
              <tr v-if="data.web"><th scope="row">{{ compName('web') }}</th><td class="num">{{ bytes(data.web.resources.rss_bytes) }}</td><td class="num">{{ bytes(data.web.resources.heap_bytes) }}</td><td>—</td><td>—</td><td>{{ t('adx.sante.notMeasured') }}</td><td>{{ t('adx.sante.notMeasured') }}</td><td>{{ secs(data.web.resources.uptime_seconds) }}</td></tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 9. Tendances -->
      <section class="sp-card" aria-labelledby="h-trend">
        <div class="sp-card-head">
          <h2 id="h-trend" class="h">{{ t('adx.sante.trends') }}</h2>
          <label class="winsel">{{ t('adx.sante.windowLabel') }}
            <select v-model="win" class="input short" :disabled="status === 'pending'">
              <option v-for="w in WINDOWS" :key="w" :value="w">{{ t(`adx.sante.win.${w}`) }}</option>
            </select>
          </label>
        </div>
        <div class="sp-card-body table-scroll">
          <table class="mini wide trends">
            <thead><tr><th scope="col">{{ t('adx.sante.signal') }}</th><th scope="col">{{ t('adx.sante.curve') }}</th><th scope="col">{{ t('adx.sante.lastValue') }}</th><th scope="col">{{ t('adx.sante.maxValue') }}</th></tr></thead>
            <tbody>
              <tr v-for="r in trend" :key="r.key">
                <th scope="row">{{ t(`adx.sante.tr.${r.key}`) }}</th>
                <td><Sparkline :values="r.values" :width="180" :height="26" :label="t(`adx.sante.tr.${r.key}`)" /></td>
                <td class="num">{{ r.last }}</td><td class="num">{{ r.max }}</td>
              </tr>
            </tbody>
          </table>
          <p class="sp-note pad">{{ t('adx.sante.trendNote', { step: secs(data.trends.step_seconds), n: restarts }) }}</p>
        </div>
      </section>

      <!-- 10. Chronologie -->
      <section class="sp-card" aria-labelledby="h-ev">
        <div class="sp-card-head"><h2 id="h-ev" class="h">{{ t('adx.sante.events') }}</h2></div>
        <div class="sp-card-body">
          <p v-if="!data.events.length" class="sp-note pad">{{ t('adx.sante.noEvents') }}</p>
          <ol v-else class="events">
            <li v-for="e in data.events" :key="e.id">
              <time class="num" :datetime="e.at"><ClientOnly>{{ fmtDateTime(e.at) }}</ClientOnly></time>
              <span class="muted">{{ compName(e.component) }}</span>
              <span>{{ eventText(e.kind) }}<span v-if="eventDetail(e)" class="muted"> · {{ eventDetail(e) }}</span></span>
            </li>
          </ol>
        </div>
      </section>

      <!-- 11. Alertes internes -->
      <form class="sp-card" @submit.prevent="saveMode">
        <div class="sp-card-head"><h2 class="h">{{ t('adx.sante.alerts') }}</h2></div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="pmode">{{ t('adx.sante.alertMode') }}</label>
            <div class="sp-value">
              <select id="pmode" v-model="mode" class="input">
                <option value="off">{{ t('adx.sante.mode.off') }}</option>
                <option value="observe">{{ t('adx.sante.mode.observe') }}</option>
                <option value="notify">{{ t('adx.sante.mode.notify') }}</option>
              </select>
              <span class="sp-note">{{ t('adx.sante.alertNote') }}</span>
            </div>
          </div>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || mode === data.alert_mode">{{ saving ? S.saving : S.save }}</button>
        </div>
      </form>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.h { margin: 0; font-size: inherit; font-weight: 600; }
.comps { list-style: none; margin: 0; display: grid; }
.comp { display: grid; grid-template-columns: minmax(120px, 180px) minmax(110px, 140px) minmax(0, 1fr); gap: 4px 18px; padding: 11px 0; border-bottom: 1px solid var(--line-soft); align-items: baseline; }
.comp:last-child { border-bottom: 0; }
.cname { font-weight: 600; }
.cstate { display: inline-flex; align-items: center; gap: 7px; }
.dot { width: 9px; height: 9px; border-radius: 50%; background: currentColor; flex: none; }
.pad { padding: 12px 0; margin: 0; }
.mini { border-collapse: collapse; font-size: var(--step--1); }
.mini th, .mini td { padding: 5px 14px 5px 0; text-align: left; border-bottom: 1px solid var(--line-soft); }
.mini td.num { white-space: nowrap; }
.mini thead th { color: var(--ink-3); font-weight: 500; }
.mini tbody th { font-weight: 500; }
.mini th.sub { padding-left: 14px; color: var(--ink-2); }
.mini.wide { width: 100%; }
.num { font-variant-numeric: tabular-nums; }
.block { display: block; }
.table-scroll { overflow-x: auto; }
.cats { display: flex; flex-wrap: wrap; gap: 6px 16px; font-size: var(--step--1); }
.events { list-style: none; margin: 0; padding: 6px 0; display: grid; gap: 6px; font-size: var(--step--1); }
.events li { display: grid; grid-template-columns: minmax(150px, 180px) minmax(90px, 120px) minmax(0, 1fr); gap: 4px 14px; }
.winsel { display: inline-flex; align-items: center; gap: 8px; font-weight: 400; font-size: var(--step--1); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
@media (max-width: 720px) {
  .comp, .events li { grid-template-columns: minmax(0, 1fr); }
}
</style>
