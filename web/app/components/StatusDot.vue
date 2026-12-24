<script setup lang="ts">
import type { Status } from '~/utils/types'
const props = withDefaults(defineProps<{ status: Status; label?: boolean; size?: 'sm' | 'md' }>(), { label: false, size: 'sm' })
const text = computed(() => statusLabel[props.status])
</script>

<template>
  <span class="status" :class="[status, size]">
    <span class="dot" aria-hidden="true" />
    <span :class="label ? 'text' : 'visually-hidden'">{{ text }}</span>
  </span>
</template>

<style scoped>
.status { display: inline-flex; align-items: center; gap: 8px; white-space: nowrap; }
.dot { width: 10px; height: 10px; border-radius: 50%; flex: none; background: var(--c); }
.md .dot { width: 12px; height: 12px; }
.text { color: var(--c-text, var(--ink)); font-weight: 600; }
.up { --c: var(--up); }
.degraded { --c: var(--degraded); }
.down { --c: var(--down); }
.maintenance { --c: var(--maint); }
/* Variante « Veille » : seules les pannes et les lenteurs émettent de la lumière. */
.down .dot { box-shadow: var(--glow-down); }
.degraded .dot { box-shadow: var(--glow-degraded); }
/* La maintenance a sa forme : un carré, pour ne pas reposer sur la seule couleur. */
.maintenance .dot { border-radius: 2px; }
/* « sans données » et « en pause » : contour, pas de pastille pleine. */
.nodata .dot { background: none; border: 2px dashed var(--nodata); }
.paused .dot { background: none; border: 2px solid var(--paused); }
.nodata, .paused { --c-text: var(--ink-2); }
</style>
