<script setup lang="ts">
// Deux rectangles et deux flèches : les éléments disponibles à gauche, les éléments choisis à droite. Les flèches ne font que
// préparer le choix (modelValue) ; c'est la page qui l'enregistre. La sélection de chaque rectangle est gardée quand la recherche
// change : on peut chercher, sélectionner, chercher autre chose, sélectionner, puis cliquer une seule fois sur la flèche.
// « Tout sélectionner » ne touche que les éléments qui correspondent à la recherche.
export interface ShuttleItem { id: string; name: string }
export interface ShuttleLabels {
  available: string // titre du rectangle de gauche
  chosen: string // titre du rectangle de droite
  search: string
  selectAll: string
  deselectAll: string
  noMatch: string
  emptyAvailable: string
  emptyChosen: string
  add: string // flèche vers la droite
  take: string // flèche vers la gauche
  count: (n: number) => string
  shownOf: (shown: number, total: number) => string
  selected: (n: number) => string
}
const props = defineProps<{ items: ShuttleItem[]; modelValue: string[]; labels: ShuttleLabels; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [ids: string[]] }>()

const sorted = computed(() => [...props.items].sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true })))
const chosenSet = computed(() => new Set(props.modelValue))
const outside = computed(() => sorted.value.filter(i => !chosenSet.value.has(i.id)))
const inside = computed(() => sorted.value.filter(i => chosenSet.value.has(i.id)))

const pickedOut = ref<string[]>([])
const pickedIn = ref<string[]>([])
const searchOut = ref('')
const searchIn = ref('')
const matching = (list: ShuttleItem[], q: string) => {
  const t = q.trim().toLowerCase()
  return t ? list.filter(i => i.name.toLowerCase().includes(t)) : list
}
const matchOut = computed(() => matching(outside.value, searchOut.value))
const matchIn = computed(() => matching(inside.value, searchIn.value))
const shownWith = (list: ShuttleItem[], match: ShuttleItem[], picked: string[]) => {
  const ids = new Set(match.map(i => i.id))
  return list.filter(i => ids.has(i.id) || picked.includes(i.id))
}
const outsideShown = computed(() => shownWith(outside.value, matchOut.value, pickedOut.value))
const insideShown = computed(() => shownWith(inside.value, matchIn.value, pickedIn.value))
// Les éléments déplacés ne sont plus dans la liste d'origine : la sélection ne garde que ce qui y est encore.
const selOut = computed(() => outside.value.filter(i => pickedOut.value.includes(i.id)).map(i => i.id))
const selIn = computed(() => inside.value.filter(i => pickedIn.value.includes(i.id)).map(i => i.id))
const flip = (list: string[], id: string) => (list.includes(id) ? list.filter(x => x !== id) : [...list, id])
const allOut = computed(() => matchOut.value.length > 0 && matchOut.value.every(i => pickedOut.value.includes(i.id)))
const allIn = computed(() => matchIn.value.length > 0 && matchIn.value.every(i => pickedIn.value.includes(i.id)))
const withAll = (picked: string[], match: ShuttleItem[], all: boolean) => {
  const ids = match.map(i => i.id)
  return all ? picked.filter(id => !ids.includes(id)) : [...new Set([...picked, ...ids])]
}

function move(add: boolean) {
  const picked = add ? selOut.value : selIn.value
  emit('update:modelValue', add ? [...props.modelValue, ...picked] : props.modelValue.filter(id => !picked.includes(id)))
  pickedOut.value = pickedOut.value.filter(id => !picked.includes(id))
  pickedIn.value = pickedIn.value.filter(id => !picked.includes(id))
}
const L = computed(() => props.labels)
</script>

