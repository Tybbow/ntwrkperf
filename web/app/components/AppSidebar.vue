<script setup lang="ts">
// Barre de gauche : état global toujours visible, dernière mise à jour en bas.
import type { Overview } from '~/utils/types'

const { t } = useI18n()
const { lastUpdate } = useLiveState()
const { data: o, refresh } = useApi<Overview>('/api/overview')
watch(lastUpdate, () => { refresh() }) // relue à chaque actualisation de la page affichée
// Les compteurs de problèmes mènent à la liste, triée par état : les domaines concernés sont en tête.
const route = useRoute()
const { home } = useSite()
const toList = computed(() => ({ path: home.value, query: { vue: 'liste', ...(route.query.range ? { range: route.query.range } : {}) } }))
</script>

<template>
  <aside class="side" :aria-label="t('health.title')">
    <section v-if="o" class="health">
      <p class="health-title">{{ t('health.title') }}</p>
      <ul>
        <li class="down" :class="{ lit: o.counts.down > 0 }">
          <NuxtLinkLocale v-if="o.counts.down" :to="toList" class="jump"><span class="n num">{{ o.counts.down }}</span> {{ t('statusWord.down', o.counts.down) }}</NuxtLinkLocale>
          <template v-else><span class="n num">0</span> {{ t('statusWord.down', 0) }}</template>
        </li>
        <li class="degraded" :class="{ lit: o.counts.degraded > 0 }">
          <NuxtLinkLocale v-if="o.counts.degraded" :to="toList" class="jump"><span class="n num">{{ o.counts.degraded }}</span> {{ t('statusWord.slow', o.counts.degraded) }}</NuxtLinkLocale>
          <template v-else><span class="n num">0</span> {{ t('statusWord.slow', 0) }}</template>
        </li>
        <li class="up"><span class="n num">{{ o.counts.up }}</span> {{ t('statusWord.up') }}</li>
        <li v-if="o.counts.nodata" class="nodata"><span class="n num">{{ o.counts.nodata }}</span> {{ t('statusWord.nodata') }}</li>
        <li v-if="o.counts.paused" class="paused"><span class="n num">{{ o.counts.paused }}</span> {{ t('statusWord.paused') }}</li>
      </ul>
      <div class="block">
        <p class="health-title">{{ t('health.availability') }}</p>
        <p class="uptime">24 h <strong class="num">{{ fmtPct(o.uptime_24h) }}</strong></p>
        <StatusRing :counts="o.counts" class="ring" />
      </div>
      <div class="block">
        <p class="health-title">{{ t('health.incidents') }}</p>
        <NuxtLinkLocale v-if="o.open_incidents" to="/incidents" class="incidents">
          {{ t('health.open', { n: o.open_incidents }, o.open_incidents) }}
        </NuxtLinkLocale>
        <p v-else class="none">{{ t('health.none') }}</p>
      </div>
    </section>
    <LiveStatus class="live" />
  </aside>
</template>

<style scoped>
.side {
  position: sticky; top: 57px; height: calc(100vh - 57px); overflow-y: auto;
  display: flex; flex-direction: column; gap: 24px; padding: 24px 18px 20px;
  border-right: 1px solid var(--line); background: var(--paper);
}
.health-title { margin: 0 0 10px; font-size: var(--step--1); font-weight: 500; color: var(--ink-3); }
.health ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
.health li { display: flex; align-items: baseline; gap: 10px; }
.health .n { min-width: 2.2ch; text-align: right; font-size: var(--step-1); color: var(--ink-3); }
/* Une valeur à zéro reste éteinte ; dès qu'il y a un problème, elle s'allume. */
.health .down.lit .n { color: var(--down); text-shadow: var(--glow-down); }
.health .degraded.lit .n { color: var(--degraded); text-shadow: var(--glow-degraded); }
.health .down.lit, .health .degraded.lit { color: var(--ink); }
.health .up .n { color: var(--up); }
.jump { display: flex; align-items: baseline; gap: 10px; color: inherit; text-decoration: none; }
.jump:hover { text-decoration: underline; text-underline-offset: 3px; }
/* Chaque bloc a son titre, séparé du précédent par un filet. */
.block { margin-top: 18px; padding-top: 14px; border-top: 1px solid var(--line-soft); }
.uptime { margin: 0; font-size: var(--step--1); color: var(--ink-2); display: flex; justify-content: space-between; gap: 8px; }
.uptime strong { color: var(--ink); font-weight: 500; }
.ring { margin-top: 16px; }
.incidents { display: block; font-size: var(--step--1); color: var(--down); text-decoration: none; }
.none { margin: 0; font-size: var(--step--1); color: var(--ink-3); }
.incidents:hover { text-decoration: underline; }
.live { margin-top: auto; }
@media (max-width: 960px) { .side { display: none; } }
</style>
