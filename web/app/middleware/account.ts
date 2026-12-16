// Pages d'un compte (Mon compte, Mes URL, Mes abonnements) : il faut être connecté. Sans compte, renvoi vers la connexion, dès
// le rendu serveur. Sans réponse de l'API, la page s'affiche et dit qu'elle ne peut pas vérifier la connexion : la session est
// peut-être valide, on n'envoie pas à la connexion.
export default defineNuxtRouteMiddleware(async (to) => {
  const { site } = useSite()
  if (!site.value?.accounts) return
  const { user, unavailable, loadUser } = useUser()
  // Navigation dans le navigateur : la session est relue (elle a pu expirer). Au chargement, le rendu serveur vient de la lire.
  await loadUser(import.meta.client && !useNuxtApp().isHydrating)
  if (user.value || unavailable.value) return
  const rest = to.fullPath.replace(/^\/[a-z]{2}(?=\/|$)/, '') || '/'
  return navigateTo({ path: useLocalePath()('/connexion'), query: { suite: rest } })
})
