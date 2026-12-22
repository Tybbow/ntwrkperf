// Lecture de l'API depuis le navigateur : la page s'affiche tout de suite, puis les données arrivent.
// `pending` vaut true tant que la première réponse n'est pas là (voir LoadingSpinner).
//
// Plusieurs composants lisent la même adresse (/api/overview : bandeau, barre de gauche et page) et chacun l'actualise.
// Par défaut, une actualisation ANNULE la requête identique encore en cours, ce que le navigateur signale par
// NS_BINDING_ABORTED. Avec `dedupe: 'defer'`, la requête en cours est réutilisée : une seule requête, aucune annulation.
// Ce que les pages passent : l'adresse (texte, ou fonction qui la calcule), la requête (objet ou valeur calculée), le rendu côté
// serveur, le chargement immédiat, l'arrêt de la relecture automatique quand la requête change, et enabled : tant qu'il est faux,
// rien n'est lu (ni chargement, ni changement de requête, ni refresh) ; repasser à vrai ne relit pas tout seul (refresh).
//
// exact : `data` est vide tant que la réponse à la demande actuelle n'est pas là, y compris après une erreur. Sans cela, Nuxt
// garde la réponse de la demande précédente : la disponibilité sur 24 h resterait affichée sous le titre « 7 j ». À utiliser
// pour tout ce qui dépend de la période, dans le navigateur seulement (sans server: true).
type ApiRequest = string | (() => string)
interface ApiOptions {
  query?: MaybeRefOrGetter<Record<string, unknown>>
  server?: boolean
  immediate?: boolean
  watch?: false
  enabled?: MaybeRefOrGetter<boolean>
  exact?: boolean
}

// La demande à laquelle répond chaque réponse reçue par le navigateur.
const answers = new WeakMap<object, string>()
const demand = (url: unknown, query: unknown) => JSON.stringify([url, query ?? {}])
const tagged = async (url: string, options: { query?: unknown }) => {
  const asked = demand(url, options.query) // avant la lecture : la requête de la page peut changer entre-temps
  const value = await $fetch(url, options as Parameters<typeof $fetch>[1])
  if (value && typeof value === 'object') answers.set(value, asked)
  return value
}

export function useApi<T>(request: ApiRequest, options: ApiOptions = {}) {
  const { exact, ...rest } = options
  // Chaque réponse réussie ou en échec date l'indicateur « Mis à jour » (voir LiveStatus).
  const { lastUpdate, failedAt } = useLiveState()
  const hooks = {
    onResponse: ({ response }: { response: Response }) => { if (response.ok) lastUpdate.value = Date.now() },
    onResponseError: () => { failedAt.value = Date.now() },
    onRequestError: () => { failedAt.value = Date.now() },
  }
  // useFetch déduit le type de la réponse de la route ; ici il est donné par l'appelant (T). Pendant le rendu serveur, useFetch
  // garde sa propre lecture (elle transmet le cookie du visiteur).
  const res = useFetch<T>(request, {
    server: false, lazy: true, dedupe: 'defer', ...(import.meta.client ? { $fetch: tagged } : {}), ...hooks, ...rest,
  } as Parameters<typeof useFetch<T>>[1])
  if (!exact) return res
  const wanted = computed(() => demand(toValue(request), toValue(options.query)))
  const data = computed(() => {
    const value = res.data.value as T | undefined
    return value && answers.get(toRaw(value) as object) === wanted.value ? value : undefined
  })
  return { ...res, data } as unknown as typeof res
}
