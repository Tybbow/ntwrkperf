<script setup lang="ts">
// Dernière mise à jour, avec pause / reprise de l'actualisation automatique.
const { t } = useI18n()
const { paused, lastUpdate, failedAt, now } = useLiveState()
const ago = computed(() => fmtAgo(new Date(lastUpdate.value).toISOString(), now.value))
const failing = computed(() => failedAt.value > lastUpdate.value) // la dernière lecture a échoué : les données ne sont plus fraîches
</script>

<template>
  <button type="button" class="live" :aria-pressed="!paused" @click="paused = !paused">
    <span class="pulse" :class="{ off: paused }" aria-hidden="true" />
    <ClientOnly :fallback="t('live.auto')">
      <span v-if="paused">{{ t('live.paused') }}</span>
      <span v-else-if="failing" class="stale">{{ t('live.failed', { ago }) }}</span>
      <span v-else>{{ t('live.updated', { ago }) }}</span>
    </ClientOnly>
  </button>
</template>

<style scoped>
.live {
  display: flex; align-items: center; gap: 8px; border: 0; background: none; font: inherit;
  font-size: var(--step--1); color: var(--ink-2); cursor: pointer; padding: 4px 2px; text-align: left;
}
.live:hover { color: var(--ink); }
.pulse { width: 8px; height: 8px; border-radius: 50%; background: var(--up); flex: none; animation: pulse 2.4s infinite; }
.pulse.off { background: var(--nodata); animation: none; }
.stale { color: var(--degraded); }
@keyframes pulse { 0% { box-shadow: 0 0 0 0 color-mix(in srgb, var(--up) 55%, transparent); } 70% { box-shadow: 0 0 0 6px transparent; } 100% { box-shadow: 0 0 0 0 transparent; } }
</style>
