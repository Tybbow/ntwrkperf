// Le brouillon d'un groupe : seuls les domaines déplacés partent à l'enregistrement.
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { draftChanges, draftMembers, draftMove } from '../app/utils/groupDraft.ts'

test('un domaine que la page ne connaît pas n’est jamais retiré', () => {
  const d = draftMove(undefined, ['b'], true)
  assert.deepEqual(draftChanges(['a', 'invisible'], d), { add: ['b'], remove: [] })
  // Le groupe a changé entre-temps, ailleurs : le nouveau domaine reste, il n'est pas dans les changements.
  assert.deepEqual(draftChanges(['a', 'invisible', 'nouveau'], d), { add: ['b'], remove: [] })
  assert.deepEqual(draftMembers(['a', 'invisible', 'nouveau'], d), ['a', 'invisible', 'nouveau', 'b'])
})

test('un aller-retour n’est plus un changement', () => {
  assert.equal(draftChanges(['a'], draftMove(draftMove(undefined, ['a'], false), ['a'], true)), null)
  assert.equal(draftChanges(['a'], draftMove(draftMove(undefined, ['b'], true), ['b'], false)), null)
  assert.equal(draftChanges(['a']), null)
})

test('les changements se cumulent', () => {
  let d = draftMove(undefined, ['b', 'c'], true)
  d = draftMove(d, ['a'], false)
  d = draftMove(d, ['c'], false)
  assert.deepEqual(draftMembers(['a'], d), ['b'])
  assert.deepEqual(draftChanges(['a'], d), { add: ['b'], remove: ['a'] })
})

test('un changement déjà fait ailleurs ne part pas', () => {
  const d = draftMove(draftMove(undefined, ['b'], true), ['a'], false)
  assert.equal(draftChanges(['b'], d), null)
  assert.deepEqual(draftMembers(['b'], d), ['b'])
})
