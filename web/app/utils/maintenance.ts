// Maintenance planifiée : dates dans le fuseau d'une règle, description d'une récurrence, messages de l'API traduits.
import type { MaintenanceRule, Occurrence } from './types'

/** La date (« 2027-01-15 ») et l'heure (« 23:30 ») d'un instant dans un fuseau. */
export function zonedParts(iso: string | number | Date, timeZone: string): { date: string; time: string } {
  const p = Object.fromEntries(new Intl.DateTimeFormat('en-GB', {
    timeZone, year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(iso)).map(x => [x.type, x.value]))
  return { date: `${p.year}-${p.month}-${p.day}`, time: `${p.hour}:${p.minute}` }
}

/** Un instant tel qu'on le lit dans le fuseau de la règle : « ven. 15 janv. 2027, 23:30 ». */
export function fmtZoned(iso: string, timeZone: string): string {
  return new Intl.DateTimeFormat(langTag(), {
    timeZone, weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
  }).format(new Date(iso))
}

/** Une durée en minutes : « 45 min », « 1 h 30 min », « 2 j ». */
export function fmtMinutes(total: number): string {
  const d = Math.floor(total / 1440), h = Math.floor((total % 1440) / 60), m = total % 60
  return [d ? `${d} ${tr('unit.d')}` : '', h ? `${h} ${tr('unit.h')}` : '', m || (!d && !h) ? `${m} ${tr('unit.min')}` : ''].filter(Boolean).join(' ')
}

/** Le nom d'un jour de la semaine (1 : lundi) dans la langue de la page. */
export function weekdayName(n: number, style: 'long' | 'short' = 'long'): string {
  return new Intl.DateTimeFormat(langTag(), { weekday: style, timeZone: 'UTC' }).format(new Date(Date.UTC(2024, 0, n))) // le 1er janvier 2024 est un lundi
}

/** La règle en une phrase : « Chaque dimanche à 02:00, pendant 1 h ». */
export function ruleText(r: MaintenanceRule): string {
  const time = r.time
  let when: string
  if (r.kind === 'once') when = tr('maint.rule.once', { date: dateText(r.date), time })
  else if (r.kind === 'daily') when = tr('maint.rule.daily', { time })
  else if (r.kind === 'weekly') {
    const days = new Intl.ListFormat(langTag()).format([...(r.weekdays ?? [])].sort().map(d => weekdayName(d)))
    when = tr('maint.rule.weekly', { days, time })
  } else if (r.day) when = tr('maint.rule.monthDay', { day: r.day, time })
  else when = tr('maint.rule.monthRank', { rank: tr(`maint.rank.${r.rank === -1 ? 'last' : r.rank}`), weekday: weekdayName(r.weekday ?? 1), time })
  const end = r.until ? tr('maint.rule.until', { date: dateText(r.until) }) : r.count && r.kind !== 'once' ? tr('maint.rule.count', { n: r.count }, r.count) : ''
  return [when, tr('maint.rule.during', { duration: fmtMinutes(r.duration_minutes) }), end].filter(Boolean).join(', ')
}

function dateText(date: string): string {
  return new Intl.DateTimeFormat(langTag(), { timeZone: 'UTC', day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(`${date}T00:00:00Z`))
}

/** L'état d'une occurrence de l'historique. */
export function occurrenceState(o: Occurrence, now: number): 'skipped' | 'cancelled' | 'running' | 'stopped' | 'done' {
  if (o.status !== 'planned') return o.status
  if (o.ended_at) return 'stopped'
  return Date.parse(o.ends_at) > now ? 'running' : 'done'
}

// Les refus de l'API sont en français : reconnus ici, ils s'affichent dans la langue de la page.
const REFUSALS: Array<[RegExp, string]> = [
  [/^la fin doit suivre le début$/, 'order'],
  [/^la date ou l'heure de fin n'existe pas$/, 'endMissing'],
  [/^la durée doit être comprise/, 'duration'],
  [/^la série se termine avant de commencer$/, 'until'],
  [/^le nombre d'occurrences/, 'count'],
  [/^choisissez au moins un jour/, 'weekdays'],
  [/^choisissez un jour du mois/, 'monthday'],
  [/^une maintenance ne peut pas commencer dans le passé$/, 'past'],
  [/^une série ne peut pas commencer dans le passé$/, 'past'],
  [/^cette règle ne donne aucune occurrence/, 'none'],
  [/^fuseau horaire inconnu$/, 'timezone'],
  [/^donnez un nom/, 'name'],
  [/^cette occurrence a commencé/, 'started'],
  [/^aucune intervention en cours$/, 'notRunning'],
  [/^cette occurrence n'existe pas$/, 'gone'],
]

export function maintenanceError(message: string): string {
  const missing = message.match(/^cette heure n'existe pas ce jour-là.*première heure possible (\d\d:\d\d)$/)
  if (missing) return tr('maint.err.hour', { time: missing[1] })
  const known = REFUSALS.find(([re]) => re.test(message))
  return known ? tr(`maint.err.${known[1]}`) : message
}
