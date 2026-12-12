// Inscription par adresse mail : un lien est envoyé, qui sert à choisir le mot de passe. Limitée par adresse IP (5 par heure) : la route
// envoie un mail à n'importe quelle adresse. La réponse ne dit pas si l'adresse avait déjà un compte.
const byIp = new FailureLimiter(5, 60 * 60_000)

export default defineEventHandler(async (event) => {
  requireSameOrigin(event)
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const ip = clientIp(event)
  const wait = byIp.wait(ip)
  if (wait) {
    setResponseHeader(event, 'Retry-After', wait)
    throw createError({ statusCode: 429, statusMessage: 'Trop de demandes. Réessayez plus tard.' })
  }
  const body = await readBody(event).catch(() => null)
  const email = typeof body?.email === 'string' ? body.email.slice(0, 254) : ''
  byIp.fail(ip) // chaque demande compte, réussie ou non
  return callAuth<{ ok: boolean }>(event, '/api/auth/register', { method: 'POST', body: { email } })
})
