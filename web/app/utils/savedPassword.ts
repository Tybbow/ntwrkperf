// Un mot de passe enregistré ne sert que pour le compte où il a été saisi : l'API refuse de le reprendre pour un autre
// (SameAccount dans internal/proxy et internal/mail). Les formulaires suivent la même règle pour demander la saisie avant l'envoi.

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
