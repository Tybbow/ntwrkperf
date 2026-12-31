// Couleur du cadenas d'un domaine ou d'une URL : rouge (certificat en défaut ou fin sous le seuil rouge), jaune (faiblesse
// réelle ou fin sous le seuil orange), vert. Les constats « info » (suites CBC, échange RSA, TLS 1.3 absent) ne colorent pas.
// not_after : la fin la plus proche parmi les destinations https des contrôles, redirections comprises ; host : l'hôte concerné.
export type TlsTone = 'ok' | 'warn' | 'crit'
export interface TlsSum { worst: '' | 'warn' | 'crit'; findings: number; not_after?: string | null; host?: string; hosts?: number }

export function tlsTone(sum: TlsSum | null | undefined, warnDays: number, critDays: number, now = Date.now()): TlsTone | null {
  if (!sum) return null
  const days = sum.not_after ? (new Date(sum.not_after).getTime() - now) / 86_400_000 : Infinity
  if (sum.worst === 'crit' || days < critDays) return 'crit'
  if (sum.worst === 'warn' || days < warnDays) return 'warn'
  return 'ok'
}
