<script setup lang="ts">
// « Statistiques de la sélection » : sous le graphique, tant qu'il est zoomé. Elles s'ajoutent à celles de la période sans les
// remplacer. En mode moyenné, seuls les comptes s'additionnent d'une tranche à l'autre : les durées demandent les données brutes.
//
// Le titre donne la durée sélectionnée, la ligne du bas les contrôles réellement exploités : les deux diffèrent, la sélection
// ne commence pas forcément sur un contrôle. Le reste (bornes exactes, comptes, règles de calcul) est derrière le « i ».
// Dessin du « i » : Info de Lucide (lucide.dev, licence ISC).
import type { SelectionStats } from '~/utils/selectionStats'
import type { Span } from '~/utils/zoom'

const props = defineProps<{
  view: Span | null // la plage sélectionnée
  step: number // durée d'une tranche (ms) en mode moyenné, 0 en données brutes
  stats: SelectionStats | null // données brutes
  counts: { checks: number; matching: number | null; failures: number | null } | null // mode moyenné, null tant que le filtre se lit
  filtered: boolean
  rawFrom: number | null // les mesures brutes ne commencent que là, après le début de la sélection
  pending: boolean // la plage est en train de bouger : la durée suit, les valeurs attendent
  partial: boolean // mode moyenné, la plage coupe des tranches : les nombres sont ceux des tranches touchées
}>()
const { t } = useI18n()
const n = (v: number | null | undefined) => (props.pending ? '—' : v == null ? '…' : `${props.partial ? '≈\u00a0' : ''}${fmtInt(v)}`)
const ms = (v: number | null | undefined) => (props.pending ? '—' : fmtMs(v))
const of = computed(() => props.stats ?? props.counts)
const span = computed(() => (props.view ? fmtSpan(props.view.end - props.view.start) : ''))

// Le premier et le dernier contrôle retenus : la date n'est répétée que si la journée change.
const used = computed(() => {
  const s = props.stats
  if (!s?.first || !s.last) return ''
  const a = Date.parse(s.first), b = Date.parse(s.last)
  const moved = new Date(a).getTimezoneOffset() !== new Date(b).getTimezoneOffset() // heure d'été : chaque heure dit son décalage
  const date = (v: number) => new Date(v).toLocaleDateString(langTag(), { dateStyle: 'short' })
  const time = (v: number) => `${new Date(v).toLocaleTimeString(langTag(), { timeStyle: 'medium' })}${moved ? fmtOffset(v) : ''}`
  const sameDay = new Date(a).toDateString() === new Date(b).toDateString()
  return t(sameDay ? 'sel.usedSameDay' : 'sel.usedDays', { date: date(a), from: time(a), date2: date(b), to: time(b) })
})

// Les lignes de l'infobulle.
const details = computed(() => {
  if (!props.view || !of.value) return []
  const [from, to] = fmtBounds(props.view.start, props.view.end)
  const s = props.stats
  const rows: [string, string][] = [['sel.start', from], ['sel.end', to], ['sel.duration', span.value]]
  if (s) rows.push(['sel.first', props.pending ? '—' : fmtDateTime(s.first)], ['sel.last', props.pending ? '—' : fmtDateTime(s.last)])
  rows.push(['sel.performed', n(of.value.checks)])
  if (props.filtered) rows.push(['sel.matching', n(of.value.matching)])
  if (s) rows.push(['sel.latencies', n(s.latencies)], ['sel.excluded', n(s.checks - s.latencies)])
  return rows
})
const rules = computed(() => [
  t('sel.bounds'), t('sel.population'),
  props.stats?.excluded && !props.pending ? t('scope.excluded', { n: fmtInt(props.stats.excluded) }, props.stats.excluded) : '', t('sel.failuresRule'),
  props.filtered ? t('sel.filterRule') : '',
  props.step ? t(props.partial ? 'sel.slicesPartial' : 'sel.slices', { step: fmtSpan(props.step) }) : '',
].filter(Boolean))

// L'infobulle est un « popover » du navigateur (Échap et clic à côté la referment) : il reste à la placer sous le bouton.
const info = ref<HTMLButtonElement>()
const open = ref(false)
function place(e: Event) {
  const tip = e.target as HTMLElement
  open.value = (e as ToggleEvent).newState === 'open'
  if (!open.value || !info.value) return
  const b = info.value.getBoundingClientRect(), edge = 8
  const left = Math.max(edge, Math.min(b.left - 16, document.documentElement.clientWidth - tip.offsetWidth - edge))
  const above = window.innerHeight - b.bottom < tip.offsetHeight + edge && b.top > tip.offsetHeight + edge
  tip.style.left = `${left + window.scrollX}px`
  tip.style.top = `${(above ? b.top - tip.offsetHeight - 6 : b.bottom + 6) + window.scrollY}px`
}
</script>

