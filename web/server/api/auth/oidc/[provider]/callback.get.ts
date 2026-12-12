// Retour du fournisseur : l'état du cookie doit être celui de l'adresse, puis l'API vérifie l'identité et ouvre la session.
export default defineEventHandler(async (event) => {
  const provider = String(getRouterParam(event, 'provider') ?? '')
  if (!PROVIDERS.includes(provider)) throw createError({ statusCode: 404, statusMessage: 'Introuvable' })
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const { code, state, error } = getQuery(event) as Record<string, string | undefined>
  const cookie = getCookie(event, OIDC_COOKIE)
  deleteCookie(event, OIDC_COOKIE, { path: '/api/auth/oidc' })
  const fail = (why: string) => sendRedirect(event, `/connexion?oidc=${why}`, 302)
  if (error || !code || !state || !cookie || cookie !== state) return fail('failed')
  try {
    const res = await callAuth<{ token: string; next?: string }>(event, '/api/auth/oidc/callback', { method: 'POST', body: { state, code } })
    setUserCookie(event, res.token)
    return sendRedirect(event, res.next || '/mes-urls', 302)
  } catch (e: any) {
    const msg = String(e?.statusMessage ?? '')
    return fail(msg === 'closed' || msg === 'unverified' ? msg : 'failed')
  }
})
