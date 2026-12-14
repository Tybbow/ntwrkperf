// Les espaces dont le compte connecté est propriétaire : « Mes sites », la liste de ses propres domaines. Lus une fois par
// session de page (GET /api/spaces), vidés à la déconnexion. null : pas encore lus.
export function useMySpaces() {
  const { user } = useUser()
  const ids = useState<string[] | null>('my-spaces', () => null)
  const loading = useState<boolean>('my-spaces-loading', () => false)
  async function load() {
    if (!user.value || ids.value || loading.value) return
    loading.value = true
    try {
      const r = await $fetch<{ spaces: SpaceInfo[] }>('/api/spaces')
      ids.value = r.spaces.filter(s => s.owner).map(s => s.id)
    } catch {
      ids.value = []
    } finally {
      loading.value = false
    }
  }
  if (import.meta.client) {
    watch(() => user.value?.id, () => { ids.value = null }) // un autre compte : ses propres espaces (relus juste après)
    watch(user, (u) => { if (u) load(); else ids.value = null }, { immediate: true })
  }
  return { ids, load }
}
