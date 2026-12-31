// Les deux scripts de rapport (Python et PowerShell) écrivent les mêmes fichiers pour Power BI : `npm test`.
// Mêmes colonnes, dans le même ordre, tirées des mêmes champs de l'API ; et la documentation du rapport décrit ce que le
// code écrit (dont l'en-tête des mesures, produit par l'API : internal/httpapi/export.go).
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

const read = (p: string) => readFileSync(new URL(p, import.meta.url), 'utf8')
const py = read('../app/assets/scripts/rapport_ntwrkperf.py')
const ps = read('../app/assets/scripts/rapport_ntwrkperf.ps1')

// Python : {"cle": source, …} ; « **u » reprend les colonnes de urls.csv. Source normalisée : st["checks"] → st.checks.
function pyColumns(block: string, urls: string[]): Array<[string, string]> {
  const out: Array<[string, string]> = []
  for (const m of block.matchAll(/"(\w+)":\s*([^,}]+)|\*\*u\b/g)) {
    if (m[0] === '**u') urls.forEach(k => out.push([k, `u.${k}`]))
    else out.push([m[1]!, m[2]!.trim().replace(/\[["'](\w+)["']\]|\.get\(["'](\w+)["']\)/g, (_, a, b) => `.${a ?? b}`)])
  }
  return out
}
// PowerShell : cle = $source ; …  since_texte et until_texte sont since et until relus dans le texte JSON (ConvertFrom-Json
// les changerait en heure locale) : la même valeur que st["since"] et st["until"] en Python, décalage du fuseau compris.
function psColumns(block: string): Array<[string, string]> {
  const raw: Record<string, string> = { 'st.since_texte': 'st.since', 'st.until_texte': 'st.until' }
  return [...block.matchAll(/(\w+) = \$([\w.]+)/g)].map(m => [m[1]!, raw[m[2]!] ?? m[2]!])
}
const between = (s: string, from: string, to: string) => {
  const a = s.indexOf(from)
  assert.ok(a >= 0, `introuvable : ${from}`)
  return s.slice(a, s.indexOf(to, a))
}

test('rapport : urls.csv et disponibilite_*.csv ont les mêmes colonnes dans les deux scripts', () => {
  const pyUrls = pyColumns(between(py, 'return [{"domaine_id"', 'for u in'), [])
  const psUrls = psColumns(between(ps, '[pscustomobject][ordered]@{ domaine_id', '}'))
  const urlCols = pyUrls.map(([k]) => k)
  assert.deepEqual(urlCols, psUrls.map(([k]) => k))
  assert.deepEqual(pyUrls.map(([, s]) => s.replace(/^(domaine|d|u)\./, '')), psUrls.map(([, s]) => s.replace(/^(domaine|d|u)\./, '')))

  const pyDispo = pyColumns(between(py, 'return {"debut": st["since"]', '}'), urlCols)
  const psDispo = psColumns(between(ps, 'debut = $st.since_texte', '}'))
  assert.deepEqual(pyDispo.map(([k]) => k), psDispo.map(([k]) => k))
  // Les colonnes tirées des statistiques : même champ de l'API des deux côtés (st.p95_total_ms, …).
  const stats = (cols: Array<[string, string]>) => cols.filter(([, s]) => s.startsWith('st.')).map(([k, s]) => `${k}=${s}`)
  assert.deepEqual(stats(pyDispo), stats(psDispo))
  assert.ok(stats(pyDispo).includes('total_p95_ms=st.p95_total_ms'))
  assert.deepEqual(pyDispo.slice(-3).map(([k, s]) => `${k}=${s}`), ['exclues=st.excluded_checks', 'perimetre=st.measure_scope', 'perimetre_depuis=st.perimetre_depuis'],
    'les colonnes ajoutées sont à la fin : les fichiers déjà écrits gardent leurs positions')
})

test('rapport : la documentation décrit les colonnes écrites', () => {
  const header = between(read('../../internal/httpapi/export.go'), 'var exportHeader = []string{', '}')
  const cols = [...header.matchAll(/"(\w+)"/g)].map(m => m[1]!)
  assert.ok(cols.length > 10)
  for (const doc of ['../app/components/RapportFr.vue', '../app/components/RapportEn.vue']) {
    const text = read(doc)
    for (const c of [...cols, 'domaine_id', 'url_id', 'page_accueil', 'disponibilite_pct', 'total_p95_ms', 'total_moyen_ms'])
      assert.ok(text.includes(c), `${doc} ne cite pas la colonne ${c}`)
  }
})
