<script setup lang="ts">
// L'URL a changé de périmètre pendant la période : ce que couvrent les durées ci-dessus, sur combien de contrôles et entre quelles
// dates. Rien sinon.
import type { MeasureScope, Stats } from '~/utils/types'

const props = defineProps<{ stats: Stats }>()
const { t } = useI18n()
const name = (s: MeasureScope) => t(`scope.short.${s}`)
const note = computed(() => {
  const s = props.stats, changes = s.scope_changes ?? [], last = changes.at(-1)
  if (!last && !s.excluded_checks) return null
  const at = fmtDateTime(last?.at)
  return {
    title: !last ? '' : changes.length > 1 ? t('scope.changedMany', { n: changes.length, at }) : t('scope.changed', { at }),
    text: [
      last ? t('scope.fromTo', { from: name(last.from), to: name(last.to) }) : '',
      s.latency_checks ? t('scope.kept', { n: fmtInt(s.latency_checks), from: fmtDateTime(s.latency_from), to: fmtDateTime(s.latency_to) }, s.latency_checks) : t('scope.keptNone'),
      s.undetermined_checks ? t('scope.undetermined', { n: fmtInt(s.undetermined_checks) }, s.undetermined_checks) : '',
      s.excluded_checks ? t('scope.excluded', { n: fmtInt(s.excluded_checks) }, s.excluded_checks) : s.latency_checks ? t('scope.noneExcluded') : '',
      t('scope.others'),
    ].filter(Boolean).join(' '),
  }
})
</script>

<template>
  <p v-if="note" class="note" role="note">
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true">
      <circle cx="12" cy="12" r="9.5" /><path d="M12 11v5.5" /><path d="M12 7.6h.01" />
    </svg>
    <span><strong v-if="note.title">{{ note.title }}</strong> {{ note.text }}</span>
  </p>
</template>

<style scoped>
.note { display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 0 10px; margin: 16px 0 0; max-width: 100ch; font-size: var(--step--1); color: var(--ink-2); }
svg { margin-top: 2px; }
strong { color: var(--ink); font-weight: 600; }
</style>
