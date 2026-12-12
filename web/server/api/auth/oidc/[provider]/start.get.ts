// Départ de la connexion par un fournisseur : l'API prépare l'adresse, le visiteur y est envoyé.
export default defineEventHandler(async (event) => {
  const provider = String(getRouterParam(event, 'provider') ?? '')
  if (!PROVIDERS.includes(provider)) throw createError({ statusCode: 404, statusMessage: 'Introuvable' })
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const next = String(getQuery(event).next ?? '').slice(0, 300)
  const res = await callAuth<{ url: string; state: string }>(event, '/api/auth/oidc/start', {
    method: 'POST', body: { provider, redirect_uri: oidcRedirect(event, provider), next },
  })
  setCookie(event, OIDC_COOKIE, res.state, {
    httpOnly: true, sameSite: 'lax', // envoyé au retour du fournisseur (navigation de haut niveau)
    secure: getRequestProtocol(event, { xForwardedProto: true }) === 'https', path: '/api/auth/oidc', maxAge: 600,
  })
  return sendRedirect(event, res.url, 302)
})
