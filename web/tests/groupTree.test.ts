// Arbre des groupes : `npm test`.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { groupTree, possibleParents } from '../app/utils/groupTree.ts'

const g = (id: string, name: string, parent_id: string | null = null) => ({ id, name, parent_id })
const groups = [g('a', 'Monde'), g('b', 'Europe', 'a'), g('c', 'France', 'b'), g('d', 'Asie'), g('e', 'Orphelin', 'zzz')]

test('arbre : chaque groupe suivi de ses sous-groupes, avec profondeur et chemin', () => {
  const t = groupTree(groups)
  assert.deepEqual(t.map(x => [x.group.id, x.depth]), [['d', 0], ['a', 0], ['b', 1], ['c', 2], ['e', 0]])
  assert.deepEqual(t.find(x => x.group.id === 'c')?.path, ['Monde', 'Europe', 'France'])
})

test('parents possibles : ni soi, ni ses descendants, trois niveaux au plus', () => {
  assert.deepEqual(possibleParents(groups, 'b').map(x => x.group.id), ['d', 'a', 'e']) // Europe a un sous-groupe : seulement sous un premier niveau
  assert.deepEqual(possibleParents(groups, 'c').map(x => x.group.id), ['d', 'a', 'b', 'e']) // France seule : partout sauf au 3e niveau
  assert.deepEqual(possibleParents(groups, 'a').map(x => x.group.id), []) // Monde a déjà trois niveaux
})
