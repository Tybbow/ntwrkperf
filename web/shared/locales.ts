// Les langues du site : la même liste pour l'interface, le serveur web et la configuration de Nuxt.
export const LOCALES = [
  { code: 'fr', language: 'fr-FR', name: 'Français' },
  { code: 'en', language: 'en-GB', name: 'English' },
  { code: 'de', language: 'de-DE', name: 'Deutsch' },
  { code: 'es', language: 'es-ES', name: 'Español' },
  { code: 'pt', language: 'pt-PT', name: 'Português' },
] as const

export type LocaleCode = (typeof LOCALES)[number]['code']
export const LOCALE_CODES: string[] = LOCALES.map(l => l.code)
export const DEFAULT_LOCALE: LocaleCode = 'fr'
export const LANG_COOKIE = 'lang'

export const isLocale = (v: unknown): v is LocaleCode => typeof v === 'string' && LOCALE_CODES.includes(v)

/** La première langue gérée d'un en-tête Accept-Language (« de-DE,de;q=0.9,en;q=0.8 »), selon l'ordre de préférence. */
export function pickLocale(header: string | undefined): LocaleCode | undefined {
  if (!header) return undefined
  const wanted = header.split(',').map((part, i) => {
    const [tag = '', ...params] = part.trim().split(';')
    const q = Number(params.find(p => p.trim().startsWith('q='))?.split('=')[1] ?? 1)
    return { lang: tag.trim().toLowerCase().split('-')[0] ?? '', q: Number.isFinite(q) ? q : 0, i }
  }).filter(w => w.q > 0).sort((a, b) => b.q - a.q || a.i - b.i)
  return wanted.map(w => w.lang).find(isLocale)
}

/** Le chemin sans son préfixe de langue (« /en/domaines » donne « /domaines »). */
export const stripLocale = (path: string) => path.replace(new RegExp(`^/(${LOCALE_CODES.join('|')})(?=/|$)`), '') || '/'
