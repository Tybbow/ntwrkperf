// Groupes rangés en arbre : chaque groupe suivi de ses sous-groupes, avec sa profondeur (0 : premier niveau) et son chemin
// (« Monde › Europe › France »). Trois niveaux au plus (voir model.MaxGroupDepth côté API).
export const MAX_GROUP_DEPTH = 3

export interface TreeItem<G> { group: G; depth: number; path: string[] }

interface Node { id: string; name: string; parent_id?: string | null }

export function groupTree<G extends Node>(groups: readonly G[], compare?: (a: G, b: G) => number): TreeItem<G>[] {
  const ids = new Set(groups.map(g => g.id))
  const children = new Map<string, G[]>()
  const roots: G[] = []
  for (const g of groups) {
    const p = g.parent_id && ids.has(g.parent_id) ? g.parent_id : null
    if (p) children.set(p, [...(children.get(p) ?? []), g])
    else roots.push(g)
  }
  const cmp = compare ?? ((a: G, b: G) => a.name.localeCompare(b.name, undefined, { numeric: true }))
  const out: TreeItem<G>[] = []
  const seen = new Set<string>()
  const visit = (g: G, depth: number, path: string[]) => {
    if (seen.has(g.id) || depth > MAX_GROUP_DEPTH + 2) return // garde-fou contre une boucle
    seen.add(g.id)
    const here = [...path, g.name]
    out.push({ group: g, depth, path: here })
    for (const c of [...(children.get(g.id) ?? [])].sort(cmp)) visit(c, depth + 1, here)
  }
  for (const r of [...roots].sort(cmp)) visit(r, 0, [])
  return out
}

/** Le groupe et tous ses descendants. */
export function descendantsOf<G extends Node>(groups: readonly G[], id: string): Set<string> {
  const out = new Set<string>([id])
  let grew = true
  while (grew) {
    grew = false
    for (const g of groups) {
      if (g.parent_id && out.has(g.parent_id) && !out.has(g.id)) { out.add(g.id); grew = true }
    }
  }
  return out
}

/** Hauteur d'un groupe : 1 sans sous-groupe, 2 avec des sous-groupes sans enfants, etc. */
export function heightOf<G extends Node>(groups: readonly G[], id: string): number {
  const kids = groups.filter(g => g.parent_id === id)
  return 1 + Math.max(0, ...kids.map(k => heightOf(groups, k.id)))
}

/** Les parents possibles d'un groupe : ni lui, ni ses descendants, et sans dépasser trois niveaux en tout. */
export function possibleParents<G extends Node>(groups: readonly G[], id: string | null): TreeItem<G>[] {
  const banned = id ? descendantsOf(groups, id) : new Set<string>()
  const h = id ? heightOf(groups, id) : 1
  return groupTree(groups).filter(it => !banned.has(it.group.id) && it.depth + 1 + h <= MAX_GROUP_DEPTH)
}
