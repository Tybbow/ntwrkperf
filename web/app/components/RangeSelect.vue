<script setup lang="ts">
// La période globale, dans le bandeau : un seul menu. Une liste native : clavier, lecteurs d'écran et mobile gratuits, et rien n'est
// lu à l'ouverture, au survol ni à la fermeture. Elle est posée, transparente, sur le texte visible : long sur un écran large
// (« 24 dernières heures »), court sur un téléphone (« 24 h »). Les options gardent toujours leur libellé complet.
const { t } = useI18n()
const { current, range, setRange } = useRange()
const groups = [
  { label: 'range.main', items: RANGES.filter(r => r.main) },
  { label: 'range.others', items: RANGES.filter(r => !r.main) },
]
const pick = (e: Event) => setRange((e.target as HTMLSelectElement).value)
</script>

<template>
  <div class="range-pick">
    <span class="shown wide" aria-hidden="true">{{ rangeLong(current) }}</span>
    <span class="shown narrow" aria-hidden="true">{{ rangeShort(current) }}</span>
    <svg viewBox="0 0 12 12" width="10" height="10" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4.5 6 8l3.5-3.5" /></svg>
    <select :value="range" :aria-label="t('header.period')" @change="pick">
      <optgroup v-for="g in groups" :key="g.label" :label="t(g.label)">
        <option v-for="r in g.items" :key="r.value" :value="r.value">{{ rangeLong(r) }}</option>
      </optgroup>
    </select>
  </div>
</template>

<style scoped>
.range-pick {
  position: relative; display: inline-flex; align-items: center; gap: 10px; min-height: 30px; padding: 4px 10px;
  border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); color: var(--ink);
  font-family: var(--font-mono); font-size: 0.75rem; white-space: nowrap;
}
.range-pick svg { color: var(--ink-2); }
.range-pick:hover { border-color: var(--ink-3); }
.range-pick:has(select:focus-visible) { outline: 2px solid var(--focus); outline-offset: 1px; }
.narrow { display: none; }
select { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: pointer; font: inherit; font-size: 1rem; background: var(--surface); color: var(--ink); }
option, optgroup { background: var(--surface); color: var(--ink); font-size: 0.875rem; }
@media (max-width: 960px) { .wide { display: none; } .narrow { display: inline; } }
@media (pointer: coarse) { .range-pick { min-height: 40px; } }
</style>
