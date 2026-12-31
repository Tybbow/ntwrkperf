<script setup lang="ts">
// Gestion des URL : ajouter, modifier, planifier une maintenance, régler les alertes, supprimer, mettre en pause. Les états
// viennent de l'API publique ; les actions passent par l'API d'administration.
import type { Monitor, PlannedInterval } from '~/utils/types'

const L = adminLabels.urls
const route = useRoute()
const router = useRouter()
const root = computed(() => `/${String(route.params.espace)}`)
const { api } = useAdmin()
const { now } = useLiveState()
useHead({ title: `${L.title} · Administration · ntwrkperf` })

const { data: monitors, error, refresh } = useAdminData<Monitor[]>('monitors')
// La prochaine maintenance de chaque URL qui en a une (administration seulement).
const { data: next, refresh: refreshNext } = useAdminData<Record<string, PlannedInterval>>('maintenance/next')
// Les URL privées des espaces ne sont pas listées : l'administration n'en reçoit que le nombre.
const { data: hidden } = useAdminData<{ urls: number; spaces: number }>('admin/hidden-urls')
useLive(() => Promise.all([refresh(), refreshNext()]))
const listState = useUrlsList()
watch(() => route.query, q => (listState.query.value = q), { immediate: true })

// ---- recherche, filtre, pagination (dans l'adresse : partageable) ----
type Filter = 'all' | 'down' | 'degraded' | 'paused' | 'maintenance'
const filter = computed<Filter>(() => {
  const f = route.query.etat
  return f === 'down' || f === 'degraded' || f === 'paused' || f === 'maintenance' ? f : 'all'
})
const search = computed({
  get: () => (typeof route.query.q === 'string' ? route.query.q : ''),
  set: (v: string) => { router.replace({ query: { ...route.query, q: v || undefined, page: undefined } }) },
})
function setFilter(f: Filter) { router.replace({ query: { ...route.query, etat: f === 'all' ? undefined : f, page: undefined } }) }

const PER_PAGE = [25, 50, 100] as const
const perPage = computed(() => PER_PAGE.find(n => n === Number(route.query.n)) ?? 50)
const matches = (m: Monitor) => {
  const q = search.value.trim().toLowerCase()
  return !q || m.name.toLowerCase().includes(q) || m.url.toLowerCase().includes(q) || m.domain.toLowerCase().includes(q)
}
// En maintenance : planifiée ou détectée, un état à part (voir le tableau de bord). Une URL en pause n'en est pas une.
const inMaintenance = (m: Monitor) => m.status === 'maintenance'
const counts = computed(() => {
  const list = (monitors.value ?? []).filter(matches)
  return { all: list.length, down: list.filter(m => m.status === 'down').length, degraded: list.filter(m => m.status === 'degraded').length, paused: list.filter(m => m.status === 'paused').length, maintenance: list.filter(inMaintenance).length }
})
const shown = computed(() => (monitors.value ?? [])
  .filter(matches)
  .filter(m => filter.value === 'all' || (filter.value === 'maintenance' ? inMaintenance(m) : m.status === filter.value))
  .sort((a, b) => a.domain.localeCompare(b.domain, 'fr', { numeric: true }) || a.url.localeCompare(b.url)))
const pageCount = computed(() => Math.max(1, Math.ceil(shown.value.length / perPage.value)))
const page = computed(() => Math.min(Math.max(1, Math.floor(Number(route.query.page)) || 1), pageCount.value))
const pageRows = computed(() => shown.value.slice((page.value - 1) * perPage.value, page.value * perPage.value))
const setPage = (p: number) => router.replace({ query: { ...route.query, page: p > 1 ? p : undefined } })
const setPerPage = (n: number) => router.replace({ query: { ...route.query, n: n === 50 ? undefined : n, page: undefined } })

// ---- actions ----
const busyId = ref<string | null>(null)
const removing = ref<string | null>(null) // URL dont on demande la confirmation de suppression
const failure = ref('')

