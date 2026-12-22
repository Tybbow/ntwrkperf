<script setup lang="ts">
// Historique façon page de statut : une barre par tranche de temps, colorée par état.
import type { CountBucket } from '~/utils/types'
const props = withDefaults(defineProps<{
  buckets: CountBucket[]; height?: number; fit?: boolean
  active?: { from: number; to: number } | null // la partie affichée au-dessus, en fractions de la barre (0 à 1)
}>(), { height: 22 })
const { t } = useI18n()
const mounted = useMounted() // infobulles en heure locale : calculées dans le navigateur

const segments = computed(() => props.buckets.map(b => {
  const st = bucketStatus(b)
  const fails = b.checks - b.successes
  let detail = t('hist.noCheck')
  if (b.checks) {
    detail = t('hist.checks', { n: b.checks }, b.checks)
    if (fails) detail += `, ${t('hist.fails', { n: fails }, fails)}`
    if (b.violations) detail += `, ${t('hist.overLimit', { n: b.violations })}`
  }
  return { st, title: mounted.value ? `${fmtDateTime(b.t)} : ${detail}` : undefined }
}))
const summary = computed(() => {
  const c = { down: 0, degraded: 0 }
  for (const s of segments.value) if (s.st === 'down' || s.st === 'degraded') c[s.st]++
  return t('hist.summary', { down: c.down, slow: c.degraded, total: segments.value.length })
})
</script>

<template>
  <div class="strip" :class="{ fit }" :role="segments.length ? 'img' : undefined" :aria-label="segments.length ? summary : undefined" :style="{ height: `${height}px` }">
    <span v-for="(s, i) in segments" :key="i" class="seg" :class="s.st" :title="s.title" />
    <template v-if="active">
      <span class="veil" :style="{ left: 0, width: `${active.from * 100}%` }" />
      <span class="veil" :style="{ left: `${active.to * 100}%`, right: 0 }" />
      <span class="win" :style="{ left: `${active.from * 100}%`, width: `${(active.to - active.from) * 100}%` }" />
    </template>
  </div>
</template>

<style scoped>
.strip { position: relative; display: flex; gap: 2px; align-items: stretch; min-width: 120px; }
.strip.fit { gap: 1px; min-width: 0; }
.strip.fit .seg { min-width: 0; border-radius: 1px; }
.seg { flex: 1 1 0; min-width: 2px; border-radius: 1px; background: var(--up-bar); }
.seg.degraded { background: var(--degraded); }
.seg.down { background: var(--down); box-shadow: 0 0 6px rgb(255 93 93 / 0.45); }
.seg.nodata { background: var(--nodata-soft); }
.veil, .win { position: absolute; pointer-events: none; }
.veil { top: 0; bottom: 0; background: color-mix(in srgb, var(--paper) 72%, transparent); }
.win { top: -4px; bottom: -4px; min-width: 6px; border: 2px solid var(--focus); border-radius: 3px; }
</style>
