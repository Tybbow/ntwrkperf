<script setup lang="ts">
// Carte : la liste dessinée en arbre, de gauche à droite. Par groupe : le site, ses groupes, leurs sous-groupes, leurs domaines
// et leurs URL (« Sans groupe » sur demande). Par domaine : le site, ses domaines, leurs URL. Chaque nœud a la couleur de son
// état, l'état remonte d'un groupe à son parent (selon ses règles ET / OU, calculées par l'API), et un clic sur le nom mène à
// sa page. Le cadenas d'un domaine (après son nom) ouvre la fenêtre de son certificat. Un domaine en ligne est replié (ses URL
// apparaissent d'un clic sur son point) ; un domaine touché est déplié.
import type { RouteLocationRaw } from 'vue-router'
import type { DomainSummary, Group, GroupOverview, Monitor, Status } from '~/utils/types'

const props = defineProps<{
  domains: DomainSummary[] // les domaines à montrer (déjà filtrés par la page)
  monitors: Monitor[] | null // toutes les URL (null : en chargement)
  groups?: Group[] // avec domaine_ids (les siens) et parent_id : affichage par groupe
  overview?: GroupOverview[] // l'état de chaque groupe
  ungroupedLabel?: string
  groupTo?: (g: { id: string; ungrouped?: boolean }) => RouteLocationRaw
}>()

const { t } = useI18n()
const localePath = useLocalePath()
const { now } = useLiveState()
const { certWarnDays, certCritDays } = useSite()
// « Sans groupe » dans l'affichage par groupe : masqué par défaut (souvent beaucoup de domaines), choix gardé dans le navigateur.
const showUngrouped = ref(false)
onMounted(() => { showUngrouped.value = localStorage.getItem('monitoring-carte-sans-groupe') === '1' })
watch(showUngrouped, v => localStorage.setItem('monitoring-carte-sans-groupe', v ? '1' : '0'))
const tlsOf = ref<{ id: string; name: string } | null>(null) // domaine dont la fenêtre du certificat est ouverte

const onlyIssues = ref(false)
const uid = useId()

type Kind = 'root' | 'group' | 'domain' | 'url'
type Tone = Status
interface MapNode { key: string; kind: Kind; label: string; tone: Tone; tip: string; to?: RouteLocationRaw; children: MapNode[]; lock?: TlsTone | null; domainId?: string }

const opened = ref(new Set<string>()) // domaines dépliés ou repliés à la main (inverse de leur état par défaut)
const flip = (key: string) => { const s = new Set(opened.value); if (s.has(key)) s.delete(key); else s.add(key); opened.value = s }

const issue = (s: Tone) => s === 'down' || s === 'degraded'
const worst = (list: Tone[]): Tone => list.reduce<Tone>((w, s) => (statusRank[s] < statusRank[w] ? s : w), 'paused')

const groupLinkOf = (g: { id: string; ungrouped?: boolean }) => (props.groupTo ? localePath(props.groupTo(g)) : undefined)

const urlsByDomain = computed(() => {
  const m = new Map<string, Monitor[]>()
  for (const u of props.monitors ?? []) m.set(u.domain_id, [...(m.get(u.domain_id) ?? []), u])
  return m
})

function urlNode(u: Monitor): MapNode {
  const bits = [statusLabel[u.status]]
  if (u.last_check?.total_ms) bits.push(fmtMs(u.last_check.total_ms))
  if (u.status === 'down' && u.last_check?.error) bits.push(errorText(u.last_check.error))
  if (u.status_since) bits.push(t('map.since', { dur: fmtDuration(u.status_since, now.value) }))
  return { key: `u-${u.id}`, kind: 'url', label: u.name || readableUrl(u.url), tone: u.status, tip: bits.join(' · '), to: localePath(`/monitors/${u.id}`), children: [] }
}

