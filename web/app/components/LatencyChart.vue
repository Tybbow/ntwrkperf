<script setup lang="ts">
// Latence par intervalle : moyenne empilée par phase, et/ou lignes du temps total
// (minimum, maximum, p95, moyenne tronquée), plus le seuil total.
//
// Un glissement horizontal choisit une plage (« select ») : la page garde la pile des zooms et rend la plage affichée dans `view`.
// Rien n'est relu ni recopié, seules les bornes des axes changent. Zoomé, deux boutons sont posés dans l'angle de la zone de tracé :
// dessins Undo2 et Maximize de Lucide (lucide.dev, licence ISC), repris en ligne plutôt que d'ajouter la bibliothèque.
import VChart from 'vue-echarts'
import '~/utils/echarts-setup'
import type { Bucket } from '~/utils/types'
import type { Span } from '~/utils/zoom'

const props = defineProps<{
  buckets: Bucket[]
  threshold?: number | null
  height?: number
  avg?: boolean; min?: boolean; max?: boolean; p95?: boolean; trim?: boolean
  highlight?: string | null // nom de la série à mettre en surbrillance
  only?: string[] // si non vide : n'afficher que ces séries
  times?: ArrayLike<number> // les instants des intervalles (ms), s'ils sont déjà calculés
  domain?: Span // toute la période chargée, données ou pas
  view?: Span | null // la plage affichée, si le graphique est zoomé
  step?: number // durée d'une tranche (ms) en mode moyenné, 0 en données brutes
  state?: '' | 'loading' | 'failed' // pourquoi le graphique est encore vide
  zeroEmpty?: boolean // filtre par code HTTP : un intervalle sans requête retenue tombe à 0 au lieu de relier ses voisins
}>()
const emit = defineEmits<{ select: [span: Span]; back: []; reset: [] }>()
const c = useChartColors()
const times = computed<ArrayLike<number>>(() => props.times ?? props.buckets.map(b => Date.parse(b.t)))
// Les intervalles affichés : [lo, hi[ dans `buckets`.
const shown = computed(() => (props.view
  ? { lo: firstFrom(times.value, props.view.start), hi: firstFrom(times.value, props.view.end) }
  : { lo: 0, hi: props.buckets.length }))
