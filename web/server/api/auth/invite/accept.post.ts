// Choix du mot de passe depuis le lien d'invitation : le compte est activé et la session ouverte.
export default defineEventHandler(async (event) => {
  requireSameOrigin(event)
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const body = await readBody(event).catch(() => null)
  const token = typeof body?.token === 'string' ? body.token.slice(0, 100) : ''
  const password = typeof body?.password === 'string' ? body.password.slice(0, 256) : ''
  const display_name = typeof body?.display_name === 'string' ? body.display_name.slice(0, 100) : ''
  const res = await callAuth<{ token: string; user: SessionUser }>(event, '/api/auth/invite/accept', { method: 'POST', body: { token, password, display_name } })
  setUserCookie(event, res.token)
  return { user: res.user }
})
