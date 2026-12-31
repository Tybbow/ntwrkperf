// Quelles mesures ont des durées comparables : la règle du navigateur est celle de l'API. `npm test`.
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import type { MeasureScope, ScopeChange } from '../app/utils/types.ts'
import { comparable, scopeBefore, scopeOf } from '../app/utils/measureScope.ts'

test('mêmes mesures comparables que l\'API (tableau écrit par internal/model/scope_test.go)', () => {
  type Line = { check: Parameters<typeof comparable>[0]; scope: MeasureScope; origin?: MeasureScope; comparable: boolean }
  const lines = JSON.parse(readFileSync(new URL('./fixtures/scopes.json', import.meta.url), 'utf8')) as Line[]
  assert.ok(lines.length > 90 && lines.some(l => l.comparable) && lines.some(l => !l.comparable))
  for (const l of lines) assert.equal(comparable(l.check, l.scope, l.origin), l.comparable, JSON.stringify(l))
})

test('périmètre d\'une URL : le réglage ne compte que si les redirections sont suivies', () => {
  assert.equal(scopeOf({ follow_redirects: true, measure_scope: 'path' }), 'path')
  assert.equal(scopeOf({ follow_redirects: true, measure_scope: 'final' }), 'final')
  assert.equal(scopeOf({ follow_redirects: false, measure_scope: 'final' }), 'first_response')
})

test('périmètre à un instant : celui du dernier changement d\'avant, sinon celui d\'avant le premier', () => {
  const at = (h: number) => Date.UTC(2026, 11, 30, h)
  const change = (h: number, from: MeasureScope, to: MeasureScope): ScopeChange => ({ at: new Date(at(h)).toISOString(), from, to })
  const changes = [change(10, 'path', 'final'), change(14, 'final', 'path')]
  assert.equal(scopeBefore(at(9), changes, 'path'), 'path')
  assert.equal(scopeBefore(at(10), changes, 'path'), 'path', 'la fin d\'une plage n\'en fait pas partie')
  assert.equal(scopeBefore(at(10) + 1, changes, 'path'), 'final')
  assert.equal(scopeBefore(at(14), changes, 'path'), 'final')
  assert.equal(scopeBefore(at(20), changes, 'path'), 'path')
  assert.equal(scopeBefore(at(20), [], 'final'), 'final')
  assert.equal(scopeBefore(at(20), undefined, 'first_response'), 'first_response')
})
