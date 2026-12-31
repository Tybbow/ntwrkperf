<script setup lang="ts">
// Carte : la liste dessinée en arbre, de gauche à droite. Par groupe : le site, ses groupes, leurs sous-groupes, leurs domaines
// et leurs URL (« Sans groupe » sur demande). Par domaine : le site, ses domaines, leurs URL. L'arbre, les synthèses et les
// explications sont calculés dans utils/mapTree, d'après ce que l'API a rendu : l'état de chaque groupe suit ses règles ET /
// OU (calculées par l'API), la racine prend l'état le plus grave des domaines du lecteur.
//
// Trois commandes par nœud, sans que le clic de l'une n'atteigne l'autre : le point développe ou réduit la branche, le nom
// ouvre la fiche, le cadenas d'un domaine ouvre la fenêtre de son certificat. La racine et les groupes ont un bouton « i »
// qui ouvre une fenêtre expliquant leur état. Une branche réduite garde son nœud et la synthèse de ce qu'elle contient. Les choix (branches
// développées, « Domaines sans groupe », version texte, légende) survivent à l'actualisation ; la recherche (dans
// l'adresse) et les éléments révélés depuis une explication ne les changent pas.
//
// Couche facultative (affichage par groupe) : « Afficher les dépendances » dessine les dépendances déclarées entre groupes
// (« A → B » : A dépend de B) et signale en violet l'impact potentiel qu'elles font courir, sans changer aucun état. Elle
// n'est lue qu'une fois affichée (GET /api/groups/dependencies), puis à chaque actualisation.
import type { RouteLocationRaw } from 'vue-router'
import type { Breakdown, Contributor, DepNote, MapNode, Shown, ViewState } from '~/utils/mapTree'
import type { DependencyImpact, DependencyView, DomainSummary, Group, GroupOverview, Monitor } from '~/utils/types'

const props = defineProps<{
  domains: DomainSummary[] // les domaines à montrer (déjà filtrés par la page)
  monitors: Monitor[] | null // toutes les URL (null : en chargement)
  groups?: Group[] // avec domain_ids (les siens) et parent_id : affichage par groupe
  overview?: GroupOverview[] // l'état de chaque groupe
  ungroupedLabel?: string
  groupTo?: (g: { id: string; ungrouped?: boolean }) => RouteLocationRaw
  search?: string // recherche de la page (groupes et domaines), affichage par groupe
  computedAt?: number | null // dernière réponse reçue
  stale?: boolean // la dernière actualisation a échoué : l'état affiché est celui de computedAt
}>()

const { t } = useI18n()
const localePath = useLocalePath()
const { now } = useLiveState()
const { certWarnDays, certCritDays } = useSite()
const uid = useId()

// ---- choix gardés dans le navigateur ----
const showUngrouped = ref(false)
const textView = ref(false)
const legendOpen = ref(false)
const help = ref<HTMLDialogElement>()
const outsideHelp = (e: MouseEvent) => { if (e.target === help.value) help.value?.close() }
const narrow = ref(false)
onMounted(() => {
  showUngrouped.value = localStorage.getItem('monitoring-carte-sans-groupe') === '1'
  textView.value = localStorage.getItem('monitoring-carte-texte') === '1'
  legendOpen.value = localStorage.getItem('monitoring-carte-legende') === '1'
  const mq = window.matchMedia('(max-width: 640px)')
  narrow.value = mq.matches
  mq.addEventListener('change', e => { narrow.value = e.matches })
})
watch(showUngrouped, v => localStorage.setItem('monitoring-carte-sans-groupe', v ? '1' : '0'))
watch(textView, v => localStorage.setItem('monitoring-carte-texte', v ? '1' : '0'))
const onLegend = (e: Event) => {
  legendOpen.value = (e.target as HTMLDetailsElement).open
  localStorage.setItem('monitoring-carte-legende', legendOpen.value ? '1' : '0')
}
const onlyIssues = ref(false)
const showDeps = ref(false)
const depsFocus = ref(false) // seulement les relations du groupe dont l'explication est ouverte
onMounted(() => { showDeps.value = localStorage.getItem('monitoring-carte-dependances') === '1' })
watch(showDeps, v => localStorage.setItem('monitoring-carte-dependances', v ? '1' : '0'))
const { site } = useSite()
const depsAllowed = computed(() => !!props.groups && !!props.overview && site.value?.dependencies !== false)
const depsWanted = computed(() => depsAllowed.value && showDeps.value)
const { data: deps, error: depsErr, refresh: refreshDeps } = useApi<DependencyView>('/api/groups/dependencies', { enabled: depsWanted })
watch(depsWanted, (on) => { if (on) refreshDeps() })
useLive(refreshDeps) // sans effet tant que la couche n'est pas affichée (enabled)
const depsOn = computed(() => depsWanted.value && !!deps.value?.enabled)
const impacts = computed<DependencyImpact[]>(() => (depsOn.value ? deps.value?.impacts ?? [] : []))
const tlsOf = ref<{ id: string; name: string } | null>(null) // domaine dont la fenêtre du certificat est ouverte

