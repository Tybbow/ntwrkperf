// Affichage de la liste : par domaine, par groupe, ou « perso » (les sites du compte connecté). Le choix est dans l'adresse
// (?affichage=groupes ou ?affichage=perso) pour pouvoir partager un lien, et le dernier choix est repris (cookie) quand l'adresse
// n'en porte pas. Sans groupe créé, la page montre les domaines.
// « perso » : seulement les domaines des espaces du compte, et, case cochée (?abonnements=1), ceux auxquels il est abonné. Tant
// qu'on ne sait pas qui est connecté, le choix reste « perso » : la page attend au lieu d'afficher les domaines un instant. Sans
// compte connecté, la page montre ensuite les domaines. L'ancien mot « mes » (adresses déjà partagées) vaut « perso ».
export type DisplayMode = 'domaines' | 'groupes' | 'perso'

const asMode = (v: unknown): DisplayMode | null => (v === 'groupes' || v === 'domaines' || v === 'perso' ? v : v === 'mes' ? 'perso' : null)

export function useDisplayMode() {
  const route = useRoute()
  const router = useRouter()
  const { user, loaded } = useUser()
  const { site } = useSite()
  const saved = useCookie<string>('monitoring-affichage', { default: () => 'domaines', maxAge: 60 * 60 * 24 * 365 })
  const mode = computed<DisplayMode>(() => {
    const v = asMode(route.query.affichage) ?? asMode(saved.value) ?? 'domaines'
    // Sans comptes activés, ou une fois connu l'absence de compte connecté : les domaines.
    return v === 'perso' && (!site.value?.accounts || (loaded.value && !user.value)) ? 'domaines' : v
  })
  function setMode(v: DisplayMode) {
    saved.value = v
    // En quittant l'affichage par groupe, le filtre d'un groupe reste : on peut aller voir ses domaines.
    router.replace({ query: { ...route.query, affichage: v === 'domaines' ? undefined : v, abonnements: v === 'perso' ? route.query.abonnements : undefined, page: undefined } })
  }
  // « Y compris mes abonnements » (affichage perso) : repris du cookie quand l'adresse n'en porte pas.
  const savedSubs = useCookie<string>('monitoring-perso-abonnements', { default: () => '0', maxAge: 60 * 60 * 24 * 365 })
  const withSubs = computed(() => (route.query.abonnements === '1' ? true : route.query.abonnements === '0' ? false : savedSubs.value === '1'))
  function setWithSubs(on: boolean) {
    savedSubs.value = on ? '1' : '0'
    router.replace({ query: { ...route.query, abonnements: on ? '1' : undefined, page: undefined } })
  }
  return { mode, setMode, withSubs, setWithSubs }
}
