<script setup lang="ts">
import type { DomainDetail, DomainPeriodStats, Monitor, Series } from '~/utils/types'
import type { Phase } from '~/utils/phases'
import type { Rate } from '~/utils/periodRates'
import type { Bars } from '~/components/MultiLineChart.vue'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
const { home, isPrivate } = useSite()
// Identifiant : 10 chiffres ou lettres ; tout autre texte donne une page introuvable.
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
const { range, label: rangeLabel, carry } = useRange()
const { now } = useLiveState()

// Rendu sur le serveur : le titre, le titre principal et le texte de la page sont dans le HTML que lisent les moteurs de recherche.
const { data: domain, error, refresh: r1 } = useApi<DomainDetail>(() => `/api/domains/${id.value}`, { server: true })
const { data: series, refresh: r2 } = useApi<Series[]>(() => `/api/domains/${id.value}/series`, {
  query: computed(() => ({ range: range.value, points: 48 })), exact: true,
})
// Les indicateurs de la période, pour le domaine et chacune de ses URL. Sur 24 h, la fiche du domaine les porte déjà.
const onDay = computed(() => range.value === DEFAULT_RANGE)
const { data: stats, error: statsErr, refresh: r3 } = useApi<DomainPeriodStats>(() => `/api/domains/${id.value}/stats`, {
  query: computed(() => ({ range: range.value })), enabled: computed(() => !onDay.value), exact: true,
})
watch(onDay, (day) => { if (!day && !stats.value) r3() })
useLive(r1, r2, r3)
const rate = computed<Rate>(() => {
  const d = domain.value, s = stats.value
  if (onDay.value) return { uptime: d?.uptime_24h ?? null, source: d?.uptime_source ?? 'urls', urls: d?.uptime_urls_24h ?? null, p95: d?.p95_total_24h ?? null }
  if (s) return { uptime: s.uptime_pct, source: s.uptime_source, urls: s.uptime_urls_pct, p95: s.p95_total_ms }
  const none = statsErr.value ? null : undefined
  return { uptime: none, source: d?.uptime_source ?? 'urls', urls: none, p95: none }
})
const urlStats = computed(() => new Map(stats.value?.urls.map(u => [u.id, u])))
const urlUptime = (u: Monitor) => (onDay.value ? u.uptime_24h : stats.value ? urlStats.value.get(u.id)?.uptime_pct ?? null : statsErr.value ? null : undefined)
const urlP95 = (u: Monitor) => (onDay.value ? u.p95_total_24h : stats.value ? urlStats.value.get(u.id)?.p95_total_ms ?? null : statsErr.value ? null : undefined)
useSeoPage({
  title: () => (domain.value ? t('dp.seoTitle', { name: domain.value.name }) : 'ntwrkperf'),
  description: () => {
    const d = domain.value
    if (!d) return ''
    const up = d.uptime_24h != null ? t('dp.seoUp', { pct: fmtPct(d.uptime_24h) }) : ''
    return t('dp.seoDescription', { name: d.name, urls: t('dom.nUrls', { n: d.monitors }, d.monitors), up })
  },
  path: () => `/domains/${id.value}`,
})

const seriesById = computed(() => new Map((series.value ?? []).map(s => [s.id, s])))
// Temps d'une phase pour la dernière requête. Sans réponse HTTP (délai dépassé…), on garde les phases exécutées :
// celle où la requête s'est arrêtée est en rouge, les suivantes restent à « — ».
function phaseCell(u: Monitor, p: Phase) {
  const c = u.last_check
  if (!c) return { text: '—' }
  const stopped = failedPhase(c) === p.key
  return { text: phaseText(c, p), stopped, slow: !stopped && overLimit(c, p.key, limitsFor(u, c)), title: stopped ? failureCause(c) : phaseNote(c, p) }
}

