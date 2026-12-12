<script setup lang="ts">
// Historique façon page de statut : une barre par tranche de temps, colorée par état.
import type { CountBucket } from '~/utils/types'
const props = withDefaults(defineProps<{ buckets: CountBucket[]; height?: number; fit?: boolean }>(), { height: 22 })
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
  <div class="strip" :class="{ fit }" role="img" :aria-label="summary" :style="{ height: `${height}px` }">
    <span v-for="(s, i) in segments" :key="i" class="seg" :class="s.st" :title="s.title" />
  </div>
</template>

<style scoped>
.strip { display: flex; gap: 2px; align-items: stretch; min-width: 120px; }
.strip.fit { gap: 1px; min-width: 0; }
.strip.fit .seg { min-width: 0; border-radius: 1px; }
.seg { flex: 1 1 0; min-width: 2px; border-radius: 1px; background: var(--up-bar); }
.seg.degraded { background: var(--degraded); }
.seg.down { background: var(--down); box-shadow: 0 0 6px rgb(255 93 93 / 0.45); }
.seg.nodata { background: var(--nodata-soft); }
</style>
