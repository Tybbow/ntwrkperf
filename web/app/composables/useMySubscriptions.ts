// Les abonnements par mail du compte connecté (domaines et groupes), pour l'affichage « perso » avec « Y compris mes abonnements ».
// Lus une fois (GET /api/auth/subscriptions), vidés à la déconnexion. null : pas encore lus, ou pas demandés.
export function useMySubscriptions(wanted: Ref<boolean> | ComputedRef<boolean>) {
  const { user } = useUser()
  const subs = useState<{ domains: string[]; groups: string[] } | null>('my-subscriptions', () => null)
  const loading = useState<boolean>('my-subscriptions-loading', () => false)
  async function load() {
    if (!user.value || !wanted.value || subs.value || loading.value) return
    loading.value = true
    try {
      const r = await $fetch<{ domain_ids: string[]; group_ids: string[] }>('/api/auth/subscriptions')
      subs.value = { domains: r.domain_ids, groups: r.group_ids }
    } catch {
      subs.value = { domains: [], groups: [] }
    } finally {
      loading.value = false
    }
  }
  if (import.meta.client) {
    watch([user, wanted], ([u]) => { if (!u) subs.value = null; else load() }, { immediate: true })
  }
  return { subs }
}
