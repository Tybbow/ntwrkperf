<script setup lang="ts">
// Synthèse en quatre blocs : URL surveillées, groupes affectés, incidents ouverts, maintenance. Chaque nombre dit ce qu'il
// compte (URL, domaines distincts, groupes, incidents) et mène à une liste dont le total se rapproche du sien. Quand la
// collecte n'est pas en état, les blocs gardent leurs dernières valeurs avec la mention « Données anciennes ».
import type { Status } from '~/utils/types'

const { t } = useI18n()
const dash = inject(dashKey)!
const urls = computed(() => dash.data.value?.urls)
const groups = computed(() => dash.data.value?.groups)
const inc = computed(() => dash.data.value?.incidents)
const maint = computed(() => dash.data.value?.maintenance)
const totals = computed(() => (inc.value ? openTotals(inc.value) : null))
const old = computed(() => !dash.fresh.value)

// URL par état : une barre segmentée aux largeurs exactes (un petit effectif n'est pas gonflé, il est dit dans la légende).
const STATES: Array<{ key: Status; color: string; filter?: string }> = [
  { key: 'up', color: 'var(--up-bar)' },
  { key: 'degraded', color: 'var(--degraded)', filter: 'degraded' },
  { key: 'down', color: 'var(--down)', filter: 'down' },
  { key: 'nodata', color: 'var(--nodata)' },
  { key: 'paused', color: 'var(--paused)', filter: 'paused' },
]
const word = (key: Status, n: number) => (key === 'degraded' ? t('statusWord.slow', { n }, n) : t(`statusWord.${key === 'up' ? 'up' : key}`, { n }))
const segments = computed(() => STATES.map(s => ({ ...s, n: urls.value?.by_status[s.key] ?? 0 })))
const urlsPath = computed(() => `${dash.root.value}/urls`)
const filterTo = (f?: string) => (f ? { path: urlsPath.value, query: { etat: f } } : null)
</script>

<template>
  <section class="sum" :aria-label="t('adm.dash.a11y.summary')">
    <article class="blk" aria-labelledby="b-urls">
      <h2 id="b-urls" class="h">{{ t('adm.dash.urls.title') }} <span v-if="old && urls" class="old">{{ t('adm.dash.oldTag') }}</span></h2>
      <DashRetry section="urls" :kept="!!urls" />
      <template v-if="urls">
        <p class="big num"><NuxtLink prefetch-on="interaction" :to="urlsPath">{{ fmtInt(urls.total) }}</NuxtLink> <span class="unit">URL</span></p>
        <p class="sub">{{ t('adm.dash.urls.detail', { active: fmtInt(urls.active), paused: fmtInt(urls.paused), domains: t('adm.dash.urls.domains', { n: fmtInt(urls.domains) }, urls.domains) }) }}</p>
        <div v-if="urls.total" class="bar" role="img" :aria-label="`${t('adm.dash.states')} : ${segments.filter(s => s.n).map(s => `${s.n} ${word(s.key, s.n)}`).join(', ')}`">
          <span v-for="s in segments.filter(x => x.n)" :key="s.key" class="seg" :style="{ flexGrow: s.n, background: s.color }" />
        </div>
        <p v-else class="sub">{{ t('adm.dash.urls.empty') }}</p>
        <ul class="legend" :aria-label="t('adm.dash.states')">
          <li v-for="s in segments" :key="s.key" :class="{ zero: !s.n }">
            <span class="sw" :style="{ background: s.color }" aria-hidden="true" />
            <NuxtLink prefetch-on="interaction" v-if="filterTo(s.filter) && s.n" :to="filterTo(s.filter)!"><b class="num">{{ fmtInt(s.n) }}</b> {{ word(s.key, s.n) }}</NuxtLink>
            <template v-else><b class="num">{{ fmtInt(s.n) }}</b> {{ word(s.key, s.n) }}</template>
          </li>
        </ul>
        <p v-if="urls.maintenance" class="sub">
          <NuxtLink prefetch-on="interaction" :to="{ path: urlsPath, query: { etat: 'maintenance' } }">{{ t('adm.dash.urls.maint', { n: fmtInt(urls.maintenance) }) }}</NuxtLink>
        </p>
      </template>
    </article>

    <article class="blk" aria-labelledby="b-groups">
      <h2 id="b-groups" class="h">{{ t('adm.dash.groups.title') }} <span v-if="old && groups" class="old">{{ t('adm.dash.oldTag') }}</span></h2>
      <DashRetry section="groups" :kept="!!groups" compact />
      <template v-if="groups">
        <template v-if="groups.evaluated">
          <p class="big num" :class="{ lit: groups.down && !old, warn: !groups.down && groups.slow && !old, zero: !groups.down && !groups.slow }">
            {{ t('adm.dash.groups.ratio', { hit: fmtInt(groups.roots_affected + groups.subgroups_affected), total: fmtInt(groups.evaluated) }) }}
          </p>
          <p class="sub">{{ groups.down || groups.slow ? t('adm.dash.groups.kinds', { down: groups.down, slow: groups.slow }) : t(old ? 'adm.dash.oldNone' : 'adm.dash.groups.none') }}</p>
          <p class="sub">{{ t('adm.dash.groups.levels', { roots: groups.roots_affected, rootsTotal: groups.roots, subs: groups.subgroups_affected, subsTotal: groups.subgroups }) }}</p>
          <p v-if="groups.items.length" class="more"><a href="#groupes-a-examiner">{{ t('adm.dash.groups.see') }}</a></p>
        </template>
        <template v-else>
          <p class="sub">{{ t('adm.dash.groups.empty') }}</p>
          <p class="more"><NuxtLink prefetch-on="interaction" :to="`${dash.root.value}/groupes`">{{ t('adm.dash.groups.create') }}</NuxtLink></p>
        </template>
      </template>
    </article>

    <article class="blk" aria-labelledby="b-inc">
      <h2 id="b-inc" class="h">{{ t('adm.dash.inc.title') }} <span v-if="old && inc" class="old">{{ t('adm.dash.oldTag') }}</span></h2>
      <DashRetry section="incidents" :kept="!!inc" compact />
      <template v-if="inc && totals">
        <p class="big num" :class="{ lit: totals.total && !old, zero: !totals.total }"><a href="#incidents-a-traiter">{{ fmtInt(totals.total) }}</a></p>
        <p class="sub">{{ t('adm.dash.inc.urls', { n: totals.url, kinds: `${t('adx.dash.nDown', { n: inc.open_url_down }, inc.open_url_down)}, ${t('adx.dash.nSlow', { n: inc.open_url_slow }, inc.open_url_slow)}` }) }}</p>
        <p class="sub">{{ t('adm.dash.inc.groups', { n: totals.group, kinds: `${t('adx.dash.nDown', { n: inc.open_group_down }, inc.open_group_down)}, ${t('adx.dash.nSlow', { n: inc.open_group_slow }, inc.open_group_slow)}` }) }}</p>
        <p class="sub apart">{{ t('adm.dash.inc.opened24h', { n: fmtInt(totals.opened24h) }, totals.opened24h) }}</p>
        <p class="more"><NuxtLinkLocale prefetch-on="interaction" :to="{ path: '/incidents', query: { status: 'open' } }">{{ t('adm.dash.inc.see') }}<SiteMark /></NuxtLinkLocale></p>
      </template>
    </article>

    <article class="blk" aria-labelledby="b-maint">
      <h2 id="b-maint" class="h">{{ t('adm.dash.maint.title') }} <span v-if="old && maint" class="old">{{ t('adm.dash.oldTag') }}</span></h2>
      <DashRetry section="maintenance" :kept="!!maint" compact />
      <template v-if="maint">
        <p class="big num" :class="{ info: maint.detected && !old, zero: !maint.detected }"><NuxtLink prefetch-on="interaction" v-if="maint.detected" :to="{ path: urlsPath, query: { etat: 'maintenance' } }">{{ fmtInt(maint.detected) }}</NuxtLink><template v-else>0</template> <span class="unit">URL</span></p>
        <p class="sub">{{ maint.detected ? t('adm.dash.maint.note') : t(old ? 'adm.dash.oldNone' : 'adm.dash.maint.none') }}</p>
        <p v-if="maint.detected" class="more"><a href="#maintenances">{{ t('adm.dash.maint.see') }}</a></p>
      </template>
    </article>
  </section>
