// La part des redirections dans une mesure, pour l'infobulle de l'historique. Tout est déjà dans la mesure : rien n'est demandé au
// serveur, et une durée qui n'a pas été enregistrée reste inconnue.
import type { Check } from './types'
import { fmtMs, fmtShare } from './format'
import { stoppedAt } from './phases'

type Measured = Pick<Check, 'total_ms' | 'redirects' | 'redirect_ms' | 'measure_scope'>

/** Les trois durées d'un parcours, sans arrondi ; null : inconnue. Pas de résultat sans redirection suivie, ou si la mesure ne le dit pas. */
export function redirectTimes(c: Measured): { redirect: number | null; last: number | null; path: number | null } | null {
  if (!c.redirects) return null
  const redirect = c.redirect_ms ?? null
  switch (c.measure_scope) {
    case 'path': return { redirect, last: redirect == null ? null : c.total_ms - redirect, path: c.total_ms }
    case 'final': return { redirect, last: c.total_ms, path: redirect == null ? null : c.total_ms + redirect }
    default: return { redirect, last: null, path: null } // périmètre inconnu : rien ne dit ce que couvre total_ms
  }
}

/** Le contenu de l'infobulle : une ligne par durée avec sa part du parcours, puis l'arrêt s'il y en a un, et le périmètre. */
export function redirectSummary(c: Check): { rows: [string, string][]; notes: string[] } | null {
  const d = redirectTimes(c)
  if (!d) return null
  const share = (ms: number | null) => (ms != null && d.path ? `${fmtMs(ms)} (${fmtShare(ms, d.path)})` : fmtMs(ms))
  const stop = stoppedAt(c)
  return {
    rows: [
      [tr('scope.hops', { n: c.redirects }, c.redirects), share(d.redirect)],
      // Sans réponse lue jusqu'au bout, la dernière requête n'est pas « finale » : rien ne dit que le parcours s'arrêtait là.
      [tr(stop || !c.status_code ? 'scope.tip.last' : 'scope.tip.final'), share(d.last)],
      [tr('scope.tip.total'), fmtMs(d.path)],
    ],
    notes: [
      ...(stop ? [tr('scope.tip.stopped', { at: stop })] : []),
      tr('scope.tip.measured', { scope: c.measure_scope ? tr(`scope.short.${c.measure_scope}`) : tr('scope.tip.unknown') }),
    ],
  }
}
