// Déconnexion : la session est fermée dans l'API, le cookie est effacé.
export default defineEventHandler(async (event) => {
  requireSameOrigin(event)
  const token = getCookie(event, USER_COOKIE)
  if (token) await callAuth(event, '/api/auth/logout', { method: 'POST', token }).catch(() => null)
  clearUserCookie(event)
  return { user: null }
})
