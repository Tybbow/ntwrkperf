// L'arbre de la carte (ImpactMap), sans affichage : construction, synthèse des branches, ce qui se dessine (filtre, recherche,
// branches réduites, chemin révélé) et ce qui explique l'état de la racine et des groupes. Rien n'y est recalculé à la place
// de l'API : l'état d'un groupe et les membres qui l'expliquent viennent de GET /api/groups/overview (why), celui d'un
// domaine et d'une URL de leurs listes. La racine prend l'état le plus grave des domaines lus, comme /api/overview.
import type { DependencyImpact, DomainSummary, Group, GroupDependency, GroupOverview, GroupRule, Monitor, Status } from './types'

export type MapKind = 'root' | 'group' | 'domain' | 'url'

export interface MapNode {
  key: string // unique dans l'arbre : un domaine rangé dans deux groupes a deux nœuds
  kind: MapKind
  id: string // l'élément : '' pour la racine, 'none' pour « Sans groupe »
  label: string
  tone: Status
  maint: boolean // URL : sa dernière mesure est en maintenance
  ungrouped?: boolean
  domainIds: string[] // racine et groupe : les domaines de la branche, sans doublon ; domaine : lui-même
  urlIds: string[] // domaine : ses URL
  children: MapNode[]
  // Ce que contient la branche (le nœud compris) : une anomalie (échec, lenteur, état inconnu), une maintenance, une pause.
  has: { anomaly: boolean; maint: boolean; paused: boolean }
}

export interface MapTree { root: MapNode; byKey: Map<string, MapNode>; parentOf: Map<string, string> }

export interface MapInput {
  domains: readonly DomainSummary[]
  monitors: readonly Monitor[]
  groups?: readonly Group[] // absent : la carte par domaine
  overview?: readonly GroupOverview[]
  ungroupedLabel?: string
  urlLabel?: (u: Monitor) => string // le nom d'une URL sur la carte (par défaut, son nom ou son adresse)
}

/** Une anomalie : un échec, une lenteur, ou un état inconnu (aucune mesure, ou plus de mesure récente). Une pause et une
 *  maintenance n'en sont pas. */
export const isAnomaly = (s: Status) => s === 'down' || s === 'degraded' || s === 'nodata'

// Une URL en maintenance ne colore pas tout un domaine : elle ne l'emporte que s'il n'y a rien d'autre que des pauses.
const RANK: Record<Status, number> = { down: 0, degraded: 1, nodata: 2, up: 3, maintenance: 4, paused: 5 }
/** L'état le plus grave d'une liste, comme worst() côté API : sans rien, « sans données ». */
export function worstOf(list: readonly Status[]): Status {
  if (!list.length) return 'nodata'
  return list.reduce<Status>((w, s) => (RANK[s] < RANK[w] ? s : w), 'paused')
}

const MAX_DEPTH = 5 // garde-fou contre une boucle de groupes écrite à la main (trois niveaux permis)

