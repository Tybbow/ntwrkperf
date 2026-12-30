import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

// La documentation et le rapport existent en deux versions écrites à la main (français, anglais) : elles doivent garder la même
// structure, sinon l'une des deux perd une section sans que personne ne le voie.
const read = (name: string) => readFileSync(new URL(`../app/${name}`, import.meta.url), 'utf8')
const sections = (code: string) => [...code.matchAll(/<section id="([^"]+)"/g)].map(m => m[1])
const count = (code: string, tag: string) => (code.match(new RegExp(`<${tag}[ >]`, 'g')) ?? []).length

for (const [fr, en] of [['components/DocumentationFr.vue', 'components/DocumentationEn.vue'], ['components/RapportFr.vue', 'components/RapportEn.vue']] as const) {
  test(`${en} suit la structure de ${fr}`, () => {
    const a = read(fr), b = read(en)
    assert.deepEqual(sections(b), sections(a), 'mêmes sections, dans le même ordre')
    for (const tag of ['h2', 'h3', 'table', 'pre', 'CodeBlock', 'dt']) assert.equal(count(b, tag), count(a, tag), `nombre de <${tag}>`)
  })
}

test('documentation : les mêmes appels d\'API dans les deux langues', () => {
  const calls = (code: string) => [...code.matchAll(/(?:path|call): '([^']+)'/g)].map(m => m[1])
  assert.deepEqual(calls(read('components/DocumentationEn.vue')), calls(read('components/DocumentationFr.vue')))
})

test('pages légales : une version française et une version anglaise', () => {
  for (const page of ['cgu', 'confidentialite', 'mentions-legales']) {
    const code = read(`pages/${page}.vue`)
    assert.equal(count(code, 'LegalDoc'), 2, `${page} : deux LegalDoc`)
    assert.match(code, /<LegalDoc v-if="french"/)
    assert.match(code, /<LegalDoc v-else/)
    const [fr, en] = code.split('<LegalDoc v-else')
    assert.equal(count(en!, 'section'), count(fr!, 'section'), `${page} : mêmes sections`)
  }
})

test('documentation et rapport : choix de la langue dans la page', () => {
  const rapport = read('pages/rapport.vue')
  assert.ok(rapport.includes('<RapportFr />') && rapport.includes('<RapportEn />'))
  // La documentation : une page par sujet dans les langues reprises (tests/documentation.test.ts), l'ancienne page ailleurs.
  const documentation = read('pages/documentation/index.vue')
  assert.ok(documentation.includes('<LazyDocumentationEn />'))
  for (const code of [rapport, documentation]) assert.ok(code.includes("t('doc.englishOnly')"), 'phrase pour l\'allemand, l\'espagnol et le portugais')
})