function domainNode(d: DomainSummary, prefix: string): MapNode {
  const urls = (urlsByDomain.value.get(d.id) ?? []).map(urlNode)
  const tip = `${t('dom.nUrls', { n: d.monitors }, d.monitors)} · ${statusLabel[d.status]}`
  const lock = tlsTone(d.tls, certWarnDays.value, certCritDays.value, now.value)
  return { key: `${prefix}d-${d.id}`, kind: 'domain', label: d.name, tone: d.status, tip, to: localePath(`/domains/${d.id}`), children: urls, lock, domainId: d.id }
}

const tree = computed<MapNode>(() => {
  const byId = new Map(props.domains.map(d => [d.id, d]))
  let children: MapNode[]
  if (props.groups && props.overview) {
    const ov = new Map(props.overview.map(o => [o.id, o]))
    const kids = new Map<string, Group[]>()
    const ids = new Set(props.groups.map(g => g.id))
    for (const g of props.groups) if (g.parent_id && ids.has(g.parent_id)) kids.set(g.parent_id, [...(kids.get(g.parent_id) ?? []), g])
    const groupNode = (g: Group, depth: number): MapNode => {
      const o = ov.get(g.id)
      const sub = depth < MAX_GROUP_DEPTH ? (kids.get(g.id) ?? []).map(c => groupNode(c, depth + 1)) : []
      const doms = g.domain_ids.map(id => byId.get(id)).filter((d): d is DomainSummary => !!d).map(d => domainNode(d, `${g.id}-`))
      const status = o?.status ?? 'nodata'
      const tip = o ? `${t('dom.nDomains', { n: o.domains }, o.domains)} · ${statusLabel[status]}` : ''
      return { key: `g-${g.id}`, kind: 'group', label: g.name, tone: status, tip, to: groupLinkOf({ id: g.id }), children: [...sub, ...doms] }
    }
    children = props.groups.filter(g => !g.parent_id || !ids.has(g.parent_id)).map(g => groupNode(g, 1))
    // « Anomalies uniquement » cherche partout : sans cela, une panne dans « Sans groupe » (masqué par défaut) ne remonterait pas.
    const none = showUngrouped.value || onlyIssues.value ? props.overview.find(o => o.ungrouped) : undefined
    if (none) {
      const doms = none.domain_ids.map(id => byId.get(id)).filter((d): d is DomainSummary => !!d).map(d => domainNode(d, 'none-'))
      children.push({ key: 'g-none', kind: 'group', label: props.ungroupedLabel ?? '', tone: none.status, tip: statusLabel[none.status], to: groupLinkOf({ id: '', ungrouped: true }), children: doms })
    }
  } else {
    children = props.domains.map(d => domainNode(d, ''))
  }
  // La racine garde l'état de tout le site, même quand « Sans groupe » est masqué.
  return { key: 'root', kind: 'root', label: 'ntwrkperf', tone: worst([...children.map(c => c.tone), ...props.domains.map(d => d.status)]), tip: '', children }
})

// Ce qui se dessine : les branches sans problème disparaissent avec « Anomalies uniquement » ; un domaine en ligne est
// replié tant qu'on ne l'a pas ouvert (et inversement).
function subtreeHasIssue(n: MapNode): boolean { return issue(n.tone) || n.children.some(subtreeHasIssue) }
function isOpen(n: MapNode): boolean {
  if (n.kind !== 'domain') return true
  return opened.value.has(n.key) !== subtreeHasIssue(n)
}