export function buildMapTree(input: MapInput): MapTree {
  const byKey = new Map<string, MapNode>()
  const parentOf = new Map<string, string>()
  const domainsById = new Map(input.domains.map(d => [d.id, d]))
  const urlsByDomain = new Map<string, Monitor[]>()
  for (const u of input.monitors) urlsByDomain.set(u.domain_id, [...(urlsByDomain.get(u.domain_id) ?? []), u])

  const add = (n: MapNode) => {
    byKey.set(n.key, n)
    for (const c of n.children) parentOf.set(c.key, n.key)
    n.has = {
      anomaly: isAnomaly(n.tone) || n.children.some(c => c.has.anomaly),
      maint: n.maint || n.children.some(c => c.has.maint),
      paused: n.tone === 'paused' || n.children.some(c => c.has.paused),
    }
    return n
  }
  const blank = { anomaly: false, maint: false, paused: false }
  const urlNode = (u: Monitor, prefix: string): MapNode => add({
    key: `${prefix}/u-${u.id}`, kind: 'url', id: u.id, label: input.urlLabel ? input.urlLabel(u) : u.name || u.url, tone: u.status, maint: u.status === 'maintenance',
    domainIds: [], urlIds: [u.id], children: [], has: blank,
  })
  const domainNode = (d: DomainSummary, prefix: string): MapNode => {
    const key = `${prefix}/d-${d.id}`
    const urls = (urlsByDomain.get(d.id) ?? []).map(u => urlNode(u, key))
    return add({ key, kind: 'domain', id: d.id, label: d.name, tone: d.status, maint: false, domainIds: [d.id], urlIds: urls.map(u => u.id), children: urls, has: blank })
  }

  let children: MapNode[]
  if (input.groups && input.overview) {
    const ov = new Map(input.overview.map(o => [o.id, o]))
    const ids = new Set(input.groups.map(g => g.id))
    const kids = new Map<string, Group[]>()
    for (const g of input.groups) if (g.parent_id && ids.has(g.parent_id)) kids.set(g.parent_id, [...(kids.get(g.parent_id) ?? []), g])
    const seen = new Set<string>()
    const groupNode = (g: Group, depth: number): MapNode | null => {
      if (seen.has(g.id) || depth > MAX_DEPTH) return null
      seen.add(g.id)
      const key = `g-${g.id}`
      const sub = (kids.get(g.id) ?? []).map(c => groupNode(c, depth + 1)).filter((n): n is MapNode => !!n)
      const doms = g.domain_ids.map(id => domainsById.get(id)).filter((d): d is DomainSummary => !!d).map(d => domainNode(d, key))
      const all = (g.all_domain_ids ?? g.domain_ids).filter(id => domainsById.has(id))
      return add({ key, kind: 'group', id: g.id, label: g.name, tone: ov.get(g.id)?.status ?? 'nodata', maint: false, domainIds: all, urlIds: [], children: [...sub, ...doms], has: blank })
    }
    children = input.groups.filter(g => !g.parent_id || !ids.has(g.parent_id)).map(g => groupNode(g, 1)).filter((n): n is MapNode => !!n)
    const none = input.overview.find(o => o.ungrouped)
    if (none) {
      const key = 'g-none'
      const doms = none.domain_ids.map(id => domainsById.get(id)).filter((d): d is DomainSummary => !!d).map(d => domainNode(d, key))
      children.push(add({ key, kind: 'group', id: 'none', ungrouped: true, label: input.ungroupedLabel ?? none.name, tone: none.status, maint: false, domainIds: doms.map(d => d.id), urlIds: [], children: doms, has: blank }))
    }
  } else {
    children = input.domains.map(d => domainNode(d, 'root'))
  }
  const root = add({
    key: 'root', kind: 'root', id: '', label: 'ntwrkperf', tone: worstOf(input.domains.map(d => d.status)), maint: false,
    domainIds: input.domains.map(d => d.id), urlIds: [], children, has: blank,
  })
  return { root, byKey, parentOf }
}

/** Le chemin d'un nœud, de la racine (comprise) jusqu'à lui. */
export function pathTo(tree: MapTree, key: string): MapNode[] {
  const out: MapNode[] = []
  for (let k: string | undefined = key; k && out.length < 10; k = tree.parentOf.get(k)) {
    const n = tree.byKey.get(k)
    if (n) out.unshift(n)
  }
  return out
}

// ---- synthèse d'une branche ----

export interface Breakdown {
  unit: 'domain' | 'url' // ce qui est compté : les domaines d'un groupe (sans doublon), les URL d'un domaine
  total: number
  by: Record<Status, number> // répartition exclusive : chaque domaine (ou URL) une seule fois, selon son état
  maint: number // domaines d'un autre état dont une URL est en maintenance (en plus : ce n'est pas une catégorie de la répartition)
}

export function breakdown(n: MapNode, domains: ReadonlyMap<string, DomainSummary>, monitors: ReadonlyMap<string, Monitor>, maintDomains: ReadonlySet<string>): Breakdown {
  const by: Record<Status, number> = { up: 0, degraded: 0, down: 0, nodata: 0, paused: 0, maintenance: 0 }
  let maint = 0
  if (n.kind === 'domain' || n.kind === 'url') {
    for (const id of n.urlIds) {
      const u = monitors.get(id)
      if (!u) continue
      by[u.status]++
    }
    return { unit: 'url', total: n.urlIds.length, by, maint }
  }
  let total = 0
  for (const id of new Set(n.domainIds)) {
    const d = domains.get(id)
    if (!d) continue
    total++
    by[d.status]++
    if (maintDomains.has(id) && d.status !== 'maintenance') maint++ // sinon déjà compté dans la répartition
  }
  return { unit: 'domain', total, by, maint }
}

