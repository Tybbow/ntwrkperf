<script setup lang="ts">
// Vue « Favicons » : un grand rectangle où chaque domaine est représenté par l'icône de son site.
// Les domaines en difficulté d'abord, en haut à gauche. La tuile est claire et estompée, avec un contour vert quand tout va bien ; un
// contour rouge (panne) ou jaune (lenteur), avec une lueur, signale un problème ; un domaine en pause est grisé.
// Le nom et les chiffres du domaine n'apparaissent qu'au survol (infobulle de la ruche). Sans icône (rien trouvé sur le site), la tuile affiche les deux premières lettres.
import type { LocationQueryRaw, RouteLocationRaw } from 'vue-router'
import type { CountSeries, DomainSummary } from '~/utils/types'
import type { Rate } from '~/utils/periodRates'

// group : l'affichage par groupe. Chaque tuile est alors un groupe, avec les icônes de ses premiers domaines ; `to` donne son lien
// et `icons` les identifiants des domaines dont on montre l'icône (quatre au plus).
const props = defineProps<{ domains: DomainSummary[]; query: LocationQueryRaw; rates: Map<string, Rate>; series?: Map<string, CountSeries>; group?: boolean; to?: (d: DomainSummary) => RouteLocationRaw; icons?: Map<string, { id: string; v: number }[]> }>()
const { t } = useI18n()
const { label: rangeLabel } = useRange()
const localePath = useLocalePath()
const linkOf = (d: DomainSummary): RouteLocationRaw => props.to?.(d) ?? { path: `/domains/${d.id}`, query: props.query }
const mosaic = (d: DomainSummary) => (props.group ? (props.icons?.get(d.id) ?? []) : [])

const sorted = computed(() => [...props.domains].sort((a, b) => statusRank[a.status] - statusRank[b.status] || a.name.localeCompare(b.name, langTag())))

// Une icône qui ne se charge pas (fichier abîmé) laisse la place aux lettres.
const broken = reactive(new Set<string>())
const hasIcon = (d: DomainSummary) => d.icon_v > 0 && !broken.has(d.id)
const iconSrc = (d: DomainSummary) => `/api/domains/${d.id}/icon?v=${d.icon_v}` // la version renouvelle le cache du navigateur
const label = (d: DomainSummary) =>
  t(props.group ? 'tile.labelGroup' : 'tile.label', { name: d.name, status: statusLabel[d.status], range: rangeLabel.value, uptime: orWait(props.rates.get(d.id)?.uptime, fmtPct), down: d.counts.down, slow: d.counts.degraded })

// Infobulle : la même que dans la ruche, une seule, au-dessus de la tuile (en dessous près du haut du rectangle),
// décalée si elle sortait sur un côté.
const wall = ref<HTMLElement>()
const active = ref<{ d: DomainSummary; x: number; y: number; below: boolean } | null>(null)
function show(d: DomainSummary, e: Event) {
  const t = e.currentTarget as HTMLElement
  const below = t.offsetTop < 250 // place pour l'infobulle (environ 240 px) au-dessus de la tuile
  const half = TIP_WIDTH / 2
  const x = Math.min(Math.max(t.offsetLeft + t.offsetWidth / 2, half), Math.max((wall.value?.clientWidth ?? 0) - half, half))
  active.value = { d, x, y: below ? t.offsetTop + t.offsetHeight + 8 : t.offsetTop - 8, below }
}
</script>

<template>
  <div>
    <ul class="legend muted" :aria-label="t('legend.label')">
      <li><span class="sw ring-up" aria-hidden="true" />{{ t(group ? 'legend.greenGroup' : 'legend.greenUrl') }}</li>
      <li><span class="sw ring-down" aria-hidden="true" />{{ t(group ? 'legend.redGroup' : 'legend.redUrl') }}</li>
      <li><span class="sw ring-deg" aria-hidden="true" />{{ t(group ? 'legend.yellowGroup' : 'legend.yellowUrl') }}</li>
      <li><span class="sw ring-maint" aria-hidden="true" />{{ t('legend.maintRing') }}</li>
      <li><span class="sw dim" aria-hidden="true" />{{ t('legend.dim') }}</li>
    </ul>

    <div ref="wall" class="wall">
      <NuxtLink
        v-for="d in sorted" :key="d.id" :to="localePath(linkOf(d))"
        class="tile" :class="`st-${d.status}`" :aria-label="label(d)"
        @mouseenter="show(d, $event)" @mouseleave="active = null" @focus="show(d, $event)" @blur="active = null"
      >
        <span v-if="mosaic(d).length" class="mosaic" :class="`n${mosaic(d).length}`" aria-hidden="true">
          <img v-for="m in mosaic(d)" :key="m.id" :src="`/api/domains/${m.id}/icon?v=${m.v}`" alt="" loading="lazy" decoding="async">
        </span>
        <img v-else-if="hasIcon(d)" :src="iconSrc(d)" alt="" width="36" height="36" loading="lazy" decoding="async" @error="broken.add(d.id)">
        <span v-else class="abbr">{{ domainAbbr(d.name) }}</span>
      </NuxtLink>

      <DomainTip v-if="active" :d="active.d" :group="group" :rate="rates.get(active.d.id)" :series="series?.get(active.d.id)" :class="{ below: active.below }" :style="{ left: `${active.x}px`, top: `${active.y}px` }" />
    </div>
  </div>
