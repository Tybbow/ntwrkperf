// Mode privé : il faut être connecté pour voir les pages du site. Les pages de connexion, d'invitation et d'abonnement (liens des mails)
// restent ouvertes. L'espace d'administration (adresse secrète) a sa propre connexion et n'est pas concerné.
const OPEN = new Set(['connexion', 'inscription', 'invitation', 'abonnement'])
// (compte et mes-urls demandent une connexion : ils renvoient eux-mêmes à la page de connexion)

export default defineNuxtRouteMiddleware(async (to) => {
  const name = String(to.name ?? '').split('___')[0] ?? ''
  if (OPEN.has(name) || name === 'espace' || name.startsWith('espace-')) return
  const { isPrivate } = useSite()
  if (!isPrivate.value) return
  const { user, unavailable, loadUser } = useUser()
  await loadUser()
  // API injoignable : on ne sait pas qui est là, on n'envoie pas à la connexion (la session serait peut-être valide). Les données,
  // elles, restent protégées : le serveur web les refuse sans session vérifiée.
  if (unavailable.value || user.value) return
  const localePath = useLocalePath()
  const rest = to.fullPath.replace(/^\/[a-z]{2}(?=\/|$)/, '') || '/'
  return navigateTo({ path: localePath('/connexion'), query: rest !== '/' ? { suite: rest } : {} })
})
