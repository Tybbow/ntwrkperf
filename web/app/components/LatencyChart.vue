<script setup lang="ts">
// Latence par intervalle : moyenne empilée par phase, et/ou lignes du temps total
// (minimum, maximum, p95, moyenne tronquée), plus le seuil total.
import VChart from 'vue-echarts'
import '~/utils/echarts-setup'
import type { Bucket } from '~/utils/types'

const props = defineProps<{
  buckets: Bucket[]
  threshold?: number | null
  height?: number
  avg?: boolean; min?: boolean; max?: boolean; p95?: boolean; trim?: boolean
  highlight?: string | null // nom de la série à mettre en surbrillance
  only?: string[] // si non vide : n'afficher que ces séries
  xMin?: number; xMax?: number // bornes de l'axe du temps (ms) : la période demandée, données ou pas
  zeroEmpty?: boolean // filtre par code HTTP : un intervalle sans requête retenue tombe à 0 au lieu de relier ses voisins
}>()
const c = useChartColors()
// Ce que montre le graphique, en une phrase : le canvas n'est pas lisible par un lecteur d'écran.
const summary = computed(() => {
  const b = props.buckets.filter(x => x.checks > 0 && x.avg_total_ms != null)
  if (!b.length) return tr('chart.summaryEmpty')
  const n = b.reduce((s, x) => s + x.checks, 0)
  const avg = b.reduce((s, x) => s + (x.avg_total_ms ?? 0) * x.checks, 0) / n
  // reduce et non Math.min(...) : en données brutes, des centaines de milliers de points
  const min = b.reduce<number | null>((m, x) => (x.min_total_ms != null && (m == null || x.min_total_ms < m) ? x.min_total_ms : m), null)
  const max = b.reduce<number | null>((m, x) => (x.max_total_ms != null && (m == null || x.max_total_ms > m) ? x.max_total_ms : m), null)
  return tr('chart.summary', { from: fmtDateTime(b[0]!.t), to: fmtDateTime(b[b.length - 1]!.t), n: b.length, avg: fmtMs(avg),
    min: min == null ? '—' : fmtMs(min), max: max == null ? '—' : fmtMs(max) })
})
// Le proxy est une couche de plus, seulement quand les données ont un temps de proxy.
const phases = computed(() => phasesWith(bucketsUseProxy(props.buckets)))

// Zoom vertical, depuis la base : la glissière à droite abaisse le haut de l'axe. Un pic isolé (timeout de 10 s)
// n'écrase plus les valeurs normales ; en remontant la glissière, tout redevient visible. Échelle logarithmique :
// la glissière reste précise même quand le pic vaut 100 fois la valeur courante.
const GRID_LEFT = 64
const GRID_RIGHT = 16
const zoom = ref(1) // 1 = axe complet, 0 = zoom maximal
const shows = (name: string) => !props.only?.length || props.only.includes(name)
const visiblePhases = computed(() => phases.value.filter(p => shows(p.label)))
const extent = computed(() => {
  const active = props.avg ? visiblePhases.value : []
  const minOn = props.min && shows(SERIES.min)
  const maxOn = props.max && shows(SERIES.max)
  const p95On = props.p95 && shows(SERIES.p95)
  const trimOn = props.trim && shows(SERIES.trim)
  let max = 0
  let count = 0
  function include(v: number | null | undefined) {
    if (v != null && v > 0) {
      count++
      if (v > max) max = v
    }
  }
  for (const b of props.buckets) {
    if (!b.checks) continue
    let total = 0
    for (const p of active) total += p.bucket(b) ?? 0
    include(total)
    if (minOn) include(b.min_total_ms)
    if (maxOn) include(b.max_total_ms)
    if (p95On) include(b.p95_total_ms)
    if (trimOn) include(b.trim_mean_total_ms)
  }
  return { max, count }
})
const dataMax = computed(() => extent.value.max)
const dataMin = computed(() => Math.min(5, dataMax.value / 2)) // zoom maximal : axe limité à 5 ms
const canZoom = computed(() => dataMax.value >= 20 && extent.value.count >= 10)
const zoomed = computed(() => canZoom.value && zoom.value < 0.995)
const yMax = computed(() => (zoomed.value ? dataMin.value * (dataMax.value / dataMin.value) ** zoom.value : undefined))

