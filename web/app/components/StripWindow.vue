<script setup lang="ts">
// Le cadre de la plage affichée, sur la barre d'historique (slot), rendu saisissable : le centre déplace la plage, chaque bord
// l'étire. Le cadre lui-même est dessiné par la barre : ici, les trois zones de prise et les deux poignées, posées par-dessus.
//
// Pendant le geste, la plage provisoire est envoyée à la page une fois par image au plus (move). « end » la valide, ou l'annule
// avec null : Échap, pointercancel, capture perdue, rotation, autre changement de la plage. Au clavier, tant qu'une flèche reste
// enfoncée, c'est un seul geste, donc une seule entrée pour « Zoom précédent ».
import type { Part, Span } from '~/utils/zoom'

const props = defineProps<{
  shown: Span | null // la plage affichée, provisoire pendant le geste
  view: Span | null // la plage validée : si elle change d'ailleurs, le geste s'annule
  domain?: Span // toute la période, ce que la barre couvre
  min: number // durée minimale d'une plage (ms)
  step: number // pas des flèches (ms), dix fois plus avec Maj
  scope: string // période, URL, mode : en changer annule le geste
}>()
const emit = defineEmits<{ start: []; move: [span: Span]; end: [span: Span | null]; hover: [clientX: number]; leave: [] }>()
const { t } = useI18n()

const track = ref<HTMLElement>()
const grabbed = ref<Part | null>(null)
const at = (ms: number) => {
  const d = props.domain!
  return `${(100 * Math.min(1, Math.max(0, (ms - d.start) / (d.end - d.start)))).toFixed(4)}%`
}
const handles = computed(() => {
  const w = props.shown, d = props.domain
  if (!w || !d) return null
  const [from, to] = fmtBounds(w.start, w.end)
  const duration = w.end - w.start
  return {
    style: { '--from': at(w.start), '--to': at(w.end) },
    list: [
      { part: 'start' as const, label: t('sel.start'), min: d.start, max: w.end - props.min, now: w.start, text: from },
      { part: 'move' as const, label: t('zoom.move'), min: d.start, max: d.end - duration, now: w.start, text: `${from} → ${to}, ${fmtSpan(duration)}` },
      { part: 'end' as const, label: t('sel.end'), min: w.start + props.min, max: d.end, now: w.end, text: to },
    ],
  }
})

// ---- le geste en cours : au pointeur (press) ou au clavier (keys) ----
let press: { id: number; x: number; y: number; lastX: number; part: Part; from: Span; width: number; el: HTMLElement; mouse: boolean; moved: boolean } | null = null
let keys: { part: Part; span: Span; held: Set<string> } | null = null
let frame = 0

const width = () => track.value?.getBoundingClientRect().width ?? 0
const spanAt = (p: NonNullable<typeof press>, x: number) =>
  dragSpan(p.from, p.part, props.domain!, dragDelta(x - p.x, props.domain!, p.width), props.min)

// Au plus une mise à jour par image, avec la dernière position reçue.
function schedule() {
  frame ||= requestAnimationFrame(() => {
    frame = 0
    if (press?.moved) {
      if (Math.abs(width() - press.width) > 1) return cancel() // rotation, fenêtre redimensionnée : la position n'a plus de sens
      emit('move', spanAt(press, press.lastX))
    } else if (keys) emit('move', keys.span)
  })
}

/** Termine le geste : `span` le valide, null l'annule. Sans geste commencé (simple clic), la page n'apprend rien. */
function finish(span: Span | null) {
  const p = press, k = keys
  press = null
  keys = null
  grabbed.value = null
  cancelAnimationFrame(frame)
  frame = 0
  window.removeEventListener('keydown', onEscape, true)
  window.removeEventListener('pointerdown', onOther, true)
  if (p?.el.hasPointerCapture(p.id)) p.el.releasePointerCapture(p.id)
  if (p?.moved || k) emit('end', span)
}
const cancel = () => { if (press || keys) finish(null) }
function onEscape(e: KeyboardEvent) {
  if (e.key !== 'Escape') return
  e.preventDefault()
  e.stopPropagation()
  cancel()
}
const onOther = (e: PointerEvent) => { if (press && e.pointerId !== press.id) cancel() } // un deuxième doigt

const THRESHOLD = { mouse: 3, touch: 6 } // en dessous, c'est un clic
function onDown(part: Part, e: PointerEvent) {
  if (press || keys) return cancel()
  if (e.button !== 0 || !props.shown || !props.domain) return
  const el = e.currentTarget as HTMLElement, mouse = e.pointerType === 'mouse'
  press = { id: e.pointerId, x: e.clientX, y: e.clientY, lastX: e.clientX, part, from: props.shown, width: width(), el, mouse, moved: false }
  emit('hover', e.clientX) // un simple clic montre le détail de la tranche, comme ailleurs sur la barre
  window.addEventListener('keydown', onEscape, true)
  window.addEventListener('pointerdown', onOther, true)
  // Au doigt, on attend de connaître la direction : vertical, il fait défiler la page (touch-action).
  if (mouse) {
    e.preventDefault() // ni texte sélectionné, ni anneau de focus pour un geste à la souris
    el.setPointerCapture(e.pointerId)
  }
}
function onMove(e: PointerEvent) {
  if (!press) {
    if (e.pointerType === 'mouse') emit('hover', e.clientX)
    return
  }
  if (e.pointerId !== press.id) return
  if (press.mouse && !(e.buttons & 1)) return cancel() // bouton relâché sans que la page l'apprenne
  press.lastX = e.clientX
  if (!press.moved) {
    const dx = Math.abs(e.clientX - press.x), dy = Math.abs(e.clientY - press.y)
    const threshold = press.mouse ? THRESHOLD.mouse : THRESHOLD.touch
    if (press.mouse ? dx < threshold : Math.max(dx, dy) < threshold) return
    if (!press.mouse) {
      if (dy >= dx) return cancel()
      press.el.setPointerCapture(e.pointerId)
    }
    press.moved = true
    grabbed.value = press.part
    emit('start')
  }
  schedule()
}
function onUp(e: PointerEvent) {
  if (!press || e.pointerId !== press.id) return
  finish(press.moved && props.domain ? spanAt(press, e.clientX) : null) // la dernière position, même si son image n'est pas passée
}
// Après une validation, press est déjà vide : la capture rendue n'annule rien.
const onCancel = (e: PointerEvent) => { if (press && e.pointerId === press.id) cancel() }

