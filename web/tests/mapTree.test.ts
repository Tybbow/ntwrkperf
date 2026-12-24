// Arbre de la carte : construction, synthèses, réduction, filtre, recherche, chemin révélé et explications. `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import {
  allOpenState, anomalies, breakdown, buildMapTree, defaultOpen, depArrows, depNoteOf, explainGroup, explainRoot, hiddenBy, impactedBy,
  quietOpenState, shownKeys, visibleTree, worstOf,
} from '../app/utils/mapTree.ts'
import type { MapNode, MapTree, ViewState } from '../app/utils/mapTree.ts'
import type { DependencyImpact, DomainSummary, Group, GroupDependency, GroupOverview, Monitor, Status } from '../app/utils/types.ts'

const counts = { up: 0, degraded: 0, down: 0, nodata: 0, paused: 0, maintenance: 0 }
const dom = (id: string, name: string, status: Status) => ({ id, name, status, counts, monitors: 1 }) as unknown as DomainSummary
const mon = (id: string, domain_id: string, status: Status) =>
  ({ id, domain_id, name: `/${id}`, url: `https://x/${id}`, status, last_check: null }) as unknown as Monitor
const any = { down: true, slow: true, down_domain: 'any', down_group: 'any', slow_domain: 'any', slow_group: 'any' } as const
const all = { ...any, down_group: 'all', slow_group: 'all' } as const
const grp = (id: string, name: string, domain_ids: string[], parent_id: string | null = null, alerts = any, all_domain_ids?: string[]) =>
  ({ id, name, parent_id, domain_ids, all_domain_ids: all_domain_ids ?? domain_ids, alerts }) as unknown as Group
const ov = (id: string, status: Status, domain_ids: string[], why: GroupOverview['why'], alerts = any, ungrouped = false) =>
  ({ id, name: ungrouped ? 'Sans groupe' : id, ungrouped, status, domain_ids, alerts, why }) as unknown as GroupOverview

// Chaînes TV (ET) : france2 en échec, le groupe reste en ligne. Institutions › Ministères › Économie : trois niveaux, un
// domaine partagé (sp). Crypto : en ligne, une maintenance et une pause. Archives : en pause. Partenaires : périmé. Vide.
// Sans groupe : ancien-portail en échec.
const domains = [
  dom('tf1', 'tf1.exemple', 'up'), dom('f2', 'france2.exemple', 'down'),
  dom('ely', 'elysee.exemple', 'up'), dom('sp', 'service-public.exemple', 'up'), dom('imp', 'impots.exemple', 'up'),
  dom('c1', 'crypto-01.exemple', 'up'), dom('c11', 'crypto-11.exemple', 'maintenance'), dom('c12', 'crypto-12.exemple', 'paused'),
  dom('arc', 'archives.exemple', 'paused'), dom('par', 'partenaire.exemple', 'nodata'), dom('old', 'ancien-portail.exemple', 'down'), dom('blog', 'blog.exemple', 'up'),
]
const monitors = [
  mon('u-tf1', 'tf1', 'up'), mon('u-f2', 'f2', 'down'), mon('u-ely', 'ely', 'up'), mon('u-sp', 'sp', 'up'), mon('u-imp', 'imp', 'up'),
  mon('u-c1', 'c1', 'up'), mon('u-c11', 'c11', 'maintenance'), mon('u-c12', 'c12', 'paused'), mon('u-arc', 'arc', 'paused'),
  mon('u-par', 'par', 'nodata'), mon('u-old', 'old', 'down'), mon('u-blog', 'blog', 'up'),
]
const groups = [
  grp('tv', 'Chaînes TV', ['tf1', 'f2'], null, all),
  grp('ins', 'Les institutions de la France', ['ely'], null, any, ['ely', 'sp', 'imp']),
  grp('min', 'Ministères', ['sp'], 'ins', any, ['sp', 'imp']),
  grp('eco', 'Économie', ['sp', 'imp'], 'min'),
  grp('cry', 'Plateformes Cryptomonnaies', ['c1', 'c11', 'c12']),
  grp('arch', 'Archives', ['arc']), grp('part', 'Partenaires', ['par']), grp('vide', 'Nouveau groupe', []),
]
const overview = [
  ov('tv', 'up', ['tf1', 'f2'], { members: 2, counted: 2, down: [{ id: 'f2' }], slow: [{ id: 'f2' }] }, all),
  ov('ins', 'up', ['ely', 'sp', 'imp'], { members: 2, counted: 2, down: [], slow: [] }),
  ov('min', 'up', ['sp', 'imp'], { members: 2, counted: 2, down: [], slow: [] }),
  ov('eco', 'up', ['sp', 'imp'], { members: 2, counted: 2, down: [], slow: [] }),
  ov('cry', 'up', ['c1', 'c11', 'c12'], { members: 3, counted: 2, down: [], slow: [] }),
  ov('arch', 'paused', ['arc'], { members: 1, counted: 0, down: [], slow: [] }),
  ov('part', 'nodata', ['par'], { members: 1, counted: 0, down: [], slow: [] }),
  ov('vide', 'nodata', [], { members: 0, counted: 0, down: [], slow: [] }),
  ov('0', 'down', ['old', 'blog'], { members: 2, counted: 2, down: [{ id: 'old' }], slow: [{ id: 'old' }] }, any, true),
]
const tree = () => buildMapTree({ domains, monitors, groups, overview, ungroupedLabel: 'Sans groupe' })