const track = ref<HTMLElement>()
const dragging = ref(false)
function setFromY(clientY: number) {
  const r = track.value!.getBoundingClientRect()
  zoom.value = Math.min(1, Math.max(0, 1 - (clientY - r.top) / r.height)) // haut de la glissière = tout afficher
}
function startDrag(e: PointerEvent) {
  (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
  dragging.value = true
  setFromY(e.clientY)
}
const onMove = (e: PointerEvent) => { if (dragging.value) setFromY(e.clientY) }
const stopDrag = () => { dragging.value = false }
const nudge = (d: number) => { zoom.value = Math.min(1, Math.max(0, zoom.value + d)) }

// Bornes de l'axe du temps : une demi-tranche avant la première et après la dernière, pour que chaque point soit
// au centre de sa tranche, donc au-dessus de la bulle correspondante de la barre d'historique.
const times = computed(() => props.buckets.map(b => Date.parse(b.t)))
const span = computed(() => {
  const t = times.value
  if (t.length < 2) return undefined
  const step = (t.at(-1)! - t[0]!) / (t.length - 1)
  return { min: t[0]! - step / 2, max: t.at(-1)! + step / 2 }
})

// Un point par contrôle, dans le même ordre que les données des infobulles.
type Point = [number, number | null]
function points(value: (b: Bucket) => number | null) {
  const t = times.value
  const data = props.buckets.map((b, i): Point =>
    [t[i]!, props.zeroEmpty && !b.checks ? 0 : value(b)])
  // Au-delà du seuil existant, hoverDot désactive déjà les symboles au repos.
  if (data.length > DOT_LIMIT) return markRaw(data)
  return markRaw(withDots(data))
}

// Le survol ne change que les styles. Vue réutilise les tableaux numériques.
const phaseData = computed(() => phases.value.map(p =>
  points(b => b.checks ? p.bucket(b) : null)))
const minData = computed(() => points(b => b.min_total_ms))
const maxData = computed(() => points(b => b.max_total_ms))
const trimData = computed(() => points(b => b.trim_mean_total_ms))
const p95Data = computed(() => points(b => b.p95_total_ms))

const option = computed(() => {
  const col = c.value
  if (!col['--ink']) return null
  const base = baseOption(col)
  const hl = props.highlight
  const dim = (name: string) => !!hl && hl !== name

  const series: any[] = []
  if (props.avg) {
    phases.value.forEach((p, i) => series.push({
      name: p.label, type: 'line', stack: 'phases', connectNulls: false, symbol: 'none',
      lineStyle: { width: 0 }, itemStyle: { color: col[`--phase-${p.key}`] },
      areaStyle: { color: col[`--phase-${p.key}`], opacity: dim(p.label) ? 0.15 : 1 },
      data: phaseData.value[i],
      z: 2 + i,
    }))
  }
  const line = (name: string, color: string, width: number, type: any, data: ReturnType<typeof points>, z: number) =>
    series.push({
      name, type: 'line', connectNulls: false, ...hoverDot(color, props.buckets.length),
      lineStyle: { color, width: hl === name ? width + 2 : width, type, opacity: dim(name) ? 0.2 : 1 },
      data, z,
    })
  const ink2 = col['--ink-2'] ?? col['--ink'] // même teinte que le texte secondaire
  if (props.min) line(SERIES.min, ink2, 1.5, 'solid', minData.value, 8)
  if (props.max) line(SERIES.max, col['--ink'], 1.5, 'solid', maxData.value, 8)
  if (props.trim) line(SERIES.trim, ink2, 3, [2, 3], trimData.value, 9)
  if (props.p95) line(SERIES.p95, col['--ink'], 1.5, [4, 3], p95Data.value, 10)

  if (props.only?.length) {
    const kept = series.filter(s => props.only!.includes(s.name))
    if (kept.length) series.splice(0, series.length, ...kept)
  }

  // Un seul point par mesure sur la pile des phases : en haut de la dernière phase affichée, donc au temps total.
  const top = series.findLast(s => s.stack === 'phases')
  if (top) Object.assign(top, hoverDot(top.itemStyle.color, props.buckets.length, col['--ink-2']))

  // Le seuil est attaché à la première série existante.
  if (props.threshold && series.length) {
    series[0].markLine = {
      silent: true, symbol: 'none',
      lineStyle: { color: col['--degraded'], width: 1.5, type: 'solid' },
      label: { formatter: tr('chart.threshold', { value: fmtMs(props.threshold) }), color: col['--degraded'], position: 'insideEndTop' },
      data: [{ yAxis: props.threshold }],
    }
  }
  return {
    ...base,
    // Marges fixes (et non « containLabel ») : la zone de tracé a une position connue, ce qui permet d'aligner
    // dessous la barre d'historique (slot) sur la même largeur.
    grid: { left: GRID_LEFT, right: GRID_RIGHT, top: 16, bottom: 28 },
    tooltip: {
      ...base.tooltip,
      formatter: (items: any[]) => {
        const b = props.buckets[items[0]?.dataIndex]
        if (!b) return ''
        const head = `<strong>${fmtDateTime(b.t)}</strong>`
        if (!b.checks) return `${head}<br>${props.zeroEmpty ? tr('chart.noRequestCode') : tr('hist.noCheck')}`
        const rows = items.filter(i => i.value[1] != null).map(i =>
          `${i.marker} ${i.seriesName} <span style="float:right;margin-left:16px">${fmtMs(i.value[1])}</span>`)
        const fails = b.checks - b.successes
        return [head, ...rows, `<span style="color:${col['--ink-2']}">${tr('hist.checks', { n: b.checks }, b.checks)}${fails ? `, ${tr('hist.fails', { n: fails }, fails)}` : ''}</span>`].join('<br>')
      },
    },
    xAxis: { ...base.xAxis, min: props.xMin ?? span.value?.min, max: props.xMax ?? span.value?.max },
    yAxis: { ...base.yAxis, max: yMax.value, axisLabel: { color: col['--ink-2'], formatter: (v: number) => fmtMs(v) } },
    series,
  }
})
</script>

<template>
  <div>
    <div class="plot">
      <div class="chart" role="img" :aria-label="summary" :style="{ height: `${height ?? 280}px` }">
        <ClientOnly>
          <VChart v-if="option" :option="option" autoresize />
        </ClientOnly>
      </div>
      <div
        v-if="canZoom" ref="track" class="zoom" :class="{ active: dragging }" role="slider" tabindex="0" aria-orientation="vertical"
        :aria-label="tr('chart.zoom')" :aria-valuemin="0" :aria-valuemax="100" :aria-valuenow="Math.round(zoom * 100)"
        :title="tr('chart.zoomHint')"
        @pointerdown.prevent="startDrag" @pointermove="onMove" @pointerup="stopDrag" @pointercancel="stopDrag" @dblclick="zoom = 1"
        @keydown.down.prevent="nudge(-0.05)" @keydown.up.prevent="nudge(0.05)" @keydown.home.prevent="zoom = 1" @keydown.end.prevent="zoom = 0"
      >
        <span class="fill" :style="{ top: `${(1 - zoom) * 100}%` }" aria-hidden="true" />
        <span class="grip" :style="{ top: `${(1 - zoom) * 100}%` }" aria-hidden="true" />
      </div>
      <div v-if="$slots.default" class="under" :style="{ paddingLeft: `${GRID_LEFT}px`, paddingRight: `${GRID_RIGHT}px` }">
        <slot />
      </div>
    </div>
  </div>
</template>

<style scoped>
.plot { display: grid; grid-template-columns: minmax(0, 1fr) 22px; }
.under { grid-column: 1; min-width: 0; }
.chart { width: 100%; }
/* Glissière : sa hauteur suit la zone de tracé du graphique (haut : marge de la grille ; bas : étiquettes de l'axe). */
.zoom { position: relative; margin: 16px 0 30px; cursor: ns-resize; touch-action: none; }
.zoom::before { content: ''; position: absolute; left: 50%; top: 0; bottom: 0; width: 4px; margin-left: -2px; border-radius: 2px; background: var(--line); }
.zoom .fill { position: absolute; left: 50%; bottom: 0; width: 4px; margin-left: -2px; border-radius: 2px; background: var(--ink-3); }
.zoom .grip { position: absolute; left: 1px; width: 20px; height: 8px; margin-top: -4px; border-radius: 4px; background: var(--ink-3); transition: background 120ms; }
.zoom:hover .grip, .zoom:hover .fill, .zoom.active .grip, .zoom.active .fill, .zoom:focus-visible .grip { background: var(--ink); }
.zoom:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 4px; }
</style>