// ---- l'arbre ----
const tree = computed(() => buildMapTree({
  domains: props.domains, monitors: props.monitors ?? [], groups: props.groups, overview: props.overview, ungroupedLabel: props.ungroupedLabel,
  urlLabel: u => u.name || readableUrl(u.url),
}))
const domainsById = computed(() => new Map(props.domains.map(d => [d.id, d])))
const monitorsById = computed(() => new Map((props.monitors ?? []).map(m => [m.id, m])))
const maintDomains = computed(() => new Set((props.monitors ?? []).filter(m => m.status === 'maintenance').map(m => m.domain_id)))
const bd = (n: MapNode): Breakdown => breakdown(n, domainsById.value, monitorsById.value, maintDomains.value)

// Branches développées : le choix de la personne, sinon l'état par défaut fixé la première fois que la branche paraît (voir
// defaultOpen). Une anomalie apparue sous une branche réduite ne la développe pas : elle se signale sur le nœud (fresh).
const openState = ref(new Map<string, boolean>())
const baseline = new Map<string, number>() // anomalies de la branche quand elle a été réduite
const fresh = ref(new Set<string>()) // branches réduites sous lesquelles une anomalie est apparue
const announce = ref('')
watch(tree, (tr) => {
  const open = new Map(openState.value)
  const nextFresh = new Set(fresh.value)
  const appeared: string[] = []
  for (const n of tr.byKey.values()) {
    if (n.kind === 'root' || !n.children.length) continue
    if (!open.has(n.key)) open.set(n.key, defaultOpen(n))
    if (open.get(n.key)) continue
    const cur = anomalies(bd(n))
    const base = baseline.get(n.key)
    if (base === undefined || cur < base) baseline.set(n.key, cur) // un rétablissement abaisse la référence
    if (cur > baseline.get(n.key)!) {
      if (!nextFresh.has(n.key)) appeared.push(n.label)
      nextFresh.add(n.key)
    } else {
      nextFresh.delete(n.key)
    }
  }
  openState.value = open
  fresh.value = nextFresh
  if (appeared.length) announce.value = t('map.freshAnnounce', { names: appeared.join(', ') })
}, { immediate: true })
function setOpen(key: string, v: boolean) {
  const n = tree.value.byKey.get(key)
  const m = new Map(openState.value)
  m.set(key, v)
  openState.value = m
  const f = new Set(fresh.value)
  f.delete(key)
  fresh.value = f
  if (n && !v) baseline.set(key, anomalies(bd(n)))
  else baseline.delete(key)
}
const flip = (key: string) => setOpen(key, !isOpen(key))
const isOpen = (key: string) => openState.value.get(key) ?? false
function applyAll(m: Map<string, boolean>) {
  openState.value = new Map([...openState.value, ...m])
  baseline.clear()
  fresh.value = new Set()
  for (const [k, v] of m) {
    const n = tree.value.byKey.get(k)
    if (!v && n) baseline.set(k, anomalies(bd(n)))
  }
}
// Un seul bouton : « Tout développer », puis « Tout réduire » quand toutes les branches le sont.
const allOpen = computed(() => { const keys = [...allOpenState(tree.value).keys()]; return keys.length > 0 && keys.every(isOpen) })
const toggleAll = () => applyAll(allOpen.value ? allClosedState(tree.value) : allOpenState(tree.value))
const collapseQuiet = () => applyAll(quietOpenState(tree.value))

// Éléments révélés depuis une explication : dessinés, avec leur chemin, quels que soient le filtre, la recherche et les
// branches réduites. « Restaurer ma vue » les retire.
const reveal = ref(new Set<string>())
const viewState = computed<ViewState>(() => ({
  isOpen: n => isOpen(n.key), onlyIssues: onlyIssues.value, showUngrouped: showUngrouped.value, search: props.groups ? props.search ?? '' : '', reveal: reveal.value,
}))
const visible = computed(() => visibleTree(tree.value, viewState.value))
const shown = computed(() => shownKeys(visible.value))

// ---- synthèses ----
function sumText(n: MapNode, compact = false): string {
  const b = bd(n)
  const d = b.unit === 'domain'
  if (compact) {
    return [String(b.total), ...(['down', 'degraded', 'nodata', 'maintenance'] as const).filter(s => b.by[s]).map(s => sumPart(s, b.by[s], d))].join(' · ')
  }
  const bits = [t(d ? 'map.sum.domains' : 'map.sum.urls', { n: b.total }, b.total)]
  for (const s of ['up', 'degraded', 'down', 'nodata', 'maintenance', 'paused'] as const) if (b.by[s]) bits.push(sumPart(s, b.by[s], d))
  if (b.maint) bits.push(t('map.sum.maint', { n: b.maint }, b.maint))
  return bits.join(' · ')
}
const sumPart = (s: Status, n: number, domain: boolean) =>
  t(s === 'degraded' ? (domain ? 'map.sum.degradedD' : 'map.sum.degradedU') : s === 'maintenance' ? 'map.sum.inMaint' : `map.sum.${s}`, { n }, n)

