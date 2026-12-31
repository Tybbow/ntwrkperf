// Le périmètre d'une mesure, pour ce que le navigateur calcule lui-même : statistiques d'une plage du graphique, seuils d'une ligne.
// Mêmes règles que internal/model/scope.go, d'où viennent les cas de tests/measureScope.test.ts.
import type { Check, MeasureScope, Monitor, ScopeChange } from './types'

/** Le périmètre que l'URL applique à ses prochaines mesures. */
export function scopeOf(m: Pick<Monitor, 'follow_redirects' | 'measure_scope'>): MeasureScope {
  if (!m.follow_redirects) return 'first_response'
  return m.measure_scope === 'final' ? 'final' : 'path'
}

type Scoped = Pick<Check, 'measure_scope' | 'redirects' | 'redirect_ignored'>

/** Les durées de cette mesure couvrent-elles la même chose que celles du périmètre `scope` ? `origin` : voir Monitor.scope_origin. */
export function comparable(c: Scoped, scope: MeasureScope, origin: MeasureScope | undefined): boolean {
  if (!origin) return true // l'URL n'a jamais changé de périmètre
  if (!c.measure_scope || c.redirects == null) return origin === scope // non enregistré : le périmètre d'avant le premier changement
  if (c.redirects === 0 && !c.redirect_ignored) return true // aucune redirection demandée : la même durée dans tous les périmètres
  return c.measure_scope === scope
}

/** Le périmètre des durées à l'instant `end` (exclu) : celui du dernier changement d'avant, sinon celui d'avant le premier. */
export function scopeBefore(end: number, changes: readonly ScopeChange[] | undefined, current: MeasureScope): MeasureScope {
  if (!changes?.length) return current
  return changes.findLast(c => Date.parse(c.at) < end)?.to ?? changes[0]!.from
}
