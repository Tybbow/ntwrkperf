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
const MIN_W = 40 // en dessous, l'écran est trop étroit : la ruche est montrée en entier, plus petite, avec « Agrandir »
const ZOOM_W = 48 // ruche agrandie : alvéoles assez grandes pour le doigt, avec la disponibilité
const MARGIN = 4 // de chaque côté, pour le trait du contour et la lueur des alvéoles du bord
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

// Taille : tout est proportionnel à la largeur W d'une alvéole. L'hexagone de la ruche a (2,16·R + 1,8)·W de large environ.
const span = computed(() => 2.16 * rings.value + 1.8)
// Trop étroit pour des alvéoles lisibles : la ruche tient quand même en entier, sans défilement, et se laisse agrandir.
const compact = computed(() => width.value > 0 && width.value < span.value * MIN_W)
const zoomed = ref(false)
watch(compact, (on) => { if (!on) { zoomed.value = false; picked.value = null } })
const W = computed(() => {
  if (!width.value) return MIN_W // avant la mesure : la hauteur est réservée, la page ne saute pas
  if (zoomed.value) return ZOOM_W
  if (compact.value) return Math.floor((width.value - 2 * MARGIN) / span.value * 10) / 10
  return Math.min(MAX_W, Math.floor(width.value / span.value))
})
// Largeur dessinée : celle de l'écran, ou plus quand la ruche est agrandie.
const inner = computed(() => Math.max(width.value, Math.ceil(span.value * W.value + (zoomed.value ? 2 * MARGIN : 0))))
const H = computed(() => (W.value * 2) / SQ3)
// Disponibilité sur la période choisie, sous les lettres : lisible à partir de 48 px de large (en dessous, elle reste dans l'infobulle).
const showPct = computed(() => W.value >= 48)
const showAbbr = computed(() => W.value >= 32) // plus petites, les initiales ne se lisent plus : la couleur dit l'état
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

// ---- au doigt, quand la ruche ne tient pas à sa taille normale ----
// Un premier appui choisit l'alvéole (son nom, son état et sa disponibilité s'affichent sous la ruche, avec le lien vers sa
// fiche) ; sur une ruche entière aux alvéoles trop petites pour viser, il agrandit d'abord. La souris et le clavier ouvrent la
// fiche directement, comme toujours.
const picked = ref<string | null>(null)
const chosen = computed(() => sorted.value.find(d => d.id === picked.value) ?? null)
let pointer = 'mouse'
async function zoom(on: boolean, at?: string) {
  zoomed.value = on
  if (!on) return
  await nextTick()
  // Sur l'alvéole touchée, dans le cadre et dans la page. Sans alvéole (bouton « Agrandir ») : au milieu de la ruche.
  const cell = at ? box.value?.querySelector(`[data-id="${at}"]`) : null
  if (cell) cell.scrollIntoView({ block: 'center', inline: 'center' })
  else if (box.value) box.value.scrollLeft = (inner.value - width.value) / 2
}
function tap(e: MouseEvent, id: string) {
  if (pointer !== 'touch' || !compact.value) return
  e.preventDefault()
  e.stopPropagation()
  picked.value = id
  if (!zoomed.value) zoom(true, id)
}
const press = (e: PointerEvent) => { pointer = e.pointerType }

