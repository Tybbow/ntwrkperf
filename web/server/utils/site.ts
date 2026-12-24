// Mode du site (présentation ou liste des domaines) et adresse publique, pour robots.txt et sitemap.xml.
import type { H3Event } from 'h3'

interface SiteInfo { presentation: boolean; private?: boolean; domains: number; monitors: number; checks: number; language?: string }

let cache: { at: number; info: SiteInfo | null } | undefined

/** Le mode du site, relu au plus toutes les 15 s. Si l'API ne répond pas, le dernier mode lu reste ; null si aucun n'a pu
 *  être lu (les appelants le traitent comme le mode le plus fermé). Un échec n'est pas gardé : la requête suivante réessaie. */
export async function readSite(event: H3Event): Promise<SiteInfo | null> {
  if (cache && Date.now() - cache.at < 15_000) return cache.info
  const { apiBase, apiKey } = useRuntimeConfig(event)
  const info = await $fetch<SiteInfo>('/api/site', { baseURL: apiBase, headers: { 'X-API-Key': apiKey, ...requestIdHeader(event) }, timeout: 5000 }).catch(() => null)
  if (!info) return cache?.info ?? null
  cache = { at: Date.now(), info }
  return info
}

/** Oublie le mode gardé : après un changement de mode dans l'administration, il compte tout de suite. */
export function forgetSite() {
  cache = undefined
}

/** Adresse publique du site (PUBLIC_URL), sans « / » final ; '' si elle n'est pas renseignée. */
export function siteUrl(event: H3Event): string {
  return String(useRuntimeConfig(event).public.siteUrl ?? '').trim().replace(/\/+$/, '')
}
