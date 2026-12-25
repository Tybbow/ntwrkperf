<script setup lang="ts">
// Plusieurs séries (une par URL) sur le même axe : comparer les tendances.
import VChart from 'vue-echarts'
import '~/utils/echarts-setup'

/** maint : les instants dont la valeur vient de requêtes faites en maintenance, dite dans l'infobulle. */
export interface Line { name: string; points: Array<[string, number | null]>; maint?: Set<string> }
/** Histogramme superposé, au bas du graphique : requêtes en échec et requêtes lentes par tranche de temps. */
export interface Bars { errors: Array<[string, number]>; slow: Array<[string, number]>; maintenance: Array<[string, number]> }
const props = withDefaults(defineProps<{ lines: Line[]; bars?: Bars; height?: number; format?: (v: number) => string }>(), {
  height: 260, format: (v: number) => fmtMs(v), bars: undefined,
})
const total = (a: Array<[string, number]>) => a.reduce((n, [, v]) => n + v, 0)
const { t } = useI18n()
const errorCount = computed(() => (props.bars ? total(props.bars.errors) : 0))
const slowCount = computed(() => (props.bars ? total(props.bars.slow) : 0))
const maintCount = computed(() => (props.bars ? total(props.bars.maintenance) : 0))
const barCount = computed(() => errorCount.value + slowCount.value + maintCount.value)
const c = useChartColors()
const hl = ref<number | null>(null) // courbe survolée dans la légende
const picked = ref<number[]>([]) // courbes choisies par clic (vide = toutes)
function pick(i: number) {
  picked.value = picked.value.includes(i) ? picked.value.filter(x => x !== i) : [...picked.value, i]
}
// Teintes neutres distinctes des états ; la rampe des phases est réservée aux phases.
const PALETTE = ['#7fa6ff', '#3cc4c8', '#d987d4', '#c2d26a', '#f19a62', '#9cbfd8', '#b9a2f5', '#e3c97a'] // lisibles sur fond noir

const option = computed(() => {
  const col = c.value
  if (!col['--ink']) return null
  const base = baseOption(col)
  return {
    ...base,
    tooltip: {
      ...base.tooltip,
      // Même date que sur la page d'une URL (jj/mm/aaaa hh:mm:ss), et non celle d'ECharts (aaaa-mm-jj).
      formatter: (items: any[]) => {
        if (!items.length) return ''
        const note = `<span style="color:${col['--maint']}">${tr('chart.maintenanceValues')}</span>`
        const rows = items.filter(i => i.value?.[1] != null).map(i =>
          `${i.marker} ${i.seriesName} <span style="float:right;margin-left:16px">${i.seriesType === 'bar' ? i.value[1] : props.format(i.value[1])}</span>${i.data?.maint ? `<br>${note}` : ''}`)
        return [`<strong>${fmtDateTime(items[0].value[0])}</strong>`, ...rows].join('<br>')
      },
    },
    yAxis: [
      { ...base.yAxis, axisLabel: { color: col['--ink-2'], formatter: props.format } },
      // Axe des barres : masqué, et étendu pour que les barres restent dans le quart du bas, sous les courbes.
      { type: 'value', show: false, minInterval: 1, splitLine: { show: false }, max: (v: { max: number }) => Math.max(4, v.max * 4) },
    ],
    series: [...(props.bars && barCount.value > 0 ? [
      { name: tr('chart.failed'), data: props.bars.errors, color: col['--down'] },
      { name: tr('chart.slow'), data: props.bars.slow, color: col['--degraded'] },
      { name: tr('chart.maintenance'), data: props.bars.maintenance, color: col['--maint'] },
    ].map(b => ({
      name: b.name, type: 'bar', stack: 'problemes', yAxisIndex: 1, z: 1, barMaxWidth: 14, data: b.data,
      itemStyle: { color: b.color, opacity: 0.85 }, emphasis: { disabled: true },
    })) : []), ...props.lines.flatMap((l, i) => picked.value.length && !picked.value.includes(i) ? [] : [{
      name: l.name, type: 'line', connectNulls: false, ...hoverDot(PALETTE[i % PALETTE.length]!, l.points.length),
      lineStyle: { color: PALETTE[i % PALETTE.length], width: hl.value === i ? 3.75 : 1.75, opacity: hl.value != null && hl.value !== i ? 0.15 : 1 },
      data: withDots(l.points).map((d, k) => (l.maint?.has(l.points[k]![0]) ? { ...d, maint: true } : d)), z: 3,
    }])],
  }
})
</script>

<template>
  <div>
    <ul v-if="lines.length > 1" class="legend">
      <li v-for="(l, i) in lines" :key="l.name" tabindex="0" role="button" :aria-pressed="picked.includes(i)"
          :class="{ off: picked.length && !picked.includes(i) }" @click="pick(i)" @keydown.enter.space.prevent="pick(i)"
          @mouseenter="hl = i" @mouseleave="hl = null" @focus="hl = i" @blur="hl = null">
        <span class="sw" :style="{ background: PALETTE[i % PALETTE.length] }" aria-hidden="true" />{{ l.name }}
      </li>
    </ul>
    <p v-if="bars" class="bars-key muted">
      <template v-if="barCount">
        {{ t('chart.barsKey') }}
        <span class="k"><span class="bar-sw" style="background: var(--down)" aria-hidden="true" />{{ t('chart.nFailed', { n: errorCount }, errorCount) }}</span>
        <span class="k"><span class="bar-sw" style="background: var(--degraded)" aria-hidden="true" />{{ t('chart.nSlow', { n: slowCount }, slowCount) }}</span>
        <span v-if="maintCount" class="k"><span class="bar-sw" style="background: var(--maint)" aria-hidden="true" />{{ t('chart.nMaintenance', { n: maintCount }) }}</span>
      </template>
      <template v-else>{{ t('chart.noProblems') }}</template>
    </p>
    <div :style="{ height: `${height}px` }">
      <ClientOnly>
        <VChart v-if="option" :option="option" autoresize />
      </ClientOnly>
    </div>
  </div>
</template>

<style scoped>
.legend { display: flex; flex-wrap: wrap; gap: 6px 20px; list-style: none; margin: 0 0 8px; padding: 0; font-size: var(--step--1); color: var(--ink-2); }
.legend li { display: flex; align-items: center; gap: 6px; cursor: pointer; }
.legend li.off { opacity: 0.45; }
.legend li:hover, .legend li:focus-visible { color: var(--ink); }
.sw { width: 14px; height: 3px; border-radius: 2px; }
.bars-key { display: flex; flex-wrap: wrap; gap: 4px 20px; margin: 0 0 8px; font-size: var(--step--1); }
.bars-key .k { display: inline-flex; align-items: center; gap: 6px; color: var(--ink-2); }
.bar-sw { width: 10px; height: 10px; border-radius: 2px; }
</style>
