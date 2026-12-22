// Les périodes proposées dans le bandeau : clé (celle de ?range= et de l'API), durée exacte et rang dans le menu. Source unique :
// le sélecteur, la lecture des données brutes et le choix des courbes s'en servent tous. L'API en accepte d'autres (90 min,
// 365 jours, hier…) pour les scripts : elles ne passent pas par ce menu.
//
// Une période est une durée écoulée : « 24 h » vaut 24 heures, même la nuit d'un changement d'heure.
const MIN = 60_000
const HOUR = 60 * MIN
const DAY = 24 * HOUR

export type RangeUnit = 'min' | 'h' | 'd'
export interface RangeDef { value: string; n: number; unit: RangeUnit; ms: number; main: boolean }

const def = (n: number, unit: RangeUnit, main: boolean): RangeDef => ({
  value: `${n}${unit === 'min' ? 'm' : unit}`, n, unit, ms: n * { min: MIN, h: HOUR, d: DAY }[unit], main,
})

/** Dans l'ordre du menu : les périodes principales, puis les autres. */
export const RANGES: readonly RangeDef[] = [
  def(1, 'h', true), def(6, 'h', true), def(24, 'h', true), def(7, 'd', true), def(30, 'd', true),
  def(15, 'min', false), def(30, 'min', false), def(2, 'h', false), def(4, 'h', false), def(12, 'h', false), def(48, 'h', false),
  def(72, 'h', false), def(14, 'd', false),
]

export const DEFAULT_RANGE = '24h'

/** La période demandée par l'adresse, ou celle par défaut si elle est absente ou inconnue. */
export function rangeOf(query: unknown): RangeDef {
  return RANGES.find(r => r.value === query) ?? RANGES.find(r => r.value === DEFAULT_RANGE)!
}

/** La durée d'une période, en millisecondes. */
export const rangeMs = (value: string): number => rangeOf(value).ms
