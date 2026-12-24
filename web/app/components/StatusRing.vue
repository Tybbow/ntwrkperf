<script setup lang="ts">
// Anneau d'état : la part des URL en panne, lentes, en ligne et sans données, d'un coup d'œil. Même principe que le reste
// de l'interface : le vert reste éteint, seuls le rouge et l'ambre s'allument. Les compteurs à côté font office de légende.
import type { Counts } from '~/utils/types'

const props = defineProps<{ counts: Counts }>()
const { t } = useI18n()

const R = 15.9155 // rayon dont la circonférence fait 100 : une part de l'anneau se lit directement en %
const MIN = 3.5 // une panne parmi des centaines doit rester visible : tout segment non nul garde au moins cette part
const GAP = 0.9

const total = computed(() => props.counts.up + props.counts.degraded + props.counts.down + props.counts.nodata + props.counts.paused + props.counts.maintenance)
const problems = computed(() => props.counts.down + props.counts.degraded)

const segments = computed(() => {
  const c = props.counts
  const raw = [
    { key: 'down', n: c.down, color: 'var(--down)', label: t('statusWord.down', c.down) },
    { key: 'degraded', n: c.degraded, color: 'var(--degraded)', label: t('statusWord.slow', c.degraded) },
    { key: 'maintenance', n: c.maintenance, color: 'var(--maint)', label: t('statusWord.maintenance') },
    { key: 'up', n: c.up, color: 'var(--up-bar)', label: t('statusWord.up') },
    { key: 'other', n: c.nodata + c.paused, color: 'var(--nodata)', label: t('ring.other') },
  ].filter(s => s.n > 0)
  if (!total.value) return []
  // Parts en % ; les petites sont relevées au minimum, prélevé sur la plus grande.
  const parts = raw.map(s => ({ ...s, pct: Math.max(MIN, (100 * s.n) / total.value) }))
  const sum = parts.reduce((a, s) => a + s.pct, 0)
  if (sum > 100) {
    const biggest = parts.reduce((a, s) => (s.pct > a.pct ? s : a))
    biggest.pct -= sum - 100
  }
  const gap = parts.length > 1 ? GAP : 0
  let start = 0
  return parts.map((s) => {
    const seg = { ...s, dash: `${Math.max(s.pct - gap, 0.1)} ${100 - Math.max(s.pct - gap, 0.1)}`, offset: -start }
    start += s.pct
    return seg
  })
})

// Le centre dit l'essentiel : combien de problèmes, ou que tout va bien.
const center = computed(() => {
  if (!total.value) return { big: '—', small: t('ring.none'), tone: '' }
  if (problems.value) return { big: String(problems.value), small: t('ring.watch'), tone: props.counts.down ? 'down' : 'degraded' }
  if (!props.counts.up && props.counts.maintenance) return { big: String(props.counts.maintenance), small: t('statusWord.maintenance'), tone: 'maint' }
  if (!props.counts.up) return { big: '—', small: t('statusWord.nodata'), tone: '' }
  return { big: 'OK', small: t('ring.allGood'), tone: 'up' }
})

const summary = computed(() => {
  const c = props.counts
  const bits = [
    c.down ? `${c.down} ${t('statusWord.down', c.down)}` : '', c.degraded ? `${c.degraded} ${t('statusWord.slow', c.degraded)}` : '',
    c.up ? `${c.up} ${t('statusWord.up')}` : '', c.maintenance ? `${c.maintenance} ${t('statusWord.maintenance')}` : '', c.nodata ? `${c.nodata} ${t('statusWord.nodata')}` : '', c.paused ? `${c.paused} ${t('statusWord.paused')}` : '',
  ].filter(Boolean)
  return t('ring.summary', { list: bits.join(', ') || t('ring.none') })
})
</script>

<template>
  <div class="ring" role="img" :aria-label="summary">
    <svg viewBox="0 0 42 42" aria-hidden="true">
      <circle class="track" cx="21" cy="21" :r="R" fill="none" />
      <g transform="rotate(-90 21 21)">
        <circle
          v-for="s in segments" :key="s.key" class="seg" :class="s.key" cx="21" cy="21" :r="R" fill="none"
          :stroke="s.color" :stroke-dasharray="s.dash" :stroke-dashoffset="s.offset"
        >
          <title>{{ s.n }} {{ s.label }}</title>
        </circle>
      </g>
    </svg>
    <div class="center" aria-hidden="true">
      <span class="big num" :class="center.tone">{{ center.big }}</span>
      <span class="small">{{ center.small }}</span>
    </div>
  </div>
</template>

<style scoped>
.ring { position: relative; width: 112px; height: 112px; margin: 0 auto; }
svg { display: block; width: 100%; height: 100%; }
.track { stroke: var(--nodata-soft); stroke-width: 4.6; }
.seg { stroke-width: 4.6; }
/* Seuls la panne et la lenteur émettent de la lumière. */
.seg.down { filter: drop-shadow(0 0 1.2px rgb(255 93 93 / 0.8)); }
.seg.degraded { filter: drop-shadow(0 0 1.2px rgb(242 179 61 / 0.7)); }
.center { position: absolute; inset: 0; display: grid; place-content: center; text-align: center; gap: 1px; }
.big { font-size: var(--step-2); line-height: 1; color: var(--ink-2); }
.big.down { color: var(--down); }
.big.degraded { color: var(--degraded); }
.big.up { color: var(--up); }
.big.maint { color: var(--maint); }
.small { font-size: 0.6875rem; color: var(--ink-3); }
</style>