async function toggle(m: Monitor) {
  busyId.value = m.id
  failure.value = ''
  try {
    await api(`monitors/${m.id}`, { method: 'PATCH', body: { enabled: !m.enabled } })
    await refresh()
  } catch (e) {
    failure.value = apiError(e)
  } finally {
    busyId.value = null
  }
}
// ---- cases « Panne » et « Lenteur » : une URL à la fois, ou toutes celles affichées d'un coup ----
type AlertKey = 'alert_enabled' | 'alert_slow'
const checked = (e: Event) => (e.target as HTMLInputElement).checked
async function setAlert(m: Monitor, key: AlertKey, on: boolean) {
  const before = m[key]
  m[key] = on // tout de suite à l'écran ; remis si l'API refuse
  failure.value = ''
  try {
    await api(`monitors/${m.id}`, { method: 'PATCH', body: { [key]: on } })
    await refresh()
  } catch (e) {
    m[key] = before
    failure.value = apiError(e)
  }
}
const bulkBusy = ref(false)
async function setAll(key: AlertKey, on: boolean) {
  bulkBusy.value = true
  failure.value = ''
  try {
    await api('monitors/alerts', { method: 'POST', body: { ids: onSite.value.map(m => m.id), [key]: on } })
    await refresh()
  } catch (e) {
    failure.value = apiError(e)
    await refresh()
  } finally {
    bulkBusy.value = false
  }
}
// Les cases de l'en-tête agissent sur les URL du site qui passent les filtres. Celles des espaces se règlent une par une.
const onSite = computed(() => shown.value.filter(m => !m.space_id))
const inSpaces = computed(() => shown.value.length - onSite.value.length)
const countOn = (key: AlertKey) => onSite.value.filter(m => m[key]).length
const allOn = (key: AlertKey) => onSite.value.length > 0 && countOn(key) === onSite.value.length
const someOn = (key: AlertKey) => countOn(key) > 0 && countOn(key) < onSite.value.length

function askRemove(m: Monitor) {
  removing.value = m.id
  nextTick(() => document.getElementById('rm-cancel')?.focus())
}
async function remove(m: Monitor) {
  busyId.value = m.id
  failure.value = ''
  try {
    await api(`monitors/${m.id}`, { method: 'DELETE' })
    removing.value = null
    await refresh()
  } catch (e) {
    failure.value = apiError(e)
  } finally {
    busyId.value = null
  }
}

// Après un ajout, une notification le confirme, une seule fois à l'arrivée, et mène à la page de l'URL. L'adresse perd
// alors son paramètre : recharger la page ne la répète pas.
const { toast } = useToasts()
const added = computed(() => {
  const id = String(route.query.ajoutee ?? '')
  return id ? (monitors.value ?? []).find(m => m.id === id) : undefined
})
watch(added, (m) => {
  if (!m) return
  toast({ id: `ajoutee-${m.id}`, kind: 'ok', title: tr('adx.urls.added'), text: `${m.name} · ${m.domain}`, to: `/monitors/${m.id}`, ms: 5000 })
  router.replace({ query: { ...route.query, ajoutee: undefined } })
}, { immediate: true })
const ALERTS = [{ key: 'alert_enabled', label: L.alerts.down }, { key: 'alert_slow', label: L.alerts.slow }] as const
// Dernière requête en une ligne courte ; la cause complète est dans l'infobulle.
const lastText = (m: Monitor) => {
  const c = m.last_check
  if (!m.enabled) return L.paused
  if (m.planned?.mode === 'suspend') return tr('adx.urls.suspended')
  if (!c) return L.noReply
  if (c.maintenance) return tr('mon.maintenanceRow')
  if (c.status_code) return `${c.status_code} · ${fmtMs(c.total_ms)}`
  const at = stoppedAt(c)
  return at ? tr('adx.urls.stoppedAt', { at }) : tr('fail.noResponse')
}
const lastTitle = (m: Monitor) => (m.enabled && m.last_check && !m.last_check.success && !m.last_check.planned_id ? failureCause(m.last_check) : undefined)
</script>

