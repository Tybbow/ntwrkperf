<script setup lang="ts">
// Légende du graphique de latence. Survoler une entrée la met en surbrillance ;
// cliquer dessus n'affiche plus que les entrées choisies (plusieurs possibles, re-cliquer pour retirer).
const props = withDefaults(defineProps<{ avg?: boolean; min?: boolean; max?: boolean; p95?: boolean; trim?: boolean; selected?: string[]; proxy?: boolean; cut?: boolean }>(), { avg: true, selected: () => [] })
const { t } = useI18n()
const phases = computed(() => phasesWith(!!props.proxy))
const emit = defineEmits<{ hover: [name: string | null]; toggle: [name: string] }>()
const on = (name: string) => ({
  onMouseenter: () => emit('hover', name), onMouseleave: () => emit('hover', null),
  onFocus: () => emit('hover', name), onBlur: () => emit('hover', null),
  onClick: () => emit('toggle', name),
  onKeydown: (e: KeyboardEvent) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); emit('toggle', name) } },
  role: 'button', 'aria-pressed': props.selected.includes(name),
  class: { off: props.selected.length > 0 && !props.selected.includes(name) },
})
</script>

<template>
  <ul class="legend" :aria-label="t('chart.legend')">
    <template v-if="avg">
      <li v-for="p in phases" :key="p.key" :title="p.hint" tabindex="0" v-bind="on(p.label)">
        <span class="sw" :style="{ background: p.color }" aria-hidden="true" />{{ p.label }}
      </li>
    </template>
    <li v-if="min" class="min" :title="t('chart.minHint')" tabindex="0" v-bind="on(SERIES.min)">
      <span class="line" aria-hidden="true" />{{ SERIES.min }}
    </li>
    <li v-if="max" class="max" :title="t('chart.maxHint')" tabindex="0" v-bind="on(SERIES.max)">
      <span class="line" aria-hidden="true" />{{ SERIES.max }}
    </li>
    <li v-if="p95" class="p95" :title="t('chart.p95Hint')" tabindex="0" v-bind="on(SERIES.p95)">
      <span class="line dashed" aria-hidden="true" />p95
    </li>
    <li v-if="trim" class="trim" :title="t('chart.trimHint')" tabindex="0" v-bind="on(SERIES.trim)">
      <span class="line dotted" aria-hidden="true" />{{ SERIES.trim }}
    </li>
    <li v-if="cut" class="cut" :title="t('scope.cutHint')"><span class="bar" aria-hidden="true" />{{ t('scope.cut') }}</li>
  </ul>
</template>

<style scoped>
.legend { display: flex; flex-wrap: wrap; gap: 6px 18px; list-style: none; margin: 0; padding: 0; font-size: var(--step--1); color: var(--ink-2); }
.legend li { display: flex; align-items: center; gap: 6px; cursor: pointer; border-radius: 4px; }
.legend li.off { opacity: 0.45; }
.legend li:hover, .legend li:focus-visible { color: var(--ink); }
.sw { width: 14px; height: 8px; border-radius: 1px; }
.line { width: 18px; border-top: 2px solid currentColor; }
.dashed { border-top-style: dashed; }
.dotted { border-top-style: dotted; border-top-width: 3px; }
.min { color: var(--ink-2); }
.max, .p95 { color: var(--ink); }
.trim { color: var(--ink-2); }
.legend .cut { cursor: help; }
.bar { height: 14px; margin: 0 4px; border-left: 2px dashed var(--ink); }
</style>