</template>

<style scoped>
.sum { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
.blk { padding: 14px 20px 16px; min-width: 0; }
.blk + .blk { border-left: 1px solid var(--line-soft); }
.blk:first-child { padding-left: 0; }
.h { margin: 0 0 6px; font: 600 var(--step--1) var(--font); letter-spacing: 0.02em; text-transform: none; color: var(--ink-2); display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.old { font-size: 0.72rem; font-weight: 600; color: var(--degraded); border: 1px solid var(--degraded); border-radius: 999px; padding: 0 7px; white-space: nowrap; }
.big { margin: 0; font: 600 var(--step-3) var(--font-mono); line-height: 1.1; letter-spacing: -0.02em; color: var(--ink); }
.big a { color: inherit; text-decoration: none; }
.big a:hover { text-decoration: underline; text-underline-offset: 4px; }
.big .unit { font: 500 var(--step--1) var(--font); color: var(--ink-3); letter-spacing: 0; }
.big.lit { color: var(--down); text-shadow: var(--glow-down); }
.big.warn { color: var(--degraded); }
.big.info { color: var(--maint); }
.big.zero { color: var(--ink-3); }
.sub { margin: 4px 0 0; font-size: var(--step--1); color: var(--ink-2); text-wrap: pretty; }
.sub.apart { margin-top: 8px; padding-top: 8px; border-top: 1px dashed var(--line); }
.more { margin: 8px 0 0; font-size: var(--step--1); }
.bar { display: flex; gap: 2px; height: 10px; margin: 10px 0 8px; }
.seg { min-width: 0; border-radius: 2px; }
.legend { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 2px 14px; font-size: var(--step--1); color: var(--ink-2); }
.legend li { display: inline-flex; align-items: center; gap: 6px; }
.legend .sw { width: 9px; height: 9px; border-radius: 2px; flex: none; }
.legend b { font-weight: 600; color: var(--ink); }
.legend .zero b { color: var(--ink-3); }
.legend a { color: inherit; text-decoration-color: var(--ink-3); text-underline-offset: 3px; }
@media (max-width: 1100px) {
  .sum { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .blk:nth-child(3) { border-left: 0; padding-left: 0; }
  .blk:nth-child(n + 3) { border-top: 1px solid var(--line-soft); }
}
@media (max-width: 640px) {
  .sum { grid-template-columns: minmax(0, 1fr); }
  .blk, .blk + .blk, .blk:first-child { padding-left: 0; padding-right: 0; border-left: 0; }
  .blk + .blk { border-top: 1px solid var(--line-soft); }
}
</style>