// ---- explications ----
const selected = ref<string | null>(null)
let trigger: HTMLElement | null = null
const whyPanel = ref<{ focus: () => void } | null>(null)
const whyDlg = ref<HTMLDialogElement>() // l'explication s'ouvre dans une fenêtre, sans déplacer la carte
watch(whyDlg, (el) => { if (el && !el.open) el.showModal() }, { flush: 'post' })
const outsideWhy = (e: MouseEvent) => { if (e.target === whyDlg.value) closeWhy() }
// Le dernier groupe expliqué : « seulement ses relations » continue de le suivre une fenêtre refermée.
const lastExplained = ref<string | null>(null)
const explainable = (n: MapNode) => n.kind === 'root' || (n.kind === 'group' && !!props.overview)
function explain(key: string, el?: HTMLElement | null) {
  if (selected.value === key && el) { closeWhy(); return }
  if (el) trigger = el
  selected.value = key
  lastExplained.value = key
  nextTick(() => whyPanel.value?.focus())
}
function closeWhy() {
  const key = selected.value
  selected.value = null
  nextTick(() => {
    // Le focus revient au bouton qui a ouvert l'explication (ou à celui du nœud, s'il a été redessiné).
    const el = trigger?.isConnected ? trigger : document.querySelector<HTMLElement>(`[data-why="${CSS.escape(key ?? '')}"]`)
    el?.focus()
  })
}
const selNode = computed(() => (selected.value ? tree.value.byKey.get(selected.value) ?? null : null))
const selOverview = computed(() => {
  const n = selNode.value
  if (!n || n.kind !== 'group') return null
  return props.overview?.find(o => (n.ungrouped ? o.ungrouped : o.id === n.id && !o.ungrouped)) ?? null
})
const rootWhy = computed(() => (selNode.value?.kind === 'root' ? explainRoot(tree.value, props.domains, viewState.value, shown.value) : undefined))
const groupWhy = computed(() => (selOverview.value ? explainGroup(tree.value, selOverview.value, viewState.value, shown.value) : undefined))
// Les groupes où se trouve un élément cité (ses parents), pour ouvrir leur explication.
function placeOf(c: Contributor) {
  const out: Array<{ key: string; label: string }> = []
  for (const k of c.keys) {
    const p = tree.value.parentOf.get(k)
    const n = p ? tree.value.byKey.get(p) : null
    if (n && n.kind === 'group' && n.key !== selected.value && !out.some(o => o.key === n.key)) out.push({ key: n.key, label: n.label })
  }
  return out
}
function revealKeys(keys: string[]) {
  reveal.value = new Set([...reveal.value, ...keys])
  selected.value = null // la fenêtre se ferme : l'élément révélé se voit sur la carte
  nextTick(() => {
    const el = document.querySelector<SVGElement | HTMLElement>(`[data-node="${CSS.escape(keys[0] ?? '')}"]`)
    const smooth = !window.matchMedia('(prefers-reduced-motion: reduce)').matches
    el?.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: smooth ? 'smooth' : 'auto' })
  })
}
const restore = () => { reveal.value = new Set() }
// Un nœud disparu (groupe supprimé, recherche) ferme son explication.
watch(selNode, (n) => { if (!n && selected.value) selected.value = null })

// ---- dessin ----
interface Placed { s: Shown; node: MapNode; x: number; y: number; depth: number; w: number }
interface Edge { from: Placed; to: Placed }
const ROW = 30
const GAP = 44 // entre la fin du nom le plus long d'une colonne et les points de la suivante
// Largeurs mesurées dans le navigateur avec la vraie police ; avant cela (rendu serveur), estimées d'après le nombre de caractères.
const measure = shallowRef<((s: string, mono: boolean, size: number, weight: number) => number) | null>(null)
function setupMeasure() {
  const ctx = document.createElement('canvas').getContext('2d')
  if (!ctx) return
  const css = getComputedStyle(document.documentElement)
  const sans = css.getPropertyValue('--font').trim() || 'sans-serif'
  const monoFont = css.getPropertyValue('--font-mono').trim() || 'monospace'
  measure.value = (s, mono, size, weight) => { ctx.font = `${weight} ${size}px ${mono ? monoFont : sans}`; return ctx.measureText(s).width }
}
onMounted(() => { setupMeasure(); document.fonts?.ready.then(setupMeasure) }) // les polices web arrivent parfois après le montage
const width = (s: string, mono: boolean, size: number, weight = 400) =>
  measure.value ? measure.value(s, mono, size, weight) : s.length * size * (mono ? 0.63 : 0.56)
