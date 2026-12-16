// Le compte connecté, lu une fois par chargement de page puis gardé.
import type { SessionUser } from '#shared/user'

export type User = SessionUser

// Lecture en cours, par application Nuxt (une par requête côté serveur, une dans le navigateur) : plusieurs composants qui
// demandent le compte au même moment partagent la même requête. La clé est l'application : rien n'est partagé entre visiteurs.
const inflight = new WeakMap<object, Promise<void>>()

export function useUser() {
  const nuxtApp = useNuxtApp()
  const user = useState<User | null>('user', () => null)
  const loaded = useState<boolean>('user-loaded', () => false)
  const unavailable = useState<boolean>('user-unavailable', () => false) // l'API ne répond pas : on ne sait pas qui est connecté
  // Génération du compte : elle change à chaque connexion ou déconnexion. Une lecture partie avant n'écrase pas le résultat.
  const generation = useState<number>('user-generation', () => 0)
  /** Le compte change (connexion, déconnexion, invitation acceptée) : les lectures en cours ne comptent plus. */
  function setUser(u: User | null) {
    generation.value++
    user.value = u
    loaded.value = true
    unavailable.value = false
  }
  function loadUser(force = false): Promise<void> {
    if (loaded.value && !force) return Promise.resolve()
    const running = inflight.get(nuxtApp)
    if (running) return running
    const gen = generation.value
    // Côté serveur, useRequestFetch transmet le cookie de session du visiteur.
    const fetcher = import.meta.server ? useRequestFetch() : $fetch
    const p = (async () => {
      try {
        const res = await fetcher<{ user: User | null }>('/api/auth/me')
        if (gen !== generation.value) return // une connexion ou une déconnexion est passée entre-temps
        user.value = res.user
        loaded.value = true
        unavailable.value = false
      } catch {
        if (gen === generation.value) unavailable.value = true // garde le compte déjà connu ; la prochaine page redemandera
      } finally {
        inflight.delete(nuxtApp)
      }
    })()
    inflight.set(nuxtApp, p)
    return p
  }
  /** Ferme la session. Sans réponse du serveur, la session est relue : elle est peut-être encore ouverte, et on le dit. */
  async function logout(): Promise<boolean> {
    try {
      await $fetch('/api/auth/logout', { method: 'POST' })
      setUser(null)
      return true
    } catch {
      await loadUser(true)
      if (!user.value && !unavailable.value) return true
      useToasts().toast({ kind: 'error', title: tr('acc.login.logoutFailed') })
      return false
    }
  }
  return { user, loaded, unavailable, loadUser, logout, setUser }
}