<template>
  <div>
    <header class="head">
      <div>
        <h1 class="headline">{{ L.title }}</h1>
        <p class="muted intro">{{ L.intro }}</p>
      </div>
      <NuxtLink :to="`${root}/urls/nouvelle`" class="btn primary">{{ L.add }}</NuxtLink>
    </header>

    <p v-if="failure" class="err" role="alert">{{ failure }}</p>

    <p v-if="error" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!monitors" />
    <p v-else-if="!monitors.length" class="empty"><strong>{{ L.empty }}</strong></p>
    <template v-else>
      <div class="tools">
        <input v-model="search" type="search" class="search" :placeholder="L.search" :aria-label="L.search">
        <div class="toggle" role="group" :aria-label="tr('adx.urls.filterState')">
          <button v-for="f in (['all', 'down', 'degraded', 'paused', 'maintenance'] as const)" :key="f" type="button" :aria-pressed="filter === f" @click="setFilter(f)">
            {{ L.filters[f] }} <span class="c num">{{ counts[f] }}</span>
          </button>
        </div>
      </div>

      <p v-if="shown.length" class="muted note">{{ L.alerts.note(onSite.length) }}<template v-if="inSpaces">{{ ` ${tr('adx.urls.alertsSpaces', { n: inSpaces })}` }}</template></p>
      <p v-if="!shown.length" class="muted">{{ L.emptyFilter }}</p>
      <div v-else>
        <table class="grid-table">
          <thead>
            <tr>
              <th>{{ L.cols.state }}</th><th>{{ L.cols.name }}</th><th>{{ L.cols.every }}</th><th>{{ L.cols.last }}</th>
              <th v-for="a in ALERTS" :key="a.key" class="chk">
                <label class="all" :title="L.alerts.allHint(onSite.length)">
                  <input type="checkbox" :checked="allOn(a.key)" :indeterminate.prop="someOn(a.key)" :disabled="bulkBusy || !onSite.length" :aria-label="L.alerts.all(a.label, onSite.length)" @change="setAll(a.key, checked($event))">
                  {{ a.label }}
                </label>
              </th>
            </tr>
          </thead>
          <tbody>
            <template v-for="m in pageRows" :key="m.id">
              <tr class="row" :class="[`st-${m.status}`, { confirm: removing === m.id }]">
                <td class="c-state"><StatusDot :status="m.status" label /></td>
                <td class="url c-url">
                  <NuxtLink :to="`${root}/urls/${m.id}`" class="name">{{ m.name }}</NuxtLink>
                  <span v-if="m.is_home" class="home-tag" :title="tr('adx.urls.homeTitle')">{{ L.home }}</span>
                  <div class="path muted"><span class="method">{{ m.method }}</span> {{ readableUrl(m.url) }}</div>
                  <ClientOnly>
                    <div v-if="m.planned" class="maint-line">{{ tr('adx.urls.activeUntil', { time: fmtDateTime(m.planned.ends_at) }) }}</div>
                    <div v-else-if="next?.[m.id]" class="maint-line muted">{{ tr('adx.urls.nextMaint', { time: fmtDateTime(next[m.id]!.from) }) }}</div>
                  </ClientOnly>
                </td>
                <td class="num nowrap c-every">{{ L.every(m.interval_seconds) }}</td>
                <td class="num nowrap c-last" :class="{ 'down-t': m.status === 'down' }" :title="lastTitle(m)">
                  {{ lastText(m) }}
                  <span v-if="m.last_check && m.enabled" class="muted ago"><ClientOnly>{{ fmtAgo(m.last_check.checked_at, now) }}</ClientOnly></span>
                </td>
                <td v-for="a in ALERTS" :key="a.key" class="chk" :class="`c-${a.key}`">
                  <label class="one">
                    <input type="checkbox" :checked="m[a.key]" :aria-label="L.alerts.one(a.label, m.name)" @change="setAlert(m, a.key, checked($event))">
                    <span class="lbl">{{ a.label }}</span>
                  </label>
                </td>
              </tr>
              <tr class="acts-row" :class="{ confirm: removing === m.id }">
                <td colspan="6">
                  <span class="acts" role="group" :aria-label="tr('adx.urls.actionsOf', { name: m.name })">
                    <NuxtLink :to="`${root}/urls/${m.id}`" class="btn sm">{{ L.edit }}</NuxtLink>
                    <NuxtLink :to="`${root}/urls/${m.id}/maintenance`" class="btn sm">
                      <!-- Dessin : Calendar de Lucide (lucide.dev, licence ISC). -->
                      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M8 2v4M16 2v4M3 10h18" /><rect width="18" height="18" x="3" y="4" rx="2" /></svg>
                      {{ tr('adx.urls.maintenance') }}
                    </NuxtLink>
                    <NuxtLink :to="`${root}/urls/${m.id}#alertes`" class="btn sm alert">{{ tr('adx.urls.alert') }}</NuxtLink>
                    <button type="button" class="btn sm remove" :disabled="busyId === m.id" @click="askRemove(m)">{{ L.remove }}</button>
                    <button type="button" class="btn sm pause" :disabled="busyId === m.id" :title="m.enabled ? L.pauseHint : undefined" @click="toggle(m)">{{ m.enabled ? L.pause : L.resume }}</button>
                  </span>
                </td>
              </tr>
              <tr v-if="removing === m.id" class="ask-row">
                <td colspan="6">
                  <div role="alertdialog" :aria-label="`${L.remove} ${m.name}`" class="ask" @keydown.esc="removing = null">
                    <p><strong>{{ m.name }}</strong> · {{ L.removeAsk }}</p>
                    <span class="acts">
                      <button type="button" class="btn danger" :disabled="busyId === m.id" @click="remove(m)">{{ busyId === m.id ? L.removing : L.removeConfirm }}</button>
                      <button id="rm-cancel" type="button" class="btn" :disabled="busyId === m.id" @click="removing = null">{{ L.cancel }}</button>
                    </span>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
      <PaginationBar
        v-if="shown.length" :total="shown.length" :page="page" :per-page="perPage" :options="PER_PAGE" :noun="[L.nounOne, L.nounMany]"
        @update:page="setPage" @update:per-page="setPerPage"
      />
    </template>
    <p v-if="hidden?.urls" class="muted hidden-urls">
      {{ tr('adx.urls.hidden', { n: fmtInt(hidden.urls), spaces: tr('adx.urls.hiddenSpaces', { n: fmtInt(hidden.spaces) }, hidden.spaces) }, hidden.urls) }}
      <NuxtLink prefetch-on="interaction" :to="`${root}/parametres/systeme/utilisation`" class="btn">{{ tr('adx.urls.seeUsage') }}</NuxtLink>
    </p>
  </div>