function view(t: MapTree, over: Partial<ViewState> = {}, open = new Map<string, boolean>()): ViewState {
  return { isOpen: (n: MapNode) => open.get(n.key) ?? defaultOpen(n), onlyIssues: false, showUngrouped: false, search: '', reveal: new Set(), ...over }
}
const shownOf = (t: MapTree, st: ViewState) => shownKeys(visibleTree(t, st))
const maps = () => ({
  d: new Map(domains.map(d => [d.id, d])), m: new Map(monitors.map(m => [m.id, m])), maint: new Set(['c11']),
})

test('la racine prend l\'état le plus grave des domaines lus ; sans domaine, sans données', () => {
  assert.equal(tree().root.tone, 'down')
  assert.equal(worstOf([]), 'nodata')
  assert.equal(worstOf(['up', 'paused']), 'up')
  assert.equal(worstOf(['paused']), 'paused')
})

test('scénario 1 : racine en échec, branches visibles en ligne, domaine sans groupe masqué', () => {
  const t = tree()
  const st = view(t)
  const shown = shownOf(t, st)
  assert.ok(!shown.has('g-none'), '« Sans groupe » est masqué par défaut')
  const why = explainRoot(t, domains, st, shown)
  assert.equal(why.status, 'down')
  assert.equal(why.domains, 12)
  assert.deepEqual(why.contributors.map(c => [c.label, c.hidden]), [['france2.exemple', null], ['ancien-portail.exemple', 'ungrouped']])
  // « Afficher » : le chemin est révélé sans toucher au choix « Domaines sans groupe ».
  const st2 = view(t, { reveal: new Set(why.contributors[1]!.keys) })
  const shown2 = shownOf(t, st2)
  assert.ok(shown2.has('g-none/d-old') && shown2.has('g-none'))
  assert.ok(!shown2.has('g-none/d-blog'), 'seul le chemin révélé paraît, pas ses voisins')
  assert.equal(explainRoot(t, domains, st2, shown2).contributors[1]!.hidden, null)
})

test('scénario 1 : sans cause connue, l\'origine reste non déterminée ; un élément privé n\'existe pas pour la carte', () => {
  // L'API n'a rendu au lecteur que des domaines en ligne : la racine est en ligne, rien ne trahit un domaine privé en échec.
  const visible = domains.filter(d => d.status === 'up')
  const t = buildMapTree({ domains: visible, monitors: monitors.filter(m => m.status === 'up'), groups, overview: overview.filter(o => !o.ungrouped) })
  const why = explainRoot(t, visible, view(t), shownOf(t, view(t)))
  assert.equal(why.status, 'up')
  assert.equal(why.contributors.length, 0)
  assert.equal(why.undetermined, false)
  // Un groupe en échec que rien de ce qui a été rendu n'explique : « non déterminée », sans nom inventé.
  const odd = ov('tv', 'down', ['tf1', 'f2'], { members: 2, counted: 2, down: [], slow: [] }, all)
  const g = explainGroup(tree(), odd, view(tree()), new Set())
  assert.equal(g.code, 'undetermined')
  assert.equal(explainGroup(tree(), { ...odd, why: undefined }, view(tree()), new Set()).code, 'undetermined')
})

