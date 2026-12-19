// Santé de la plateforme : le motif, l'âge des données et la recommandation d'un composant s'affichaient collés
// (« Dernier passage de “Cumuls” en échec.données d'il y a 3 sPiste : … »). Le composant PlatformWhy les rend sur trois
// lignes séparées. Ce test compile le vrai composant (compilateur Vue), le rend côté serveur pour les huit combinaisons de
// présence, et vérifie le texte, l'ordre et la séparation des lignes. `npm test`.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { stripTypeScriptTypes } from 'node:module'
import { test } from 'node:test'
import { compileScript, parse } from '@vue/compiler-sfc'
import { createSSRApp, type Component } from 'vue'
import { renderToString } from 'vue/server-renderer'

const g = globalThis as unknown as { langTag: () => string, tr: (k: string) => string }
g.langTag = () => 'fr-FR'
g.tr = (k: string) => k
const { fmtSeconds } = await import('../app/utils/format.ts')

const src = readFileSync(new URL('../app/components/PlatformWhy.vue', import.meta.url), 'utf8')
const { descriptor } = parse(src)
const compiled = compileScript(descriptor, { id: 'platform-why', inlineTemplate: true })
const code = stripTypeScriptTypes(compiled.content).replace(/from ['"]vue['"]/g, `from '${import.meta.resolve('vue')}'`)
const PlatformWhy = (await import(`data:text/javascript,${encodeURIComponent(code)}`)).default as Component

// Les lignes rendues, dans l'ordre : [classe, texte]. Tout texte hors d'une ligne fait échouer le test.
async function lines(props: { reason?: string, age?: string, hint?: string }) {
  const html = await renderToString(createSSRApp(PlatformWhy, props))
  assert.match(html, /^<span class="cwhy">.*<\/span>$/s)
  const inner = html.slice('<span class="cwhy">'.length, -'</span>'.length)
  const found = [...inner.matchAll(/<span class="(line[^"]*)">([^<]*)<\/span>/g)].map(m => [m[1]!, m[2]!])
  assert.equal(inner.replace(/<span class="line[^"]*">[^<]*<\/span>/g, '').replace(/<!--[^>]*-->/g, '').trim(), '', `texte hors d'une ligne : ${html}`)
  for (const [, text] of found) assert.notEqual(text.trim(), '', 'ligne vide')
  return found
}

// Les textes français de la capture (fr.json), interpolés comme vue-i18n, avec le pluriel du français (0, 1, plusieurs).
const fr = JSON.parse(readFileSync(new URL('../i18n/locales/fr.json', import.meta.url), 'utf8'))
function msg(key: string, params: Record<string, string | number> = {}, n?: number): string {
  let s = key.split('.').reduce((o, k) => o[k], fr) as unknown as string
  const forms = s.split(' | ')
  if (n != null && forms.length > 1) s = forms.length === 2 ? forms[n < 2 ? 0 : 1]! : forms[n === 0 ? 0 : n === 1 ? 1 : 2]!
  return s.replace(/\{(\w+)\}/g, (_, k) => String(params[k]))
}

const reason = msg('adx.sante.reason.task_failed', { task: msg('adx.sante.task.rollup') })
const age = (s: number) => msg('adx.sante.age', { age: fmtSeconds(s) })
const hint = msg('adx.sante.hint.task_logs')

test('santé : le cas de la capture donne trois lignes distinctes, dans l\'ordre motif, âge, recommandation', async () => {
  assert.deepEqual(await lines({ reason, age: age(3), hint }), [
    ['line', 'La dernière exécution de la tâche «\u00a0Cumuls\u00a0» a échoué.'],
    ['line note', 'Données mises à jour il y a 3\u00a0s'],
    ['line hint', 'Consultez les journaux du service de collecte (docker compose logs checker) pour cette tâche.'],
  ])
})

test('santé : les huit combinaisons de présence, âge de zéro seconde compris', async () => {
  const parts = { reason: ['line', reason], age: ['line note', age(0)], hint: ['line hint', hint] } as const
  for (let mask = 0; mask < 8; mask++) {
    const props: Record<string, string> = {}
    const want: string[][] = []
    for (const [i, k] of (['reason', 'age', 'hint'] as const).entries()) {
      if (mask & (1 << i)) { props[k] = parts[k][1]; want.push([...parts[k]]) }
    }
    assert.deepEqual(await lines(props), want, `combinaison ${mask.toString(2).padStart(3, '0')}`)
  }
  assert.equal(age(0), 'Données mises à jour il y a 0\u00a0s', 'un âge nul s\'affiche')
})

test('santé : chaque information est un bloc (une ligne à l\'écran et à la copie)', () => {
  const css = descriptor.styles.map(s => s.content).join('\n')
  assert.match(css, /\.cwhy\s*\{[^}]*display:\s*grid/)
  assert.match(css, /\.line\s*\{[^}]*display:\s*block/)
})

test('santé : les recommandations sont des phrases autonomes et les pluriels sont choisis par le nombre', () => {
  for (const [k, v] of Object.entries(fr.adx.sante.hint as Record<string, string>)) {
    assert.match(v, /^[A-ZÀ-Ý]/, `${k} : majuscule initiale`)
    assert.match(v, /\.$/, `${k} : point final`)
  }
  assert.equal(msg('adx.sante.reason.timeouts', { count: '1' }, 1), 'Une requête a dépassé le délai imparti.')
  assert.equal(msg('adx.sante.reason.timeouts', { count: '3' }, 3), '3 requêtes ont dépassé le délai imparti.')
  assert.equal(msg('adx.sante.reason.timeouts', { count: '0' }, 0), 'Aucune requête n’a dépassé le délai imparti.')
})