// Le certificat qui prend fin le premier parmi les destinations https des URL du domaine, avec l'hôte qui le présente.
const certLine = (at: 'sum' | 'sub') => {
  const { host, not_after } = domain.value?.tls ?? {}
  const n = daysUntil(not_after, now.value)
  return !host || n == null ? '' : n < 0 ? t(`dp.${at}.certExpired`, { host }) : t(`dp.${at}.cert`, { host, n }, n)
}
const nameDays = computed(() => daysUntil(domain.value?.domain_expiry, now.value))
// Une ligne par information.
// Résumé rédigé à partir des mesures : un texte propre à chaque domaine, lisible par les moteurs de recherche.
const every = (s: number) => (s === 60 ? t('dp.everyMinute') : s === 3600 ? t('dp.everyHour') : s % 3600 === 0 ? t('dp.everyHours', { n: s / 3600 }) : s % 60 === 0 ? t('dp.everyMinutes', { n: s / 60 }) : t('dp.everySeconds', { n: s }))
const summary = computed(() => {
  const d = domain.value
  if (!d || !d.urls.length) return []
  const names = d.urls.map(u => u.name)
  const shown = names.length > 6 ? `${names.slice(0, 6).join(', ')}…` : names.join(', ')
  const fastest = Math.min(...d.urls.map(u => u.interval_seconds))
  const out = [t('dp.sum.watched', { name: d.name, urls: t('dom.nUrls', { n: d.monitors }, d.monitors), shown, every: every(fastest) })]

  const down = d.urls.filter(u => u.status === 'down'), slow = d.urls.filter(u => u.status === 'degraded')
  const paused = d.urls.filter(u => u.status === 'paused').length
  let state = down.length
    ? t('dp.sum.nowDown', { n: down.length, names: down.map(u => u.name).join(', ') }, down.length)
    : slow.length
      ? t('dp.sum.nowSlow', { n: slow.length, names: slow.map(u => u.name).join(', ') }, slow.length)
      : d.counts.up ? t('dp.sum.nowOk') : t('dp.sum.nowNone')
  const maint = d.urls.filter(u => u.status === 'maintenance').length
  if (maint) state += ` ${t('dp.sum.maint', { n: maint }, maint).trim()}`
  if (paused) state += ` ${t('dp.sum.paused', { n: paused }, paused).trim()}`
  state += d.open_incidents ? ` ${t('dp.sum.incidentsOpen', { n: d.open_incidents }, d.open_incidents).trim()}` : ` ${t('dp.sum.incidentsNone').trim()}`
  out.push(state)

  const facts: string[] = []
  const { uptime, source, p95 } = rate.value
  if (uptime != null) facts.push(t(source === 'home' ? 'dp.sum.homeUp' : 'dp.sum.urlsUp', { range: rangeLabel.value, pct: fmtPct(uptime) }))
  if (p95 != null) facts.push(t('dp.sum.p95', { ms: fmtMs(p95) }))
  let perf = facts.length ? `${facts.join(t('dp.sum.factsJoin'))}.` : ''
  if (certLine('sum')) perf += `${perf ? ' ' : ''}${certLine('sum')}`
  if (nameDays.value != null && nameDays.value >= 0) perf += `${perf ? ' ' : ''}${t('dp.sum.nameExp', { n: nameDays.value }, nameDays.value)}`
  if (perf) out.push(perf)

  out.push(t('dp.sum.phases'))
  return out.map(fr)
})

const sublines = computed(() => {
  const d = domain.value
  if (!d) return []
  const lines = [t('dp.sub.urlsUp', { urls: t('dom.nUrls', { n: d.monitors }, d.monitors), up: d.counts.up })]
  // Les lignes gardent leur place pendant la lecture (« … ») : la page ne saute pas quand la période change.
  const { uptime, source, urls } = rate.value, range = rangeLabel.value
  if (uptime !== null) lines.push(t(source === 'home' ? 'dp.sub.uptimeHome' : 'dp.sub.uptimeAvg', { range, pct: orWait(uptime, fmtPct) }))
  if (source === 'home' && urls !== null) lines.push(t('dp.sub.urlsAvg', { range, pct: orWait(urls, fmtPct) }))
  if (certLine('sub')) lines.push(certLine('sub'))
  if (nameDays.value != null) lines.push(nameDays.value >= 0 ? t('dp.sub.name', { n: nameDays.value }, nameDays.value) : t('dp.sub.nameExpired'))
  if (d.open_incidents) lines.push(t('dom.sub.incidents', { n: d.open_incidents }, d.open_incidents))
  return lines
})

// Le proxy est une colonne de plus, seulement quand une URL du domaine en a un.
const tablePhases = computed(() => phasesWith((domain.value?.urls ?? []).some(u => (u.last_check?.proxy_ms ?? 0) > 0)))
const lines = computed(() => (domain.value?.urls ?? []).map((u) => {
  const buckets = seriesById.value.get(u.id)?.buckets ?? []
  return {
    name: u.name,
    points: buckets.map(b => [b.t, curveBucket(b).p95_total_ms] as [string, number | null]),
    maint: new Set(buckets.filter(drawnFromMaintenance).map(b => b.t)),
  }
}))

// Requêtes en échec et lentes de toutes les URL du domaine, additionnées par tranche de temps (barres sous les courbes).
const bars = computed<Bars>(() => {
  const byTime = new Map<string, { errors: number, slow: number, maintenance: number }>()
  for (const u of domain.value?.urls ?? []) {
    for (const b of seriesById.value.get(u.id)?.buckets ?? []) {
      const t = byTime.get(b.t) ?? { errors: 0, slow: 0, maintenance: 0 }
      const p = bucketParts(b)
      t.errors += p.failures
      t.slow += p.slow
      t.maintenance += p.maintenance
      byTime.set(b.t, t)
    }
  }
  const times = [...byTime.keys()].sort()
  return {
    errors: times.map(t => [t, byTime.get(t)!.errors] as [string, number]),
    slow: times.map(t => [t, byTime.get(t)!.slow] as [string, number]),
    maintenance: times.map(t => [t, byTime.get(t)!.maintenance] as [string, number]),
  }
})
</script>

