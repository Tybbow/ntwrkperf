// Ce que la liste des domaines lit selon ce qu'elle affiche : `npm test`. Les comptes réels d'appels, rendu serveur compris, sont
// vérifiés dans un navigateur par scripts/appels-web.mjs (voir docs/vitesse.md).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { listReads } from '../app/utils/listReads.ts'

test('la carte en mode groupes ne lit aucun historique, ni des domaines ni des groupes', () => {
  assert.deepEqual(listReads({ view: 'carte', inGroups: true, groupMode: true }),
    { groupsOverview: true, domainSeries: false, groupSeries: false, p95: false, monitors: true })
})

test('la carte par domaine lit les URL, pas les historiques', () => {
  assert.deepEqual(listReads({ view: 'carte', inGroups: false, groupMode: false }),
    { groupsOverview: false, domainSeries: false, groupSeries: false, p95: false, monitors: true })
})

test('en mode groupes, seuls les historiques des groupes servent', () => {
  for (const view of ['liste', 'grille', 'ruche', 'favicons']) {
    assert.deepEqual(listReads({ view, inGroups: true, groupMode: true }),
      { groupsOverview: true, domainSeries: false, groupSeries: true, p95: false, monitors: false }, view)
  }
})

test('par domaine, les historiques des domaines, sans l\'état des groupes ni les URL', () => {
  for (const view of ['liste', 'grille', 'ruche', 'favicons']) {
    assert.deepEqual(listReads({ view, inGroups: false, groupMode: false }),
      { groupsOverview: false, domainSeries: true, groupSeries: false, p95: true, monitors: false }, view)
  }
})

test('mode groupes sans aucun groupe : la liste des domaines s\'affiche, avec ses historiques', () => {
  assert.deepEqual(listReads({ view: 'liste', inGroups: true, groupMode: false }),
    { groupsOverview: true, domainSeries: true, groupSeries: false, p95: true, monitors: false })
})