interface Placed { node: MapNode; x: number; y: number; depth: number; open: boolean; hasKids: boolean; w: number }
interface Edge { from: Placed; to: Placed }
const ROW = 30
const GAP = 44 // entre la fin du nom le plus long d'une colonne et les points de la suivante
// Largeur du nom (et de l'état affiché après lui), estimée d'après le nombre de caractères : les colonnes s'alignent sur le
// plus long, et les traits partent après le nom au lieu de le barrer.
// Mesurée dans le navigateur avec la vraie police (le cadenas se colle ainsi à la fin du nom, quelle que soit sa longueur) ;
// avant cela (rendu serveur), estimée d'après le nombre de caractères.
const measure = shallowRef<((s: string, mono: boolean, size: number, weight: number) => number) | null>(null)
function setupMeasure() {
  const ctx = document.createElement('canvas').getContext('2d')
  if (!ctx) return
  const css = getComputedStyle(document.documentElement)
  const sans = css.getPropertyValue('--font-sans').trim() || 'sans-serif'
  const monoFont = css.getPropertyValue('--font-mono').trim() || 'monospace'
  measure.value = (s, mono, size, weight) => { ctx.font = `${weight} ${size}px ${mono ? monoFont : sans}`; return ctx.measureText(s).width }
}
onMounted(() => { setupMeasure(); document.fonts?.ready.then(setupMeasure) }) // les polices web arrivent parfois après le montage
const nameStart = (n: MapNode) => (n.kind === 'root' ? 14 : 12)
const nameWidth = (n: MapNode) => {
  const mono = n.kind === 'root' || n.kind === 'group'
  const s = short(n.label)
  return measure.value ? measure.value(s, mono, 13, mono ? 600 : 400) : s.length * (mono ? 8.2 : 7.3)
}
const toneWidth = (n: MapNode) => {
  if (!issue(n.tone) || n.kind === 'root') return 0
  const s = toneLabel(n.tone)
  return 6 + (measure.value ? measure.value(s, true, 11, 400) : s.length * 6.9 + 2)
}
const textEnd = (n: MapNode) => nameStart(n) + nameWidth(n) + toneWidth(n) // où finit le nom (et l'état affiché après lui)
const LOCK_GAP = 7
const labelWidth = (n: MapNode) => textEnd(n) + (n.lock ? LOCK_GAP + 16 : 0)
const layout = computed(() => {
  const placed: Placed[] = []
  const edges: Edge[] = []
  let row = 0
  const visit = (n: MapNode, depth: number): Placed | null => {
    if (onlyIssues.value && n.kind !== 'root' && !subtreeHasIssue(n)) return null
    const open = isOpen(n)
    const kids = open ? n.children : []
    const p: Placed = { node: n, x: 0, y: 0, depth, open, hasKids: n.children.length > 0, w: labelWidth(n) }
    const childPlaced = kids.map(c => visit(c, depth + 1)).filter((c): c is Placed => !!c)
    if (childPlaced.length) {
      p.y = (childPlaced[0]!.y + childPlaced[childPlaced.length - 1]!.y) / 2
      for (const c of childPlaced) edges.push({ from: p, to: c })
    } else {
      p.y = row * ROW
      row++
    }
    placed.push(p)
    return p
  }
  visit(tree.value, 0)
  // Les colonnes : chacune commence après le nom le plus long de la précédente.
  const widest: number[] = []
  for (const p of placed) widest[p.depth] = Math.max(widest[p.depth] ?? 0, p.w)
  const colX: number[] = [0]
  for (let d = 1; d < widest.length; d++) colX[d] = colX[d - 1]! + widest[d - 1]! + GAP
  for (const p of placed) p.x = colX[p.depth]!
  const last = widest.length - 1
  return { placed, edges, width: (colX[last] ?? 0) + (widest[last] ?? 0) + 20, height: Math.max(1, row) * ROW }
})