</template>

<style scoped>
.head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 16px 32px; margin-bottom: 28px; }
.intro { margin: 10px 0 0; max-width: 62ch; text-wrap: pretty; }
.err { color: var(--down); font-weight: 600; }
.hidden-urls { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 16px; margin-top: 20px; }
.tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; margin: 0 0 20px; }
.search {
  font: inherit; width: min(100%, 340px); margin: 0; padding: 9px 12px; color: var(--ink);
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
}
.search::placeholder { color: var(--ink-3); }
.search:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.toggle { display: flex; flex-wrap: wrap; gap: 2px; border: 1px solid var(--line); border-radius: var(--radius); padding: 2px; background: var(--surface); }
.toggle button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 6px 12px; border-radius: 4px; cursor: pointer;
}
.toggle button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.toggle button:hover:not([aria-pressed='true']) { color: var(--ink); }
.toggle .c { margin-left: 4px; opacity: 0.85; }
.note { margin: 0 0 12px; font-size: var(--step--1); }
.chk { text-align: center; white-space: nowrap; }
.all, .one { display: inline-flex; align-items: center; gap: 6px; cursor: pointer; }
.one .lbl { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
.url { min-width: 200px; max-width: 520px; }
.name { font-weight: 600; text-decoration: none; overflow-wrap: anywhere; }
.name:hover { text-decoration: underline; }
.path { font-size: var(--step--1); overflow-wrap: anywhere; }
.method { font-family: var(--font-mono); }
.home-tag { margin-left: 8px; padding: 0 8px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); color: var(--ink-2); white-space: nowrap; }
.ago { display: block; font-size: var(--step--1); font-family: var(--font); }
.nowrap { white-space: nowrap; }
.acts { display: flex; flex-wrap: wrap; gap: 8px; }
/* Chaque URL tient en deux lignes : ses mesures, puis ses actions, sans trait entre les deux. */
.grid-table tr.row > td { border-bottom: 0; }
.grid-table tr.acts-row > td { padding: 0 0 12px; }
.grid-table tr.st-down + tr.acts-row > td { box-shadow: inset 3px 0 0 var(--down); padding-left: 12px; }
.grid-table tr.st-degraded + tr.acts-row > td { box-shadow: inset 3px 0 0 var(--degraded); padding-left: 12px; }
.grid-table tr.acts-row.confirm > td { border-bottom-color: transparent; }
.btn.sm { display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; min-height: 30px; font-size: var(--step--1); }
.btn.remove:hover:not(:disabled) { color: var(--down); border-color: var(--down); }
.maint-line { margin-top: 2px; font-size: var(--step--1); color: var(--maint); }
.maint-line.muted { color: var(--ink-3); }
.ask-row td { padding: 0 0 14px; }
.ask { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; padding: 14px 16px; background: var(--down-soft); border: 1px solid color-mix(in srgb, var(--down) 55%, transparent); border-radius: var(--radius); }
.ask p { margin: 0; max-width: 64ch; color: var(--ink); }
.down-t { color: var(--down); }

