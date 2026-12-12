<script setup lang="ts">
// Tableau de bord de l'administration : l'état de la surveillance, les incidents, les alertes et les données, en chiffres.
import type { AdminStats, MailSettings, Overview, Status } from '~/utils/types'

const L = adminLabels.dashboard
const route = useRoute()
const root = computed(() => `/${String(route.params.espace)}`)
const { now } = useLiveState()
useHead({ title: `${L.title} · Administration · ntwrkperf` })

const { data: stats, error, refresh: r1 } = useAdminData<AdminStats>('admin/stats')
const { data: overview, refresh: r2 } = useApi<Overview>('/api/overview')
const { data: mail, refresh: r3 } = useAdminData<MailSettings>('settings/mail')
useLive(r1, r2, r3)

// Répartition des URL par état : une barre segmentée, et la même information en texte (la couleur ne porte rien seule).
const STATES: Array<{ key: Status; label: (n: number) => string; color: string }> = [
  { key: 'up', label: () => tr('statusWord.up'), color: 'var(--up-bar)' },
  { key: 'degraded', label: n => tr('statusWord.slow', {}, n), color: 'var(--degraded)' },
  { key: 'down', label: n => tr('statusWord.down', {}, n), color: 'var(--down)' },
  { key: 'nodata', label: () => tr('statusWord.nodata'), color: 'var(--nodata)' },
  { key: 'paused', label: () => tr('statusWord.paused'), color: 'var(--paused)' },
]
const segments = computed(() => STATES.map((s) => {
  const n = overview.value?.counts[s.key] ?? 0
  return { key: s.key, color: s.color, n, label: s.label(n) }
}))

// Dernière requête : trop ancienne par rapport à la fréquence la plus rapide des URL actives, le checker est peut-être arrêté.
const lastLate = computed(() => {
  const s = stats.value
  if (!s || !s.monitors.active) return false
  if (!s.last_check_at) return true
  const allowed = Math.max(3 * (s.fastest_interval_seconds ?? 300), 120) + 60
  return (now.value - Date.parse(s.last_check_at)) / 1000 > allowed
})
</script>

