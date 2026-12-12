<script setup lang="ts">
// Mini-courbe SVG ; les valeurs nulles créent une coupure dans le tracé.
const props = withDefaults(defineProps<{ values: Array<number | null>; width?: number; height?: number; label?: string }>(), {
  width: 120, height: 28, label: undefined,
})
const { t } = useI18n()
const ariaLabel = computed(() => props.label ?? t('spark.label'))
const path = computed(() => {
  const vals = props.values
  const nums = vals.filter((v): v is number => v != null)
  if (nums.length < 4) return ''
  // Axe ancré à 0 : sinon quelques ms d'écart ressemblent à un pic.
  const max = Math.max(...nums), min = 0
  const span = max - min || 1
  const stepX = props.width / Math.max(1, vals.length - 1)
  let d = '', pen = false
  vals.forEach((v, i) => {
    if (v == null) { pen = false; return }
    const x = (i * stepX).toFixed(1)
    const y = (props.height - 2 - ((v - min) / span) * (props.height - 4)).toFixed(1)
    d += `${pen ? 'L' : 'M'}${x},${y}`
    pen = true
  })
  return d
})
</script>

<template>
  <svg v-if="path" class="spark" :viewBox="`0 0 ${width} ${height}`" :width="width" :height="height" role="img" :aria-label="ariaLabel" preserveAspectRatio="none">
    <path :d="path" fill="none" stroke="var(--phase-ttfb)" stroke-width="1.5" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
  </svg>
  <span v-else class="faint none">{{ t('spark.none') }}</span>
</template>

<style scoped>
.spark { display: block; overflow: visible; }
.none { font-size: var(--step--1); }
</style>
