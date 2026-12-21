// Lecture du tableau de bord de l'administration (GET /api/admin/dashboard par l'API d'administration). Une seule réponse
// porte toutes les sections ; chacune est rangée indépendamment (voir mergeDashboard) : une section qui échoue laisse les
// autres à l'écran, avec le dernier état exploitable, et une nouvelle tentative ne relit que celle-là. Une réponse plus
// ancienne que celle déjà affichée est ignorée, même si elle arrive après.
import type { SectionClock } from '~/utils/dashboard'
import type { DashSection, Dashboard } from '~/utils/types'

export function useAdminDashboard() {
  const { api } = useAdmin()
  const data = shallowRef<Dashboard | null>(null)
  const clock = shallowRef<SectionClock>({})
  const failed = ref<DashSection[]>([]) // sections dont la dernière lecture a échoué
  const loadedAt = ref<number | null>(null) // l'écran a reçu une réponse à cet instant (horloge du navigateur)
  const loading = ref(true) // première lecture en cours
  const retrying = ref<DashSection[]>([])

  async function refresh(only?: DashSection[]) {
    const asked = only?.length ? only : DASH_SECTIONS
    if (only?.length) retrying.value = [...new Set([...retrying.value, ...only])]
    try {
      const r = await api<Dashboard>('admin/dashboard', { query: only?.length ? { only: only.join(',') } : undefined })
      const m = mergeDashboard(data.value, clock.value, r)
      data.value = m.data
      clock.value = m.clock
      failed.value = [...failed.value.filter(s => !asked.includes(s)), ...m.failed]
      loadedAt.value = Date.now()
    } catch {
      // La session expirée est gérée par useAdmin (retour à la connexion). Autre erreur : toutes les sections demandées échouent.
      failed.value = [...new Set([...failed.value, ...asked])]
    } finally {
      loading.value = false
      retrying.value = retrying.value.filter(s => !asked.includes(s))
    }
  }
  return { data, failed, loadedAt, loading, retrying, refresh }
}