<template>
  <div>
    <header class="head">
      <div>
        <h1 class="headline">{{ L.title }}</h1>
        <p v-if="stats" class="muted sub">
          {{ stats.presentation ? L.mode.public : L.mode.internal }}
          <NuxtLink :to="`${root}/parametres`">{{ L.change }}</NuxtLink>
        </p>
      </div>
      <div class="actions">
        <NuxtLink :to="`${root}/urls/nouvelle`" class="btn primary">{{ L.addUrl }}</NuxtLink>
        <NuxtLink :to="`${root}/urls`" class="btn">{{ L.manageUrls }}</NuxtLink>
      </div>
    </header>

    <CheckerBanner :link="`${root}/parametres/systeme/version`" />
    <p v-if="error" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!stats" />
    <template v-else>
      <section class="states" aria-labelledby="states-title">
        <h2 id="states-title" class="section-title">{{ L.states }}</h2>
        <div v-if="overview?.monitors" class="bar" role="img" :aria-label="segments.filter(s => s.n).map(s => `${s.n} ${s.label}`).join(', ')">
          <span v-for="s in segments.filter(x => x.n)" :key="s.key" class="seg" :style="{ flexGrow: s.n, background: s.color }" />
        </div>
        <ul class="legend">
          <li v-for="s in segments" :key="s.key" :class="{ zero: !s.n }">
            <span class="sw" :style="{ background: s.color }" aria-hidden="true" />
            <span class="n num">{{ fmtInt(s.n) }}</span> {{ s.label }}
          </li>
        </ul>
      </section>

      <div class="panels">
        <section class="panel" aria-labelledby="p-surv">
          <h2 id="p-surv" class="section-title">{{ L.surveillance }}</h2>
          <dl>
            <dt>{{ L.domains }}</dt><dd class="num">{{ fmtInt(stats.domains) }}</dd>
            <dt>{{ L.urls }}</dt>
            <dd class="num">{{ fmtInt(stats.monitors.total) }}
              <span class="sub-n">{{ fmtInt(stats.monitors.active) }} {{ L.urlsActive }}<template v-if="stats.monitors.paused">, {{ fmtInt(stats.monitors.paused) }} {{ L.urlsPaused }}</template></span>
            </dd>
            <dt>{{ L.checks24h }}</dt><dd class="num">{{ fmtInt(stats.checks.last_24h) }}</dd>
            <dt>{{ L.lastCheck }}</dt>
            <dd class="num" :class="{ late: lastLate }">
              <ClientOnly>{{ stats.last_check_at ? fmtAgo(stats.last_check_at, now) : L.lastCheckNone }}</ClientOnly>
              <span v-if="lastLate" class="note" role="status">{{ L.lastCheckLate }}</span>
            </dd>
          </dl>
        </section>

        <section class="panel" aria-labelledby="p-inc">
          <h2 id="p-inc" class="section-title">{{ L.incidents }}</h2>
          <dl>
            <dt>{{ L.open }}</dt>
            <dd class="num" :class="{ lit: stats.incidents.open > 0, zero: !stats.incidents.open }">{{ fmtInt(stats.incidents.open) }}
              <span class="sub-n">{{ tr('adx.dash.nDown', { n: stats.incidents.open_down }, stats.incidents.open_down) }}, {{ tr('adx.dash.nSlow', { n: stats.incidents.open_slow }, stats.incidents.open_slow) }}</span>
            </dd>
            <dt>{{ L.opened24h }}</dt><dd class="num" :class="{ zero: !stats.incidents.last_24h }">{{ fmtInt(stats.incidents.last_24h) }}</dd>
          </dl>
          <p class="more"><NuxtLink to="/incidents">{{ L.seeIncidents }}</NuxtLink></p>
        </section>

        <section class="panel" aria-labelledby="p-alerts">
          <h2 id="p-alerts" class="section-title">{{ L.alerts }}</h2>
          <dl>
            <dt>{{ L.subscribers }}</dt>
            <dd class="num" :class="{ zero: !stats.subscribers.total }">{{ fmtInt(stats.subscribers.total) }}
              <span class="sub-n">{{ tr('adx.dash.confirmed', { n: stats.subscribers.confirmed }, stats.subscribers.confirmed) }}, {{ stats.subscribers.pending }} {{ L.pending }}</span>
            </dd>
            <dt>{{ L.mailSending }}</dt>
            <dd v-if="mail" :class="mail.configured ? 'ok' : 'warn'">{{ mail.configured ? L.mailOn : L.mailOff }}</dd>
            <dd v-else class="muted">…</dd>
          </dl>
          <p class="more"><NuxtLink :to="`${root}/alertes`">{{ adminLabels.nav.mail }}</NuxtLink></p>
        </section>

        <section class="panel" aria-labelledby="p-data">
          <h2 id="p-data" class="section-title">{{ L.data }}</h2>
          <dl>
            <dt>{{ L.checksStored }}</dt><dd class="num">{{ fmtInt(stats.checks.total) }} <span class="sub-n">{{ L.approx }}</span></dd>
            <dt>{{ L.dbSize }}</dt><dd class="num">{{ fmtBytes(stats.database_bytes) }}</dd>
          </dl>
        </section>
      </div>
    </template>
  </div>
</template>

<style scoped>
.head { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: 16px 32px; margin-bottom: 40px; }
.sub { margin: 10px 0 0; max-width: 70ch; }
.actions { display: flex; flex-wrap: wrap; gap: 10px; }
.err { color: var(--down); font-weight: 600; }

.states { margin-bottom: 40px; }
.bar { display: flex; gap: 2px; height: 14px; margin: 14px 0 12px; }
.seg { min-width: 6px; border-radius: 2px; }
.legend { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 8px 28px; color: var(--ink-2); font-size: var(--step--1); }
.legend li { display: flex; align-items: baseline; gap: 8px; }
.legend .sw { width: 10px; height: 10px; border-radius: 2px; align-self: center; flex: none; }
.legend .n { font-size: var(--step-1); color: var(--ink); }
.legend .zero .n { color: var(--ink-3); } /* un zéro reste éteint */

.panels { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
.panel { padding: 20px 24px 22px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
dl { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 12px 24px; margin: 18px 0 0; align-items: baseline; }
dt { color: var(--ink-2); }
dd { margin: 0; text-align: right; font-size: var(--step-1); }
.sub-n { display: block; font-family: var(--font); font-size: var(--step--1); color: var(--ink-3); text-shadow: none; }
dd.zero { color: var(--ink-3); }
dd.lit { color: var(--down); text-shadow: var(--glow-down); }
dd.late { color: var(--degraded); }
dd.ok { color: var(--up); font-size: var(--step-0); }
dd.warn { color: var(--degraded); font-size: var(--step-0); }
.note { display: block; font-family: var(--font); font-size: var(--step--1); color: var(--degraded); }
.more { margin: 18px 0 0; font-size: var(--step--1); }
@media (max-width: 760px) { .panels { grid-template-columns: 1fr; } }
</style>
