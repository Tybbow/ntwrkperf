// Affichages de la liste des domaines et des groupes. L'administration choisit ceux que le site propose et celui par défaut
// (Paramètres > Site > Affichages) ; chacun masque ensuite ceux qu'il ne veut pas voir, dans son navigateur (cookie
// monitoring-vues-masquees). Il en reste toujours au moins un.
export type View = 'liste' | 'grille' | 'ruche' | 'favicons' | 'carte'
export const ALL_VIEWS: View[] = ['liste', 'grille', 'ruche', 'favicons', 'carte']
export const isView = (v: unknown): v is View => typeof v === 'string' && (ALL_VIEWS as string[]).includes(v)

export function useViews() {
  const { site } = useSite()
  const hiddenCookie = useCookie<string>('monitoring-vues-masquees', { default: () => '', maxAge: 60 * 60 * 24 * 365 })
  const offered = computed<View[]>(() => {
    const list = (site.value?.views ?? ALL_VIEWS).filter(isView)
    return list.length ? list : ALL_VIEWS
  })
  const hidden = computed(() => new Set(hiddenCookie.value.split(',').filter(isView)))
  const available = computed<View[]>(() => {
    const list = offered.value.filter(v => !hidden.value.has(v))
    return list.length ? list : offered.value
  })
  const fallback = computed<View>(() => {
    const d = site.value?.default_view
    return isView(d) && available.value.includes(d) ? d : available.value[0]!
  })
  /** Montrer ou masquer un affichage pour ce navigateur. Le dernier affichage visible ne se masque pas. */
  function setShown(v: View, shown: boolean) {
    const next = new Set(hidden.value)
    if (shown) next.delete(v)
    else if (offered.value.filter(x => !next.has(x) && x !== v).length > 0) next.add(v)
    hiddenCookie.value = [...next].join(',')
  }
  return { offered, available, hidden, fallback, setShown }
}
