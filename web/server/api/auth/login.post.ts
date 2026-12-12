// Connexion d'un compte : adresse et mot de passe, vérifiés par l'API. Essais limités par adresse IP, par compte et pour tout le site.
export default defineEventHandler(async (event) => {
  requireSameOrigin(event)
  setResponseHeader(event, 'Cache-Control', 'no-store')
  const body = await readBody(event).catch(() => null)
  const email = typeof body?.email === 'string' ? body.email.slice(0, 254) : ''
  const password = typeof body?.password === 'string' ? body.password.slice(0, 256) : ''
  const ip = clientIp(event)
  const account = email.trim().toLowerCase()
  const wait = Math.max(userLoginByIp.wait(ip), userLoginByAccount.wait(account), userLoginAll.wait('all'))
  if (wait) {
    setResponseHeader(event, 'Retry-After', wait)
    const min = Math.ceil(wait / 60)
    throw createError({ statusCode: 429, statusMessage: `Trop de tentatives. Réessayez dans ${min} minute${min > 1 ? 's' : ''}.` })
  }
  try {
    const res = await callAuth<{ token: string; user: SessionUser }>(event, '/api/auth/login', { method: 'POST', body: { email, password } })
    userLoginByIp.reset(ip)
    userLoginByAccount.reset(account)
    setUserCookie(event, res.token)
    return { user: res.user }
  } catch (err: any) {
    if (err?.statusCode === 401) {
      userLoginByIp.fail(ip)
      userLoginByAccount.fail(account)
      userLoginAll.fail('all')
      await new Promise(resolve => setTimeout(resolve, 500)) // ralentit les essais en rafale
      throw createError({ statusCode: 401, statusMessage: 'Adresse ou mot de passe incorrect.' })
    }
    throw err
  }
})
