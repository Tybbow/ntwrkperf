// Les abonnements par mail du compte connecté (domaines et groupes), pour l'affichage « perso » avec « Y compris mes abonnements ».
// Lus une fois (GET /api/auth/subscriptions), vidés au changement de compte, remplacés après un enregistrement (page Mes
// abonnements, voir setMySubscriptions). null : pas encore lus, ou pas demandés. all : abonné à tous les domaines.
export interface MySubscriptions { domains: string[]; groups: string[]; all: boolean }

export function useMySubscriptions(wanted: Ref<boolean> | ComputedRef<boolean>) {
  const { user } = useUser()
  const subs = useState<MySubscriptions | null>('my-subscriptions', () => null)
  const loading = useState<boolean>('my-subscriptions-loading', () => false)
  const failed = useState<boolean>('my-subscriptions-failed', () => false) // la lecture a échoué : ce n'est pas « aucun abonnement »
  async function load() {
    if (!user.value || !wanted.value || subs.value || loading.value) return
    const who = user.value.id
    loading.value = true
    try {
      const r = await $fetch<{ domain_ids: string[]; group_ids: string[]; all?: boolean }>('/api/auth/subscriptions')
      if (user.value?.id === who) subs.value = { domains: r.domain_ids, groups: r.group_ids, all: !!r.all } // pas celle d'un autre compte
      failed.value = false
    } catch {
      failed.value = true
    } finally {
      loading.value = false
    }
  }
  if (import.meta.client) {
    watch(() => user.value?.id, () => { subs.value = null; failed.value = false }) // un autre compte : ses propres abonnements
    watch([user, wanted], ([u]) => { if (!u) subs.value = null; else load() }, { immediate: true })
  }
  return { subs, failed, load }
}

/** Après un enregistrement des abonnements : la liste « Mes sites » les suit sans relire la page. */
export function setMySubscriptions(r: { domain_ids: string[]; group_ids: string[]; all?: boolean }) {
  useState<MySubscriptions | null>('my-subscriptions').value = { domains: r.domain_ids, groups: r.group_ids, all: !!r.all }
}
