// Affichages de la liste des domaines et des groupes. L'administration choisit ceux que le site propose et celui par défaut
// (Paramètres > Site public > Affichages) ; un compte masque ensuite ceux qu'il ne veut pas voir (Mon compte > Affichages).
// Il en reste toujours au moins un.
export type View = 'liste' | 'grille' | 'ruche' | 'favicons' | 'carte'
export const ALL_VIEWS: View[] = ['liste', 'grille', 'ruche', 'favicons', 'carte']
export const isView = (v: unknown): v is View => typeof v === 'string' && (ALL_VIEWS as string[]).includes(v)
export const VIEW_LABEL: Record<View, string> = { liste: 'footer.viewList', grille: 'footer.viewGrid', ruche: 'footer.viewHoneycomb', favicons: 'footer.viewFavicons', carte: 'footer.viewMap' }

export function useViews() {
  const { site } = useSite()
  const { user } = useUser()
  const offered = computed<View[]>(() => {
    const list = (site.value?.views ?? ALL_VIEWS).filter(isView)
    return list.length ? list : ALL_VIEWS
  })
  const hidden = computed(() => new Set((user.value?.hidden_views ?? []).filter(isView)))
  const available = computed<View[]>(() => {
    const list = offered.value.filter(v => !hidden.value.has(v))
    return list.length ? list : offered.value
  })
  const fallback = computed<View>(() => {
    const d = site.value?.default_view
    return isView(d) && available.value.includes(d) ? d : available.value[0]!
  })
  return { offered, available, hidden, fallback }
}
