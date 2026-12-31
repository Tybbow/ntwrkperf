<script setup lang="ts">
// Le cadenas d'un domaine ou d'une URL : sa couleur résume ses certificats (voir tlsTone), un clic ouvre leur fenêtre. Rien n'est
// affiché tant qu'aucun certificat n'a été vu, ni par un contrôle ni par une inspection.
const props = defineProps<{ summary?: TlsSum | null; domainId?: string; monitorId?: string; name: string; size?: number; text?: string }>()
const { t } = useI18n()
const { certWarnDays, certCritDays } = useSite()
const tone = computed(() => tlsTone(props.summary, certWarnDays.value, certCritDays.value))
const open = ref(false)
const label = computed(() => t('tls.lockLabel', { name: props.name, state: t(`tls.lock.${tone.value}`) }))
</script>

<template>
  <button v-if="tone" type="button" class="lock" :class="[tone, { labelled: text }]" :title="label" :aria-label="label" @click.stop.prevent="open = true">
    <svg :width="size ?? 14" :height="size ?? 14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
      <rect x="4.5" y="10.5" width="15" height="10" rx="2" fill="currentColor" fill-opacity=".18" />
      <path d="M8 10.5V7.5a4 4 0 0 1 8 0v3" />
    </svg>
    <span v-if="text" class="txt">{{ text }}</span>
  </button>
  <TlsDialog v-if="open" :domain-id="domainId" :monitor-id="monitorId" :name="name" @close="open = false" />
</template>

<style scoped>
.lock { display: inline-grid; place-items: center; padding: 2px; margin: 0 2px; border: 0; border-radius: 4px; background: none; cursor: pointer; line-height: 0; vertical-align: middle; }
.lock.labelled { display: inline-flex; gap: 8px; align-items: center; margin: 0; padding: 7px 14px; border: 1px solid var(--line); background: var(--surface); line-height: 1.2; }
.lock.labelled .txt { color: var(--ink); font-size: var(--step-0); }
.lock:hover { background: var(--surface-2); }
.lock:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.lock.ok { color: var(--up); }
.lock.warn { color: var(--degraded); }
.lock.crit { color: var(--down); filter: drop-shadow(0 0 3px rgb(255 93 93 / .6)); }
</style>