/** Le nombre d'anomalies d'une synthèse : ce qui signale une nouvelle anomalie sous une branche réduite. */
export const anomalies = (b: Breakdown) => b.by.down + b.by.degraded + b.by.nodata

// ---- ce qui se dessine ----

export interface ViewState {
  isOpen: (n: MapNode) => boolean // branche développée (choix de la personne, ou état par défaut)
  onlyIssues: boolean
  showUngrouped: boolean
  search: string
  reveal: ReadonlySet<string> // nœuds montrés quoi qu'il arrive (« Afficher »), avec leur chemin développé
}

export type HiddenBy = 'ungrouped' | 'filter' | 'search' | 'collapsed'

export interface Shown { node: MapNode; open: boolean; children: Shown[] }

/** Ce que la recherche garde : les nœuds dont le nom correspond (groupes et domaines), ce qu'ils contiennent, et leurs
 *  ancêtres (path), développés le temps de la recherche pour situer le résultat. Sans recherche, null. */
export function searchKeep(tree: MapTree, search: string): { keep: Set<string>; path: Set<string> } | null {
  const q = search.trim().toLocaleLowerCase()
  if (!q) return null
  const keep = new Set<string>()
  const path = new Set<string>()
  const under = (n: MapNode) => { keep.add(n.key); n.children.forEach(under) }
  for (const n of tree.byKey.values()) {
    if ((n.kind === 'group' || n.kind === 'domain') && n.label.toLocaleLowerCase().includes(q)) {
      under(n)
      for (const p of pathTo(tree, n.key)) {
        keep.add(p.key)
        if (p.key !== n.key) path.add(p.key)
      }
    }
  }
  return { keep, path }
}

/** Les nœuds révélés et leurs ancêtres. */
export function revealed(tree: MapTree, reveal: ReadonlySet<string>): Set<string> {
  const out = new Set<string>()
  for (const k of reveal) for (const p of pathTo(tree, k)) out.add(p.key)
  return out
}

/** Pourquoi un nœud n'est pas dessiné par lui-même (null : il l'est). */
function hiddenSelf(n: MapNode, st: ViewState, found: ReturnType<typeof searchKeep>, shownPath: Set<string>): HiddenBy | null {
  if (n.kind === 'root' || shownPath.has(n.key)) return null
  if (found && !found.keep.has(n.key)) return 'search'
  if (st.onlyIssues && !n.has.anomaly) return 'filter'
  if (n.ungrouped && !st.showUngrouped && !(st.onlyIssues && n.has.anomaly)) return 'ungrouped'
  return null
}

export function visibleTree(tree: MapTree, st: ViewState): Shown | null {
  const found = searchKeep(tree, st.search)
  const path = revealed(tree, st.reveal)
  const none = new Set<string>()
  const visit = (n: MapNode): Shown | null => {
    if (hiddenSelf(n, st, found, path)) return null
    const leads = path.has(n.key) && n.children.some(c => path.has(c.key)) // mène à un élément révélé
    const chosen = n.kind === 'root' || !!found?.path.has(n.key) || (n.children.length > 0 && st.isOpen(n))
    // Une branche que seul un élément révélé ouvre (masquée ou réduite sans lui) ne montre que le chemin vers cet élément.
    const only = leads && (!chosen || !!hiddenSelf(n, st, found, none))
    const open = chosen || leads
    const kids = !open ? [] : only ? n.children.filter(c => path.has(c.key)) : n.children
    return { node: n, open, children: kids.map(visit).filter((c): c is Shown => !!c) }
  }
  return visit(tree.root)
}

/** Les clés dessinées. */
export function shownKeys(s: Shown | null, out = new Set<string>()): Set<string> {
  if (!s) return out
  out.add(s.node.key)
  s.children.forEach(c => shownKeys(c, out))
  return out
}

/** Pourquoi un nœud n'est pas dessiné : le premier obstacle sur son chemin (null : il est dessiné). */
export function hiddenBy(tree: MapTree, key: string, st: ViewState, shown: Set<string>): HiddenBy | null {
  if (shown.has(key)) return null
  const found = searchKeep(tree, st.search)
  const path = revealed(tree, st.reveal)
  for (const n of pathTo(tree, key)) {
    const why = hiddenSelf(n, st, found, path)
    if (why) return why
    if (n.kind !== 'root' && shown.has(n.key) && n.key !== key && !st.isOpen(n) && !path.has(n.key) && !found?.path.has(n.key)) return 'collapsed'
  }
  return 'collapsed'
}

