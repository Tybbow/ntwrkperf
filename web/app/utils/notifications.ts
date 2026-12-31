// Les notifications du site : les incidents d'URL et de groupe, avec leur état lu / supprimé gardé dans ce navigateur (localStorage).
// Partagé par la cloche et la page Notifications.
import type { GroupIncident, Incident } from '~/utils/types'

export const READ_KEY = 'monitoring-notifications-lues'
export const GONE_KEY = 'monitoring-notifications-supprimees'
export const BASE_KEY = 'monitoring-notifications-depuis' // première visite de la page : ce qui est résolu et plus ancien compte comme lu
export const PUBLIC_KEY = 'monitoring-notifications-public' // « Aussi tout ce qui est public » : oui par défaut
export const CHANGE_EVENT = 'monitoring-notifications-change' // une page a modifié l'état : les autres le relisent
// Clés lues ou supprimées gardées : au moins tout ce que la page Notifications affiche (500 incidents d'URL + 500 de groupe),
// sinon « Tout marquer comme lu » en laisserait. La cloche et la page gardent le même nombre : l'une ne tronque pas l'autre.
export const KEEP_KEYS = 2000

export type NotificationKind = 'down' | 'slow'

/** Une notification : l'incident d'une URL ou celui d'un groupe entier. La clé des groupes est préfixée (leurs identifiants ne sont
 *  pas ceux des incidents d'URL). */
export interface NotificationEntry {
  key: string
  kind: NotificationKind
  group: boolean
  domain_id: string | null // le domaine de l'URL ; null pour un groupe
  started_at: string
  resolved_at: string | null
  state: 'bell.open' | 'bell.resolved' | 'bell.closed' // « clos » : le périmètre de la mesure a changé, aucun rétablissement constaté
  title: string // « Panne : Accueil », « Lenteur du groupe : Production »
  detail: string
  to: string
  label: string // pour les lecteurs d'écran : ce que marque le bouton
}

const stateOf = (i: Incident | GroupIncident): NotificationEntry['state'] => (!i.resolved_at ? 'bell.open' : i.closed_reason ? 'bell.closed' : 'bell.resolved')

export function buildNotifications(urls: Incident[], groups: GroupIncident[]): NotificationEntry[] {
  const fromUrls = urls.map<NotificationEntry>(i => ({
    key: i.id, kind: i.kind, group: false, domain_id: i.domain_id, started_at: i.started_at, resolved_at: i.resolved_at, state: stateOf(i), to: `/monitors/${i.monitor_id}`, label: i.monitor_name,
    title: tr(i.kind === 'slow' ? 'bell.titleSlow' : 'bell.titleDown', { name: i.monitor_name }), detail: `${i.domain}${i.last_error ? ` · ${errorText(i.last_error)}` : ''}`,
  }))
  const fromGroups = groups.map<NotificationEntry>(i => ({
    key: `g${i.id}`, kind: i.kind, group: true, domain_id: null, started_at: i.started_at, resolved_at: i.resolved_at, state: stateOf(i), to: `/domaines?groupe=${i.group_id}&affichage=domaines`,
    label: tr('bell.groupLabel', { name: i.group_name }), title: tr(i.kind === 'slow' ? 'bell.groupSlow' : 'bell.groupDown', { name: i.group_name }), detail: i.detail,
  }))
  return [...fromUrls, ...fromGroups]
}

/** Lit une liste d'identifiants gardée dans le navigateur ; null si elle n'a jamais été écrite. */
export function loadKeys(storeKey: string): string[] | null {
  try {
    const raw = localStorage.getItem(storeKey)
    return raw ? JSON.parse(raw) : null
  } catch { return null }
}

/** Garde les clés ; au-delà de KEEP_KEYS, les premières ajoutées partent. */
export function saveKeys(storeKey: string, keys: Iterable<string>) {
  try { localStorage.setItem(storeKey, JSON.stringify([...keys].slice(-KEEP_KEYS))) } catch { /* stockage indisponible */ }
  window.dispatchEvent(new CustomEvent(CHANGE_EVENT))
}

export function loadPublicPref(): boolean {
  try { return localStorage.getItem(PUBLIC_KEY) !== '0' } catch { return true }
}
export function savePublicPref(on: boolean) {
  try { localStorage.setItem(PUBLIC_KEY, on ? '1' : '0') } catch { /* stockage indisponible */ }
  window.dispatchEvent(new CustomEvent(CHANGE_EVENT))
}
