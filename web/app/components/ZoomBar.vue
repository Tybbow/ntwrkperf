<script setup lang="ts">
// Les à-côtés du zoom, au-dessus du graphique : ils ne prennent de place que lorsqu'ils disent quelque chose.
//
// Le bouton « Choisir une plage » est l'équivalent du glissement au clavier et au lecteur d'écran : il apparaît quand il reçoit
// le focus, et ouvre deux champs de date. La plage affichée est annoncée au lecteur d'écran, sans être écrite à l'écran : la barre
// d'historique la montre et les statistiques donnent sa durée.
import type { Span } from '~/utils/zoom'

const props = defineProps<{ domain?: Span; view: Span | null; step: number; note: '' | 'moved' | 'lost' }>()
const emit = defineEmits<{ select: [span: Span] }>()
const { t } = useI18n()
const bounds = computed(() => (props.view ? fmtBounds(props.view.start, props.view.end) : null))

const open = ref(false)
const from = ref('')
const to = ref('')
const invalid = ref(false)
const first = ref<HTMLInputElement>()
const pick = ref<HTMLButtonElement>()
// Le champ de date du navigateur parle à l'heure locale, à la seconde.
const local = (ms: number) => new Date(ms - new Date(ms).getTimezoneOffset() * 60_000).toISOString().slice(0, 19)
const all = computed(() => props.view ?? props.domain)
async function show() {
  if (!all.value) return
  from.value = local(all.value.start)
  to.value = local(all.value.end)
  invalid.value = false
  open.value = true
  await nextTick()
  first.value?.focus()
}
function close() {
  open.value = false
  nextTick(() => pick.value?.focus())
}
function apply() {
  const d = all.value
  const a = Date.parse(from.value), b = Date.parse(to.value) // sans fuseau : l'heure locale
  invalid.value = !d || !(b > a) || b <= d.start || a >= d.end
  if (invalid.value || !d) return
  // Ramenée dans la plage affichée, puis alignée sur les tranches de la période (la plage affichée peut en couper une).
  emit('select', spanBetween(Math.max(a, d.start), Math.min(b, d.end), props.step ? props.domain! : d, props.step))
  close()
}
watch(() => props.domain === undefined, (gone) => { if (gone) open.value = false }) // période ou URL changée
</script>

<template>
  <div class="zoombar">
    <p class="sr" aria-live="polite">
      <template v-if="view && bounds">{{ t('zoom.shown') }} · {{ bounds[0] }} → {{ bounds[1] }} · {{ fmtSpan(view.end - view.start) }}</template>
    </p>
    <button v-if="domain && !open" ref="pick" type="button" class="btn pick" @click="show">{{ t('zoom.pick') }}</button>
    <form v-if="open" class="form" @submit.prevent="apply" @keydown.esc="close">
      <label>{{ t('zoom.from') }} <input ref="first" v-model="from" type="datetime-local" step="1" required></label>
      <label>{{ t('zoom.to') }} <input v-model="to" type="datetime-local" step="1" required></label>
      <button type="submit" class="btn">{{ t('zoom.apply') }}</button>
      <button type="button" class="btn" @click="close">{{ t('zoom.cancel') }}</button>
      <p v-if="invalid" class="down-t" role="alert">{{ t('zoom.invalid') }}</p>
    </form>
    <p v-if="note" class="note" role="status">{{ t(`zoom.${note}`) }}</p>
  </div>
</template>

<style scoped>
.zoombar { position: relative; font-size: var(--step--1); color: var(--ink-2); }
.note { margin: 2px 0 0; color: var(--ink); }
.sr, .pick:not(:focus-visible) { position: absolute; width: 1px; height: 1px; padding: 0; border: 0; overflow: hidden; clip-path: inset(50%); }
.pick:focus-visible { position: absolute; right: 16px; top: 4px; z-index: 2; }
.form { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin: 6px 0; }
.form input { font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 8px; padding: 5px 8px; }
.form p { flex-basis: 100%; margin: 0; }
</style>
