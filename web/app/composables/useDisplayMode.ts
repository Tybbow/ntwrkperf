// Affichage de la liste : par domaine ou par groupe. Le choix est dans l'adresse (?affichage=groupes) pour pouvoir partager
// un lien, et le dernier choix est repris (cookie) quand l'adresse n'en porte pas. Sans groupe créé, la page montre les domaines.
// « mes » (Mes sites) : seulement les domaines du compte connecté ; sans compte connecté, la page montre les domaines.
export type DisplayMode = 'domaines' | 'groupes' | 'mes'

export function useDisplayMode() {
  const route = useRoute()
  const router = useRouter()
  const { user } = useUser()
  const saved = useCookie<DisplayMode>('monitoring-affichage', { default: () => 'domaines', maxAge: 60 * 60 * 24 * 365 })
  const mode = computed<DisplayMode>(() => {
    const q = route.query.affichage
    const v = q === 'groupes' || q === 'domaines' || q === 'mes' ? q : saved.value
    if (v === 'mes') return user.value ? 'mes' : 'domaines'
    return v === 'groupes' ? 'groupes' : 'domaines'
  })
  function setMode(v: DisplayMode) {
    saved.value = v
    // En quittant l'affichage par groupe, le filtre d'un groupe reste : on peut aller voir ses domaines.
    router.replace({ query: { ...route.query, affichage: v === 'domaines' ? undefined : v, page: undefined } })
  }
  return { mode, setMode }
}
