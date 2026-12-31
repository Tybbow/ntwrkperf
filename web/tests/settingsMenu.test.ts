// Sommaire des paramètres : six cartes dans l'ordre de lecture, chaque page une seule fois, à la même adresse qu'avant le
// partage de « Système et sécurité », et chaque adresse servie par un fichier de pages/. `npm test`.
import assert from 'node:assert/strict'
import { existsSync, readdirSync } from 'node:fs'
import { test } from 'node:test'
import { settingsLink, settingsMenu, settingsPath } from '../app/utils/adminSettings.ts'

const pages = new URL('../app/pages/[espace]/parametres/', import.meta.url)
const paths = settingsMenu.flatMap(g => g.items.map(i => settingsPath('/gestion', g, i)))

test('paramètres : six cartes, lues ligne par ligne', () => {
  assert.deepEqual(settingsMenu.map(g => g.id), ['surveillance', 'notifications', 'site', 'donnees', 'securite', 'exploitation'])
  assert.deepEqual(settingsMenu.find(g => g.id === 'securite')!.items.map(i => i.slug), ['acces', 'inscription', 'comptes', 'groupes-utilisateurs', 'cles'])
  assert.deepEqual(settingsMenu.find(g => g.id === 'exploitation')!.items.map(i => i.slug), ['utilisation', 'sante', 'journaux', 'version'])
  assert.notEqual(settingsMenu.find(g => g.id === 'exploitation')!.icon, settingsMenu.find(g => g.id === 'securite')!.icon)
})

test('paramètres : les adresses d\'avant restent les mêmes, chaque page une seule fois', () => {
  const before = [
    'surveillance/identifiants', 'surveillance/valeurs-par-defaut', 'surveillance/dns', 'surveillance/proxy',
    'notifications/alertes', 'notifications/alertes-groupes', 'notifications/mail', 'notifications/connecteurs', 'notifications/abonnes',
    'site/mode', 'site/langue', 'site/affichages', 'site/adresse', 'donnees/base', 'donnees/pages',
    'systeme/acces', 'systeme/cles', 'systeme/journaux', 'systeme/inscription', 'systeme/comptes', 'systeme/groupes-utilisateurs',
    'systeme/sante', 'systeme/version',
    'systeme/utilisation', // ajoutée avec l'utilisation de la plateforme
  ].map(p => `/gestion/parametres/${p}`)
  assert.deepEqual([...paths].sort(), [...before].sort())
  assert.equal(new Set(paths).size, paths.length, 'une page en double dans le sommaire')
})

test('paramètres : chaque entrée a son fichier, et chaque fichier son entrée', () => {
  for (const p of paths) {
    const file = new URL(`${p.replace('/gestion/parametres/', '')}.vue`, pages)
    assert.ok(existsSync(file), `pas de page pour ${p}`)
  }
  const files = readdirSync(pages, { withFileTypes: true }).filter(d => d.isDirectory())
    .flatMap(d => readdirSync(new URL(`${d.name}/`, pages)).filter(f => f.endsWith('.vue')).map(f => `/gestion/parametres/${d.name}/${f.slice(0, -4)}`))
  assert.deepEqual(files.sort(), [...paths].sort())
})

// Les liens de diagnostic du tableau de bord suivent le classement des cartes sans le connaître : Santé et Journaux sont dans
// « Exploitation », la base dans « Données », et les trois gardent leur dossier d'adresse.
test('paramètres : les liens de diagnostic du tableau de bord', () => {
  assert.equal(settingsLink('/gestion', 'sante'), '/gestion/parametres/systeme/sante')
  assert.equal(settingsLink('/gestion', 'journaux'), '/gestion/parametres/systeme/journaux')
  assert.equal(settingsLink('/gestion', 'base'), '/gestion/parametres/donnees/base')
  assert.equal(settingsLink('/gestion', 'mode'), '/gestion/parametres/site/mode')
  assert.throws(() => settingsLink('/gestion', 'inconnue'))
})
