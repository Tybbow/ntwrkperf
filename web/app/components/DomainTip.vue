<script setup lang="ts">
// Infobulle d'un domaine, commune aux vues Ruche et Favicons : nom, état et chiffres du domaine.
// Le parent la place (style left/top, classe `below` quand elle s'ouvre sous l'élément survolé).
import type { CountSeries, DomainSummary } from '~/utils/types'
import type { Rate } from '~/utils/periodRates'

// Les chiffres (rate) portent sur la période affichée, l'état et les décomptes sur l'instant. group : l'entrée est un groupe, son
// taux est la part des contrôles réussis de ses domaines.
const props = defineProps<{ d: DomainSummary; rate?: Rate; series?: CountSeries; group?: boolean }>()
const { t } = useI18n()
const { label: rangeLabel } = useRange()
const { now } = useLiveState()
const certDays = computed(() => daysUntil(props.d.tls_expiry, now.value))
</script>

<template>
  <div class="tip" role="tooltip" :style="{ width: `${TIP_WIDTH}px` }">
    <p class="tip-name"><span>{{ d.name }}</span><StatusDot :status="d.status" label /></p>
    <dl>
      <dt>{{ t(group ? 'dom.colSuccessRange' : 'tip.uptime', { range: rangeLabel }) }}</dt><dd class="num">{{ orWait(rate?.uptime, fmtPct) }}</dd>
      <dt>{{ t('tip.urlsUp') }}</dt><dd class="num">{{ d.counts.up }} / {{ d.monitors - d.counts.paused }}</dd>
      <dt>{{ t('tip.down') }}</dt><dd class="num" :class="{ 'down-t': d.counts.down }">{{ d.counts.down }}</dd>
      <dt>{{ t('tip.slow') }}</dt><dd class="num" :class="{ 'deg-t': d.counts.degraded }">{{ d.counts.degraded }}</dd>
      <template v-if="d.counts.maintenance"><dt>{{ t('tip.maint') }}</dt><dd class="num maint-t">{{ d.counts.maintenance }}</dd></template>
      <template v-if="!group"><dt>{{ t('dom.colP95', { range: rangeLabel }) }}</dt><dd class="num">{{ orWait(rate?.p95, fmtMs) }}</dd></template>
      <template v-if="certDays != null">
        <dt>{{ t('tip.cert') }}<span v-if="d.tls?.host && d.tls.host !== d.name" class="cert-host">{{ d.tls.host }}</span></dt>
        <dd class="num" :class="{ expired: certDays < 0 }">{{ certDays < 0 ? t('tls.st.expired') : `${certDays} ${t('unit.d')}` }}</dd>
      </template>
    </dl>
    <div v-if="series" class="tip-hist">
      <span class="muted cap">{{ t('tip.history', { range: rangeLabel }) }}</span>
      <HistoryStrip :buckets="series.buckets" :height="18" fit />
    </div>
    <p v-if="rate?.source === 'urls'" class="tip-note muted">{{ t('tip.noHome') }}</p>
  </div>
</template>

<style scoped>
.maint-t { color: var(--maint); }
.tip {
  position: absolute; z-index: 5; pointer-events: none; transform: translate(-50%, -100%); max-width: 100%;
  padding: 12px 14px; background: var(--surface-2); border: 1px solid var(--line); border-radius: var(--radius);
  box-shadow: 0 8px 24px rgb(0 0 0 / 0.6);
}
.tip.below { transform: translate(-50%, 0); }
.tip-name { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin: 0 0 8px; font-weight: 600; }
.tip-name span:first-child { min-width: 0; word-break: break-all; }
.tip dl { display: grid; grid-template-columns: 1fr auto; gap: 4px 16px; margin: 0; }
.tip dt { color: var(--ink-2); font-size: var(--step--1); }
.tip dd { margin: 0; text-align: right; }
.cert-host { display: block; overflow-wrap: anywhere; }
.expired { color: var(--down); }
/* Même écart que entre les lignes de chiffres (4 px). */
.tip-hist { display: grid; gap: 4px; margin-top: 4px; }
.cap { font-size: var(--step--1); }
.tip-note { margin: 8px 0 0; font-size: var(--step--1); }
</style>
