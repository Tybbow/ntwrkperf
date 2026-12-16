// Déconnexion : la session est fermée dans l'API, puis le cookie est effacé. Si l'API ne peut pas la fermer, le cookie reste et
// l'erreur est renvoyée : la page le dit, au lieu d'annoncer une déconnexion alors que la session est toujours valide.
export default defineEventHandler(async (event) => {
  requireSameOrigin(event)
  const token = getCookie(event, USER_COOKIE)
  if (token) {
    await callAuth(event, '/api/auth/logout', { method: 'POST', token }).catch((err) => {
      if (err?.statusCode !== 401) throw err // 401 : la session était déjà fermée ou expirée, rien à révoquer
    })
  }
  clearUserCookie(event)
  return { user: null }
})