test('scénario 2 : parent en ligne avec un domaine en échec sous le seuil ; la réduction garde le chemin', () => {
  const t = tree()
  const tv = overview[0]!
  const st = view(t, {}, quietOpenState(t))
  const shown = shownOf(t, st)
  const g = explainGroup(t, tv, st, shown)
  assert.equal(g.code, 'below-threshold')
  assert.deepEqual(g.rules, { downDomain: 'any', downGroup: 'all', slowDomain: 'any', slowGroup: 'all' })
  assert.equal(g.members, 2)
  assert.deepEqual(g.down.map(d => d.label), ['france2.exemple'])
  assert.equal(g.slow.length, 0, 'une panne n\'est pas comptée deux fois')
  assert.equal(g.slowHits, 1)
  assert.ok(shown.has('g-tv') && shown.has('g-tv/d-f2') && shown.has('g-tv/d-f2/u-u-f2'), 'le chemin jusqu\'à l\'URL en échec reste dessiné')
  assert.ok(!shown.has('g-tv/d-tf1/u-u-tf1'), 'le domaine en ligne est réduit')
})

test('scénario 3 : branche en ligne, maintenance seule, pause seule, état périmé, groupe vide, recherche sans résultat', () => {
  const t = tree()
  const q = quietOpenState(t)
  assert.equal(q.get('g-ins'), false, 'branche entièrement en ligne : réduite')
  assert.equal(q.get('g-cry'), true, 'maintenance et pause : la branche reste développée')
  assert.equal(q.get('g-cry/d-c11'), true, 'le domaine en maintenance reste développé')
  assert.equal(q.get('g-arch'), true, 'pause seule : développée')
  assert.equal(q.get('g-part'), true, 'état périmé : une anomalie, jamais un bon fonctionnement')
  assert.equal(q.has('g-vide'), false, 'un groupe vide n\'a rien à réduire')
  assert.equal(explainGroup(t, overview[7]!, view(t), new Set()).code, 'no-member')
  assert.equal(explainGroup(t, overview[6]!, view(t), new Set()).code, 'none-known')
  assert.equal(explainGroup(t, overview[5]!, view(t), new Set()).code, 'paused')
  assert.equal(explainGroup(t, overview[1]!, view(t), new Set()).code, 'all-good')
  // Anomalies uniquement : l'état périmé et le groupe vide (inconnu) restent ; la pause et la branche en ligne partent.
  const only = shownOf(t, view(t, { onlyIssues: true }))
  assert.ok(only.has('g-part') && only.has('g-vide') && only.has('g-tv') && only.has('g-none'))
  assert.ok(!only.has('g-arch') && !only.has('g-ins') && !only.has('g-cry'))
  // Recherche sans résultat : la racine seule.
  assert.deepEqual([...shownOf(t, view(t, { search: 'introuvable' }))], ['root'])
})

test('recherche : le domaine trouvé avec les ancêtres qui le situent, sans écraser les choix', () => {
  const t = tree()
  const open = new Map([['g-ins', false]])
  const st = view(t, { search: 'impots' }, open)
  const shown = shownOf(t, st)
  assert.ok(shown.has('g-ins') && shown.has('g-min') && shown.has('g-min/d-sp') === false)
  assert.ok(!shown.has('g-tv'))
  assert.equal(open.get('g-ins'), false, 'la recherche ne change pas les branches réduites')
  assert.equal(hiddenBy(t, 'g-tv/d-f2', st, shown), 'search')
})

test('scénario 4 : trois niveaux, domaine partagé compté une fois, rétablissement sous un nœud réduit', () => {
  const t = tree()
  const { d, m, maint } = maps()
  const ins = t.byKey.get('g-ins')!
  assert.deepEqual(ins.children.map(c => c.key), ['g-min', 'g-ins/d-ely'])
  assert.deepEqual(t.byKey.get('g-min')!.children.map(c => c.key), ['g-eco', 'g-min/d-sp'])
  assert.ok(t.byKey.has('g-eco/d-sp') && t.byKey.has('g-min/d-sp'), 'le domaine partagé a un nœud par groupe')
  const b = breakdown(ins, d, m, maint)
  assert.equal(b.unit, 'domain')
  assert.equal(b.total, 3, 'sp compté une seule fois')
  assert.equal(b.by.up + b.by.down + b.by.degraded + b.by.nodata + b.by.paused + b.by.maintenance, b.total, 'la répartition se réconcilie')
  const root = breakdown(t.root, d, m, maint)
  assert.equal(root.total, 12)
  assert.deepEqual(root.by, { up: 6, degraded: 0, down: 2, nodata: 1, paused: 2, maintenance: 1 })
  assert.equal(root.maint, 0, 'déjà compté dans la répartition : pas deux fois')
  // Un domaine d'un autre état dont une URL est en maintenance : signalé en plus, sans recolorer le domaine.
  const partly = new Map(d).set('c11', dom('c11', 'crypto-11.exemple', 'up'))
  assert.equal(breakdown(t.root, partly, m, maint).maint, 1)
  const cry = breakdown(t.byKey.get('g-cry/d-c11')!, d, m, maint)
  assert.deepEqual([cry.unit, cry.total, cry.by.maintenance, cry.maint], ['url', 1, 1, 0])
  // Rétablissement : france2 revient en ligne sous « Chaînes TV » réduit : la synthèse le dit, sans anomalie.
  const healed = domains.map(x => (x.id === 'f2' ? { ...x, status: 'up' as Status } : x))
  const t2 = buildMapTree({ domains: healed, monitors, groups, overview, ungroupedLabel: 'Sans groupe' })
  assert.equal(anomalies(breakdown(t.byKey.get('g-tv')!, d, m, maint)), 1)
  assert.equal(anomalies(breakdown(t2.byKey.get('g-tv')!, new Map(healed.map(x => [x.id, x])), m, maint)), 0)
})