<template>
  <div class="shuttle">
    <div class="box">
      <div class="box-head">
        <strong>{{ L.available }}</strong>
        <span class="muted">{{ searchOut.trim() ? L.shownOf(outsideShown.length, outside.length) : L.count(outside.length) }}<template v-if="selOut.length"> · {{ L.selected(selOut.length) }}</template></span>
        <div v-if="outside.length" class="tools">
          <input v-model="searchOut" type="search" class="find" :placeholder="L.search" :aria-label="`${L.search} : ${L.available}`">
          <button type="button" class="btn all" :disabled="disabled || !matchOut.length" @click="pickedOut = withAll(pickedOut, matchOut, allOut)">{{ allOut ? L.deselectAll : L.selectAll }}</button>
        </div>
      </div>
      <p v-if="!outside.length" class="muted empty">{{ L.emptyAvailable }}</p>
      <p v-else-if="!outsideShown.length" class="muted empty">{{ L.noMatch }}</p>
      <ul v-else class="items" :aria-label="L.available">
        <li v-for="i in outsideShown" :key="i.id">
          <button type="button" class="item" :aria-pressed="pickedOut.includes(i.id)" :disabled="disabled" @click="pickedOut = flip(pickedOut, i.id)">{{ i.name }}</button>
        </li>
      </ul>
    </div>

    <div class="arrows">
      <button type="button" class="btn arrow" :disabled="disabled || !selOut.length" :title="L.add" :aria-label="L.add" @click="move(true)">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 12h16M14 6l6 6-6 6" /></svg>
      </button>
      <button type="button" class="btn arrow" :disabled="disabled || !selIn.length" :title="L.take" :aria-label="L.take" @click="move(false)">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M20 12H4M10 6l-6 6 6 6" /></svg>
      </button>
    </div>

    <div class="box">
      <div class="box-head">
        <strong>{{ L.chosen }}</strong>
        <span class="muted">{{ searchIn.trim() ? L.shownOf(insideShown.length, inside.length) : L.count(inside.length) }}<template v-if="selIn.length"> · {{ L.selected(selIn.length) }}</template></span>
        <div v-if="inside.length" class="tools">
          <input v-model="searchIn" type="search" class="find" :placeholder="L.search" :aria-label="`${L.search} : ${L.chosen}`">
          <button type="button" class="btn all" :disabled="disabled || !matchIn.length" @click="pickedIn = withAll(pickedIn, matchIn, allIn)">{{ allIn ? L.deselectAll : L.selectAll }}</button>
        </div>
      </div>
      <p v-if="!inside.length" class="muted empty">{{ L.emptyChosen }}</p>
      <p v-else-if="!insideShown.length" class="muted empty">{{ L.noMatch }}</p>
      <ul v-else class="items" :aria-label="L.chosen">
        <li v-for="i in insideShown" :key="i.id">
          <button type="button" class="item" :aria-pressed="pickedIn.includes(i.id)" :disabled="disabled" @click="pickedIn = flip(pickedIn, i.id)">{{ i.name }}</button>
        </li>
      </ul>
    </div>
  </div>
</template>

<style scoped>
.shuttle { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); gap: 14px; align-items: stretch; }
.box { display: grid; grid-template-rows: auto minmax(0, 1fr); border: 1px solid var(--line); border-radius: var(--radius); background: var(--paper); min-height: 220px; }
.box-head { display: grid; gap: 2px; padding: 10px 14px; border-bottom: 1px solid var(--line-soft); }
.box-head .muted { font-size: var(--step--1); }
.tools { display: flex; gap: 8px; margin-top: 6px; }
.find { flex: 1; min-width: 0; font: inherit; font-size: var(--step--1); color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 6px; padding: 6px 10px; }
.btn { font: inherit; cursor: pointer; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
.all { flex: none; padding: 5px 10px; font-size: var(--step--1); }
.empty { margin: 0; padding: 14px; }
.items { list-style: none; margin: 0; padding: 4px; max-height: 420px; overflow-y: auto; display: grid; align-content: start; gap: 1px; }
.item {
  display: flex; align-items: center; gap: 10px; width: 100%; text-align: left; font: inherit; font-family: var(--font-mono); font-size: var(--step--1);
  color: var(--ink); background: none; border: 0; border-radius: 4px; padding: 7px 10px; cursor: pointer; overflow-wrap: anywhere;
}
.item::before { content: ''; flex: none; width: 14px; height: 14px; border: 1.5px solid var(--ink-3); border-radius: 3px; }
.item:hover:not(:disabled) { background: var(--surface-2); }
.item[aria-pressed='true'] { background: var(--surface-2); }
.item[aria-pressed='true']::before { background: var(--ink) center / 10px no-repeat url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 10'%3E%3Cpath d='M1.5 5.2 4 7.6 8.5 2.6' fill='none' stroke='%23000' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E"); border-color: var(--ink); }
.item:focus-visible, .find:focus-visible, .btn:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.item:disabled { cursor: wait; opacity: 0.6; }
.arrows { display: flex; flex-direction: column; justify-content: center; gap: 10px; }
.arrow { display: grid; place-items: center; width: 48px; height: 48px; padding: 0; }
@media (max-width: 760px) {
  .shuttle { grid-template-columns: minmax(0, 1fr); }
  .arrows { flex-direction: row; justify-content: center; }
  .arrow svg { transform: rotate(90deg); }
}
</style>
