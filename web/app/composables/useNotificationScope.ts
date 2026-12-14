// « Aussi tout ce qui est public » pour les notifications du site (cloche et page Notifications). Décoché, un compte ne voit que
// les incidents des domaines de ses espaces (ceux où il est propriétaire ou membre). Le choix est gardé dans ce navigateur ;
// il n'est proposé qu'à un compte connecté, hors mode privé (où tout ce qu'il voit est déjà à lui).
import { CHANGE_EVENT, loadPublicPref, savePublicPref, type NotificationEntry } from '~/utils/notifications'
import type { DomainSummary, SpaceInfo } from '~/utils/types'

export function useNotificationScope() {
  const { user } = useUser()
  const { site, isPrivate } = useSite()
  const includePublic = useState<boolean>('notif-public', () => true)
  const mine = useState<string[] | null>('notif-my-domains', () => null)
  const offered = computed(() => !!user.value && !!site.value?.accounts && !isPrivate.value)
  const filtering = computed(() => offered.value && !includePublic.value)

  async function loadMine() {
    if (mine.value !== null || !user.value) return
    try {
      const [spaces, domains] = await Promise.all([$fetch<{ spaces: SpaceInfo[] }>('/api/spaces'), $fetch<DomainSummary[]>('/api/domains')])
      const ids = new Set(spaces.spaces.map(s => s.id))
      mine.value = domains.filter(d => d.space_id && ids.has(d.space_id)).map(d => d.id)
    } catch {
      mine.value = []
    }
  }
  function reload() {
    includePublic.value = loadPublicPref()
    if (!includePublic.value) loadMine()
  }
  if (import.meta.client) {
    onMounted(() => { reload(); window.addEventListener(CHANGE_EVENT, reload) })
    onBeforeUnmount(() => window.removeEventListener(CHANGE_EVENT, reload))
    // Un autre compte (ou plus de compte) : ses propres domaines.
    watch(() => user.value?.id, (id) => { mine.value = null; if (id && !includePublic.value) loadMine() })
  }
  function setPublic(on: boolean) {
    includePublic.value = on
    savePublicPref(on)
    if (!on) loadMine()
  }
  /** Les notifications visibles : toutes, ou seulement celles des domaines du compte (sans les groupes, qui sont ceux du site). */
  function scope(entries: NotificationEntry[]): NotificationEntry[] {
    if (!filtering.value) return entries
    const own = new Set(mine.value ?? [])
    return entries.filter(e => !e.group && !!e.domain_id && own.has(e.domain_id))
  }
  return { offered, includePublic, setPublic, scope }
}
