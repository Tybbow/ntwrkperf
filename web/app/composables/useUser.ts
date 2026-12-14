// Le compte connecté, lu une fois par chargement de page puis gardé.
export interface User { id: string; email: string; display_name: string; admin: boolean; pending: boolean; groups: { id: string; name: string }[] }

export function useUser() {
  const user = useState<User | null>('user', () => null)
  const loaded = useState<boolean>('user-loaded', () => false)
  const unavailable = useState<boolean>('user-unavailable', () => false) // l'API ne répond pas : on ne sait pas qui est connecté
  async function loadUser(force = false) {
    if (loaded.value && !force) return
    // Côté serveur, useRequestFetch transmet le cookie de session du visiteur.
    const fetcher = import.meta.server ? useRequestFetch() : $fetch
    try {
      const res = await fetcher<{ user: User | null }>('/api/auth/me')
      user.value = res.user
      loaded.value = true
      unavailable.value = false
    } catch {
      unavailable.value = true // garde le compte déjà connu ; la prochaine page redemandera
    }
  }
  /** Ferme la session. Sans réponse du serveur, la session est relue : elle est peut-être encore ouverte, et on le dit. */
  async function logout(): Promise<boolean> {
    try {
      await $fetch('/api/auth/logout', { method: 'POST' })
      user.value = null
      return true
    } catch {
      await loadUser(true)
      if (!user.value && !unavailable.value) return true
      useToasts().toast({ kind: 'error', title: tr('acc.login.logoutFailed') })
      return false
    }
  }
  return { user, loaded, unavailable, loadUser, logout }
}
