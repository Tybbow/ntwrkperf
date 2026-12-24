// sitemap.xml : les pages publiques, et la page de chaque domaine surveillé (mode public seulement ; l'adresse du site
// vient de PUBLIC_URL). Chaque page y figure dans chaque langue, avec ses alternatives (hreflang). Les pages des URL
// (/monitors/…) n'y figurent pas.
import { DEFAULT_LOCALE, LOCALE_CODES } from '#shared/locales'

export default defineEventHandler(async (event) => {
  const base = siteUrl(event)
  const site = await readSite(event)
  if (!base || !site?.presentation) throw createError({ statusCode: 404, statusMessage: 'Introuvable' })

  // Lu comme un visiteur sans compte (X-Visitor) : seulement les domaines publics, jamais ceux des espaces privés. Sans réponse
  // de l'API, une erreur passagère plutôt qu'un sitemap appauvri que les moteurs prendraient pour complet.
  const { apiBase, apiKey } = useRuntimeConfig(event)
  const domains = await $fetch<Array<{ id: string }>>('/api/domains', { baseURL: apiBase, headers: { 'X-API-Key': apiKey, 'X-Visitor': '1', ...requestIdHeader(event) }, timeout: 10000 })
    .catch(() => { throw createError({ statusCode: 503, statusMessage: 'Service momentanément indisponible' }) })
  setResponseHeader(event, 'Content-Type', 'application/xml; charset=utf-8')

  const pages: Array<[string, string]> = [['/', '1.0'], ['/domaines', '0.8'], ['/documentation', '0.7'], ['/rapport', '0.6'], ['/incidents', '0.5'], ['/a-propos', '0.4'], ['/mentions-legales', '0.2'], ['/confidentialite', '0.2'], ['/cgu', '0.2']]
  // Un sitemap compte 50 000 adresses au plus, et chaque page y compte une fois par langue.
  const room = Math.floor(50_000 / LOCALE_CODES.length) - pages.length
  for (const d of domains.slice(0, Math.max(room, 0))) pages.push([`/domains/${d.id}`, '0.6'])
  const xml = (v: string) => v.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
  const loc = (lang: string, p: string) => xml(`${base}/${lang}${p === '/' ? '' : p}`)
  const urls = pages.flatMap(([p, prio]) => {
    const alternates = [...LOCALE_CODES.map(l => `    <xhtml:link rel="alternate" hreflang="${l}" href="${loc(l, p)}"/>`), `    <xhtml:link rel="alternate" hreflang="x-default" href="${loc(DEFAULT_LOCALE, p)}"/>`].join('\n')
    return LOCALE_CODES.map(l => `  <url>\n    <loc>${loc(l, p)}</loc>\n${alternates}\n    <priority>${prio}</priority>\n  </url>`)
  }).join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls}\n</urlset>\n`
})
