// Traduction hors des composants (mise en forme des nombres, des dates, des libellés d'état). Lit la langue de la page en
// cours de rendu : jamais de langue gardée à part, car le serveur rend plusieurs visiteurs, chacun dans sa langue.
import { DEFAULT_LOCALE, LOCALES } from '#shared/locales'

/** La langue de la page (fr, en…), ou le français hors d'une page (tests, tâche sans contexte). */
export function curLocale(): string {
  try { return useNuxtApp().$i18n.locale.value } catch { return DEFAULT_LOCALE }
}

/** La même langue au format des API d'internationalisation (fr-FR, en-GB…). */
export function langTag(): string {
  const code = curLocale()
  return LOCALES.find(l => l.code === code)?.language ?? 'fr-FR'
}

/** Traduit une clé ; `plural` choisit la forme (« 1 domaine | {n} domaines »). */
export function tr(key: string, named?: Record<string, unknown>, plural?: number): string {
  try {
    const { t } = useNuxtApp().$i18n
    return plural == null ? t(key, named ?? {}) : t(key, named ?? {}, plural)
  } catch {
    return key
  }
}