const DIRECTION: Record<string, number> = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1, PageDown: -10, PageUp: 10, Home: -Infinity, End: Infinity }
function onKeydown(part: Part, e: KeyboardEvent) {
  const direction = DIRECTION[e.key]
  if (direction == null || e.ctrlKey || e.metaKey || e.altKey || !props.shown || !props.domain) return
  e.preventDefault()
  if (press) return
  if (keys && keys.part !== part) commitKeys()
  if (!keys) {
    keys = { part, span: props.shown, held: new Set() }
    window.addEventListener('keydown', onEscape, true)
    emit('start')
  }
  keys.held.add(e.key)
  const delta = Number.isFinite(direction) ? direction * props.step * (e.shiftKey ? 10 : 1) : Math.sign(direction) * (props.domain.end - props.domain.start)
  keys.span = dragSpan(keys.span, part, props.domain, delta, props.min)
  schedule()
}
const commitKeys = () => { if (keys) finish(keys.span) }
function onKeyup(e: KeyboardEvent) {
  if (!keys?.held.delete(e.key)) return
  if (!keys.held.size) commitKeys()
}
function onBlur() {
  commitKeys()
  emit('leave')
}

watch([() => props.view, () => props.scope], cancel)
onBeforeUnmount(cancel)
</script>

<template>
  <div class="holder" :class="{ grabbed }">
    <slot />
    <div v-if="handles" ref="track" class="track" :style="handles.style">
      <div v-for="h in handles.list" :key="h.part" class="zone" :class="[h.part, { on: grabbed === h.part }]" role="slider" tabindex="0"
           :aria-label="h.label" :aria-valuemin="h.min" :aria-valuemax="h.max" :aria-valuenow="h.now" :aria-valuetext="h.text"
           @pointerdown="onDown(h.part, $event)" @pointermove="onMove" @pointerup="onUp" @pointercancel="onCancel"
           @lostpointercapture.self="onCancel" @pointerleave="$event.pointerType === 'mouse' && !press && emit('leave')"
           @keydown="onKeydown(h.part, $event)" @keyup="onKeyup" @blur="onBlur" @contextmenu.prevent />
      <span class="grip start" :class="{ on: grabbed === 'start' }" aria-hidden="true" />
      <span class="grip end" :class="{ on: grabbed === 'end' }" aria-hidden="true" />
    </div>
  </div>
</template>

<style scoped>
.holder { position: relative; }
/* La piste : exactement la barre, à laquelle les positions en % et la conversion des pixels en temps se rapportent. */
.track {
  --reach: 6px; /* demi-largeur d'une zone de poignée */
  --core: 12px; /* le centre garde au moins cette largeur : les poignées s'écartent, les bornes ne bougent pas */
  --inner: max(calc(var(--to) - var(--from) - 2 * var(--reach)), var(--core));
  /* Une plage étroite au bord : le centre reste sur la barre, les poignées ne sortent pas de l’écran. */
  --middle: clamp(var(--inner) / 2, (var(--from) + var(--to)) / 2, 100% - var(--inner) / 2);
  position: absolute; inset: 0; pointer-events: none;
}
.zone {
  position: absolute; top: -4px; bottom: -4px; border-radius: 3px; pointer-events: auto;
  touch-action: pan-y pinch-zoom; user-select: none; -webkit-user-select: none; -webkit-touch-callout: none;
}
.zone.move { left: calc(var(--middle) - var(--inner) / 2); width: var(--inner); cursor: grab; }
.zone.start { left: calc(var(--middle) - var(--inner) / 2 - 2 * var(--reach)); width: calc(2 * var(--reach)); cursor: ew-resize; }
.zone.end { left: calc(var(--middle) + var(--inner) / 2); width: calc(2 * var(--reach)); cursor: ew-resize; }
.holder.grabbed .zone.move.on { cursor: grabbing; }
.zone:focus { outline: none; }
.zone:focus-visible { outline: 2px solid var(--ink); outline-offset: 2px; z-index: 1; }
/* Les poignées dessinées : sur les vraies bornes, écartées juste ce qu'il faut quand la plage est trop étroite pour le centre. */
.grip {
  position: absolute; top: 50%; width: 6px; height: 14px; margin: -7px 0 0 -3px; border-radius: 3px; pointer-events: none;
  background: var(--focus); box-shadow: 0 0 0 1px var(--paper);
}
.grip.start { left: min(var(--from), var(--middle) - var(--inner) / 2 - 3px); }
.grip.end { left: max(var(--to), var(--middle) + var(--inner) / 2 + 3px); }
.zone.start:hover ~ .grip.start, .zone.start:focus-visible ~ .grip.start,
.zone.end:hover ~ .grip.end, .zone.end:focus-visible ~ .grip.end, .grip.on { background: var(--ink); }
/* Au doigt : des surfaces de 44 px, sans épaissir la barre. */
@media (pointer: coarse) {
  .track { --reach: 22px; --core: 32px; }
  .zone { top: -14px; bottom: -14px; }
}
</style>
