<script setup lang="ts">
// La carte en texte : la même arborescence que le dessin (mêmes branches développées, même filtre, même recherche), en
// listes imbriquées. C'est l'équivalent textuel de la carte pour le clavier et les lecteurs d'écran.
import type { RouteLocationRaw } from 'vue-router'
import type { MapNode, Shown } from '~/utils/mapTree'

defineProps<{
  items: Shown[]
  summaryOf: (n: MapNode) => string
  linkOf: (n: MapNode) => RouteLocationRaw | undefined
  lockOf: (n: MapNode) => TlsTone | null
  fresh: ReadonlySet<string>
  explainable: (n: MapNode) => boolean
  selected: string | null
  depOf?: (n: MapNode) => string // impact potentiel signalé par une dépendance (couche affichée)
}>()
const emit = defineEmits<{ toggle: [key: string]; explain: [key: string, el: HTMLElement]; tls: [n: MapNode] }>()
const { t } = useI18n()
</script>

<template>
  <ul class="tt">
    <li v-for="s in items" :key="s.node.key">
      <span class="row">
        <button
          v-if="s.node.children.length && s.node.kind !== 'root'" type="button" class="tog" :aria-expanded="s.open"
          :aria-label="t(s.open ? 'map.close' : 'map.open', { name: s.node.label })" @click="emit('toggle', s.node.key)"
        >{{ s.open ? '▾' : '▸' }}</button>
        <span v-else class="tog-pad" aria-hidden="true" />
        <svg width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true"><MapGlyph :status="s.node.tone" :maint="s.node.maint" :r="6" /></svg>
        <NuxtLink v-if="linkOf(s.node)" :to="linkOf(s.node)!" class="name">{{ s.node.label }}</NuxtLink>
        <span v-else class="name">{{ s.node.label }}</span>
        <span class="state">{{ statusLabel[s.node.tone] }}<template v-if="s.node.maint">, {{ t('map.legend.maint') }}</template></span>
        <span v-if="!s.open && s.node.children.length" class="sum">{{ summaryOf(s.node) }}</span>
        <span v-if="fresh.has(s.node.key)" class="fresh">{{ t('map.fresh') }}</span>
        <span v-if="depOf?.(s.node)" class="dep">◆ {{ depOf(s.node) }}</span>
        <button v-if="lockOf(s.node)" type="button" class="mini" @click="emit('tls', s.node)">
          {{ t('tls.lockLabel', { name: s.node.label, state: t(`tls.lock.${lockOf(s.node)}`) }) }}
        </button>
        <button
          v-if="explainable(s.node)" type="button" class="mini" :aria-expanded="selected === s.node.key"
          @click="emit('explain', s.node.key, $event.currentTarget as HTMLElement)"
        >{{ t('map.why.button') }}</button>
      </span>
      <MapTextTree
        v-if="s.children.length" :items="s.children" :summary-of="summaryOf" :link-of="linkOf" :lock-of="lockOf" :fresh="fresh"
        :explainable="explainable" :selected="selected" :dep-of="depOf" @toggle="k => emit('toggle', k)" @explain="(k, el) => emit('explain', k, el)" @tls="n => emit('tls', n)"
      />
    </li>
  </ul>
</template>

<style scoped>
.tt { margin: 0; padding: 0 0 0 18px; list-style: none; }
.tt .tt { border-left: 1px solid var(--line); margin-left: 9px; }
li { margin: 4px 0; }
.row { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
.tog, .tog-pad { width: 22px; height: 22px; flex: none; }
.tog { padding: 0; border: 1px solid var(--line); border-radius: 4px; background: var(--surface); color: var(--ink); cursor: pointer; line-height: 1; }
.tog:focus-visible, .mini:focus-visible, .name:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.name { color: var(--ink); }
.state { color: var(--ink-2); font-size: var(--step--1); }
.sum { color: var(--ink-3); font-size: var(--step--1); }
.dep { color: var(--impact); font-size: var(--step--1); }
.fresh { color: var(--down); font-size: var(--step--1); font-weight: 600; }
.mini { padding: 1px 8px; border: 1px solid var(--line); border-radius: 4px; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); cursor: pointer; }
.mini:hover { color: var(--ink); }
</style>