// Ce que montre le graphique, en une phrase : le canvas n'est pas lisible par un lecteur d'écran.
const summary = computed(() => {
  const b = props.buckets.slice(shown.value.lo, shown.value.hi).filter(x => x.checks > 0 && x.avg_total_ms != null)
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
  for (let i = shown.value.lo; i < shown.value.hi; i++) {
    const b = props.buckets[i]!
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

// Bornes de l'axe du temps. Une moyenne est dessinée au début de sa tranche : l'axe est décalé d'une demi-tranche, pour que chaque
// point soit au centre de la sienne, donc au-dessus de la bulle correspondante de la barre d'historique.
const half = computed(() => (props.step ?? 0) / 2)
const axis = computed(() => {
  const s = props.view ?? props.domain
  return s && { min: s.start - half.value, max: s.end - half.value }
})

// ---- choisir une plage : glissement horizontal dans la zone de tracé ----
// Marges fixes (et non « containLabel ») : la zone de tracé a une position connue, ce qui permet d'aligner dessous la barre
// d'historique (slot), et de convertir les pixels en instants.
const TOP = 16
const BOTTOM = 28
const MIN_PX = 8 // en dessous, c'est un clic qui a bougé
const frame = ref<HTMLElement>()
const area = ref<HTMLElement>() // la zone de tracé
const chart = ref<InstanceType<typeof VChart>>()
const drag = ref<{ from: number; to: number } | null>(null) // en instants de l'axe : la fenêtre peut changer de taille pendant le geste
let press: { id: number; x: number; y: number; at: number } | null = null
const canSelect = computed(() => !!axis.value && props.buckets.length > 0)
const timeAt = (clientX: number) => {
  const r = area.value!.getBoundingClientRect()
  const { min, max } = axis.value!
  return min + Math.min(1, Math.max(0, (clientX - r.left) / r.width)) * (max - min)
}
const picked = computed(() => (drag.value && props.domain
  ? spanBetween(drag.value.from + half.value, drag.value.to + half.value, props.view ?? props.domain, props.step) : null))
const veil = computed(() => {
  if (!picked.value || !axis.value) return null
  const { min, max } = axis.value
  const at = (t: number) => (100 * (t - half.value - min)) / (max - min)
  const left = at(picked.value.start), right = at(picked.value.end)
  return { left, width: right - left, middle: (left + right) / 2, bounds: fmtBounds(picked.value.start, picked.value.end), span: fmtSpan(picked.value.end - picked.value.start) }
})
// L'infobulle et son trait, restés là où le geste a commencé.
function hideTip() {
  chart.value?.dispatchAction({ type: 'hideTip' })
  chart.value?.dispatchAction({ type: 'updateAxisPointer', currTrigger: 'leave' })
}
function endDrag() {
  if (press && frame.value?.hasPointerCapture(press.id)) frame.value.releasePointerCapture(press.id)
  press = null
  drag.value = null
}
function onDown(e: PointerEvent) {
  if (press) return endDrag() // un deuxième doigt : ce n'est plus une sélection
  if (!canSelect.value || e.button !== 0) return
  const r = area.value!.getBoundingClientRect()
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) return
  press = { id: e.pointerId, x: e.clientX, y: e.clientY, at: timeAt(e.clientX) }
  // À la souris, le geste est suivi tout de suite, même s'il sort du graphique. Au doigt, on attend de connaître sa direction :
  // vertical, il fait défiler la page (touch-action) et le navigateur envoie pointercancel.
  if (e.pointerType === 'mouse') {
    e.preventDefault()
    frame.value!.setPointerCapture(e.pointerId)
  }
}
function onDrag(e: PointerEvent) {
  if (!press || e.pointerId !== press.id || !axis.value) return
  if (!drag.value) {
    const dx = Math.abs(e.clientX - press.x), dy = Math.abs(e.clientY - press.y)
    if (Math.max(dx, dy) < MIN_PX / 2) return
    if (e.pointerType !== 'mouse') {
      if (dy >= dx) return endDrag()
      frame.value!.setPointerCapture(e.pointerId)
    }
    hideTip()
  }
  drag.value = { from: press.at, to: timeAt(e.clientX) }
}
function onUp(e: PointerEvent) {
  if (!press || e.pointerId !== press.id) return
  const span = picked.value
  const wide = drag.value && axis.value
    && (Math.abs(drag.value.to - drag.value.from) / (axis.value.max - axis.value.min)) * area.value!.clientWidth >= MIN_PX
  endDrag()
  if (!span || !wide) return
  hideTip() // au doigt, ECharts a suivi le geste
  emit('select', span)
}
watch(canSelect, (ok) => { if (!ok) endDrag() }) // période ou URL changée pendant le geste

// Pour la page : quand les boutons du zoom disparaissent, le focus revient sur le graphique.
defineExpose({ focus: () => frame.value?.focus({ preventScroll: true }) })

// Les intervalles dessinés : ceux de la plage affichée et leurs deux voisins, pour que la courbe aille jusqu'aux bords. Des
// dizaines de milliers de mesures brutes se réduisent à leur enveloppe (voir drawnIndices).
const stackAt = (i: number) => {
  const b = props.buckets[i]!
  if (!b.checks) return props.zeroEmpty && !b.gap ? 0 : null
  return visiblePhases.value.reduce<number | null>((sum, p) => { const v = p.bucket(b); return v == null ? sum : (sum ?? 0) + v }, null)
}
const drawn = computed(() => drawnIndices(Math.max(0, shown.value.lo - 1), Math.min(props.buckets.length, shown.value.hi + 1), stackAt))

// Un point par intervalle dessiné, dans le même ordre que les données des infobulles.
type Point = [number, number | null]
function points(value: (b: Bucket) => number | null) {
  const t = times.value, { lo, hi } = shown.value
  const data = drawn.value.map((i): Point => {
    const b = props.buckets[i]!
    return [t[i]!, props.zeroEmpty && !b.checks && !b.gap ? 0 : value(b)]
  })
  // Au-delà du seuil existant, hoverDot désactive déjà les symboles au repos.
  if (data.length > DOT_LIMIT) return markRaw(data)
  // Une seule mesure dans la plage affichée : un rond la montre, même reliée à ses voisines hors du cadre.
  const alone = props.view && hi - lo === 1 ? drawn.value.indexOf(lo) : -1
  return markRaw(withDots(data).map((p, k) => (k === alone ? { ...p, itemStyle: { opacity: 1 } } : p)))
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
      name, type: 'line', connectNulls: false, ...hoverDot(color, drawn.value.length),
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
  if (top) Object.assign(top, hoverDot(top.itemStyle.color, drawn.value.length, col['--ink-2']))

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
    grid: { left: GRID_LEFT, right: GRID_RIGHT, top: TOP, bottom: BOTTOM },
    tooltip: {
      ...base.tooltip, className: 'chart-tip',
      formatter: (items: any[]) => {
        const i = drawn.value[items[0]?.dataIndex] ?? -1
        const b = props.buckets[i]
        if (!b || i < shown.value.lo || i >= shown.value.hi) return '' // la mesure la plus proche est hors de la plage affichée
        const head = `<strong>${fmtDateTime(b.t)}</strong>`
        if (!b.checks) return `${head}<br>${props.zeroEmpty && !b.gap ? tr('chart.noRequestCode') : tr('hist.noCheck')}`
        const rows = items.filter(i => i.value[1] != null).map(i =>
          `${i.marker} ${i.seriesName} <span style="float:right;margin-left:16px">${fmtMs(i.value[1])}</span>`)
        const fails = bucketParts(b).failures
        return [head, ...rows, `<span style="color:${col['--ink-2']}">${tr('hist.checks', { n: b.checks }, b.checks)}${fails ? `, ${tr('hist.fails', { n: fails }, fails)}` : ''}</span>`].join('<br>')
      },
    },
    xAxis: { ...base.xAxis, min: axis.value?.min, max: axis.value?.max },
    // Zoomé, l'axe suit les valeurs affichées : ECharts, lui, compterait celles de toute la période.
    yAxis: { ...base.yAxis, max: yMax.value, ...(props.view && !zoomed.value ? niceAxis(dataMax.value) : {}), axisLabel: { color: col['--ink-2'], formatter: (v: number) => fmtMs(v) } },
    series,
  }
})
</script>

