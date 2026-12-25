<script setup lang="ts">
// Historique façon page de statut : une barre par tranche de temps, colorée par état. Une tranche qui compte des réponses de
// maintenance détectée montre les proportions empilées dans sa case (violet), sans inventer l'ordre des événements.
// Les plages planifiées (planned) se voient même sans mesure : la case est violette ; avec des mesures, un liseré violet.
import type { CountBucket, PlannedInterval } from '~/utils/types'
const props = withDefaults(defineProps<{
  buckets: CountBucket[]; height?: number; fit?: boolean
  active?: { from: number; to: number } | null // la partie affichée au-dessus, en fractions de la barre (0 à 1)
  interactive?: boolean // le détail de chaque tranche aussi au clavier et au toucher (la barre d'une fiche)
  planned?: PlannedInterval[] // plages de maintenance planifiées passées ou en cours, aux bornes effectives
  // Les instants (ms) des deux extrémités, quand la barre sert de repère au graphique : la première et la dernière tranche
  // peuvent alors n'être montrées qu'en partie. Sans lui, chaque tranche a la même largeur.
  bounds?: { start: number; end: number }
  quiet?: boolean // un geste est en cours sur la barre : pas de détail affiché
}>(), { height: 22, active: null, interactive: false, planned: () => [], bounds: undefined, quiet: false })
const { t } = useI18n()
const mounted = useMounted() // infobulles en heure locale : calculées dans le navigateur

const color = { down: 'var(--down)', maint: 'var(--maint)', degraded: 'var(--degraded)', up: 'var(--up-bar)' }
const step = computed(() => {
  const [a, b] = props.buckets
  return a && b ? Date.parse(b.t) - Date.parse(a.t) : 0
})
// La part de chaque tranche comprise dans les bornes (1 : entière), et le vide avant la première ou après la dernière.
const layout = computed(() => {
  const d = props.bounds, s = step.value, first = props.buckets[0]
  if (!d || !s || !first) return null
  const starts = props.buckets.map(b => Date.parse(b.t))
  return {
    before: Math.max(0, starts[0]! - d.start) / s,
    after: Math.max(0, d.end - starts.at(-1)! - s) / s,
    shares: starts.map(t => Math.max(0, Math.min(t + s, d.end) - Math.max(t, d.start)) / s),
  }
})
const sized = (share: number) => (share === 1 ? undefined : share ? { flexGrow: share, minWidth: 0 } : { display: 'none' })

// Les plages planifiées qui recoupent une tranche [début, début + pas[.
function windowsOf(b: CountBucket): PlannedInterval[] {
  const from = Date.parse(b.t), to = from + Math.max(step.value, 1)
  return props.planned.filter(p => Date.parse(p.from) < to && Date.parse(p.to) > from)
}
function detail(b: CountBucket): string {
  const start = fmtDateTime(b.t)
  const when = step.value ? `${start} → ${fmtDateTime(new Date(Date.parse(b.t) + step.value).toISOString())}` : start
  const windows = windowsOf(b).map(w => t(w.mode === 'suspend' ? 'hist.plannedSuspend' : 'hist.planned', { from: fmtDateTime(w.from), to: fmtDateTime(w.to) }))
  if (!b.checks) return `${when} : ${[t('hist.noCheck'), ...windows].join(', ')}`
  const p = bucketParts(b)
  const lines = [t('hist.checks', { n: b.checks }, b.checks)]
  if (p.failures) lines.push(t('hist.fails', { n: p.failures }, p.failures))
  if (p.planned) lines.push(t('hist.plannedChecks', { n: p.planned }, p.planned))
  if (p.plannedFailures) lines.push(t('hist.plannedFails', { n: p.plannedFailures }, p.plannedFailures))
  if (p.detected) lines.push(t('hist.maint', { n: p.detected }, p.detected))
  if (p.slow) lines.push(t('hist.overLimit', { n: p.slow }))
  if (p.ok && p.ok < b.checks) lines.push(t('hist.ok', { n: p.ok }, p.ok))
  if (b.maintenance_unknown) lines.push(t('hist.maintUnknown'))
  lines.push(...windows)
  return `${when} : ${lines.join(', ')}`
}
const segments = computed(() => props.buckets.map(b => {
  const stack = bucketStack(b)
  const background = stack && (stack.length === 1
    ? color[stack[0]!.tone]
    : `linear-gradient(to top, ${stack.map(s => `${color[s.tone]} ${+(s.from * 100).toFixed(1)}% ${+(s.to * 100).toFixed(1)}%`).join(', ')})`)
  const planned = windowsOf(b).length > 0
  const st = stack ? (stack.some(s => s.tone === 'down') ? 'down' : 'maint') : planned && !b.checks ? 'maint' : bucketStatus(b)
  return { st, planned: planned && st !== 'maint', background: background || undefined,
    title: mounted.value && !props.interactive ? detail(b) : undefined }
}))
const summary = computed(() => {
  let down = 0, slow = 0, maint = 0
  for (const b of props.buckets) {
    const p = bucketParts(b)
    if (p.failures > 0) down++
    else if (p.slow > 0) slow++
    if (p.maintenance > 0 || windowsOf(b).length) maint++
  }
  const text = t('hist.summary', { down, slow, total: props.buckets.length })
  return maint ? `${text} ${t('hist.summaryMaint', { n: maint })}` : text
})

