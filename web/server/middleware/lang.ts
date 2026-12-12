// Adresses sans langue : « / » et les liens d'avant les langues (/monitors/xxx, /incidents…) vont vers la même page dans la
// langue du visiteur : celle qu'il a choisie (cookie), sinon celle de son navigateur, sinon la langue par défaut réglée dans
// l'administration. L'administration (adresse secrète), l'API et les fichiers ne sont pas concernés.
import { LANG_COOKIE, isLocale, pickLocale } from '#shared/locales'

const PUBLIC_ROOTS = new Set(['', 'domaines', 'domains', 'monitors', 'incidents', 'documentation', 'rapport', 'abonnement', 'a-propos', 'cgu', 'confidentialite', 'mentions-legales'])

export default defineEventHandler(async (event) => {
  if (event.method !== 'GET' && event.method !== 'HEAD') return
  const [path = '/', query = ''] = event.path.split('?') as [string, string?]
  const first = path.split('/')[1] ?? ''
  if (!PUBLIC_ROOTS.has(first)) return

  const cookie = getCookie(event, LANG_COOKIE)
  const lang = isLocale(cookie) ? cookie
    : pickLocale(getRequestHeader(event, 'accept-language'))
      ?? (await readSite(event))?.language
      ?? 'fr'
  const target = `/${isLocale(lang) ? lang : 'fr'}${path === '/' ? '' : path}${query ? `?${query}` : ''}`
  // Pas de cache : la même adresse mène à des langues différentes selon le visiteur.
  setResponseHeader(event, 'Cache-Control', 'no-store')
  setResponseHeader(event, 'Vary', 'Accept-Language, Cookie')
  return sendRedirect(event, target, 302)
})
