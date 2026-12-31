// Un secret enregistré ne sert que pour le compte où il a été saisi : l'API refuse de le reprendre pour un autre (SameAccount dans
// internal/proxy et internal/mail, Merge dans internal/channel). Les formulaires suivent la même règle pour demander la saisie avant
// l'envoi.
import type { ChannelKind } from './types'

/** Même protocole, même hôte, même port et même identifiant. */
export function sameProxyAccount(a: { url?: string; user?: string }, b: { url?: string; user?: string }): boolean {
  const origin = proxyOrigin(a.url)
  return origin !== '' && origin === proxyOrigin(b.url) && (a.user ?? '').trim() === (b.user ?? '').trim()
}

function proxyOrigin(raw = ''): string {
  try {
    return new URL(raw.trim()).origin // en minuscules, sans le port par défaut
  } catch {
    return ''
  }
}

/** Même serveur, même port (il décide du chiffrement) et même identifiant. */
export function sameMailAccount(a: { host: string; port: number | string; user: string }, b: { host: string; port: number | string; user: string }): boolean {
  return a.host.trim().toLowerCase() === b.host.trim().toLowerCase()
    && (Number(a.port) || 465) === (Number(b.port) || 465)
    && a.user.trim() === b.user.trim()
}

type ConnectorTarget = Record<'url' | 'user' | 'chat_id' | 'project' | 'table', string>

const TARGET_FIELDS: Partial<Record<ChannelKind, readonly (keyof ConnectorTarget)[]>> = {
  webhook: ['url'], ntfy: ['url'], telegram: ['chat_id'], jira: ['url', 'user', 'project'], servicenow: ['url', 'user', 'table'],
}

/**
 * La modification d'un connecteur change-t-elle sa destination ou son compte ? L'API ne renvoie pas ces valeurs : un champ rempli vaut
 * pour un changement, un champ vide garde la valeur enregistrée.
 */
export function connectorMoved(kind: ChannelKind, draft: ConnectorTarget): boolean {
  return (TARGET_FIELDS[kind] ?? []).some(f => draft[f].trim() !== '')
}
