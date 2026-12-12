// L'administration n'a pas d'adresse par langue : sa langue est celle choisie dans le sélecteur (cookie), sinon la langue par
// défaut du site (Paramètres > Site > Langue). Les liens qu'elle fait vers les pages publiques suivent cette langue.
import { LANG_COOKIE, isLocale } from '#shared/locales'

export default defineNuxtRouteMiddleware(async (to) => {
  if (to.meta.i18n !== false) return
  const { $i18n } = useNuxtApp()
  const { site } = useSite()
  const cookie = useCookie(LANG_COOKIE).value
  const fromSite = site.value?.language
  const wanted = isLocale(cookie) ? cookie : isLocale(fromSite) ? fromSite : undefined
  if (wanted && $i18n.locale.value !== wanted) await $i18n.setLocale(wanted)
})