/** « Réduire les branches sans anomalie » : chaque branche développée ou non. Restent développés les chemins qui mènent à
 *  une anomalie (y compris sous un groupe en ligne, quand sa règle n'est pas atteinte), à une maintenance ou à une pause. */
export function quietOpenState(tree: MapTree): Map<string, boolean> {
  const out = new Map<string, boolean>()
  for (const n of tree.byKey.values()) {
    if (n.kind === 'root' || !n.children.length) continue
    out.set(n.key, n.has.anomaly || n.has.maint || n.has.paused)
  }
  return out
}

/** « Tout développer ». */
export function allOpenState(tree: MapTree): Map<string, boolean> {
  const out = new Map<string, boolean>()
  for (const n of tree.byKey.values()) if (n.kind !== 'root' && n.children.length) out.set(n.key, true)
  return out
}

/** « Tout réduire », proposé à la place de « Tout développer » quand tout l'est : la racine garde ses enfants immédiats. */
export function allClosedState(tree: MapTree): Map<string, boolean> {
  return new Map([...allOpenState(tree).keys()].map(k => [k, false]))
}

/** L'état par défaut d'une branche, la première fois qu'elle paraît : un groupe est développé, un domaine l'est s'il a une
 *  anomalie. Il n'est plus recalculé ensuite : une nouvelle anomalie ne déplace pas la carte, elle se signale sur le nœud. */
export const defaultOpen = (n: MapNode) => n.kind === 'group' || (n.kind === 'domain' && n.has.anomaly)

// ---- pourquoi cet état ----

export interface Contributor { id: string; group: boolean; label: string; tone: Status; keys: string[]; hidden: HiddenBy | null }

export interface RootWhy {
  status: Status
  domains: number // domaines du périmètre (ceux que l'API a rendus au lecteur)
  shown: number // dont dessinés sur la carte
  contributors: Contributor[] // les domaines qui donnent son état à la racine
  undetermined: boolean
}

/** Les nœuds d'un domaine dans l'arbre (plusieurs s'il est rangé dans plusieurs groupes). */
function domainKeys(tree: MapTree, id: string): string[] {
  return [...tree.byKey.values()].filter(n => n.kind === 'domain' && n.id === id).map(n => n.key)
}

/** Un élément est masqué si aucun de ses nœuds n'est dessiné : la raison est celle de son premier nœud. */
function hiddenOf(tree: MapTree, keys: string[], st: ViewState, shown: Set<string>): HiddenBy | null {
  if (!keys.length) return null
  if (keys.some(k => shown.has(k))) return null
  return hiddenBy(tree, keys[0]!, st, shown)
}

export function explainRoot(tree: MapTree, domains: readonly DomainSummary[], st: ViewState, shown: Set<string>): RootWhy {
  const status = tree.root.tone
  const shownDomains = new Set([...shown].map(k => tree.byKey.get(k)).filter(n => n?.kind === 'domain').map(n => n!.id))
  const contributors = !isAnomaly(status)
    ? []
    : domains.filter(d => d.status === status).map((d) => {
        const keys = domainKeys(tree, d.id)
        return { id: d.id, group: false, label: d.name, tone: d.status, keys, hidden: hiddenOf(tree, keys, st, shown) }
      })
  return {
    status,
    domains: domains.length,
    shown: domains.filter(d => shownDomains.has(d.id)).length,
    contributors,
    undetermined: isAnomaly(status) && domains.length > 0 && contributors.length === 0,
  }
}

export type GroupVerdictCode =
  | 'down-reached' // la règle d'échec est atteinte
  | 'slow-reached' // la règle de lenteur est atteinte (pas celle d'échec)
  | 'below-threshold' // en ligne : des membres sont touchés, la règle du groupe n'est pas atteinte
  | 'all-good' // en ligne : aucun membre touché
  | 'no-member' // ni domaine ni sous-groupe
  | 'none-known' // aucun membre dont l'état est connu
  | 'paused' // tout est en pause
  | 'maintenance' // toutes les URL actives sont en maintenance
  | 'undetermined' // l'état ne s'explique pas par ce que l'API a rendu

export interface GroupWhyView {
  status: Status
  rules: { downDomain: GroupRule; downGroup: GroupRule; slowDomain: GroupRule; slowGroup: GroupRule }
  members: number
  counted: number
  down: Contributor[]
  slow: Contributor[] // lents sans être en échec (une panne compte aussi comme une lenteur pour la règle)
  slowHits: number // membres lents ou pires, ce que compte la règle de lenteur
  code: GroupVerdictCode
  alertsOff: boolean // l'état est affiché, mais le groupe n'envoie aucune alerte
}

