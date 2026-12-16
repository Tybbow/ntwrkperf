<script setup lang="ts">
// Carte : la liste dessinée en arbre, de gauche à droite. Par groupe : le site, ses groupes, leurs sous-groupes, leurs domaines,
// leurs URL et le certificat de chaque URL https. Par domaine : le site, ses domaines, leurs URL. Chaque nœud a la couleur de
// son état, l'état remonte d'un groupe à son parent (selon ses règles ET / OU, calculées par l'API), et un clic sur le nom
// mène à sa page. Un domaine en ligne est replié (ses URL apparaissent d'un clic sur son point) ; un domaine touché est déplié.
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

type Kind = 'root' | 'group' | 'domain' | 'url' | 'cert'
type Tone = Status | 'warn' | 'crit'
interface MapNode { key: string; kind: Kind; label: string; tone: Tone; tip: string; to?: RouteLocationRaw; children: MapNode[] }

const onlyIssues = ref(false)
const opened = ref(new Set<string>()) // domaines dépliés ou repliés à la main (inverse de leur état par défaut)
const flip = (key: string) => { const s = new Set(opened.value); if (s.has(key)) s.delete(key); else s.add(key); opened.value = s }

const issue = (s: Tone) => s === 'down' || s === 'degraded' || s === 'crit' || s === 'warn'
const worst = (list: Tone[]): Tone => {
  const rank: Record<Tone, number> = { down: 0, crit: 1, degraded: 2, warn: 3, nodata: 4, up: 5, paused: 6 }
  return list.reduce<Tone>((w, s) => (rank[s] < rank[w] ? s : w), 'paused')
}

const groupLinkOf = (g: { id: string; ungrouped?: boolean }) => (props.groupTo ? localePath(props.groupTo(g)) : undefined)

const urlsByDomain = computed(() => {
  const m = new Map<string, Monitor[]>()
  for (const u of props.monitors ?? []) m.set(u.domain_id, [...(m.get(u.domain_id) ?? []), u])
  return m
})

function certNode(u: Monitor): MapNode | null {
  if (!u.url.startsWith('https://') || !u.tls) return null
  const tone: Tone = u.tls.worst === 'crit' ? 'crit' : u.tls.worst === 'warn' ? 'warn' : 'up'
  const tip = u.tls.findings ? t('map.certFindings', { n: u.tls.findings }, u.tls.findings) : t('map.certOk')
  return { key: `c-${u.id}`, kind: 'cert', label: t('map.cert'), tone, tip, to: localePath(`/monitors/${u.id}`), children: [] }
}

function urlNode(u: Monitor): MapNode {
  const c = certNode(u)
  const bits = [statusLabel[u.status]]
  if (u.last_check?.total_ms) bits.push(fmtMs(u.last_check.total_ms))
  if (u.status === 'down' && u.last_check?.error) bits.push(errorText(u.last_check.error))
  if (u.status_since) bits.push(t('map.since', { dur: fmtDuration(u.status_since, now.value) }))
  return { key: `u-${u.id}`, kind: 'url', label: u.name || readableUrl(u.url), tone: u.status, tip: bits.join(' · '), to: localePath(`/monitors/${u.id}`), children: c ? [c] : [] }
}

function domainNode(d: DomainSummary, prefix: string): MapNode {
  const urls = (urlsByDomain.value.get(d.id) ?? []).map(urlNode)
  const tip = `${t('dom.nUrls', { n: d.monitors }, d.monitors)} · ${statusLabel[d.status]}`
  return { key: `${prefix}d-${d.id}`, kind: 'domain', label: d.name, tone: d.status, tip, to: localePath(`/domains/${d.id}`), children: urls }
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
    const none = props.overview.find(o => o.ungrouped)
    if (none) {
      const doms = none.domain_ids.map(id => byId.get(id)).filter((d): d is DomainSummary => !!d).map(d => domainNode(d, 'none-'))
      children.push({ key: 'g-none', kind: 'group', label: props.ungroupedLabel ?? '', tone: none.status, tip: statusLabel[none.status], to: groupLinkOf({ id: '', ungrouped: true }), children: doms })
    }
  } else {
    children = props.domains.map(d => domainNode(d, ''))
  }
  return { key: 'root', kind: 'root', label: 'ntwrkperf', tone: worst(children.map(c => c.tone)), tip: '', children }
})

// Ce qui se dessine : les branches sans problème disparaissent avec « Seulement ce qui ne va pas » ; un domaine en ligne est
// replié tant qu'on ne l'a pas ouvert (et inversement).
function subtreeHasIssue(n: MapNode): boolean { return issue(n.tone) || n.children.some(subtreeHasIssue) }
function isOpen(n: MapNode): boolean {
  if (n.kind !== 'domain' && n.kind !== 'url') return true
  if (n.kind === 'url') return issue(n.tone) || n.children.some(c => issue(c.tone)) || opened.value.has(n.key)
  return opened.value.has(n.key) !== subtreeHasIssue(n)
}

