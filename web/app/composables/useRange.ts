// Période globale, conservée dans l'URL (?range=7d) pour pouvoir partager un lien. Elle pilote les lectures et les statistiques
// des pages. Sans paramètre (ou avec une valeur inconnue) : 24 h. Les définitions sont dans utils/ranges.ts.
//
// Les libellés dépendent de la langue de la page : lus à l'affichage, jamais figés.
const LONG: Record<RangeUnit, string> = { min: 'range.lastMinutes', h: 'range.lastHours', d: 'range.lastDays' }

/** « 24 h », « 7 j », « 15 min » : dans les titres de colonnes et le sélecteur fermé d'un téléphone. */
export const rangeShort = (r: RangeDef): string => `${r.n}\u00a0${r.unit === 'd' ? tr('range.day') : r.unit}`
/** « 24 dernières heures », « 7 derniers jours » : dans le menu. */
export const rangeLong = (r: RangeDef): string => tr(LONG[r.unit], { n: r.n }, r.n)

export function useRange() {
  const route = useRoute()
  const router = useRouter()
  const current = computed(() => rangeOf(route.query.range))
  const range = computed(() => current.value.value)
  const label = computed(() => rangeShort(current.value))
  // Ce que les liens internes emportent : ouvrir un domaine, une URL ou les incidents ne ramène pas à 24 h.
  const carry = computed<{ range?: string }>(() => (range.value === DEFAULT_RANGE ? {} : { range: range.value }))
  function setRange(value: string) {
    if (value === range.value) return // la période déjà active : ni navigation, ni lecture
    router.replace({ query: { ...route.query, range: value === DEFAULT_RANGE ? undefined : value }, hash: route.hash })
  }
  return { current, range, label, carry, setRange }
}
