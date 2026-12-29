// L'API vue d'un compte connecté (/api/…, le serveur web transmet sa session). Même signature que l'API d'administration
// (useAdmin) : le formulaire d'une URL et celui d'une maintenance servent aux deux.
const call = $fetch as unknown as <T>(url: string, options?: Record<string, any>) => Promise<T>
export const accountApi = <T = unknown>(path: string, options: Record<string, any> = {}) => call<T>(`/api/${path}`, options)

/** « 5 min », « 1 h »… : la fréquence d'une URL, dans la langue de la page. */
export const everyLabel = (t: (key: string, named: Record<string, unknown>) => string, s: number) =>
  s % 3600 === 0 ? t('acc.space.everyHour', { n: s / 3600 }) : s % 60 === 0 ? t('acc.space.everyMin', { n: s / 60 }) : t('acc.space.everySec', { n: s })
