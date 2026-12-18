// Lecture de l'API depuis le navigateur : la page s'affiche tout de suite, puis les données arrivent.
// `pending` vaut true tant que la première réponse n'est pas là (voir LoadingSpinner).
//
// Plusieurs composants lisent la même adresse (/api/overview : bandeau, barre de gauche et page) et chacun l'actualise.
// Par défaut, une actualisation ANNULE la requête identique encore en cours, ce que le navigateur signale par
// NS_BINDING_ABORTED. Avec `dedupe: 'defer'`, la requête en cours est réutilisée : une seule requête, aucune annulation.
// Ce que les pages passent : l'adresse (texte, ou fonction qui la calcule), la requête (objet ou valeur calculée), le rendu côté
// serveur, le chargement immédiat, l'arrêt de la relecture automatique quand la requête change, et enabled : tant qu'il est faux,
// rien n'est lu (ni chargement, ni changement de requête, ni refresh) ; repasser à vrai ne relit pas tout seul (refresh).
type ApiRequest = string | (() => string)
interface ApiOptions {
  query?: MaybeRefOrGetter<Record<string, unknown>>
  server?: boolean
  immediate?: boolean
  watch?: false
  enabled?: MaybeRefOrGetter<boolean>
}

export function useApi<T>(request: ApiRequest, options: ApiOptions = {}) {
  // Chaque réponse réussie ou en échec date l'indicateur « Mis à jour » (voir LiveStatus).
  const { lastUpdate, failedAt } = useLiveState()
  const hooks = {
    onResponse: ({ response }: { response: Response }) => { if (response.ok) lastUpdate.value = Date.now() },
    onResponseError: () => { failedAt.value = Date.now() },
    onRequestError: () => { failedAt.value = Date.now() },
  }
  // useFetch déduit le type de la réponse de la route ; ici il est donné par l'appelant (T).
  return useFetch<T>(request, { server: false, lazy: true, dedupe: 'defer', ...hooks, ...options } as Parameters<typeof useFetch<T>>[1])
}
