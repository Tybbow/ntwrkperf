import type { DestCert, MonitorTls } from './types'

/** Une destination https dans la fenêtre du certificat : l'hôte d'une URL, inspecté chaque jour, ou celui où mène une redirection
 *  (redirect), dont les contrôles relèvent seulement le certificat. Voir domainTLS côté API. */
export interface TlsHost extends MonitorTls {
  host: string
  port: string
  target_ip?: string
  redirect?: boolean
  certificate?: DestCert
  monitors: { id: string; name: string; url: string }[]
}

/** Les destinations d'une seule URL (GET /api/monitors/{id}/tls), sous la même forme que celles d'un domaine : son hôte, puis ceux où
 *  mènent ses redirections. Une adresse en http n'a que les secondes. */
export function urlHosts({ destinations, ...own }: MonitorTls & { destinations: DestCert[] }): TlsHost[] {
  const at = own.report ?? destinations.find(d => d.step === 1)
  const mine = (d: DestCert) => d.host === at?.host && d.port === at.port
  return [
    ...(at ? [{ ...own, host: at.host, port: at.port, certificate: destinations.find(mine), monitors: [] }] : []),
    ...destinations.filter(d => !mine(d)).map(d => ({ host: d.host, port: d.port, redirect: true, certificate: d, report: null, checked_at: null, changes: [], monitors: [] })),
  ]
}

/** L'état d'un certificat. Refusé : la vérification du contrôle n'en a pas voulu, pour une autre raison que sa date. */
export function certState(notAfter: string, warnDays: number, now: number, refused = false): 'valid' | 'expiring' | 'expired' | 'refused' {
  const days = (new Date(notAfter).getTime() - now) / 86_400_000
  return days < 0 ? 'expired' : refused ? 'refused' : days < warnDays ? 'expiring' : 'valid'
}