</template>

<style scoped>
.legend { display: flex; flex-wrap: wrap; gap: 8px 24px; list-style: none; margin: 0 0 16px; padding: 0; font-size: var(--step--1); }
.legend li { display: flex; align-items: center; gap: 8px; }
.sw { width: 14px; height: 14px; border-radius: 4px; background: #a9a7a4; }
.sw.ring-up { box-shadow: 0 0 0 2px var(--up); }
.sw.ring-down { box-shadow: 0 0 0 2px var(--down); }
.sw.ring-deg { box-shadow: 0 0 0 2px var(--degraded); }
.sw.ring-maint { box-shadow: 0 0 0 2px var(--maint); }
.sw.dim { opacity: 0.35; }

.wall {
  position: relative; display: grid; grid-template-columns: repeat(auto-fill, 56px); justify-content: start; gap: 14px;
  margin: 0 0 24px; padding: 20px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
}
/* Tuile claire : les favicons sont dessinés pour un onglet clair, plusieurs (GitHub, ChatGPT) disparaîtraient sur du noir.
   Sa luminosité est baissée tant que tout va bien : la lumière signale le problème, pas le calme. */
.tile {
  display: grid; place-items: center; width: 56px; height: 56px; border-radius: 12px; background: #d9d7d3; text-decoration: none;
  filter: brightness(0.78); transition: transform 120ms, filter 120ms;
}
.tile img { width: 36px; height: 36px; object-fit: contain; }
.abbr { font-family: var(--font-mono); font-weight: 600; font-size: 18px; color: #3a3a3a; }
/* Groupe : jusqu'à quatre icônes de ses domaines, serrées dans la tuile. */
.mosaic { display: grid; grid-template-columns: repeat(2, 20px); grid-auto-rows: 20px; gap: 2px; place-content: center; }
.mosaic.n1 { grid-template-columns: 36px; grid-auto-rows: 36px; }
.mosaic img { width: 100%; height: 100%; object-fit: contain; }
.tile:hover, .tile:focus-visible { transform: scale(1.08); filter: none; z-index: 2; }
.tile:focus-visible { outline: 2px solid var(--focus); outline-offset: 4px; }
/* Le contour et sa lueur marquent le problème ; la panne l'emporte sur la lenteur (l'état du domaine est le pire de ses URL). */
.tile.st-down { filter: none; box-shadow: 0 0 0 2px var(--paper), 0 0 0 4px var(--down), 0 0 14px 4px rgb(255 93 93 / 0.55); }
.tile.st-degraded { filter: none; box-shadow: 0 0 0 2px var(--paper), 0 0 0 4px var(--degraded), 0 0 12px 2px rgb(242 179 61 / 0.45); }
/* Domaine en ligne : contour vert, sans lueur (la lueur est réservée aux problèmes). */
.tile.st-maintenance { box-shadow: 0 0 0 2px var(--paper), 0 0 0 4px var(--maint); }
.tile.st-up { box-shadow: 0 0 0 2px var(--paper), 0 0 0 4px var(--up); }
.tile.st-nodata { filter: grayscale(0.6) brightness(0.6); }
.tile.st-paused { opacity: 0.35; filter: grayscale(1); }

/* Téléphone et tablette : autant de colonnes que la largeur en contient, la place qui reste répartie des deux côtés. Les lignes
   restent alignées sur les mêmes colonnes. « auto-fit » : quelques tuiles seulement sont centrées, sans s'étirer. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .wall { grid-template-columns: repeat(auto-fit, 56px); justify-content: center; }
}
@media (max-width: 640px) {
  .wall { grid-template-columns: repeat(auto-fit, 52px); gap: 12px; padding: 14px 8px; }
  .tile { width: 52px; height: 52px; }
}
@media (prefers-reduced-motion: reduce) { .tile { transition: none; } }
</style>
