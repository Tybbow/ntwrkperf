<script setup lang="ts">
// Cascade d'une requête : chaque phase démarre où la précédente s'arrête,
// comparée à son seuil s'il est défini.
import type { Check, Monitor } from '~/utils/types'
const props = defineProps<{ check: Check; monitor: Monitor }>()
const { t } = useI18n()

// La phase où la requête s'est arrêtée est en rouge. Celles qui n'ont pas eu lieu ont « — » et non une barre vide de 0 ms.
const limits = computed(() => limitsFor(props.monitor, props.check))
const failed = computed(() => !props.check.status_code)
const rows = computed(() => {
  const c = props.check
  const total = c.total_ms || 1
  let start = 0
  return phasesWith(checksUseProxy([c])).map(p => {
    const ms = p.check(c), state = phaseState(c, p.key), text = phaseText(c, p)
    const row = {
      ...p, text, note: phaseNote(c, p), limit: limits.value(p.key), over: overLimit(c, p.key, limits.value), left: (start / total) * 100, width: (ms / total) * 100,
      stop: state === 'failed' || state === 'interrupted' ? state : null, absent: text === '—',
    }
    start += ms
    return row
  })
})
// Ce que la somme des phases n'explique pas : montré dès que c'est lisible, et jamais réparti entre les phases.
const rest = computed(() => unattributedMs(props.check))
const totalLimit = computed(() => limits.value('total'))
const totalOver = computed(() => overLimit(props.check, 'total', limits.value))
</script>

<template>
  <div class="wf">
    <div v-for="r in rows" :key="r.key" class="row" :class="{ over: r.over, stuck: r.stop, unreached: r.absent }" :title="r.note">
      <span class="name" :title="r.hint">{{ r.label }}</span>
      <span class="track">
        <span v-if="!r.absent" class="seg" :style="{ left: `${r.left}%`, width: `max(2px, ${r.width}%)`, background: r.color }" />
      </span>
      <span class="ms num">{{ r.text }}<span v-if="r.note" class="visually-hidden">{{ r.note }}</span></span>
      <span class="limit" :class="{ faint: !r.over && !r.stop }">
        <template v-if="r.stop">{{ t(`wf.${r.stop}`) }}</template>
        <template v-else-if="r.limit != null && !r.absent">{{ t(r.over ? 'wf.over' : 'wf.threshold') }} {{ fmtMs(r.limit) }}</template>
      </span>
    </div>
    <div v-if="Math.abs(rest) >= 0.05" class="row" :class="{ over: rest < 0 }" :title="t(rest < 0 ? 'wf.overlapHint' : 'wf.unattributedHint')">
      <span class="name">{{ t('wf.unattributed') }}</span>
      <span class="track none" />
      <span class="ms num">{{ fmtMs(rest) }}<span class="visually-hidden">{{ t(rest < 0 ? 'wf.overlapHint' : 'wf.unattributedHint') }}</span></span>
      <span class="limit" />
    </div>
    <div class="row total" :class="{ stuck: failed }">
      <span class="name">{{ t('dp.colTotal') }}</span>
      <span class="track" />
      <span class="ms num">{{ fmtMs(check.total_ms) }}</span>
      <span class="limit" :class="{ faint: !totalOver }">
        <template v-if="totalLimit != null">{{ t(totalOver ? 'wf.over' : 'wf.threshold') }} {{ fmtMs(totalLimit) }}</template>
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
.total .track, .track.none { background: none; }
.total .name { color: var(--ink); font-weight: 600; }
@media (max-width: 560px) {
  .row { grid-template-columns: 7rem 1fr 4rem; }
  .limit { grid-column: 2 / -1; margin-top: -4px; }
}
</style>