test('tout développer, réduire, et branche réduite : le nœud et sa synthèse restent', () => {
  const t = tree()
  const open = allOpenState(t)
  assert.ok([...open.values()].every(Boolean))
  open.set('g-tv', false)
  const st = view(t, {}, open)
  const shown = shownOf(t, st)
  assert.ok(shown.has('g-tv') && !shown.has('g-tv/d-f2'), 'branche réduite : le nœud reste, pas ses enfants')
  assert.equal(hiddenBy(t, 'g-tv/d-f2', st, shown), 'collapsed')
  // Filtrée : la branche disparaît.
  assert.equal(hiddenBy(t, 'g-arch', view(t, { onlyIssues: true }), shownOf(t, view(t, { onlyIssues: true }))), 'filter')
})

test('carte par domaine : la racine et les domaines, sans groupe', () => {
  const t = buildMapTree({ domains, monitors })
  assert.equal(t.root.children.length, domains.length)
  assert.equal(t.root.children[0]!.key, 'root/d-tf1')
})

// Lot B : Boutique (bou) → API (api) → Authentification (auth), Paiement (pay) sans relation. Les impacts viennent de l'API.
const imp = (group_id: string, target_id: string, target_status: Status, path: string[], required = true): DependencyImpact => ({ group_id, target_id, target_status, path, required })
const edge = (id: string, group_id: string, depends_on: string, required = true): GroupDependency => ({ id, group_id, depends_on, required, label: '', created_at: '' })

test('scénario 6 : dépendance directe, indirecte, multiple et en diamant', () => {
  const impacts = [imp('api', 'auth', 'down', ['api', 'auth']), imp('bou', 'auth', 'down', ['bou', 'api', 'auth'])]
  assert.deepEqual(depNoteOf('api', impacts), { primary: impacts[0], direct: true, count: 1 })
  assert.equal(depNoteOf('bou', impacts)!.direct, false)
  assert.equal(depNoteOf('pay', impacts), null, 'aucune relation : rien')
  assert.deepEqual(impactedBy('auth', impacts).map(i => i.group_id), ['api', 'bou'])
  // Multiple : la cible la plus grave d'abord, puis la plus proche ; chaque groupe touché compte une fois (l'API l'assure).
  const many = [imp('a', 'x', 'nodata', ['a', 'x'], false), imp('a', 'y', 'degraded', ['a', 'b', 'y']), imp('a', 'z', 'down', ['a', 'c', 'd', 'z'])]
  const n = depNoteOf('a', many)!
  assert.equal(n.primary.target_id, 'z')
  assert.equal(n.count, 3)
})

test('scénario 6 : flèches dessinées, masquées, et celles du groupe choisi seulement', () => {
  const edges = [edge('1', 'api', 'auth'), edge('2', 'bou', 'api', false), edge('3', 'pay', 'bou')]
  const shown = new Set(['root', 'g-api', 'g-auth', 'g-bou'])
  const all = depArrows(edges, shown, null)
  assert.deepEqual(all.drawn.map(a => [a.fromKey, a.toKey, a.required]), [['g-api', 'g-auth', true], ['g-bou', 'g-api', false]])
  assert.equal(all.hidden, 1, 'le Paiement n\'est pas dessiné')
  const focus = depArrows(edges, shown, 'auth')
  assert.deepEqual(focus.drawn.map(a => a.id), ['1'])
  assert.equal(focus.hidden, 0)
  assert.deepEqual(depArrows([], shown, null), { drawn: [], hidden: 0 }, 'sans dépendance : rien ne change')
})