<template>
  <div>
    <LoadError v-if="error" :error="error" />
    <LoadingSpinner v-else-if="!domain" />
    <template v-else>
      <nav class="crumbs" :aria-label="t('dp.crumbs')">
        <NuxtLinkLocale :to="{ path: home, query: route.query }">{{ t('nav.domains') }}</NuxtLinkLocale>
      </nav>
      <header class="hero">
        <StatusDot :status="domain.status" size="md" class="hero-dot" />
        <h1 class="headline title">
          <DomainIcon v-if="domain.icon_v" :d="domain" :size="34" />
          <span>{{ t('dp.title', { name: domain.name }) }}</span>
        </h1>
        <p class="muted sub"><span v-for="l in sublines" :key="l" class="line">{{ l }}</span></p>
        <!-- Les alertes du site ne couvrent pas les espaces : pas d'abonnement par adresse, les alertes se règlent dans le compte. -->
        <p v-if="domain.space_id" class="muted subscribe">
          <i18n-t keypath="dp.spaceAlerts" scope="global">
            <template #account><NuxtLinkLocale to="/compte">{{ t('dp.spaceAlertsLink') }}</NuxtLinkLocale></template>
          </i18n-t>
        </p>
        <SubscribeForm v-else :domain-id="domain.id" :domain-name="domain.name" :label="t('dp.subscribeLabel')" :own-only="isPrivate" class="subscribe" />
      </header>

      <!-- Le certificat du domaine : un bouton visible (le petit cadenas du titre passait inaperçu). Rien sans destination https. -->
      <section v-if="domain.tls" class="block">
        <div class="block-head">
          <h2 class="section-title">{{ t('dp.ssl') }}</h2>
        </div>
        <TlsLock :summary="domain.tls" :domain-id="domain.id" :name="domain.name" :size="18" :text="t('dp.sslOpen')" />
      </section>

      <section class="block">
        <div class="block-head">
          <h2 class="section-title">{{ t('dp.urls') }}</h2>
        </div>
        <p v-if="statsErr && !stats && !onDay" class="down-t" role="alert">{{ t('load.periodFailed', { range: rangeLabel }) }}</p>
        <PeriodNote v-if="stats && !onDay" :coverage="stats.coverage" :since="stats.since" :until="stats.until" />
        <p v-if="!onDay && stats?.coverage.resolutions.some(r => r !== 'raw')" class="muted">{{ t('dom.p95Purged') }}</p>
        <div class="table-scroll">
          <table class="grid-table urls stack nohead">
            <thead>
              <tr>
                <th>URL</th>
                <th class="r">{{ t('dp.colCode') }}</th>
                <th v-for="p in tablePhases" :key="p.key" class="r hide-sm" :class="`c-${p.key}`" :title="p.hint">{{ p.label }}</th>
                <th class="r total c-total">{{ t('dp.colTotal') }}</th>
                <th class="r">{{ t('dom.colP95', { range: rangeLabel }) }}</th>
                <th class="r hide-md">{{ t('dp.colSize') }}</th>
                <th class="hide-md">{{ t('dp.colChecked') }}</th>
                <th class="r">{{ t('dom.colUptimeRange', { range: rangeLabel }) }}</th>
                <th class="hist hide-sm">{{ t('dom.colHistory', { range: rangeLabel }) }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="u in domain.urls" :key="u.id" class="clickable" :class="[`st-${u.status}`, { paused: u.status === 'paused' }]"
                  @click="navigateTo(localePath({ path: `/monitors/${u.id}`, query: carry }))">
                <td class="wide">
                  <div class="uname">
                    <StatusDot :status="u.status" />
                    <NuxtLinkLocale :to="{ path: `/monitors/${u.id}`, query: route.query }" @click.stop>{{ u.name }}</NuxtLinkLocale>
                  </div>
                  <div class="path muted"><span class="method">{{ u.method }}</span> {{ pathOf(u.url) }}<span v-if="scopeOf(u) === 'final'" class="final" :title="t('scope.line', { scope: t('scope.short.final') })"> · {{ t('scope.short.final') }}</span></div>
                  <div v-if="u.status === 'down'" class="cause">{{ failureCause(u.last_check) }}</div>
                </td>
                <td class="r num" :class="{ 'down-t': u.last_check && !u.last_check.success && !u.last_check.planned_id }" :data-label="t('dp.colCode')">{{ u.last_check?.status_code || '—' }}</td>
                <td v-for="{ key, x } in tablePhases.map(p => ({ key: p.key, x: phaseCell(u, p) }))" :key="key" class="r num hide-sm"
                    :class="{ 'deg-t': x.slow, 'down-t': x.stopped }" :title="x.title">{{ x.text }}</td>
                <td class="r num total" :class="{ 'down-t': u.last_check && !u.last_check.status_code }" :data-label="t('dp.colTotal')">{{ u.last_check?.total_ms ? fmtMs(u.last_check.total_ms) : '—' }}</td>
                <td class="r num" :data-label="t('dom.colP95', { range: rangeLabel })">{{ orWait(urlP95(u), fmtMs) }}</td>
                <td class="r num hide-md">{{ fmtBytes(u.last_check?.size_bytes) }}</td>
                <td class="muted hide-md nowrap"><ClientOnly>{{ fmtAgo(u.last_check?.checked_at, now) }}</ClientOnly></td>
                <td class="r num" :data-label="t('dom.colUptimeRange', { range: rangeLabel })">{{ orWait(urlUptime(u), fmtPct) }}</td>
                <td class="hist wide"><HistoryStrip :buckets="seriesById.get(u.id)?.buckets ?? []" :height="18" fit /></td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <section v-if="domain.urls.length" class="block">
        <div class="block-head">
          <h2 class="section-title">{{ t('dp.chartTitle', { range: rangeLabel }) }}</h2>
        </div>
        <MultiLineChart :lines="lines" :bars="bars" />
      </section>

      <section v-if="summary.length" class="block summary">
        <h2 class="section-title">{{ t('dp.summaryTitle', { name: domain.name }) }}</h2>
        <p v-for="(line, i) in summary" :key="i">{{ line }}</p>
        <i18n-t keypath="dp.summaryFoot" tag="p">
          <template #link><NuxtLinkLocale to="/documentation">{{ t('dom.howto.docsLink') }}</NuxtLinkLocale></template>
        </i18n-t>
      </section>
    </template>
  </div>
</template>

<style scoped>
.crumbs { font-size: var(--step--1); color: var(--ink-2); margin-bottom: 8px; }
.hero { margin-bottom: 0; }
.sub .line { display: block; }
.title { display: flex; align-items: center; gap: 14px; }
/* Sur téléphone, un nom de domaine courant tient sur sa ligne sans être coupé au milieu. */
@media (max-width: 480px) { .title { gap: 10px; font-size: var(--step-2); } }
.hero-dot { align-self: center; transform: none; } /* le titre porte l'icône : on centre la pastille sur la ligne */
.subscribe { grid-column: 2; margin-top: 20px; }
.block { margin-top: 48px; }
.summary p { margin: 12px 0 0; max-width: 75ch; color: var(--ink-2); text-wrap: pretty; }
.summary h2 { margin-bottom: 4px; }
.block-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; margin-bottom: 16px; }
.table-scroll { overflow-x: auto; }
.uname { display: flex; align-items: center; gap: 10px; font-weight: 600; }
.uname a { text-decoration: none; }
.uname a:hover { text-decoration: underline; }
.path { margin: 2px 0 0 20px; font-size: var(--step--1); overflow-wrap: anywhere; }
.cause { margin: 4px 0 0 20px; max-width: 46ch; font-size: var(--step--1); color: var(--down); text-wrap: pretty; }
.method { font-weight: 600; font-stretch: 85%; color: var(--ink-3); }
.down-t { color: var(--down); }
.deg-t { color: var(--degraded); }
/* Colonnes séparées par un filet discret, chacune assez large pour ses valeurs. */
.urls td, .urls th { font-size: var(--step--1); padding-left: 10px; padding-right: 10px; }
.urls td + td, .urls th + th { border-left: 1px solid var(--line-soft); }
.urls th:not(:first-child) { min-width: 72px; }
.urls td:first-child, .urls th:first-child { padding-left: 0; min-width: 170px; }
.urls th:not(:first-child), .urls td:not(:first-child) { text-align: center; } /* tout est centré, sauf l'URL */
.hist { width: 150px; }
.nowrap { white-space: nowrap; }
tr.paused { opacity: 0.6; }
@media (max-width: 1500px) { .hide-md { display: none; } } /* le rail de gauche prend 248 px */
@media (max-width: 720px) { .hide-sm { display: none; } }
/* Téléphone et tablette : une fiche par URL (voir .stack), sans les filets de colonnes ni les phases, qui restent sur la fiche
   de l'URL. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .urls.stack td { border-left: 0; text-align: left; padding: 0; }
  .urls.stack td:not(:first-child) { text-align: left; }
  .urls.stack td.hide-md, .urls.stack td.hide-sm { display: none; }
  .hist { width: auto; }
  .uname a { min-width: 0; overflow-wrap: anywhere; }
}
</style>
