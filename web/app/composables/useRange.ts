// Période d'affichage, conservée dans l'URL (?range=24h) pour pouvoir partager un lien.
// L'unité des jours dépend de la langue (7 j, 7 d, 7 T) : `label` est donc lu à l'affichage, pas figé ici.
const DAY = () => tr('range.day')
export const RANGES = [
  { value: '1h', get label() { return '1 h' } },
  { value: '6h', get label() { return '6 h' } },
  { value: '24h', get label() { return '24 h' } },
  { value: '7d', get label() { return `7 ${DAY()}` } },
  { value: '30d', get label() { return `30 ${DAY()}` } },
] as const

export function useRange() {
  const route = useRoute()
  const router = useRouter()
  const range = computed<string>(() => {
    const q = route.query.range
    return typeof q === 'string' && RANGES.some(r => r.value === q) ? q : '24h'
  })
  const label = computed(() => RANGES.find(r => r.value === range.value)?.label ?? range.value)
  function setRange(value: string) {
    router.replace({ query: { ...route.query, range: value === '24h' ? undefined : value } })
  }
  return { range, label, setRange }
}