// La tranche désignée (souris, clavier, doigt) : son détail s'affiche au-dessus de la barre et se lit par un lecteur d'écran.
const picked = ref<number | null>(null)
const shown = computed(() => (picked.value != null && picked.value < props.buckets.length ? picked.value : null))
const tip = computed(() => (shown.value != null && mounted.value ? detail(props.buckets[shown.value]!) : ''))
// Le milieu de la tranche désignée, en % de la barre.
const at = computed(() => {
  const i = shown.value ?? 0, d = props.bounds, b = props.buckets[i]
  if (!layout.value || !d || !b) return (i + 0.5) / Math.max(props.buckets.length, 1) * 100
  const from = Math.max(d.start, Date.parse(b.t)), to = Math.min(d.end, Date.parse(b.t) + step.value)
  return Math.min(1, Math.max(0, ((from + to) / 2 - d.start) / (d.end - d.start))) * 100
})
const strip = ref<HTMLElement>()
function pointAt(clientX: number) {
  if (!props.interactive || !props.buckets.length || !strip.value) return
  const r = strip.value.getBoundingClientRect()
  const x = (clientX - r.left) / r.width, d = props.bounds
  const i = layout.value && d
    ? (d.start + x * (d.end - d.start) - Date.parse(props.buckets[0]!.t)) / step.value
    : x * props.buckets.length
  picked.value = Math.min(props.buckets.length - 1, Math.max(0, Math.floor(i)))
}
const point = (e: PointerEvent) => pointAt(e.clientX)
watch(() => props.quiet, (quiet) => { if (quiet) picked.value = null })
defineExpose({ pointAt, clear: () => { picked.value = null } })
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') return (picked.value = null)
  const last = props.buckets.length - 1
  const from = shown.value ?? last
  const to = ({ ArrowLeft: from - 1, ArrowRight: from + 1, Home: 0, End: last } as Record<string, number>)[e.key]
  if (to == null) return
  e.preventDefault()
  picked.value = Math.min(last, Math.max(0, to))
}
// Au doigt, le détail reste après le contact : un toucher ailleurs le ferme (la barre perd le focus).
const leave = (e: PointerEvent) => { if (e.pointerType === 'mouse') picked.value = null }
</script>

<template>
  <div ref="strip" class="strip" :class="{ fit, interactive }" :style="{ height: `${height}px` }"
       :role="!segments.length ? undefined : interactive ? 'slider' : 'img'" :tabindex="interactive && segments.length ? 0 : undefined"
       :aria-label="segments.length ? summary : undefined"
       :aria-valuemin="interactive ? 0 : undefined" :aria-valuemax="interactive ? segments.length - 1 : undefined"
       :aria-valuenow="interactive ? shown ?? segments.length - 1 : undefined" :aria-valuetext="interactive ? tip || undefined : undefined"
       @pointermove="point" @pointerdown="point" @pointerleave="leave" @keydown="interactive && onKey($event)"
       @focus="interactive && picked == null && (picked = buckets.length - 1)" @blur="picked = null">
    <span v-if="layout?.before" class="void" :style="{ flexGrow: layout.before }" />
    <span v-for="(s, i) in segments" :key="i" class="seg" :class="[s.st, { on: shown === i, planned: s.planned }]"
          :style="[{ background: s.background }, layout ? sized(layout.shares[i]!) : undefined]" :title="s.title" />
    <span v-if="layout?.after" class="void" :style="{ flexGrow: layout.after }" />
    <template v-if="active">
      <span class="veil" :style="{ left: 0, width: `${active.from * 100}%` }" />
      <span class="veil" :style="{ left: `${active.to * 100}%`, right: 0 }" />
      <span class="win" :style="{ left: `${active.from * 100}%`, width: `${(active.to - active.from) * 100}%` }" />
    </template>
    <span v-if="interactive && tip && !quiet" class="tip" :style="{ left: `${at}%`, transform: `translateX(-${at}%)` }" aria-hidden="true">{{ tip }}</span>
  </div>
</template>

<style scoped>
.strip { position: relative; display: flex; gap: 2px; align-items: stretch; min-width: 120px; }
.strip.fit { gap: 1px; min-width: 0; }
.strip.fit .seg { min-width: 0; border-radius: 1px; }
.strip.interactive { touch-action: pan-y; cursor: default; }
.seg { flex: 1 1 0; min-width: 2px; border-radius: 1px; background: var(--up-bar); }
.seg.degraded { background: var(--degraded); }
.seg.down { background: var(--down); box-shadow: 0 0 6px rgb(255 93 93 / 0.45); }
.seg.maint { background: var(--maint); }
.seg.nodata { background: var(--nodata-soft); }
/* Plage planifiée sur une tranche qui garde aussi d'autres résultats : un liseré violet en haut de la case. */
.seg.planned { border-top: 3px solid var(--maint); }
.seg.on { outline: 1px solid var(--ink); outline-offset: 0; }
.void { flex: 0 1 0; }
.veil, .win { position: absolute; pointer-events: none; }
.veil { top: 0; bottom: 0; background: color-mix(in srgb, var(--paper) 72%, transparent); }
/* Un liseré sombre de chaque côté : le cadre de la sélection reste lisible sur le violet comme sur le vert. */
.win { top: -4px; bottom: -4px; min-width: 6px; border: 2px solid var(--focus); border-radius: 3px; box-shadow: 0 0 0 1px var(--paper), inset 0 0 0 1px var(--paper); }
.tip { position: absolute; bottom: calc(100% + 8px); z-index: 5; width: max-content; max-width: min(320px, 90vw); padding: 6px 10px; border: 1px solid var(--line-strong); border-radius: 6px; background: var(--surface-2); color: var(--ink); font-size: var(--step--1); line-height: 1.4; pointer-events: none; }
</style>
