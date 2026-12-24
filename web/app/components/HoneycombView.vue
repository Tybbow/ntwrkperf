<script setup lang="ts">
// Vue « Ruche » : un grand hexagone rempli d'alvéoles, une par domaine. Il grandit avec le nombre de domaines.
// Elle se remplit ligne par ligne, de haut en bas et de gauche à droite : les domaines en difficulté en haut à gauche,
// là où commence la lecture ; les places libres restent en bas.
// Intérieur vert = le site répond ; contour rouge = au moins une URL en panne ; contour jaune = au moins une URL lente.
// Une panne l'emporte sur une lenteur (l'état du domaine est le pire de ses URL). Aucun historique : l'état de l'instant.
import type { LocationQueryRaw, RouteLocationRaw } from 'vue-router'
import type { CountSeries, DomainSummary } from '~/utils/types'
import type { Rate } from '~/utils/periodRates'

// group : l'affichage par groupe. Chaque entrée est alors un groupe (rangé dans un DomainSummary) et `to` donne son lien.
const props = defineProps<{ domains: DomainSummary[]; query: LocationQueryRaw; rates: Map<string, Rate>; series?: Map<string, CountSeries>; group?: boolean; to?: (d: DomainSummary) => RouteLocationRaw }>()
const { t } = useI18n()
const { label: rangeLabel } = useRange()
const localePath = useLocalePath()
const linkOf = (d: DomainSummary): RouteLocationRaw => props.to?.(d) ?? { path: `/domains/${d.id}`, query: props.query }

const MAX_W = 76 // largeur maximale d'une alvéole (pointe en haut) ; elle rétrécit pour que la ruche tienne à l'écran
const MIN_W = 40 // en dessous, les initiales deviennent illisibles : la ruche défile alors de côté
const SQ3 = Math.sqrt(3)

const box = ref<HTMLElement>()
const width = ref(0)
let observer: ResizeObserver | undefined
onMounted(() => {
  if (!box.value) return
  width.value = Math.floor(box.value.clientWidth)
  observer = new ResizeObserver(([e]) => { width.value = Math.floor(e!.contentRect.width) })
  observer.observe(box.value)
})
onBeforeUnmount(() => observer?.disconnect())

// Les domaines en difficulté d'abord : en haut de la ruche.
const sorted = computed(() => [...props.domains].sort((a, b) => statusRank[a.status] - statusRank[b.status] || a.name.localeCompare(b.name, langTag())))

// Nombre d'anneaux autour de l'alvéole centrale : 0 → 1 alvéole, 1 → 7, 2 → 19, 3 → 37…
const rings = computed(() => {
  let r = 0
  while (3 * r * (r + 1) + 1 < sorted.value.length) r++
  return r
})

// Positions des alvéoles (coordonnées axiales q, r) dans l'ordre de lecture : ligne r du haut vers le bas,
// puis de gauche à droite. Les lignes s'allongent jusqu'au milieu (2R + 1 alvéoles) puis raccourcissent.
function rows(R: number) {
  const out: Array<[number, number]> = []
  for (let r = -R; r <= R; r++) {
    for (let q = Math.max(-R, -r - R); q <= Math.min(R, -r + R); q++) out.push([q, r])
  }
  return out
}

// Taille : tout est proportionnel à la largeur W d'une alvéole. L'hexagone de la ruche a 2·(2,16·R + 1,8)·W de large environ.
const W = computed(() => Math.max(MIN_W, Math.min(MAX_W, Math.floor(width.value / (2.16 * rings.value + 1.8)))))
// Largeur dessinée : celle de l'écran, ou plus quand les alvéoles ont atteint leur taille minimale.
const inner = computed(() => Math.max(width.value, Math.ceil((2.16 * rings.value + 1.8) * W.value)))
const H = computed(() => (W.value * 2) / SQ3)
// Disponibilité sur la période choisie, sous les lettres : lisible à partir de 48 px de large (en dessous, elle reste dans l'infobulle).
const showPct = computed(() => W.value >= 48)
const uptime = (d: DomainSummary) => props.rates.get(d.id)?.uptime // absente : pas encore lue
const pct = (d: DomainSummary) => orWait(uptime(d), fmtPct).replace(/\s/g, '')
const GAP = computed(() => W.value * 0.08)
const sx = computed(() => W.value + GAP.value)
const sy = computed(() => H.value * 0.75 + GAP.value * (SQ3 / 2))
const apothem = computed(() => rings.value * sy.value + H.value / 2 + W.value * 0.2) // distance du centre aux côtés plats
const radius = computed(() => apothem.value / (SQ3 / 2)) // distance du centre aux pointes gauche et droite
const height = computed(() => Math.ceil(apothem.value * 2))