/* Téléphone : chaque URL devient un bloc (état et nom, fréquence et dernière requête, puis les boutons), sans défilement de côté. */
@media (max-width: 900px) {
  /* L'en-tête ne garde que les deux cases « Panne » et « Lenteur » pour toute la liste, annoncées par la note au-dessus. */
  .grid-table thead, .grid-table thead tr { display: flex; gap: 20px; }
  .grid-table thead th { padding: 0 0 8px; border: 0; }
  .grid-table thead th:not(.chk) { display: none; }
  .grid-table thead { border-bottom: 1px solid var(--line); }
  .search { width: 100%; }
  .grid-table, .grid-table tbody { display: block; }
  .grid-table tr.row {
    display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 6px 20px; padding: 14px 0 10px;
    grid-template-areas: 'state state' 'url url' 'every last' 'alert_enabled alert_slow';
  }
  .grid-table tr.row > td { display: block; padding: 0; border: 0; }
  .grid-table tr.row > td:first-child { padding-left: 0; box-shadow: none; }
  .c-state { grid-area: state; }
  .c-url { grid-area: url; min-width: 0; }
  .c-every { grid-area: every; font-size: var(--step--1); color: var(--ink-2); }
  .c-last { grid-area: last; font-size: var(--step--1); }
  .c-alert_enabled { grid-area: alert_enabled; text-align: left; }
  .c-alert_slow { grid-area: alert_slow; text-align: left; }
  .one .lbl { position: static; width: auto; height: auto; overflow: visible; clip-path: none; font-size: var(--step--1); color: var(--ink-2); }
  .grid-table tr.acts-row, .grid-table tr.acts-row > td, .grid-table tr.ask-row, .grid-table tr.ask-row > td { display: block; }
  .grid-table tr.acts-row { border-bottom: 1px solid var(--line-soft); }
  .grid-table tr.acts-row > td { border: 0; padding-bottom: 14px; }
  .grid-table tr.st-down + tr.acts-row > td, .grid-table tr.st-degraded + tr.acts-row > td { box-shadow: none; padding-left: 0; }
  .one, .grid-table thead .all { min-height: 44px; }
  .btn.sm { justify-content: center; min-height: 44px; }
}
/* Téléphone : les filtres en grille régulière (« Toutes » sur la première ligne), et les actions sur toute la largeur de la
   fiche. Modifier, Maintenance et Pause d'abord ; Alerte dessous, la suppression à part. */
@media (max-width: 640px) {
  .toggle { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); width: 100%; }
  .toggle button { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 44px; padding: 4px 12px; text-align: left; }
  .toggle button:first-child { grid-column: 1 / -1; }
  .toggle .c { margin-left: 0; }
  .acts-row .acts { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .acts-row .btn.sm { order: 1; min-width: 0; padding: 5px 6px; text-align: center; line-height: 1.25; overflow-wrap: anywhere; }
  .acts-row .btn.pause { order: 2; }
  .acts-row .btn.alert { order: 3; }
  .acts-row .btn.remove { order: 4; grid-column: 3; color: var(--down); border-color: color-mix(in srgb, var(--down) 45%, transparent); }
  .ask .acts { width: 100%; }
  .ask .acts .btn { flex: 1; min-height: 44px; }
}
</style>