const PAD = { x: 24, y: 20 }
const color = (s: Tone) => ({ down: 'var(--down)', degraded: 'var(--degraded)', up: 'var(--up)', nodata: 'var(--ink-3)', paused: 'var(--ink-3)' })[s]
const LOCK_COLOR: Record<TlsTone, string> = { ok: 'var(--up)', warn: 'var(--degraded)', crit: 'var(--down)' }
// Le cadenas : toujours au même écart de la fin du nom (et de l'état affiché après lui).
const lockX = (p: Placed) => textEnd(p.node) + LOCK_GAP
const edgePath = (e: Edge) => {
  const x1 = e.from.x + e.from.w + 6
  const x2 = e.to.x - 10
  const mid = (x1 + x2) / 2
  return `M${x1},${e.from.y} C${mid},${e.from.y} ${mid},${e.to.y} ${x2},${e.to.y}`
}
const short = (s: string, n = 30) => (s.length > n ? `${s.slice(0, n - 1)}…` : s)
const toneLabel = (s: Tone) => statusLabel[s]
const go = (n: MapNode) => { if (n.to) navigateTo(n.to) }
const expandAll = () => { opened.value = new Set(layout.value.placed.filter(p => p.node.kind === 'domain' && !subtreeHasIssue(p.node)).map(p => p.node.key)) }
const collapseAll = () => { opened.value = new Set(layout.value.placed.filter(p => p.node.kind === 'domain' && subtreeHasIssue(p.node)).map(p => p.node.key)) }
</script>

<template>
  <div class="map">
    <div class="map-tools">
      <label class="opt" :title="t('map.issuesHint')"><input v-model="onlyIssues" type="checkbox" :aria-describedby="`${uid}-issues`">{{ t('map.onlyIssues') }}<span :id="`${uid}-issues`" class="sr-only">{{ t('map.issuesHint') }}</span></label>
      <label v-if="groups && overview?.some(o => o.ungrouped)" class="opt"><input v-model="showUngrouped" type="checkbox" :disabled="onlyIssues">{{ t('map.ungrouped') }}</label>
      <button type="button" class="btn small" @click="expandAll">{{ t('map.expand') }}</button>
      <button type="button" class="btn small" @click="collapseAll">{{ t('map.collapse') }}</button>
      <ul class="map-help muted small" :aria-label="t('map.helpLabel')">
        <li>{{ t('map.helpDot') }}</li>
        <li>{{ t('map.helpName') }}</li>
        <li>{{ t('map.helpLock') }}</li>
      </ul>
    </div>
    <p v-if="!monitors" class="muted">…</p>
    <p v-else-if="onlyIssues && layout.placed.length <= 1" class="muted">{{ t('map.allGood') }}</p>
    <div v-else class="map-scroll" tabindex="0" :aria-label="t('map.label')">
      <svg :width="layout.width + PAD.x * 2" :height="layout.height + PAD.y * 2" role="group" :aria-label="t('map.label')">
        <g :transform="`translate(${PAD.x},${PAD.y})`">
          <path
            v-for="e in layout.edges" :key="`${e.from.node.key}>${e.to.node.key}`" :d="edgePath(e)" class="edge"
            :class="{ hot: issue(e.to.node.tone) }" :style="{ stroke: issue(e.to.node.tone) ? color(e.to.node.tone) : undefined }"
          />
          <g v-for="p in layout.placed" :key="p.node.key" class="node" :class="[`k-${p.node.kind}`, { hot: issue(p.node.tone) }]" :transform="`translate(${p.x},${p.y})`">
            <title>{{ p.node.label }}{{ p.node.tip ? `${t('lang.colon')} ${p.node.tip}` : '' }}</title>
            <circle
              :r="p.node.kind === 'root' ? 9 : 7" :fill="color(p.node.tone)" class="dot"
              :class="{ toggle: p.hasKids && p.node.kind === 'domain' }"
              :role="p.hasKids && p.node.kind === 'domain' ? 'button' : undefined"
              :tabindex="p.hasKids && p.node.kind === 'domain' ? 0 : undefined"
              :aria-label="p.hasKids && p.node.kind === 'domain' ? t(p.open ? 'map.close' : 'map.open', { name: p.node.label }) : undefined"
              :aria-expanded="p.hasKids && p.node.kind === 'domain' ? p.open : undefined"
              @click="p.hasKids && p.node.kind === 'domain' && flip(p.node.key)"
              @keydown.enter.prevent="flip(p.node.key)" @keydown.space.prevent="flip(p.node.key)"
            />
            <text v-if="p.hasKids && !p.open && p.node.kind !== 'root'" class="more" x="-1" y="3.5" text-anchor="middle" aria-hidden="true">+</text>
            <text
              class="label" :x="p.node.kind === 'root' ? 14 : 12" y="4" :role="p.node.to ? 'link' : undefined" :tabindex="p.node.to ? 0 : undefined"
              :aria-label="`${p.node.label}, ${toneLabel(p.node.tone)}`" @click="go(p.node)" @keydown.enter.prevent="go(p.node)"
            >{{ short(p.node.label) }}<tspan v-if="issue(p.node.tone) && p.node.kind !== 'root'" class="tone" dx="6">{{ toneLabel(p.node.tone) }}</tspan></text>
            <g
              v-if="p.node.lock" class="lock" :transform="`translate(${lockX(p)},-7)`" :style="{ color: LOCK_COLOR[p.node.lock] }" role="button" tabindex="0"
              :aria-label="t('tls.lockLabel', { name: p.node.label, state: t(`tls.lock.${p.node.lock}`) })"
              @click.stop="tlsOf = { id: p.node.domainId!, name: p.node.label }" @keydown.enter.prevent="tlsOf = { id: p.node.domainId!, name: p.node.label }"
            >
              <title>{{ t('tls.lockLabel', { name: p.node.label, state: t(`tls.lock.${p.node.lock}`) }) }}</title>
              <rect x="-2" y="-1" width="18" height="17" fill="transparent" />
              <rect x="2" y="6.5" width="10" height="7" rx="1.5" fill="currentColor" fill-opacity=".25" stroke="currentColor" stroke-width="1.6" />
              <path d="M4.5 6.5V4.5a2.5 2.5 0 0 1 5 0v2" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
            </g>
          </g>
        </g>
      </svg>
    </div>
    <TlsDialog v-if="tlsOf" :domain-id="tlsOf.id" :name="tlsOf.name" @close="tlsOf = null" />
  </div>