// Infobulle : une seule, placée au-dessus de l'alvéole (en dessous si elle sortirait en haut de la ruche).
const active = ref<(typeof cells.value)[number] | null>(null)
const hover = (c: (typeof cells.value)[number] | null) => { if (pointer !== 'touch') active.value = c }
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

    <div v-if="compact" class="zoom-bar">
      <button type="button" :aria-pressed="zoomed" @click="zoom(!zoomed, picked ?? undefined)">{{ t(zoomed ? 'hive.fit' : 'hive.zoom') }}</button>
    </div>
    <div ref="box" class="scroll" :class="{ pan: zoomed }" @pointerdown="press" @keydown="pointer = 'key'">
    <div class="hive" :class="{ tiny: W < 32 }" :style="{ width: width ? `${inner}px` : undefined, height: `${height}px`, '--w': `${W}px` }">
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
          class="cell" :data-id="c.d.id" :class="[`st-${c.d.status}`, fillClass(c.d), { picked: picked === c.d.id }]"
          :style="{ left: `${c.x - W / 2}px`, top: `${c.y - H / 2}px`, width: `${W}px`, height: `${H}px` }" :aria-label="label(c.d)"
          @click.capture="tap($event, c.d.id)" @mouseenter="hover(c)" @mouseleave="hover(null)" @focus="hover(c)" @blur="hover(null)"
        >
          <span class="ring"><span class="fill"><span v-if="showAbbr" class="abbr">{{ domainAbbr(c.d.name) }}</span><span v-if="showPct && uptime(c.d) !== null" class="pct">{{ pct(c.d) }}</span></span></span>
        </NuxtLink>

        <DomainTip v-if="tip && active" :d="active.d" :group="group" :rate="rates.get(active.d.id)" :series="series?.get(active.d.id)" :class="{ below: tip.below }" :style="{ left: `${tip.left}px`, top: `${tip.top}px` }" />
      </template>
    </div>
    </div>
    <!-- Au doigt : ce que le survol montre à la souris, et le lien vers la fiche. Collé en bas de l'écran tant qu'il le faut. -->
    <div v-if="compact && chosen" class="picked-card" aria-live="polite">
      <div class="who">
        <strong>{{ chosen.name }}</strong>
        <StatusDot :status="chosen.status" label />
        <span class="muted">{{ t(group ? 'dom.colSuccessRange' : 'tip.uptime', { range: rangeLabel }) }} : <span class="num">{{ orWait(uptime(chosen), fmtPct) }}</span></span>
      </div>
      <NuxtLink :to="localePath(linkOf(chosen))" class="btn primary">{{ t('hive.open') }}</NuxtLink>
      <button type="button" class="x" :aria-label="t('help.close')" @click="picked = null">×</button>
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

/* Entière, la ruche ne défile pas (la lueur des alvéoles du bord reste visible) ; agrandie, elle se déplace dans son cadre. */
.scroll { margin: 0 0 24px; }
.scroll.pan { overflow-x: auto; overscroll-behavior-x: contain; }
.zoom-bar { display: flex; justify-content: flex-end; margin-bottom: 8px; }
.zoom-bar button { min-height: 44px; padding: 0 16px; cursor: pointer; font: inherit; font-size: var(--step--1); color: var(--ink); background: var(--surface); border: 1px solid var(--line-strong); border-radius: var(--radius); }
.picked-card {
  position: sticky; bottom: 8px; z-index: 6; display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 10px 8px; align-items: start;
  margin: -12px 0 24px; padding: 12px; background: var(--surface-2); border: 1px solid var(--line-strong); border-radius: var(--radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.6);
}
.picked-card .who { grid-column: 1; grid-row: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 4px 12px; font-size: var(--step--1); overflow-wrap: anywhere; }
.picked-card strong { flex-basis: 100%; font-size: var(--step-0); }
.picked-card .btn { grid-column: 1 / -1; display: grid; place-items: center; min-height: 44px; }
.picked-card .x { grid-column: 2; grid-row: 1; width: 44px; height: 44px; margin: -8px -8px 0 0; font-size: 1.4rem; color: var(--ink-2); background: none; border: 0; cursor: pointer; }
/* Alvéoles très petites : contour plus fin, lueur réduite. */
.tiny .cell { --r: 2px; }
.tiny a.cell.st-down { filter: drop-shadow(0 0 3px rgb(255 93 93 / 0.8)); }
.tiny a.cell.st-degraded { filter: drop-shadow(0 0 3px rgb(242 179 61 / 0.7)); }
.cell.picked .ring { background: var(--focus); }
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
