// Relais public vers l'API Go (voir utils/relay.ts). Lecture libre, abonnement aux alertes par mail ; tout le reste
// demande la clé d'API dans l'en-tête X-API-Key (scripts). L'interface d'administration passe par son propre relais,
// sous l'adresse secrète de l'espace d'administration.
// La clé personnelle d'un compte passe par le même en-tête : elle lit ce que voit ce compte, et ne fait rien d'autre.
// Un compte connecté (cookie de session) lit comme un visiteur, et son jeton est transmis à l'API qui limite tout à son périmètre
// en mode privé. En mode privé, un visiteur anonyme ne voit que le mode du site.
//
// Le jeton part avec l'appel sans être vérifié d'abord (par /api/auth/me) : l'API le vérifie elle-même à chaque appel. Une page
// faisait ainsi une vérification de plus par appel (huit pour la liste des domaines). Une session fermée ou expirée est refusée
// par l'API : le cookie est alors effacé et l'appel repart en visiteur, comme avant.
export default defineEventHandler(async (event) => {
  const path = getRouterParam(event, 'path') ?? ''
  const key = await checkApiKey(event)
  if (key === 'valid') return relay(event, path, 'admin')
  if (key === 'personal') {
    try {
      return await relay(event, path, 'public', undefined, getHeader(event, 'x-api-key'))
    } catch (err) {
      if ((err as { statusMessage?: string })?.statusMessage === KEY_REFUSED) personalKeyRefused(event)
      throw err
    }
  }
  const token = sessionToken(event)
  if (token) {
    // Une écriture doit venir d'une page de ce site, pas d'un autre site qui profiterait du cookie (CSRF).
    if (event.method !== 'GET') requireSameOrigin(event)
    try {
      return await relay(event, path, 'user', token)
    } catch (err) {
      if (!sessionRefused(err)) throw err
      deleteCookie(event, USER_COOKIE, { path: '/' })
      event.context.userSession = null
    }
  }
  const site = await readSite(event)
  // Mode inconnu (API muette depuis le démarrage) : le plus fermé ; l'API filtre de toute façon selon son propre mode.
  return relay(event, path, !site || site.private ? 'none' : 'public')
})
