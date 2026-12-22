<script setup lang="ts">
// « Statistiques de la sélection » : sous le graphique, tant qu'il est zoomé. Elles s'ajoutent à celles de la période sans les
// remplacer. En mode moyenné, seuls les comptes s'additionnent d'une tranche à l'autre : les durées demandent les données brutes.
import type { SelectionStats } from '~/utils/selectionStats'

const props = defineProps<{
  stats: SelectionStats | null // données brutes
  counts: { checks: number; matching: number | null; failures: number | null } | null // mode moyenné, null tant que le filtre se lit
  filtered: boolean
  rawFrom: number | null // les mesures brutes ne commencent que là, après le début de la sélection
}>()
const { t } = useI18n()
const n = (v: number | null | undefined) => (v == null ? '…' : fmtInt(v))
const of = computed(() => props.stats ?? props.counts)
const note = computed(() => [
  props.stats?.first && props.stats.last ? t('sel.firstLast', { first: fmtDateTime(props.stats.first), last: fmtDateTime(props.stats.last) }) : '',
  t('sel.population'),
].filter(Boolean).join(' '))
</script>

<template>
  <section v-if="of" class="sel" aria-labelledby="sel-title">
    <h3 id="sel-title">{{ t('sel.title') }}</h3>
    <dl>
      <Metric :label="t('sel.checks')" :value="n(of.checks)" />
      <Metric v-if="filtered" :label="t('sel.matching')" :value="n(of.matching)" />
      <Metric :label="t('mon.m.failures')" :value="n(of.failures)" :tone="of.failures ? 'down' : null" />
      <template v-if="stats">
        <Metric :label="t('sel.latencies')" :value="n(stats.latencies)" :hint="t('sel.population')" />
        <Metric :label="t('mon.min')" :value="fmtMs(stats.min)" />
        <Metric :label="t('mon.avg')" :value="fmtMs(stats.mean)" />
        <Metric :label="t('mon.max')" :value="fmtMs(stats.max)" />
        <Metric :label="t('mon.m.median')" :value="fmtMs(stats.median)" />
        <Metric label="p95" :value="fmtMs(stats.p95)" />
      </template>
      <div v-else class="wait">
        <dt>{{ t('sel.durations') }}</dt>
        <dd>{{ t('sel.rawOnly') }}</dd>
      </div>
    </dl>
    <p v-if="stats" class="more">{{ note }}</p>
    <p v-if="rawFrom" class="more" role="status">{{ t('sel.partial', { from: fmtDateTime(new Date(rawFrom).toISOString()) }) }}</p>
  </section>
</template>

<style scoped>
.sel { margin-top: 20px; padding-top: 14px; border-top: 1px solid var(--line); }
h3 { margin: 0 0 12px; font-size: var(--step-0); font-weight: 650; }
dl { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 14px; margin: 0; }
.wait { grid-column: span 2; min-width: 0; }
.wait dt { font-size: var(--step--1); color: var(--ink-2); }
.wait dd { margin: 6px 0 0; }
.more { margin: 12px 0 0; font-size: var(--step--1); color: var(--ink-2); text-wrap: pretty; }
</style>