export function explainGroup(tree: MapTree, o: GroupOverview, st: ViewState, shown: Set<string>): GroupWhyView {
  const a = o.alerts
  const rules = { downDomain: a.down_domain, downGroup: a.down_group, slowDomain: a.slow_domain, slowGroup: a.slow_group }
  const groupKey = o.ungrouped ? 'g-none' : `g-${o.id}`
  const member = (m: { id: string; group?: boolean }): Contributor => {
    const keys = m.group ? [`g-${m.id}`] : [`${groupKey}/d-${m.id}`]
    const node = tree.byKey.get(keys[0]!)
    return { id: m.id, group: !!m.group, label: node?.label ?? '', tone: node?.tone ?? 'nodata', keys, hidden: hiddenOf(tree, keys.filter(k => tree.byKey.has(k)), st, shown) }
  }
  const why = o.why
  const down = (why?.down ?? []).map(member)
  const downIds = new Set(down.map(d => `${d.group}-${d.id}`))
  const slowAll = (why?.slow ?? []).map(member)
  const slow = slowAll.filter(s => !downIds.has(`${s.group}-${s.id}`))
  let code: GroupVerdictCode
  if (!why) code = 'undetermined'
  else if (o.status === 'down') code = down.length ? 'down-reached' : 'undetermined'
  else if (o.status === 'degraded') code = slowAll.length ? 'slow-reached' : 'undetermined'
  else if (o.status === 'up') code = down.length || slowAll.length ? 'below-threshold' : 'all-good'
  else if (o.status === 'paused') code = 'paused'
  else if (o.status === 'maintenance') code = 'maintenance'
  else code = why.members === 0 ? 'no-member' : 'none-known'
  return {
    status: o.status, rules, members: why?.members ?? 0, counted: why?.counted ?? 0, down, slow, slowHits: slowAll.length, code,
    alertsOff: !o.ungrouped && !a.down && !a.slow,
  }
}

// ---- dépendances (couche facultative) ----
// « A → B » : A dépend de B, l'impact potentiel va de B vers A. Les impacts viennent de l'API (GET /api/groups/dependencies),
// calculés sur les mêmes états que la liste : la carte ne fait que les placer. Ils ne changent jamais l'état d'un nœud.

export interface DepNote {
  primary: DependencyImpact // l'impact à montrer sur le nœud : le groupe touché le plus grave, puis le plus proche
  direct: boolean // primary est une dépendance directe
  count: number // groupes touchés atteints par ses dépendances, chacun une fois
}

export function depNoteOf(groupId: string, impacts: readonly DependencyImpact[]): DepNote | null {
  const mine = impacts.filter(i => i.group_id === groupId)
  if (!mine.length) return null
  const p = [...mine].sort((a, b) => RANK[a.target_status] - RANK[b.target_status] || a.path.length - b.path.length || Number(b.required) - Number(a.required))[0]!
  return { primary: p, direct: p.path.length === 2, count: mine.length }
}

/** Les groupes que ce groupe peut toucher : ceux qui en dépendent, directement ou non (il est leur cible). */
export const impactedBy = (groupId: string, impacts: readonly DependencyImpact[]) => impacts.filter(i => i.target_id === groupId)

export interface DepArrow { id: string; fromKey: string; toKey: string; required: boolean; label: string }

/** Les flèches à dessiner : celles dont les deux groupes sont dessinés (seulement celles de focus s'il est donné), et le
 *  nombre de celles qu'on ne peut pas dessiner (un des deux groupes est masqué ou dans une branche réduite). */
export function depArrows(edges: readonly GroupDependency[], shown: ReadonlySet<string>, focus: string | null): { drawn: DepArrow[]; hidden: number } {
  const drawn: DepArrow[] = []
  let hidden = 0
  for (const e of edges) {
    if (focus && e.group_id !== focus && e.depends_on !== focus) continue
    const fromKey = `g-${e.group_id}`, toKey = `g-${e.depends_on}`
    if (shown.has(fromKey) && shown.has(toKey)) drawn.push({ id: e.id, fromKey, toKey, required: e.required, label: e.label })
    else hidden++
  }
  return { drawn, hidden }
}