const slots = computed(() => {
  const cx = inner.value / 2, cy = apothem.value
  return rows(rings.value).map(([q, r], i) => ({ x: cx + sx.value * (q + r / 2), y: cy + sy.value * r, d: sorted.value[i] }))
})
const cells = computed(() => slots.value.filter((s): s is typeof s & { d: DomainSummary } => !!s.d))
const empty = computed(() => slots.value.filter(s => !s.d))

// Grand hexagone (côtés plats en haut et en bas), centré.
const outline = computed(() => {
  const cx = inner.value / 2, cy = apothem.value, a = radius.value, h = apothem.value
  return [[cx - a, cy], [cx - a / 2, cy - h], [cx + a / 2, cy - h], [cx + a, cy], [cx + a / 2, cy + h], [cx - a / 2, cy + h]]
    .map(p => p.map(v => v.toFixed(1)).join(',')).join(' ')
})

function fillClass(d: DomainSummary) {
  if (d.status === 'paused') return 'f-paused'
  if (d.status === 'nodata') return 'f-none'
  if (d.status === 'maintenance') return 'f-maint'
  return 'f-good' // l'intérieur dit l'état actuel, pas la période : une période sans mesure ne grise pas un site qui répond
}
const label = (d: DomainSummary) =>
  t(props.group ? 'tile.labelGroup' : 'tile.label', { name: d.name, status: statusLabel[d.status], range: rangeLabel.value, uptime: orWait(uptime(d), fmtPct), down: d.counts.down, slow: d.counts.degraded })

// Infobulle : une seule, placée au-dessus de l'alvéole (en dessous si elle sortirait en haut de la ruche).
const active = ref<(typeof cells.value)[number] | null>(null)
const tip = computed(() => {
  const a = active.value
  if (!a) return null
  const left = Math.min(Math.max(a.x, TIP_WIDTH / 2), Math.max(inner.value - TIP_WIDTH / 2, TIP_WIDTH / 2))
  const below = a.y - H.value / 2 < 250
  return { left, top: below ? a.y + H.value / 2 + 8 : a.y - H.value / 2 - 8, below }
})
</script>

<template>
  <div>
    <ul class="legend muted" :aria-label="t('legend.label')">
      <li><span class="sw good" aria-hidden="true" />{{ t('legend.available') }}</li>
      <li><span class="sw ring-down" aria-hidden="true" />{{ t(group ? 'legend.redGroup' : 'legend.redUrl') }}</li>
      <li><span class="sw ring-deg" aria-hidden="true" />{{ t(group ? 'legend.yellowGroup' : 'legend.yellowUrl') }}</li>
      <li><span class="sw maint" aria-hidden="true" />{{ t('legend.maint') }}</li>
      <li><span class="sw none" aria-hidden="true" />{{ t('legend.grey') }}</li>
    </ul>

    <div ref="box" class="scroll">
    <div class="hive" :style="{ width: width ? `${inner}px` : undefined, height: `${height}px`, '--w': `${W}px` }">
      <template v-if="width">
        <svg class="shape" :width="inner" :height="height" aria-hidden="true">
          <polygon :points="outline" />
        </svg>
        <span
          v-for="(e, i) in empty" :key="`e${i}`" class="cell hole" aria-hidden="true"
          :style="{ left: `${e.x - W / 2}px`, top: `${e.y - H / 2}px`, width: `${W}px`, height: `${H}px` }"
        />
        <NuxtLink
          v-for="c in cells" :key="c.d.id" :to="localePath(linkOf(c.d))"
          class="cell" :class="[`st-${c.d.status}`, fillClass(c.d)]"
          :style="{ left: `${c.x - W / 2}px`, top: `${c.y - H / 2}px`, width: `${W}px`, height: `${H}px` }" :aria-label="label(c.d)"
          @mouseenter="active = c" @mouseleave="active = null" @focus="active = c" @blur="active = null"
        >
          <span class="ring"><span class="fill"><span class="abbr">{{ domainAbbr(c.d.name) }}</span><span v-if="showPct && uptime(c.d) !== null" class="pct">{{ pct(c.d) }}</span></span></span>
        </NuxtLink>

        <DomainTip v-if="tip && active" :d="active.d" :group="group" :rate="rates.get(active.d.id)" :series="series?.get(active.d.id)" :class="{ below: tip.below }" :style="{ left: `${tip.left}px`, top: `${tip.top}px` }" />
      </template>
    </div>
    </div>
  </div>