interface Placed { node: MapNode; x: number; y: number; depth: number; open: boolean; hasKids: boolean; w: number }
interface Edge { from: Placed; to: Placed }
const ROW = 30
const GAP = 44 // entre la fin du nom le plus long d'une colonne et les points de la suivante
// Largeur du nom (et de l'état affiché après lui), estimée d'après le nombre de caractères : les colonnes s'alignent sur le
// plus long, et les traits partent après le nom au lieu de le barrer.
const labelWidth = (n: MapNode) => {
  const mono = n.kind === 'root' || n.kind === 'group'
  const text = short(n.label).length * (mono ? 8.2 : 7.3)
  const tone = issue(n.tone) && n.kind !== 'root' ? toneLabel(n.tone).length * 6.9 + 8 : 0
  return (n.kind === 'root' ? 14 : 12) + text + tone
}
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
const color = (s: Tone) => ({ down: 'var(--down)', crit: 'var(--down)', degraded: 'var(--degraded)', warn: 'var(--degraded)', up: 'var(--up)', nodata: 'var(--ink-3)', paused: 'var(--ink-3)' })[s]
const edgePath = (e: Edge) => {
  const x1 = e.from.x + e.from.w + 6
  const x2 = e.to.x - 10
  const mid = (x1 + x2) / 2
  return `M${x1},${e.from.y} C${mid},${e.from.y} ${mid},${e.to.y} ${x2},${e.to.y}`
}
const short = (s: string, n = 30) => (s.length > n ? `${s.slice(0, n - 1)}…` : s)
const toneLabel = (s: Tone) => (s === 'crit' ? t('map.certCrit') : s === 'warn' ? t('map.certWarn') : statusLabel[s as Status])
const go = (n: MapNode) => { if (n.to) navigateTo(n.to) }
const expandAll = () => { opened.value = new Set(layout.value.placed.filter(p => p.node.kind === 'domain' && !subtreeHasIssue(p.node)).map(p => p.node.key)) }
const collapseAll = () => { opened.value = new Set(layout.value.placed.filter(p => p.node.kind === 'domain' && subtreeHasIssue(p.node)).map(p => p.node.key)) }
</script>

<template>
  <div class="map">
    <div class="map-tools">
      <label class="opt"><input v-model="onlyIssues" type="checkbox">{{ t('map.onlyIssues') }}</label>
      <button type="button" class="btn small" @click="expandAll">{{ t('map.expand') }}</button>
      <button type="button" class="btn small" @click="collapseAll">{{ t('map.collapse') }}</button>
      <span class="muted small">{{ t('map.help') }}</span>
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
            <title>{{ p.node.label }}{{ p.node.tip ? ` : ${p.node.tip}` : '' }}</title>
            <circle
              :r="p.node.kind === 'root' ? 9 : p.node.kind === 'cert' ? 5 : 7" :fill="color(p.node.tone)" class="dot"
              :class="{ toggle: p.hasKids && (p.node.kind === 'domain' || p.node.kind === 'url') }"
              :role="p.hasKids && (p.node.kind === 'domain' || p.node.kind === 'url') ? 'button' : undefined"
              :tabindex="p.hasKids && (p.node.kind === 'domain' || p.node.kind === 'url') ? 0 : undefined"
              :aria-label="p.hasKids ? t(p.open ? 'map.close' : 'map.open', { name: p.node.label }) : undefined"
              :aria-expanded="p.hasKids && (p.node.kind === 'domain' || p.node.kind === 'url') ? p.open : undefined"
              @click="p.hasKids && (p.node.kind === 'domain' || p.node.kind === 'url') && flip(p.node.key)"
              @keydown.enter.prevent="flip(p.node.key)" @keydown.space.prevent="flip(p.node.key)"
            />
            <text v-if="p.hasKids && !p.open && p.node.kind !== 'root'" class="more" x="-1" y="3.5" text-anchor="middle" aria-hidden="true">+</text>
            <text
              class="label" :x="p.node.kind === 'root' ? 14 : 12" y="4" :role="p.node.to ? 'link' : undefined" :tabindex="p.node.to ? 0 : undefined"
              :aria-label="`${p.node.label}, ${toneLabel(p.node.tone)}`" @click="go(p.node)" @keydown.enter.prevent="go(p.node)"
            >{{ short(p.node.label) }}<tspan v-if="issue(p.node.tone) && p.node.kind !== 'root'" class="tone" dx="6">{{ toneLabel(p.node.tone) }}</tspan></text>
          </g>
        </g>
      </svg>
    </div>
  </div>
</template>

<style scoped>
.map { display: grid; gap: 12px; }
.map-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; }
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
.k-cert .label { fill: var(--ink-2); font-size: 12px; }
.node:not(.hot) .label { fill: var(--ink-2); }
.k-root .label, .k-group .label { fill: var(--ink); }
.label:hover, .label:focus-visible { text-decoration: underline; outline: none; }
.tone { font-family: var(--font-mono); font-size: 11px; }
.node.hot .tone { fill: currentColor; }
.k-url.hot .tone, .k-domain.hot .tone, .k-group.hot .tone, .k-cert.hot .tone { fill: var(--ink-2); }
</style>
