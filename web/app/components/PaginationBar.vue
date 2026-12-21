<script setup lang="ts">
// Barre de pagination : position dans la liste, pages (avec « … » quand il y en a beaucoup) et nombre d'éléments par page.
const props = withDefaults(defineProps<{
  total: number
  page: number
  perPage: number
  options?: readonly number[]
  noun?: [string, string] // singulier, pluriel ; par défaut : les domaines
}>(), { options: () => [25, 50, 100], noun: undefined })
const { t } = useI18n()
const nounOne = computed(() => props.noun?.[0] ?? t('pager.nounDomains', 1))
const nounMany = computed(() => props.noun?.[1] ?? t('pager.nounDomains', 2))
const emit = defineEmits<{ 'update:page': [number], 'update:perPage': [number] }>()

const pageCount = computed(() => Math.max(1, Math.ceil(props.total / props.perPage)))
const from = computed(() => (props.total ? (props.page - 1) * props.perPage + 1 : 0))
const to = computed(() => Math.min(props.page * props.perPage, props.total))

// Toujours la première et la dernière page, et les voisines de la page courante ; « … » pour les trous.
const items = computed<Array<number | 'gap'>>(() => {
  const n = pageCount.value, p = props.page
  const keep = new Set([1, n, p - 1, p, p + 1].filter(x => x >= 1 && x <= n))
  const out: Array<number | 'gap'> = []
  let prev = 0
  for (const x of [...keep].sort((a, b) => a - b)) {
    if (x - prev > 2) out.push('gap')
    else if (x - prev === 2) out.push(prev + 1) // un seul trou : on montre la page plutôt que « … »
    out.push(x)
    prev = x
  }
  return out
})
</script>

<template>
  <nav class="pager" :aria-label="t('pager.label', { noun: nounMany })">
    <p class="where muted">
      {{ t('pager.of', { from, to, total, noun: total > 1 ? nounMany : nounOne }) }}
    </p>
    <div v-if="pageCount > 1" class="pages">
      <button type="button" class="step" :disabled="page <= 1" :aria-label="t('pager.prev')" @click="emit('update:page', page - 1)"><ArrowIcon dir="left" /></button>
      <template v-for="(it, i) in items" :key="i">
        <span v-if="it === 'gap'" class="gap" aria-hidden="true">…</span>
        <button
          v-else type="button" class="num" :aria-current="it === page ? 'page' : undefined"
          :aria-label="t('pager.page', { n: it })" @click="emit('update:page', it)"
        >{{ it }}</button>
      </template>
      <button type="button" class="step" :disabled="page >= pageCount" :aria-label="t('pager.next')" @click="emit('update:page', page + 1)"><ArrowIcon /></button>
    </div>
    <label class="per muted">
      {{ t('pager.show') }}
      <select class="input" :value="perPage" @change="emit('update:perPage', Number(($event.target as HTMLSelectElement).value))">
        <option v-for="o in options" :key="o" :value="o">{{ o }}</option>
      </select>
      {{ t('pager.perPage') }}
    </label>
  </nav>
</template>

<style scoped>
.pager {
  display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px;
  margin-top: 16px; font-size: var(--step--1);
}
.where { margin: 0; }
.where .num { color: var(--ink); }
.pages { display: flex; align-items: center; gap: 4px; }
.pages button {
  min-width: 34px; height: 34px; padding: 0 8px; border: 1px solid var(--line); border-radius: var(--radius);
  background: var(--surface); color: var(--ink-2); font: inherit; cursor: pointer;
}
.pages button.num { font-family: var(--font-mono); }
.pages button:hover:not(:disabled):not([aria-current]) { color: var(--ink); border-color: var(--ink-3); }
.pages button[aria-current='page'] { background: var(--ink); color: var(--paper); border-color: var(--ink); cursor: default; }
.pages button:disabled { opacity: 0.4; cursor: default; }
.pages button:focus-visible, .per select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.step { font-size: 1.1rem; line-height: 1; }
.gap { padding: 0 4px; color: var(--ink-3); }
.per { display: flex; align-items: center; gap: 8px; }
.per select { width: auto; padding: 5px 8px; font-family: var(--font-mono); }
</style>
