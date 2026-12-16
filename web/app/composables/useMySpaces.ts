// Les espaces dont le compte connecté est propriétaire : « Mes sites », la liste de ses propres domaines. Lus une fois par
// session de page (GET /api/spaces), vidés à la déconnexion. null : pas encore lus. failed : la lecture a échoué (ce n'est pas
// « aucun espace ») ; load() la retente.
export function useMySpaces() {
  const { user } = useUser()
  const ids = useState<string[] | null>('my-spaces', () => null)
  const loading = useState<boolean>('my-spaces-loading', () => false)
  const failed = useState<boolean>('my-spaces-failed', () => false)
  async function load() {
    if (!user.value || ids.value || loading.value) return
    const who = user.value.id
    loading.value = true
    try {
      const r = await $fetch<{ spaces: SpaceInfo[] }>('/api/spaces')
      if (user.value?.id === who) ids.value = r.spaces.filter(s => s.owner).map(s => s.id) // pas ceux d'un autre compte
      failed.value = false
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }
  if (import.meta.client) {
    watch(() => user.value?.id, () => { ids.value = null; failed.value = false }) // un autre compte : ses propres espaces (relus juste après)
    watch(user, (u) => { if (u) load(); else ids.value = null }, { immediate: true })
  }
  return { ids, failed, load }
}
