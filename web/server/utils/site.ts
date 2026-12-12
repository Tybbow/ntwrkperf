// Mode du site (présentation ou liste des domaines) et adresse publique, pour robots.txt et sitemap.xml.
import type { H3Event } from 'h3'

interface SiteInfo { presentation: boolean; private?: boolean; domains: number; monitors: number; checks: number; language?: string }

let cache: { at: number; info: SiteInfo | null } | undefined

/** Le mode du site, relu au plus toutes les 15 s ; null si l'API ne répond pas. */
export async function readSite(event: H3Event): Promise<SiteInfo | null> {
  if (cache && Date.now() - cache.at < 15_000) return cache.info
  const { apiBase, apiKey } = useRuntimeConfig(event)
  const info = await $fetch<SiteInfo>('/api/site', { baseURL: apiBase, headers: { 'X-API-Key': apiKey }, timeout: 5000 }).catch(() => null)
  cache = { at: Date.now(), info }
  return info
}

/** Adresse publique du site (PUBLIC_URL), sans « / » final ; '' si elle n'est pas renseignée. */
export function siteUrl(event: H3Event): string {
  return String(useRuntimeConfig(event).public.siteUrl ?? '').trim().replace(/\/+$/, '')
}