<template>
  <section v-if="of" class="sel" :class="{ pending }" aria-labelledby="sel-title" :aria-busy="pending">
    <div class="titleline">
      <h3 id="sel-title">{{ t('sel.title') }} <span class="span">· <span class="num">{{ span }}</span></span></h3>
      <button ref="info" type="button" class="info" popovertarget="sel-info" :aria-expanded="open" :aria-label="t('sel.info')" :title="t('sel.info')">
        <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="10" /><path d="M12 16v-4" /><path d="M12 8h.01" /></svg>
      </button>
      <div id="sel-info" popover class="tip" role="dialog" :aria-label="t('sel.info')" @toggle="place">
        <table>
          <tbody>
            <tr v-for="[key, value] in details" :key="key">
              <th scope="row">{{ t(key) }}</th>
              <td class="num">{{ value }}</td>
            </tr>
          </tbody>
        </table>
        <p v-for="r in rules" :key="r">{{ r }}</p>
      </div>
    </div>
    <dl>
      <Metric :label="t('sel.checks')" :value="n(of.checks)" />
      <Metric v-if="filtered" :label="t('sel.matching')" :value="n(of.matching)" />
      <Metric :label="t('mon.m.failures')" :value="n(of.failures)" :tone="of.failures && !pending ? 'down' : null" />
      <template v-if="stats">
        <Metric :label="t('sel.latencies')" :value="n(stats.latencies)" :hint="t('sel.population')" />
        <Metric :label="t('mon.min')" :value="ms(stats.min)" />
        <Metric :label="t('mon.avg')" :value="ms(stats.mean)" />
        <Metric :label="t('mon.max')" :value="ms(stats.max)" />
        <Metric :label="t('mon.m.median')" :value="ms(stats.median)" />
        <Metric label="p95" :value="ms(stats.p95)" />
      </template>
      <div v-else class="wait">
        <dt>{{ t('sel.durations') }}</dt>
        <dd>{{ t('sel.rawOnly') }}</dd>
      </div>
    </dl>
    <p v-if="used" class="more">{{ used }}</p>
    <p v-if="rawFrom" class="more" role="status">{{ t('sel.partial', { from: fmtDateTime(new Date(rawFrom).toISOString()) }) }}</p>
  </section>
</template>

<style scoped>
.sel { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--line); }
.sel.pending dl { opacity: 0.5; }
.sel.pending .more { visibility: hidden; } /* sa place reste : rien ne bouge sous le graphique */
.titleline { display: flex; align-items: center; gap: 4px; margin-bottom: 10px; }
h3 { margin: 0; font-size: var(--step-0); font-weight: 650; }
.span { color: var(--ink-2); font-weight: 400; font-size: var(--step--1); white-space: nowrap; }
.info { position: relative; display: grid; place-items: center; width: 26px; height: 26px; padding: 0; border: 0; border-radius: 6px; background: none; color: var(--ink-2); cursor: pointer; }
.info:hover, .info[aria-expanded="true"] { color: var(--ink); }
.info:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.info svg { width: 15px; height: 15px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
@media (pointer: coarse) { .info::after { content: ''; position: absolute; inset: -9px; } }
.tip {
  position: absolute; inset: auto; margin: 0; width: max-content; max-width: min(380px, calc(100vw - 16px)); padding: 12px 14px; overflow: auto;
  border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); color: var(--ink); font-size: var(--step--1); line-height: 1.45;
}
.tip table { width: 100%; border-collapse: collapse; }
.tip th { text-align: left; font-weight: 400; color: var(--ink-2); padding: 2px 16px 2px 0; vertical-align: top; }
.tip td { text-align: right; padding: 2px 0; white-space: nowrap; vertical-align: top; }
.tip p { margin: 8px 0 0; color: var(--ink-2); text-wrap: pretty; }
dl { display: grid; grid-template-columns: repeat(auto-fill, minmax(104px, 1fr)); gap: 14px; margin: 0; }
.wait { grid-column: span 2; min-width: 0; }
.wait dt { font-size: var(--step--1); color: var(--ink-2); }
.wait dd { margin: 6px 0 0; }
.more { margin: 10px 0 0; font-size: var(--step--1); color: var(--ink-2); text-wrap: pretty; }
</style>
