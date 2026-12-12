import { stripLocale } from '#shared/locales'

/** Le chemin de la page sans son préfixe de langue (« /en/domaines » donne « /domaines »), pour savoir où l'on est. */
export function useBarePath() {
  const route = useRoute()
  return computed(() => stripLocale(route.path))
}
