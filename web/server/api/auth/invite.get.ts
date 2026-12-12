// L'adresse d'une invitation valide (page « Choisir mon mot de passe »).
export default defineEventHandler(async (event) => {
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const token = String(getQuery(event).token ?? '')
  if (!/^[\w-]{20,100}$/.test(token)) throw createError({ statusCode: 404, statusMessage: 'Invitation inconnue ou périmée.' })
  return callAuth<{ email: string }>(event, '/api/auth/invite', { query: { token } })
})
