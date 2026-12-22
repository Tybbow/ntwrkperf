<script setup lang="ts">
// La ligne au-dessus du graphique de latence : comment l'agrandir, puis la plage affichée. Sa place est réservée, le graphique ne
// bouge pas sous la souris quand un zoom commence.
//
// Le bouton « Choisir une plage » est l'équivalent du glissement au clavier et au lecteur d'écran : il apparaît quand il reçoit
// le focus, et ouvre deux champs de date.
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
  emit('select', spanBetween(a, b, d, props.step))
  close()
}
watch(() => props.domain === undefined, (gone) => { if (gone) open.value = false }) // période ou URL changée
</script>

<template>
  <div class="zoombar">
    <p class="line" aria-live="polite">
      <template v-if="view && bounds">
        {{ t('zoom.shown') }} · <span class="num">{{ bounds[0] }} → {{ bounds[1] }}</span> · <strong class="num">{{ fmtSpan(view.end - view.start) }}</strong><template v-if="step"> · {{ t('zoom.slices', { step: fmtSpan(step) }) }}</template>
      </template>
      <template v-else>{{ t('zoom.hint') }}</template>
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
.line { min-height: 1.5em; margin: 0; line-height: 1.5; text-wrap: pretty; }
.line strong { color: var(--ink); font-weight: 600; }
.note { margin: 2px 0 0; color: var(--ink); }
.pick:not(:focus-visible) { position: absolute; width: 1px; height: 1px; padding: 0; border: 0; overflow: hidden; clip-path: inset(50%); }
.pick:focus-visible { position: absolute; right: 0; top: -4px; z-index: 2; }
.form { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 12px; margin: 6px 0; }
.form input { font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 8px; padding: 5px 8px; }
.form p { flex-basis: 100%; margin: 0; }
@media (max-width: 720px) { .line { min-height: 3em; } } /* deux lignes, zoomé ou non */
</style>
