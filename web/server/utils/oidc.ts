// Connexion par Google et Microsoft : l'état du départ est gardé dans un cookie, comparé au retour (il lie le retour au navigateur qui est
// parti). L'échange du code et la vérification du jeton d'identité sont faits par l'API.
import type { H3Event } from 'h3'

export const OIDC_COOKIE = 'ntwrkperf_oidc'
export const PROVIDERS = ['google', 'microsoft']

/** L'adresse du site (PUBLIC_URL, sinon celle de la requête) : c'est celle qu'il faut déclarer chez le fournisseur. */
export function oidcRedirect(event: H3Event, provider: string): string {
  const base = siteUrl(event) || getRequestURL(event, { xForwardedHost: true, xForwardedProto: true }).origin
  return `${base}/api/auth/oidc/${provider}/callback`
}
