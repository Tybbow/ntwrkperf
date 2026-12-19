<script setup lang="ts">
// Le point d'un nœud de la carte, avec son symbole : la couleur n'est jamais seule à dire l'état. En ligne : une coche ;
// lent : un point d'exclamation ; en échec : une croix ; en pause : deux barres ; sans données : un point d'interrogation, ou
// une horloge quand des mesures existent mais sont trop anciennes (stale) ; maintenance : une clé, en bleu. À placer dans
// un <svg>, centré sur (0, 0).
import type { Status } from '~/utils/types'

const props = withDefaults(defineProps<{ status: Status; r?: number; maint?: boolean; stale?: boolean }>(), { r: 7 })
const kind = computed(() => (props.maint && props.status === 'up' ? 'maint' : props.status === 'nodata' && props.stale ? 'stale' : props.status))
const FILL: Record<string, string> = {
  up: 'var(--up)', degraded: 'var(--degraded)', down: 'var(--down)', nodata: 'var(--ink-3)', stale: 'var(--ink-3)', paused: 'var(--ink-3)', maint: 'var(--maint)',
}
// Les symboles sont dessinés pour un rayon de 7 et mis à l'échelle.
const PATH: Record<string, string> = {
  up: 'M-3.2,0.2 L-1,2.4 L3.2,-2.2',
  degraded: 'M0,-3.6 L0,0.9 M0,3.1 L0,3.2',
  down: 'M-2.6,-2.6 L2.6,2.6 M2.6,-2.6 L-2.6,2.6',
  paused: 'M-1.6,-3 L-1.6,3 M1.6,-3 L1.6,3',
  nodata: 'M-2.1,-1.4 A2.2,2.2 0 1 1 0.9,0.6 C0.2,1 0,1.3 0,1.9 M0,3.6 L0,3.7',
  stale: 'M0,-3.4 A3.4,3.4 0 1 1 -0.01,-3.4 M0,-1.8 L0,0.2 L1.7,1.2',
  maint: 'M-2.8,2.8 L0.4,-0.4 M0.9,-3.4 A2,2 0 1 0 3.4,-0.9 L2.2,-0.6 L0.6,-2.2 Z',
}
</script>

<template>
  <g class="glyph" :class="`g-${kind}`">
    <circle :r="r" :fill="FILL[kind]" class="disc" />
    <path :d="PATH[kind]" :transform="`scale(${r / 7})`" class="mark" />
  </g>
</template>

<style scoped>
.disc { stroke: var(--paper); stroke-width: 2; }
.mark { fill: none; stroke: var(--paper); stroke-width: 1.7; stroke-linecap: round; stroke-linejoin: round; }
.g-maint .mark { stroke-width: 1.5; }
.g-down .mark, .g-degraded .mark { stroke-width: 1.9; }
</style>