<template>
  <div>
    <div class="plot">
      <div ref="frame" class="frame" :class="{ can: canSelect, selecting: drag }" tabindex="-1"
           @pointerdown="onDown" @pointermove="onDrag" @pointerup="onUp" @pointercancel="endDrag" @lostpointercapture.self="endDrag">
        <div class="chart" role="img" :aria-label="summary" :style="{ height: `${height ?? 280}px` }">
          <ClientOnly>
            <VChart v-if="option" ref="chart" :option="option" autoresize />
          </ClientOnly>
        </div>
        <div ref="area" class="area" :style="{ left: `${GRID_LEFT}px`, right: `${GRID_RIGHT}px`, top: `${TOP}px`, bottom: `${BOTTOM}px` }">
          <p v-if="state" class="state" :class="{ 'down-t': state === 'failed' }" :role="state === 'failed' ? 'alert' : 'status'">{{ tr(state === 'failed' ? 'load.failed' : 'load.loading') }}</p>
          <template v-if="veil">
            <span class="veil" :style="{ left: `${veil.left}%`, width: `${veil.width}%` }" />
            <p class="preview num" :style="{ left: `${veil.middle}%`, transform: `translateX(-${veil.middle}%)` }">
              <span>{{ veil.bounds[0] }} → {{ veil.bounds[1] }}</span> <strong>{{ veil.span }}</strong>
            </p>
          </template>
          <!-- Un appui sur ces boutons ne commence pas une sélection, et l'infobulle de la courbe s'efface devant eux. -->
          <div v-if="view" class="cmds" role="group" :aria-label="tr('zoom.group')" @pointerdown.stop @pointerenter="hideTip" @pointermove.stop>
            <button type="button" class="cmd" :title="tr('zoom.back')" :aria-label="tr('zoom.back')" @click="emit('back')">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 14 4 9l5-5" /><path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11" /></svg>
            </button>
            <button type="button" class="cmd" :title="tr('zoom.reset')" :aria-label="tr('zoom.reset')" @click="emit('reset')">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M8 3H5a2 2 0 0 0-2 2v3" /><path d="M21 8V5a2 2 0 0 0-2-2h-3" /><path d="M3 16v3a2 2 0 0 0 2 2h3" /><path d="M16 21h3a2 2 0 0 0 2-2v-3" /></svg>
            </button>
          </div>
        </div>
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
/* Un doigt qui glisse à l'horizontale choisit une plage ; à la verticale, il fait défiler la page. */
.frame { position: relative; min-width: 0; touch-action: pan-y pinch-zoom; }
.frame:focus { outline: none; }
.frame.can :deep(canvas) { cursor: crosshair; }
.frame.selecting { user-select: none; }
.frame.selecting :deep(.chart-tip) { visibility: hidden !important; }
.area { position: absolute; pointer-events: none; }
.state { position: absolute; inset: 0; display: grid; place-items: center; margin: 0; color: var(--ink-2); font-size: var(--step--1); }
.state.down-t { color: var(--down); }
/* Posés sur la courbe, à droite de l'axe : ils ne prennent aucune place et ne cachent pas les graduations. */
.cmds { position: absolute; top: 8px; left: 8px; display: flex; gap: 4px; pointer-events: auto; }
.frame.selecting .cmds { visibility: hidden; }
.cmd {
  position: relative; display: grid; place-items: center; width: 26px; height: 26px; padding: 0; border: 1px solid var(--line); border-radius: 6px;
  background: color-mix(in srgb, var(--surface) 80%, transparent); color: var(--ink); cursor: pointer; opacity: 0.65;
}
.cmd:hover, .cmd:focus-visible { opacity: 1; border-color: var(--ink-3); }
.cmd:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.cmd svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
/* Au doigt : un dessin de 32 px et une surface de 44 px, les deux surfaces ne se touchant pas. */
@media (pointer: coarse) {
  .cmds { gap: 12px; }
  .cmd { width: 32px; height: 32px; opacity: 0.85; }
  .cmd::after { content: ''; position: absolute; inset: -7px -6px; }
}
.veil { position: absolute; top: 0; bottom: 0; border: solid var(--focus); border-width: 0 1px; background: color-mix(in srgb, var(--focus) 18%, transparent); }
.preview {
  position: absolute; top: 6px; width: max-content; max-width: 100%; margin: 0; padding: 4px 10px; border: 1px solid var(--line); border-radius: 8px;
  background: var(--surface); font-size: var(--step--1); line-height: 1.4; text-align: center;
}
.preview span { color: var(--ink-2); }
.preview strong { white-space: nowrap; }
/* Glissière : sa hauteur suit la zone de tracé du graphique (haut : marge de la grille ; bas : étiquettes de l'axe). */
.zoom { position: relative; margin: 16px 0 30px; cursor: ns-resize; touch-action: none; }
.zoom::before { content: ''; position: absolute; left: 50%; top: 0; bottom: 0; width: 4px; margin-left: -2px; border-radius: 2px; background: var(--line); }
.zoom .fill { position: absolute; left: 50%; bottom: 0; width: 4px; margin-left: -2px; border-radius: 2px; background: var(--ink-3); }
.zoom .grip { position: absolute; left: 1px; width: 20px; height: 8px; margin-top: -4px; border-radius: 4px; background: var(--ink-3); transition: background 120ms; }
.zoom:hover .grip, .zoom:hover .fill, .zoom.active .grip, .zoom.active .fill, .zoom:focus-visible .grip { background: var(--ink); }
.zoom:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 4px; }
</style>