const short = (s: string, n = 30) => (s.length > n ? `${s.slice(0, n - 1)}…` : s)
const isMono = (n: MapNode) => n.kind === 'root' || n.kind === 'group'
const nameStart = (n: MapNode) => (n.kind === 'root' ? 16 : 15) // après le cercle d'une branche réduite
const toneText = (n: MapNode) => (n.kind !== 'root' && isAnomaly(n.tone) ? statusLabel[n.tone] : '')
// Ce qui suit le nom : l'état (anomalie), et pour une branche réduite, sa synthèse et le signal d'une nouvelle anomalie.
const extraText = (p: { s: Shown; node: MapNode }) => {
  const bits = [toneText(p.node)]
  if (!p.s.open && p.node.children.length) bits.push(sumText(p.node, narrow.value))
  if (fresh.value.has(p.node.key)) bits.push(t('map.fresh'))
  return bits.filter(Boolean).join(' · ')
}
const nameW = (n: MapNode) => width(short(n.label), isMono(n), 13, isMono(n) ? 600 : 400)
const extraW = (p: { s: Shown; node: MapNode }) => { const e = extraText(p); return e ? 6 + width(e, true, 11) : 0 }
const lockOf = (n: MapNode): TlsTone | null => (n.kind === 'domain' ? tlsTone(domainsById.value.get(n.id)?.tls, certWarnDays.value, certCritDays.value, now.value) : null)
// L'impact potentiel signalé par une dépendance (violet), après l'état : il ne remplace jamais l'état mesuré.
const depNote = (n: MapNode): DepNote | null => (n.kind === 'group' && !n.ungrouped && impacts.value.length ? depNoteOf(n.id, impacts.value) : null)
const groupName = (id: string) => tree.value.byKey.get(`g-${id}`)?.label ?? props.groups?.find(g => g.id === id)?.name ?? ''
function depText(n: MapNode): string {
  const d = depNote(n)
  if (!d) return ''
  if (!d.direct) return t('map.dep.indirect')
  return t(d.primary.required ? 'map.dep.risk' : 'map.dep.optional', { name: groupName(d.primary.target_id) })
}
const extraEnd = (p: { s: Shown; node: MapNode }) => nameStart(p.node) + nameW(p.node) + extraW(p)
const depW = (n: MapNode) => { const d = depText(n); return d ? 20 + width(d, true, 11) : 0 }
const LOCK_GAP = 7
const lockX = (p: Placed) => extraEnd(p) + depW(p.node) + LOCK_GAP
const whyX = (p: Placed) => lockX(p) + (lockOf(p.node) ? 16 + LOCK_GAP : 0) + 7
const labelWidth = (p: { s: Shown; node: MapNode }) => {
  const base = extraEnd(p) + depW(p.node)
  return base + (lockOf(p.node) ? LOCK_GAP + 16 : 0) + (explainable(p.node) ? LOCK_GAP + 16 : 0)
}
const layout = computed(() => {
  const placed: Placed[] = []
  const edges: Edge[] = []
  let row = 0
  const visit = (s: Shown, depth: number): Placed => {
    const p: Placed = { s, node: s.node, x: 0, y: 0, depth, w: labelWidth({ s, node: s.node }) }
    const kids = s.children.map(c => visit(c, depth + 1))
    if (kids.length) {
      p.y = (kids[0]!.y + kids[kids.length - 1]!.y) / 2
      for (const c of kids) edges.push({ from: p, to: c })
    } else {
      p.y = row * ROW
      row++
    }
    placed.push(p)
    return p
  }
  if (visible.value) visit(visible.value, 0)
  const widest: number[] = []
  for (const p of placed) widest[p.depth] = Math.max(widest[p.depth] ?? 0, p.w)
  const colX: number[] = [0]
  for (let d = 1; d < widest.length; d++) colX[d] = colX[d - 1]! + widest[d - 1]! + GAP
  for (const p of placed) p.x = colX[p.depth]!
  const last = widest.length - 1
  return { placed, edges, width: (colX[last] ?? 0) + (widest[last] ?? 0) + 20, height: Math.max(1, row) * ROW }
})
const PAD = { x: 24, y: 20 }
// Les flèches des dépendances : de A (qui dépend) vers B, par la gauche des points, pour ne pas barrer les noms.
const depFocusId = computed(() => {
  const n = lastExplained.value ? tree.value.byKey.get(lastExplained.value) : null
  return depsFocus.value && n?.kind === 'group' && !n.ungrouped ? n.id : null
})
const arrows = computed(() => (depsOn.value ? depArrows(deps.value?.edges ?? [], shown.value, depFocusId.value) : { drawn: [], hidden: 0 }))
const placedByKey = computed(() => new Map(layout.value.placed.map(p => [p.node.key, p])))
function arrowPath(fromKey: string, toKey: string): string {
  const a = placedByKey.value.get(fromKey), b = placedByKey.value.get(toKey)
  if (!a || !b) return ''
  const k = 34 + Math.abs(a.y - b.y) * 0.18
  return `M${a.x - 9},${a.y} C${a.x - k},${a.y} ${b.x - k},${b.y} ${b.x - 12},${b.y}`
}
const arrowTitle = (fromKey: string, toKey: string, required: boolean, label: string) => {
  const a = tree.value.byKey.get(fromKey)?.label ?? '', b = tree.value.byKey.get(toKey)?.label ?? ''
  return [t('map.dep.arrow', { from: a, to: b }), t(required ? 'map.dep.required' : 'map.dep.optionalWord'), label].filter(Boolean).join(' · ')
}
// Ce que l'explication d'un groupe dit de ses dépendances (couche affichée seulement).
const groupDeps = computed(() => {
  const n = selNode.value
  if (!depsOn.value || !n || n.kind !== 'group' || n.ungrouped) return undefined
  const edges = deps.value?.edges ?? []
  return {
    dependsOn: edges.filter(e => e.group_id === n.id).map(e => ({ name: groupName(e.depends_on), required: e.required, label: e.label })),
    impacts: impacts.value.filter(i => i.group_id === n.id).map(i => ({ name: groupName(i.target_id), status: i.target_status, path: i.path.map(groupName), direct: i.path.length === 2, required: i.required })),
    impactedBy: impactedBy(n.id, impacts.value).map(i => ({ name: groupName(i.group_id), direct: i.path.length === 2 })),
  }
})
const COLOR = { down: 'var(--down)', degraded: 'var(--degraded)', up: 'var(--up)', nodata: 'var(--ink-3)', paused: 'var(--ink-3)', maintenance: 'var(--maint)' }
const LOCK_COLOR: Record<TlsTone, string> = { ok: 'var(--up)', warn: 'var(--degraded)', crit: 'var(--down)' }
const hot = (n: MapNode) => n.tone === 'down' || n.tone === 'degraded'
const edgePath = (e: Edge) => {
  const x1 = e.from.x + e.from.w + 6
  const x2 = e.to.x - 10
  const mid = (x1 + x2) / 2
  return `M${x1},${e.from.y} C${mid},${e.from.y} ${mid},${e.to.y} ${x2},${e.to.y}`
}
const linkOf = (n: MapNode): RouteLocationRaw | undefined => {
  if (n.kind === 'url') return localePath(`/monitors/${n.id}`)
  if (n.kind === 'domain') return localePath(`/domains/${n.id}`)
  if (n.kind === 'group') return props.groupTo ? localePath(props.groupTo({ id: n.id, ungrouped: n.ungrouped })) : undefined
  return undefined
}
const go = (n: MapNode) => { const to = linkOf(n); if (to) navigateTo(to) }
const isStale = (n: MapNode) => n.kind === 'url' && n.tone === 'nodata' && !!monitorsById.value.get(n.id)?.last_check
// L'infobulle d'un nœud : son état, sa synthèse, et pour une URL sa dernière mesure.
function tipOf(p: Placed): string {
  const n = p.node
  const bits = [statusLabel[n.tone]]
  if (n.kind === 'url') {
    const u = monitorsById.value.get(n.id)
    if (u?.last_check?.total_ms) bits.push(fmtMs(u.last_check.total_ms))
    if (u?.status === 'down' && u.last_check?.error) bits.push(errorAt(errorText(u.last_check.error), u.last_check))
    if (u?.status_since) bits.push(t('map.since', { dur: fmtDuration(u.status_since, now.value) }))
  } else if (n.children.length || n.kind === 'group') {
    bits.push(sumText(n))
  }
  return bits.join(' · ')
}
const nameLabel = (p: Placed) => {
  const n = p.node
  const bits = [n.label, statusLabel[n.tone]]
  if (n.children.length && !p.s.open) bits.push(t('map.collapsedSum', { sum: sumText(n) }))
  if (fresh.value.has(n.key)) bits.push(t('map.fresh'))
  if (depText(n)) bits.push(depText(n))
  return bits.join(', ')
}
const ageText = computed(() => (props.computedAt ? fmtAgo(new Date(props.computedAt).toISOString(), now.value) : ''))
const searching = computed(() => !!props.groups && !!props.search?.trim())
const emptySearch = computed(() => searching.value && layout.value.placed.length <= 1)
</script>

