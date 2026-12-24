// La liste des URL de l'administration garde son adresse (filtre, recherche, page) : les pages ouvertes depuis une ligne y
// ramènent telle qu'on l'a quittée.
import type { LocationQuery } from 'vue-router'

export function useUrlsList() {
  const query = useState<LocationQuery>('urls-list-query', () => ({}))
  const route = useRoute()
  const router = useRouter()
  const back = computed(() => router.resolve({ path: `/${String(route.params.espace)}/urls`, query: query.value }).fullPath)
  return { query, back }
}
