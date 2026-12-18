// Contrat entre l'API Go et les types TypeScript de l'interface : `npm test`.
// Les réponses de référence viennent de Go (internal/model/contract_test.go, fichier fixtures/contracts.json). Pour chacune :
// chaque champ envoyé est déclaré dans le type TypeScript, chaque champ obligatoire du type est envoyé, une valeur nulle est
// permise par le type (« | null »), et le type de base (nombre, texte, booléen) correspond. Absent (champ optionnel), null
// (inconnu) et zéro restent trois choses différentes.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'

interface Field { optional: boolean; type: string }
type Iface = Map<string, Field>

function parseInterfaces(...files: string[]): Map<string, Iface> {
  const out = new Map<string, Iface>()
  for (const file of files) {
    const src = readFileSync(new URL(file, import.meta.url), 'utf8')
    for (const m of src.matchAll(/export interface (\w+)(?: extends ([\w, ]+))? \{([\s\S]*?)\n?\}\n/g)) {
      const fields: Iface = new Map(m[2] ? m[2].split(',').flatMap(base => [...(out.get(base.trim()) ?? new Map())]) : [])
      // Un champ par ligne (ou séparés par « ; » sur une ligne) ; les commentaires sont retirés. Les types en ligne ({ … }[])
      // ne sont pas détaillés : seul leur nom de champ compte.
      const body = m[3]!.replace(/\/\/.*$/gm, '').replace(/\{[^{}]*\}/g, 'object')
      for (const part of body.split(/[\n;]/)) {
        const f = part.trim().match(/^(\w+)(\?)?:\s*(.+)$/)
        if (f) fields.set(f[1]!, { optional: !!f[2], type: f[3]!.trim() })
      }
      out.set(m[1]!, fields)
    }
  }
  return out
}

const ifaces = parseInterfaces('../app/utils/types.ts', '../app/utils/tlsTone.ts')
const fixtures = JSON.parse(readFileSync(new URL('./fixtures/contracts.json', import.meta.url), 'utf8')) as Record<string, { type: string; value: Record<string, unknown> }>

function check(value: Record<string, unknown>, typeName: string, path: string, problems: string[]) {
  const iface = ifaces.get(typeName)
  if (!iface) { problems.push(`${path} : type ${typeName} introuvable dans types.ts`); return }
  for (const [k, v] of Object.entries(value)) {
    const f = iface.get(k)
    if (!f) { problems.push(`${path}.${k} : envoyé par l'API, absent du type ${typeName}`); continue }
    const parts = f.type.split('|').map(s => s.trim())
    if (v === null) {
      if (!parts.includes('null')) problems.push(`${path}.${k} : null envoyé, le type ${typeName} ne l'accepte pas (${f.type})`)
      continue
    }
    const base = parts.filter(p => p !== 'null' && p !== 'undefined')
    const kind = Array.isArray(v) ? 'array' : typeof v
    if (base.length === 1) {
      const t = base[0]!
      if (['string', 'number', 'boolean'].includes(t) && kind !== t) problems.push(`${path}.${k} : ${kind} envoyé, ${t} attendu`)
      else if (ifaces.has(t) && kind === 'object') check(v as Record<string, unknown>, t, `${path}.${k}`, problems)
    }
  }
  for (const [k, f] of iface) {
    if (!f.optional && !(k in value)) problems.push(`${path}.${k} : obligatoire dans ${typeName}, absent de la réponse`)
  }
}

test('contrats : les réponses de l\'API correspondent aux types TypeScript', () => {
  assert.ok(Object.keys(fixtures).length >= 10)
  const problems: string[] = []
  for (const [name, f] of Object.entries(fixtures)) check(f.value, f.type, name, problems)
  assert.deepEqual(problems, [])
})

test('contrats : le test voit bien un écart', () => {
  const problems: string[] = []
  check({ ...fixtures.stats_empty!.value, nouveau_champ: 1, checks: 'x' }, 'Stats', 'essai', problems)
  check({ worst: '', findings: 0 }, 'TlsSum', 'essai_tls', problems)
  assert.ok(problems.some(p => p.includes('nouveau_champ')))
  assert.ok(problems.some(p => p.includes('checks : string envoyé')))
  assert.equal(problems.length, 2, problems.join('\n'))
})