</template>

<style scoped>
.map { display: grid; gap: 12px; }
.map-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; }
.map-help { flex-basis: 100%; display: flex; flex-wrap: wrap; gap: 2px 18px; margin: 0; padding: 0; list-style: none; }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.opt { display: inline-flex; align-items: center; gap: 6px; font-size: var(--step--1); }
.small { font-size: var(--step--1); }
.btn.small { padding: 4px 10px; }
.map-scroll { overflow: auto; border: 1px solid var(--line-soft); border-radius: var(--radius); background: var(--paper); max-height: 78vh; }
.map-scroll:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
svg { display: block; }
.edge { fill: none; stroke: var(--line); stroke-width: 1.2; }
.edge.hot { stroke-width: 1.6; opacity: .85; }
.dot { stroke: var(--paper); stroke-width: 2; }
.node:not(.hot) .dot { opacity: .55; }
.node.k-root .dot, .node.k-group .dot { opacity: 1; }
.node.hot .dot { filter: drop-shadow(0 0 4px currentColor); }
.toggle { cursor: pointer; }
.toggle:focus-visible { outline: none; stroke: var(--focus); stroke-width: 3; }
.more { font: 600 9px var(--font-mono); fill: var(--paper); pointer-events: none; }
.label { font-family: var(--font-sans); font-size: 13px; fill: var(--ink); cursor: pointer; }
.k-group .label, .k-root .label { font-family: var(--font-mono); font-weight: 600; }
.lock { cursor: pointer; }
.lock:focus-visible { outline: none; }
.lock:focus-visible rect:first-of-type { stroke: var(--focus); stroke-width: 1.5; }
.node:not(.hot) .label { fill: var(--ink-2); }
.k-root .label, .k-group .label { fill: var(--ink); }
.label:hover, .label:focus-visible { text-decoration: underline; outline: none; }
.tone { font-family: var(--font-mono); font-size: 11px; }
.node.hot .tone { fill: currentColor; }
.k-url.hot .tone, .k-domain.hot .tone, .k-group.hot .tone { fill: var(--ink-2); }
</style>
