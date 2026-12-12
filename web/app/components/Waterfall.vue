<script setup lang="ts">
// Cascade d'une requête : chaque phase démarre où la précédente s'arrête,
// comparée à son seuil s'il est défini.
import type { Check, Monitor } from '~/utils/types'
const props = defineProps<{ check: Check; monitor: Monitor }>()
const { t } = useI18n()

// Requête sans réponse (délai dépassé, connexion refusée…) : la dernière phase atteinte est celle où ça bloque.
const stalled = computed(() => stalledPhase(props.check))
const failed = computed(() => !props.check.status_code)

const rows = computed(() => {
  const c = props.check
  const total = c.total_ms || 1
  let start = 0
  return phasesWith((c.proxy_ms ?? 0) > 0).map(p => {
    const ms = p.check(c)
    const limit = p.limit(props.monitor)
    const row = {
      ...p, ms, limit, over: limit != null && ms > limit, left: (start / total) * 100, width: (ms / total) * 100,
      stuck: stalled.value === p.key,
      unreached: failed.value && ms <= 0, // jamais atteinte : la requête s'est arrêtée avant
    }
    start += ms
    return row
  })
})
</script>

<template>
  <div class="wf">
    <div v-for="r in rows" :key="r.key" class="row" :class="{ over: r.over, stuck: r.stuck, unreached: r.unreached }">
      <span class="name" :title="r.hint">{{ r.label }}</span>
      <span class="track">
        <span class="seg" :style="{ left: `${r.left}%`, width: `max(2px, ${r.width}%)`, background: r.color }" />
      </span>
      <span class="ms num">{{ r.unreached ? '—' : fmtMs(r.ms) }}</span>
      <span class="limit" :class="{ faint: !r.over && !r.stuck }">
        <template v-if="r.stuck">{{ t('wf.stuck') }}</template>
        <template v-else-if="r.limit != null && !r.unreached">{{ t(r.over ? 'wf.over' : 'wf.threshold') }} {{ fmtMs(r.limit) }}</template>
      </span>
    </div>
    <div class="row total" :class="{ stuck: failed }">
      <span class="name">{{ t('dp.colTotal') }}</span>
      <span class="track" />
      <span class="ms num">{{ fmtMs(check.total_ms) }}</span>
      <span class="limit" :class="{ faint: !(monitor.max_total_ms != null && check.total_ms > monitor.max_total_ms) }">
        <template v-if="monitor.max_total_ms != null">
          {{ t(check.total_ms > monitor.max_total_ms ? 'wf.over' : 'wf.threshold') }} {{ fmtMs(monitor.max_total_ms) }}
        </template>
      </span>
    </div>
  </div>
</template>

<style scoped>
.wf { display: grid; gap: 6px; }
.row { display: grid; grid-template-columns: 9.5rem 1fr 4.5rem 8.5rem; align-items: center; gap: 12px; font-size: var(--step--1); }
.name { color: var(--ink-2); }
.track { position: relative; height: 12px; background: var(--line-soft); border-radius: 2px; }
.seg { position: absolute; top: 0; bottom: 0; border-radius: 2px; }
.ms { text-align: right; }
.limit { font-size: var(--step--1); }
.over .limit { color: var(--degraded); font-weight: 600; }
.over .ms { color: var(--degraded); }
/* Phase où une requête sans réponse s'est arrêtée : en rouge, comme l'erreur. */
.stuck .limit, .stuck .ms { color: var(--down); font-weight: 600; }
.stuck .track { outline: 1px solid var(--down); outline-offset: 1px; }
.total.stuck .track { outline: 0; }
.unreached .name { color: var(--ink-3); }
.total { border-top: 1px solid var(--line); padding-top: 8px; margin-top: 2px; }
.total .track { background: none; }
.total .name { color: var(--ink); font-weight: 600; }
@media (max-width: 560px) {
  .row { grid-template-columns: 7rem 1fr 4rem; }
  .limit { grid-column: 2 / -1; margin-top: -4px; }
}
</style>
