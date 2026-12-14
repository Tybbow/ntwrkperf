// Le compte connecté est lu pendant le rendu serveur : l'en-tête arrive déjà dans le bon état (rond du compte, et non
// « Se connecter » un instant avant de basculer). Le fichier s'exécute après site.ts (ordre alphabétique), qui charge le mode.
// Sans cookie de session, il n'y a personne à chercher : on le note sans appeler l'API. Avec un cookie, la page contient des
// données propres au visiteur : elle est marquée privée et non stockable, pour qu'aucun cache intermédiaire ne la resserve à
// quelqu'un d'autre.
import { getCookie, setResponseHeader } from 'h3'

export default defineNuxtPlugin(async () => {
  if (!import.meta.server) return
  const { site } = useSite()
  if (!site.value?.accounts) return
  const { user, loaded, loadUser } = useUser()
  const event = useRequestEvent()
  if (!event) return
  if (!getCookie(event, 'ntwrkperf_session')) { // même nom que USER_COOKIE (server/utils/userSession.ts)
    user.value = null
    loaded.value = true
    return
  }
  setResponseHeader(event, 'Cache-Control', 'private, no-store')
  await loadUser()
})