<template>
  <div class="map">
    <div class="map-tools">
      <label class="opt" :title="t('map.issuesHint')"><input v-model="onlyIssues" type="checkbox" :aria-describedby="`${uid}-issues`">{{ t('map.onlyIssues') }}</label>
      <label v-if="groups && overview?.some(o => o.ungrouped)" class="opt" :title="t('map.ungroupedHint')">
        <input v-model="showUngrouped" type="checkbox" :aria-describedby="`${uid}-ungrouped`">{{ t('map.ungrouped') }}
      </label>
      <button type="button" class="btn small" @click="toggleAll">{{ t(allOpen ? 'map.collapseAll' : 'map.expand') }}</button>
      <button type="button" class="btn small" :title="t('map.collapseHint')" :aria-describedby="`${uid}-collapse`" @click="collapseQuiet">{{ t('map.collapse') }}</button>
      <button type="button" class="btn small" :aria-pressed="textView" @click="textView = !textView">{{ t('map.textView') }}</button>
      <button type="button" class="btn small" aria-haspopup="dialog" @click="help?.showModal()">{{ t('map.helpButton') }}</button>
      <button v-if="reveal.size" type="button" class="btn small" @click="restore">{{ t('map.why.restore') }}</button>
      <label v-if="depsAllowed" class="opt deps-opt"><input v-model="showDeps" type="checkbox">{{ t('map.dep.show') }}</label>
      <label v-if="depsOn" class="opt" :title="t('map.dep.focusHint')"><input v-model="depsFocus" type="checkbox">{{ t('map.dep.focus') }}</label>
      <span :id="`${uid}-issues`" class="sr-only">{{ t('map.issuesHint') }}</span>
      <span :id="`${uid}-ungrouped`" class="sr-only">{{ t('map.ungroupedHint') }}</span>
      <span :id="`${uid}-collapse`" class="sr-only">{{ t('map.collapseHint') }}</span>
    </div>
    <dialog ref="help" class="map-help" :aria-labelledby="`${uid}-help`" @click="outsideHelp">
      <header>
        <h2 :id="`${uid}-help`">{{ t('map.helpButton') }}</h2>
        <button type="button" class="btn small" @click="help?.close()">{{ t('help.close') }}</button>
      </header>
      <ul>
        <li>{{ t('map.helpDot') }}</li>
        <li>{{ t('map.helpName') }}</li>
        <li>{{ t('map.helpLock') }}</li>
        <li>{{ t('map.helpWhy') }}</li>
        <li>{{ t('map.helpCollapsed') }}</li>
        <li>{{ t('map.issuesHint') }}</li>
        <li v-if="groups">{{ t('map.ungroupedHint') }}</li>
        <li>{{ t('map.collapseHint') }}</li>
        <li>{{ t('map.helpText') }}</li>
      </ul>
    </dialog>
    <details class="legend" :open="legendOpen" @toggle="onLegend">
      <summary>{{ t('map.legend.title') }}</summary>
      <ul>
        <li v-for="s in (['up', 'degraded', 'down', 'maintenance', 'paused', 'nodata'] as const)" :key="s">
          <svg width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true"><MapGlyph :status="s" :r="6" /></svg>{{ statusLabel[s] }}
        </li>
        <li><svg width="16" height="16" viewBox="-8 -8 16 16" aria-hidden="true"><MapGlyph status="nodata" stale :r="6" /></svg>{{ t('map.legend.stale') }}</li>
        <li>
          <svg width="16" height="16" viewBox="0 0 16 16" aria-hidden="true" class="lg-lock"><rect x="3" y="7.5" width="10" height="7" rx="1.5" fill="currentColor" fill-opacity=".25" stroke="currentColor" stroke-width="1.6" /><path d="M5.5 7.5V5.5a2.5 2.5 0 0 1 5 0v2" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
          {{ t('map.legend.lock') }}
        </li>
        <li><span class="lg-plus" aria-hidden="true">+</span>{{ t('map.legend.collapsed') }}</li>
        <li><span class="lg-fresh" aria-hidden="true" />{{ t('map.legend.fresh') }}</li>
      </ul>
    </details>
    <div v-if="depsOn" class="legend deps-legend" role="note" :aria-label="t('map.dep.legendTitle')">
      <p class="deps-conv"><strong>{{ t('map.dep.convention') }}</strong></p>
      <ul>
        <li><svg width="28" height="10" aria-hidden="true"><path d="M1,5 H27" class="lg-member" /></svg>{{ t('map.dep.lgMember') }}</li>
        <li><svg width="28" height="10" aria-hidden="true"><path d="M1,5 H22" class="dep-line" /><path d="M21,1.5 L27,5 L21,8.5 Z" class="dep-head" /></svg>{{ t('map.dep.lgRequired') }}</li>
        <li><svg width="28" height="10" aria-hidden="true"><path d="M1,5 H22" class="dep-line opt" /><path d="M21,1.5 L27,5 L21,8.5 Z" class="dep-head" /></svg>{{ t('map.dep.lgOptional') }}</li>
        <li><svg width="14" height="14" viewBox="-7 -7 14 14" aria-hidden="true"><path d="M0,-5 L5,0 L0,5 L-5,0 Z" class="dep-badge" /></svg>{{ t('map.dep.lgImpact') }}</li>
      </ul>
      <p v-if="!deps?.edges.length" class="muted">{{ t('map.dep.none') }}</p>
      <p v-else-if="arrows.hidden" class="muted">{{ t('map.dep.hidden', { n: arrows.hidden }, arrows.hidden) }}</p>
    </div>
    <p v-if="depsWanted && depsErr" class="stale" role="status">{{ t('load.unavailable') }}</p>
    <p v-if="stale && computedAt" class="stale" role="status">{{ t('map.stale', { age: ageText }) }}</p>
    <dialog v-if="selNode && (rootWhy || groupWhy)" ref="whyDlg" class="why-dlg" :aria-label="t('map.why.button')" @close="closeWhy" @click="outsideWhy">
      <MapWhy
        ref="whyPanel" :name="selNode.label" :status="selNode.tone" :root="rootWhy" :group="groupWhy"
        :ungrouped="selNode.ungrouped" :summary="sumText(selNode)" :computed-at="computedAt ?? null" :revealing="reveal.size > 0" :place-of="placeOf" :deps="groupDeps"
        @close="closeWhy" @reveal="revealKeys" @restore="restore" @explain="k => explain(k)"
      />
    </dialog>
    <p class="sr-only" aria-live="polite">{{ announce }}</p>
    <p v-if="!monitors" class="muted">…</p>
    <p v-else-if="emptySearch" class="muted">{{ t('map.noMatch', { search: search?.trim() }) }}</p>
    <p v-else-if="onlyIssues && layout.placed.length <= 1" class="muted">{{ t('map.allGood') }}</p>
    <div v-else-if="textView" class="map-text">
      <MapTextTree
        v-if="visible" :items="[visible]" :summary-of="n => sumText(n)" :link-of="linkOf" :lock-of="lockOf" :fresh="fresh" :explainable="explainable" :dep-of="depText"
        :selected="selected" @toggle="flip" @explain="explain" @tls="n => tlsOf = { id: n.id, name: n.label }"
      />
    </div>
    <div v-else class="map-scroll" tabindex="0" :aria-label="t('map.label')">
      <svg :width="layout.width + PAD.x * 2" :height="layout.height + PAD.y * 2" role="group" :aria-label="t('map.label')">
        <defs v-if="depsOn">
          <marker :id="`${uid}-arrow`" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
            <path d="M0,0 L10,5 L0,10 Z" class="dep-head" />
          </marker>
        </defs>
        <g :transform="`translate(${PAD.x},${PAD.y})`">
          <path
            v-for="e in layout.edges" :key="`${e.from.node.key}>${e.to.node.key}`" :d="edgePath(e)" class="edge"
            :class="{ hot: hot(e.to.node) }" :style="{ stroke: hot(e.to.node) ? COLOR[e.to.node.tone] : undefined }"
          />
          <g v-for="a in arrows.drawn" :key="`dep-${a.id}`" class="dep">
            <title>{{ arrowTitle(a.fromKey, a.toKey, a.required, a.label) }}</title>
            <path :d="arrowPath(a.fromKey, a.toKey)" class="dep-hit" />
            <path :d="arrowPath(a.fromKey, a.toKey)" class="dep-line" :class="{ opt: !a.required }" :marker-end="`url(#${uid}-arrow)`" />
          </g>
          <g
            v-for="p in layout.placed" :key="p.node.key" class="node" :class="[`k-${p.node.kind}`, { hot: hot(p.node), fresh: fresh.has(p.node.key) }]"
            :transform="`translate(${p.x},${p.y})`" :data-node="p.node.key"
          >
            <title>{{ p.node.label }}{{ t('lang.colon') }} {{ tipOf(p) }}</title>
            <circle v-if="fresh.has(p.node.key)" r="11.5" class="ring" />
            <g
              class="dot" :class="{ toggle: p.node.children.length && p.node.kind !== 'root' }"
              :role="p.node.children.length && p.node.kind !== 'root' ? 'button' : undefined"
              :tabindex="p.node.children.length && p.node.kind !== 'root' ? 0 : undefined"
              :aria-label="p.node.children.length && p.node.kind !== 'root' ? t(p.s.open ? 'map.close' : 'map.open', { name: p.node.label }) : undefined"
              :aria-expanded="p.node.children.length && p.node.kind !== 'root' ? p.s.open : undefined"
              @click.stop="p.node.children.length && p.node.kind !== 'root' && flip(p.node.key)"
              @keydown.enter.prevent.stop="p.node.children.length && p.node.kind !== 'root' && flip(p.node.key)"
              @keydown.space.prevent.stop="p.node.children.length && p.node.kind !== 'root' && flip(p.node.key)"
            >
              <circle r="13" fill="transparent" class="hit" />
              <MapGlyph :status="p.node.tone" :stale="isStale(p.node)" :r="p.node.kind === 'root' ? 9 : 7" />
              <circle v-if="p.node.children.length && !p.s.open && p.node.kind !== 'root'" class="more" r="10" />
            </g>
            <text
              class="label" :x="nameStart(p.node)" y="4" :role="linkOf(p.node) ? 'link' : undefined" :tabindex="linkOf(p.node) ? 0 : undefined"
              :aria-label="nameLabel(p)" @click.stop="go(p.node)" @keydown.enter.prevent.stop="go(p.node)"
            >{{ short(p.node.label) }}</text>
            <text v-if="extraText(p)" class="extra" :class="{ 'fresh-t': fresh.has(p.node.key) }" :x="nameStart(p.node) + nameW(p.node) + 6" y="4" aria-hidden="true">{{ extraText(p) }}</text>
            <g v-if="depText(p.node)" aria-hidden="true">
              <path d="M0,-4.5 L4.5,0 L0,4.5 L-4.5,0 Z" class="dep-badge" :transform="`translate(${extraEnd(p) + 11},0)`" />
              <text class="dep-t" :x="extraEnd(p) + 19" y="4">{{ depText(p.node) }}</text>
            </g>
            <g
              v-if="lockOf(p.node)" class="lock" :transform="`translate(${lockX(p)},-7)`" :style="{ color: LOCK_COLOR[lockOf(p.node)!] }" role="button" tabindex="0"
              :aria-label="t('tls.lockLabel', { name: p.node.label, state: t(`tls.lock.${lockOf(p.node)}`) })"
              @click.stop="tlsOf = { id: p.node.id, name: p.node.label }" @keydown.enter.prevent.stop="tlsOf = { id: p.node.id, name: p.node.label }"
              @keydown.space.prevent.stop="tlsOf = { id: p.node.id, name: p.node.label }"
            >
              <title>{{ t('tls.lockLabel', { name: p.node.label, state: t(`tls.lock.${lockOf(p.node)}`) }) }}</title>
              <rect x="-2" y="-1" width="18" height="17" fill="transparent" />
              <rect x="2" y="6.5" width="10" height="7" rx="1.5" fill="currentColor" fill-opacity=".25" stroke="currentColor" stroke-width="1.6" />
              <path d="M4.5 6.5V4.5a2.5 2.5 0 0 1 5 0v2" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" />
            </g>
            <g
              v-if="explainable(p.node)" class="why-btn" :class="{ on: selected === p.node.key }" :transform="`translate(${whyX(p)},0)`" role="button" tabindex="0"
              :data-why="p.node.key" :aria-label="t('map.why.explainOf', { name: p.node.label })" :aria-expanded="selected === p.node.key"
              @click.stop="explain(p.node.key, $event.currentTarget as HTMLElement)"
              @keydown.enter.prevent.stop="explain(p.node.key, $event.currentTarget as HTMLElement)"
              @keydown.space.prevent.stop="explain(p.node.key, $event.currentTarget as HTMLElement)"
            >
              <title>{{ t('map.why.explainOf', { name: p.node.label }) }}</title>
              <circle r="11" fill="transparent" />
              <circle r="7" class="why-ring" />
              <path d="M0,-0.6 L0,3 M0,-3.2 L0,-3.1" class="why-i" />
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
.map-help { width: min(560px, 94vw); max-height: 82vh; padding: 18px 22px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); color: var(--ink); overflow: auto; }
.map-help::backdrop, .why-dlg::backdrop { background: rgb(0 0 0 / 0.65); }
/* Le cadre est celui de l'explication : la fenêtre ne fait que la porter et la faire défiler. */
.why-dlg { width: min(640px, 94vw); max-height: 82vh; padding: 0; border: 0; border-radius: var(--radius); background: var(--surface); color: var(--ink); overflow: auto; }
.map-help header { display: flex; justify-content: space-between; align-items: center; gap: 16px; margin-bottom: 10px; }
.map-help h2 { margin: 0; font-size: var(--step-1); font-weight: 600; }
.map-help ul { display: grid; gap: 8px; margin: 0; padding: 0 0 0 18px; color: var(--ink-2); font-size: var(--step--1); max-width: 90ch; }
.legend { font-size: var(--step--1); color: var(--ink-2); }
.legend summary { cursor: pointer; width: fit-content; }
.legend summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 2px; }
.legend ul { display: flex; flex-wrap: wrap; gap: 6px 18px; margin: 8px 0 0; padding: 0; list-style: none; }
.legend li { display: inline-flex; align-items: center; gap: 6px; }
.lg-lock { color: var(--degraded); }
.lg-plus { display: inline-grid; place-items: center; width: 16px; height: 16px; border: 1.5px dashed var(--ink-3); border-radius: 50%; font: 600 10px var(--font-mono); color: var(--ink-2); }
.lg-fresh { display: inline-block; width: 14px; height: 14px; border: 2px solid var(--down); border-radius: 50%; }
.stale { margin: 0; padding: 8px 12px; border: 1px solid color-mix(in srgb, var(--degraded) 50%, transparent); border-radius: var(--radius); color: var(--ink); font-size: var(--step--1); }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.opt { display: inline-flex; align-items: center; gap: 6px; font-size: var(--step--1); }
.btn.small { padding: 4px 10px; font-size: var(--step--1); }
.btn[aria-pressed='true'], .btn[aria-expanded='true'] { border-color: var(--ink-3); color: var(--ink); }
.map-scroll { overflow: auto; border: 1px solid var(--line-soft); border-radius: var(--radius); background: var(--paper); max-height: 78vh; }
.map-scroll:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.map-text { padding: 10px 6px; border: 1px solid var(--line-soft); border-radius: var(--radius); overflow-x: auto; }
svg { display: block; }
.edge { fill: none; stroke: var(--line); stroke-width: 1.2; }
.edge.hot { stroke-width: 1.6; opacity: .85; }
.node:not(.hot) .dot :deep(.disc) { opacity: .72; }
.node.k-root .dot :deep(.disc), .node.k-group .dot :deep(.disc) { opacity: 1; }
.node.hot .dot :deep(.disc) { filter: drop-shadow(0 0 4px currentColor); }
.toggle { cursor: pointer; }
.toggle:focus-visible { outline: none; }
.toggle:focus-visible .hit { stroke: var(--focus); stroke-width: 2; }
.more { fill: none; stroke: var(--ink-3); stroke-width: 1.4; stroke-dasharray: 2.5 2.5; pointer-events: none; }
.ring { fill: none; stroke: var(--down); stroke-width: 2; }
@media (prefers-reduced-motion: no-preference) { .ring { animation: ring 1.6s ease-in-out 3; } }
@keyframes ring { 50% { stroke-opacity: .25; } }
.label { font-family: var(--font); font-size: 13px; fill: var(--ink); cursor: pointer; }
.k-group .label, .k-root .label { font-family: var(--font-mono); font-weight: 600; }
.node:not(.hot) .label { fill: var(--ink-2); }
.k-root .label, .k-group .label { fill: var(--ink); }
.label:hover, .label:focus-visible { text-decoration: underline; outline: none; }
.label:focus-visible { fill: var(--focus); }
.extra { font-family: var(--font-mono); font-size: 11px; fill: var(--ink-2); pointer-events: none; }
.extra.fresh-t { fill: var(--down); }
.lock { cursor: pointer; }
.lock:focus-visible { outline: none; }
.lock:focus-visible rect:first-of-type { stroke: var(--focus); stroke-width: 1.5; }
.why-btn { cursor: pointer; }
.why-ring { fill: none; stroke: var(--ink-3); stroke-width: 1.4; }
.why-i { stroke: var(--ink-2); stroke-width: 1.7; stroke-linecap: round; }
.why-btn:hover .why-ring, .why-btn.on .why-ring { stroke: var(--ink); }
.why-btn:hover .why-i, .why-btn.on .why-i { stroke: var(--ink); }
.why-btn:focus-visible { outline: none; }
.why-btn:focus-visible .why-ring { stroke: var(--focus); stroke-width: 2; }
/* Couche des dépendances : violet, distinct des états. Tirets : indispensable ; pointillés : facultative. */
.dep-line { fill: none; stroke: var(--impact); stroke-width: 1.6; stroke-dasharray: 6 4; }
.dep-line.opt { stroke-dasharray: 1.5 4; stroke-linecap: round; opacity: .85; }
.dep-hit { fill: none; stroke: transparent; stroke-width: 10; }
.dep:hover .dep-line { stroke-width: 2.4; }
.dep-head { fill: var(--impact); }
.dep-badge { fill: var(--impact); stroke: var(--paper); stroke-width: 1.2; }
.dep-t { font-family: var(--font-mono); font-size: 11px; fill: var(--impact); pointer-events: none; }
.deps-legend { display: grid; gap: 4px; }
.deps-legend p { margin: 0; }
.deps-conv strong { color: var(--ink); font-weight: 600; }
.lg-member { stroke: var(--ink-3); stroke-width: 1.4; }
/* Téléphone : les boutons se partagent chaque rangée, sur les mêmes bords. */
@media (max-width: 640px) { .map-tools .btn.small { flex: 1 1 auto; min-height: 44px; justify-content: center; } }
</style>