</template>

<style scoped>
.legend { display: flex; flex-wrap: wrap; gap: 8px 24px; list-style: none; margin: 0 0 16px; padding: 0; font-size: var(--step--1); }
.legend li { display: flex; align-items: center; gap: 8px; }
.sw { width: 14px; height: 16px; clip-path: polygon(50% 0, 100% 25%, 100% 75%, 50% 100%, 0 75%, 0 25%); background: var(--c); }
.sw.good { --c: var(--up-cell); }
.sw.ring-down { --c: var(--down); }
.sw.ring-deg { --c: var(--degraded); }
.sw.none { --c: var(--nodata); }
.sw.maint { --c: var(--maint); }

.scroll { overflow-x: auto; margin: 0 0 24px; }
.hive { position: relative; }
.shape { position: absolute; inset: 0; }
.shape polygon { fill: #0b0b0b; stroke: var(--line); stroke-width: 2; stroke-linejoin: round; }
.cell {
  --r: 4px; /* épaisseur du contour */
  position: absolute; display: block; text-decoration: none;
  --hex: polygon(50% 0, 100% 25%, 100% 75%, 50% 100%, 0 75%, 0 25%);
  transition: transform 120ms;
}
/* Place libre dans la ruche : alvéole vide très discrète, pour garder la forme en nid d'abeille. */
.hole { background: var(--surface); clip-path: var(--hex); opacity: 0.55; }
a.cell:hover, a.cell:focus-visible { transform: scale(1.08); z-index: 2; outline: none; }
a.cell:focus-visible .ring { background: var(--focus); }
.ring, .fill { position: absolute; display: grid; place-items: center; align-content: center; clip-path: var(--hex); }
.ring { inset: 0; background: var(--ring); }
.fill { inset: calc(var(--r) * 1.1547) var(--r); background: var(--fill); }
.pct { font-family: var(--font-mono); font-weight: 500; font-size: calc(var(--w) * 0.17); letter-spacing: -0.04em; line-height: 1; color: var(--on-fill); opacity: 0.85; margin-top: calc(var(--w) * 0.05); }
.abbr { line-height: 1.1; font-family: var(--font-mono); font-weight: 600; font-size: calc(var(--w) * 0.28); letter-spacing: -0.02em; color: var(--on-fill); }

/* Intérieur : la disponibilité du site. */
.f-good { --fill: var(--up-cell); --on-fill: #04210f; }
.f-none { --fill: var(--nodata-soft); --on-fill: var(--ink-2); }
.f-paused { --fill: var(--surface); --on-fill: var(--ink-3); }
.f-maint { --fill: var(--maint); --on-fill: #1c0f3d; }
/* Contour : l'état du domaine. La panne l'emporte sur la lenteur ; sans problème il reste discret.
   L'ombre est portée par l'élément lui-même, hors de la forme : le clip-path ne la coupe pas. */
a.cell { --ring: color-mix(in srgb, var(--fill) 55%, #000); }
a.cell.st-down { --ring: var(--down); filter: drop-shadow(0 0 7px rgb(255 93 93 / 0.7)); }
a.cell.st-degraded { --ring: var(--degraded); filter: drop-shadow(0 0 7px rgb(242 179 61 / 0.6)); }
a.cell.st-nodata { --ring: var(--nodata); }
a.cell.st-paused { --ring: var(--paused); }
a.cell.st-maintenance { --ring: var(--maint); }

@media (prefers-reduced-motion: reduce) { .cell { transition: none; } }
</style>
