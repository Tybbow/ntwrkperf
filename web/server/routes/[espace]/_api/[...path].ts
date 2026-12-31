// API de l'espace d'administration : /<ADMIN_PATH>/_api/…
// L'adresse secrète est la première protection (une autre adresse reçoit un 404 comme n'importe quelle page inconnue),
// le mot de passe la seconde. Tout, sauf la connexion, demande une session ouverte ; une écriture doit en plus venir
// d'une page de ce site.
export default defineEventHandler(async (event) => {
  const cfg = await adminConfig(event)
  if (!cfg || getRouterParam(event, 'espace') !== cfg.path) throw createError({ statusCode: 404, statusMessage: 'Introuvable' })
  setResponseHeaders(event, { 'Cache-Control': 'no-store', 'X-Robots-Tag': 'noindex, nofollow' })

  const path = getRouterParam(event, 'path') ?? ''
  const method = event.method
  if (method !== 'GET' && !sameOrigin(event)) throw createError({ statusCode: 403, statusMessage: 'Requête refusée.' })

  if (method === 'GET' && path === 'session') return { authenticated: await hasSession(event, cfg) }
  if (method === 'POST' && path === 'login') return login(event, cfg)
  if (method === 'POST' && path === 'logout') {
    await closeSession(event, cfg)
    return { authenticated: false }
  }
  if (!(await hasSession(event, cfg))) throw createError({ statusCode: 401, statusMessage: 'Session expirée : reconnectez-vous.' })
  const out = await relay(event, path, 'admin')
  if (method === 'GET' && path === 'monitors') hideSecrets(path, out) // la liste n'en a pas besoin : ils se lisent URL par URL
  // La santé de la plateforme : le serveur web y ajoute ce que lui seul sait (les appels qu'il n'a pas pu transmettre).
  if (method === 'GET' && path === 'admin/platform' && out && typeof out === 'object') {
    const web = webTelemetry()
    const o = out as { components?: unknown[]; web?: unknown }
    o.web = web
    if (Array.isArray(o.components)) o.components.push(web.component)
  }
  if (method === 'PUT' && path === 'settings/site') forgetSite() // le nouveau mode compte tout de suite pour ce serveur web
  return out
})
