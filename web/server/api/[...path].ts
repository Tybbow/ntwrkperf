// Relais public vers l'API Go (voir utils/relay.ts). Lecture libre, abonnement aux alertes par mail ; tout le reste
// demande la clé d'API dans l'en-tête X-API-Key (scripts). L'interface d'administration passe par son propre relais,
// sous l'adresse secrète de l'espace d'administration.
// Un compte connecté (cookie de session) lit comme un visiteur, et son jeton est transmis à l'API qui limite tout à son périmètre
// en mode privé. En mode privé, un visiteur anonyme ne voit que le mode du site.
export default defineEventHandler(async (event) => {
  const path = getRouterParam(event, 'path') ?? ''
  if ((await checkApiKey(event)) === 'valid') return relay(event, path, 'admin')
  const session = await currentUser(event)
  if (session) {
    // Une écriture doit venir d'une page de ce site, pas d'un autre site qui profiterait du cookie (CSRF).
    if (event.method !== 'GET') requireSameOrigin(event)
    return relay(event, path, 'user', session.token)
  }
  const site = await readSite(event)
  // Mode inconnu (API muette depuis le démarrage) : le plus fermé ; l'API filtre de toute façon selon son propre mode.
  return relay(event, path, !site || site.private ? 'none' : 'public')
})
