// Le brouillon d'un groupe dans l'administration : les domaines ajoutés et retirés, jamais la liste complète.
export type GroupDraft = { add: string[]; remove: string[] }

/** Les domaines déplacés par une flèche rejoignent le brouillon (add : vers le groupe). */
export function draftMove(d: GroupDraft | undefined, ids: string[], add: boolean): GroupDraft {
  const others = (list: string[] = []) => list.filter(id => !ids.includes(id))
  return add ? { add: [...others(d?.add), ...ids], remove: others(d?.remove) } : { add: others(d?.add), remove: [...others(d?.remove), ...ids] }
}

/** Le groupe tel que le brouillon le montre. */
export const draftMembers = (saved: string[], d?: GroupDraft) =>
  d ? [...saved.filter(id => !d.remove.includes(id)), ...d.add.filter(id => !saved.includes(id))] : saved

/** Ce qu'il reste à enregistrer, null si rien ne change. */
export function draftChanges(saved: string[], d?: GroupDraft): GroupDraft | null {
  const add = d?.add.filter(id => !saved.includes(id)) ?? []
  const remove = d?.remove.filter(id => saved.includes(id)) ?? []
  return add.length || remove.length ? { add, remove } : null
}
