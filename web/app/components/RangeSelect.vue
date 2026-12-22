<script setup lang="ts">
// La période globale, dans le bandeau : un bouton et sa liste, les périodes usuelles puis les autres. Flèches, Début et Fin
// parcourent la liste, Entrée choisit, Échap ou un clic ailleurs la ferment. Rien n'est lu à l'ouverture ni à la fermeture, et
// reprendre la période active ne fait rien (voir setRange).
//
// Le bouton écrit la période en entier sur un écran large (« 24 dernières heures »), en court sur un téléphone (« 24 h »). Sa
// largeur est celle du libellé le plus long de la langue : il ne bouge pas quand on change de période.
// Dessins : Clock, ChevronDown et Check de Lucide (lucide.dev, licence ISC), repris en ligne.
const { t } = useI18n()
const route = useRoute()
const { current, range, setRange } = useRange()
const groups = [
  { id: 'range-main', label: 'range.main', items: RANGES.filter(r => r.main) },
  { id: 'range-others', label: 'range.others', items: RANGES.filter(r => !r.main) },
]

const open = ref(false)
const root = ref<HTMLElement>()
const button = ref<HTMLButtonElement>()
const list = ref<HTMLElement>()
const place = ref<{ left: string; right: string; maxHeight: string }>()

const options = () => [...(list.value?.querySelectorAll<HTMLElement>('[role="option"]') ?? [])]
// La liste se centre sous le bouton, sans jamais sortir de l'écran, et défile quand la hauteur manque.
function fit() {
  if (!root.value || !list.value) return
  const r = root.value.getBoundingClientRect()
  const width = list.value.offsetWidth, edge = 8
  const left = Math.min(Math.max((r.width - width) / 2, edge - r.left), document.documentElement.clientWidth - edge - width - r.left)
  place.value = { left: `${left}px`, right: 'auto', maxHeight: `${Math.max(160, window.innerHeight - r.bottom - 6 - edge)}px` }
}
async function show() {
  open.value = true
  await nextTick()
  fit()
  await nextTick()
  options().find(o => o.getAttribute('aria-selected') === 'true')?.focus()
}
function hide(refocus = false) {
  open.value = false
  place.value = undefined
  if (refocus) button.value?.focus()
}
function pick(value: string) {
  hide(true)
  setRange(value)
}
function onButtonKey(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); show() }
  else if (e.key === 'Escape' && open.value) { e.preventDefault(); hide() }
}
function onListKey(e: KeyboardEvent) {
  const all = options()
  const i = all.indexOf(document.activeElement as HTMLElement)
  const to = e.key === 'ArrowDown' ? (i + 1) % all.length : e.key === 'ArrowUp' ? (i - 1 + all.length) % all.length
    : e.key === 'Home' ? 0 : e.key === 'End' ? all.length - 1 : -1
  if (to >= 0) { e.preventDefault(); all[to]?.focus() }
  else if (e.key === 'Escape') { e.preventDefault(); hide(true) }
  else if (e.key === 'Tab') hide()
}
function outside(e: Event) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) hide()
}
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  window.addEventListener('resize', fit)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside)
  window.removeEventListener('resize', fit)
})
watch(() => route.fullPath, () => hide())
</script>

<template>
  <div ref="root" class="range-pick">
    <button
      ref="button" type="button" class="trigger" aria-haspopup="listbox" :aria-expanded="open"
      :aria-label="`${t('header.period')}, ${rangeLong(current)}`"
      @click="open ? hide() : show()" @keydown="onButtonKey"
    >
      <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" /><path d="M12 6v6l4 2" /></svg>
      <!-- Tous les libellés au même endroit, un seul visible : la largeur est celle du plus long. -->
      <span class="shown wide"><span v-for="r in RANGES" :key="r.value" :class="{ on: r.value === range }">{{ rangeLong(r) }}</span></span>
      <span class="shown narrow"><span v-for="r in RANGES" :key="r.value" :class="{ on: r.value === range }">{{ rangeShort(r) }}</span></span>
      <svg class="chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m6 9 6 6 6-6" /></svg>
    </button>
    <div v-if="open" ref="list" class="list" role="listbox" :aria-label="t('header.period')" :style="place" @keydown="onListKey">
      <div v-for="g in groups" :key="g.id" class="group" role="group" :aria-labelledby="g.id">
        <p :id="g.id" class="title" role="presentation">{{ t(g.label) }}</p>
        <button
          v-for="r in g.items" :key="r.value" type="button" role="option" tabindex="-1" class="option"
          :data-value="r.value" :aria-selected="r.value === range" @click="pick(r.value)"
        >
          <span>{{ rangeLong(r) }}</span>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 6 9 17l-5-5" /></svg>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.range-pick { position: relative; font-size: var(--step--1); }
svg { flex: none; width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.trigger {
  display: flex; align-items: center; gap: 8px; min-height: 30px; padding: 4px 10px; cursor: pointer; font: inherit;
  color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); white-space: nowrap;
}
.trigger:hover, .trigger[aria-expanded='true'] { border-color: var(--ink-3); }
.trigger:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.trigger > svg { color: var(--ink-2); }
.chevron { transition: transform 150ms; }
.trigger[aria-expanded='true'] .chevron { transform: rotate(180deg); }
.shown { display: grid; text-align: left; font-variant-numeric: tabular-nums; }
.shown span { grid-area: 1 / 1; visibility: hidden; }
.shown span.on { visibility: visible; }
.narrow { display: none; }
.list {
  /* Tant qu'elle n'est pas placée, elle part de la droite du bouton : dépasser à droite ferait élargir la fenêtre d'un téléphone,
     et la hauteur mesurée serait fausse. */
  position: absolute; right: 0; top: calc(100% + 6px); z-index: 30; width: max-content; min-width: max(100%, 210px);
  max-width: calc(100vw - 16px); overflow-y: auto; overscroll-behavior: contain; padding: 4px;
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
}
.group + .group { margin-top: 4px; padding-top: 4px; border-top: 1px solid var(--line); }
.title { margin: 0; padding: 8px 12px 4px; font-size: 0.75rem; color: var(--ink-3); }
.option {
  display: flex; align-items: center; justify-content: space-between; gap: 16px; width: 100%; padding: 8px 12px; cursor: pointer;
  font: inherit; text-align: left; white-space: nowrap; color: var(--ink-2); background: none; border: 0; border-radius: 4px;
  font-variant-numeric: tabular-nums;
}
.option svg { visibility: hidden; color: var(--ink); }
.option[aria-selected='true'] { color: var(--ink); background: color-mix(in srgb, var(--ink) 10%, transparent); }
.option[aria-selected='true'] svg { visibility: visible; }
.option:hover:not([aria-selected='true']) { color: var(--ink); background: color-mix(in srgb, var(--ink) 5%, transparent); }
.option:focus-visible { outline: none; color: var(--ink); box-shadow: inset 0 0 0 2px var(--focus); }
@media (max-width: 960px) { .wide { display: none; } .narrow { display: grid; } }
@media (pointer: coarse) { .trigger { min-height: 40px; } .option { min-height: 44px; } }
@media (prefers-reduced-motion: reduce) { .chevron { transition: none; } }
</style>
