<script setup lang="ts">
// La démonstration du premier écran : une requête découpée en phases, dans trois états. C'est le vrai composant du
// produit (Waterfall) alimenté par des mesures d'exemple, étiquetées comme telles. Seul l'état anormal s'allume :
// ambre pour une phase trop lente, rouge pour l'étape où une requête s'est arrêtée.
import type { Check, Monitor } from '~/utils/types'

type Key = 'ok' | 'slow' | 'stuck'

const { t } = useI18n()
const base = { monitor_id: '', id: '', checked_at: '', tls_expiry: undefined, ip: '', dns_server: '', size_bytes: 48210, measure_scope: 'path' as const, redirects: 0 }
const SAMPLES: Record<Key, { label: string; check: Check; limits: Partial<Monitor>; say: string }> = {
  ok: {
    label: 'trace.ok',
    check: { ...base, success: true, status_code: 200, dns_ms: 18, connect_ms: 21, tls_ms: 38, ttfb_ms: 142, download_ms: 12, total_ms: 231 },
    limits: {},
    say: 'trace.sayOk',
  },
  slow: {
    label: 'trace.slow',
    check: { ...base, success: true, status_code: 200, dns_ms: 19, connect_ms: 24, tls_ms: 41, ttfb_ms: 1840, download_ms: 35, total_ms: 1959 },
    limits: { max_ttfb_ms: 500, max_total_ms: 1000 },
    say: 'trace.saySlow',
  },
  stuck: {
    label: 'trace.stuck',
    check: { ...base, success: false, status_code: 0, error: 'timeout', dns_ms: 10000, connect_ms: 0, tls_ms: 0, ttfb_ms: 0, download_ms: 0, total_ms: 10000, size_bytes: 0,
      failed_phase: 'dns', failed_step: 1, phase_states: { dns: 'interrupted', connect: 'skipped', tls: 'skipped', ttfb: 'skipped', download: 'skipped' } },
    limits: {},
    say: 'trace.sayStuck',
  },
}
const KEYS: Key[] = ['ok', 'slow', 'stuck']
const NO_LIMITS = { max_dns_ms: null, max_connect_ms: null, max_tls_ms: null, max_ttfb_ms: null, max_download_ms: null, max_total_ms: null }

// L'exemple s'ouvre sur la lenteur : dès le premier écran, quelque chose s'allume, comme dans l'application.
const current = ref<Key>('slow')
const sample = computed(() => SAMPLES[current.value])
const monitor = computed(() => ({ ...NO_LIMITS, ...sample.value.limits }) as unknown as Monitor)
// Une nouvelle clé remonte la cascade : les barres se dessinent de nouveau, phase après phase.
const play = ref(0)
function pick(k: Key) { current.value = k; play.value++ }
</script>

<template>
  <figure class="trace">
    <div class="top">
      <p class="req"><span class="method">GET</span> {{ t('trace.req') }}</p>
      <div class="pick" role="group" :aria-label="t('trace.stateLabel')">
        <button v-for="k in KEYS" :key="k" type="button" :aria-pressed="current === k" :class="k" @click="pick(k)">{{ t(SAMPLES[k].label) }}</button>
      </div>
    </div>
    <Waterfall :key="play" class="wf" :check="sample.check" :monitor="monitor" />
    <figcaption>
      <span class="say" aria-live="polite">{{ t(sample.say) }}</span>
      <span class="tag">{{ t('trace.sampleTag') }}</span>
    </figcaption>
  </figure>
</template>

<style scoped>
.trace {
  margin: 0; padding: 22px 26px 20px; background: var(--surface); border: 1px solid var(--line); border-radius: 10px;
  display: grid; gap: 22px;
}
.top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; }
.req { margin: 0; font-family: var(--font-mono); font-size: var(--step-0); color: var(--ink-2); overflow-wrap: anywhere; }
.method { color: var(--ink); font-weight: 600; margin-right: 6px; }
.pick { display: flex; gap: 2px; padding: 2px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--paper); }
.pick button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 6px 14px; border-radius: 4px; cursor: pointer; transition: color 150ms, background-color 150ms;
}
.pick button:hover:not([aria-pressed='true']) { color: var(--ink); }
.pick button[aria-pressed='true'] { background: var(--ink); color: var(--paper); font-weight: 600; }
.pick button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }

/* La cascade du produit, en plus grand : le premier écran la montre à l'échelle où on la lit. */
.wf { gap: 14px; }
.wf :deep(.row) { font-size: var(--step-0); grid-template-columns: 8.5rem 1fr 5rem 9rem; }
.wf :deep(.track) { height: 22px; border-radius: 3px; }
/* Une phase au-delà de son seuil s'allume en ambre, comme une phase bloquée s'allume en rouge. */
.wf :deep(.row.over .track) { outline: 1px solid var(--degraded); outline-offset: 1px; }
.wf :deep(.row.over .seg) { box-shadow: var(--glow-degraded); }
.wf :deep(.seg) { border-radius: 3px; transform-origin: left center; animation: grow 520ms cubic-bezier(0.16, 1, 0.3, 1) both; }
.wf :deep(.row:nth-child(2) .seg) { animation-delay: 240ms; }
.wf :deep(.row:nth-child(3) .seg) { animation-delay: 480ms; }
.wf :deep(.row:nth-child(4) .seg) { animation-delay: 720ms; }
.wf :deep(.row:nth-child(5) .seg) { animation-delay: 960ms; }
@keyframes grow { from { transform: scaleX(0); } to { transform: scaleX(1); } }

figcaption { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 8px 24px; padding-top: 14px; border-top: 1px solid var(--line-soft); }
.say { color: var(--ink); max-width: 64ch; text-wrap: pretty; }
.tag { font-size: var(--step--1); color: var(--ink-3); white-space: nowrap; }
@media (max-width: 640px) {
  .trace { padding: 18px 16px 16px; }
  .wf :deep(.row) { grid-template-columns: 6.5rem 1fr 4.5rem; font-size: var(--step--1); }
}
</style>
