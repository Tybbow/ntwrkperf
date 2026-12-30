// Documentation : ce que la mise en page, le sommaire, la recherche et les pages partagent.
import { addresses, oldAnchors } from '#build/documentation/index.mjs'
import type { DocsHeading } from '#shared/docs/types'

/** La fenêtre de recherche : ouverte depuis la barre, l'accueil, une rubrique ou le clavier. */
export const useDocsSearch = () => useState('docs-search', () => false)

/** L'ancienne page tenait en une seule adresse et douze sections : /fr/documentation#gestion mène à la page qui reprend le sujet. */
export function docsOldAnchor(hash: string, lang: string) {
  const old = hash.slice(1), id = Object.hasOwn(oldAnchors, old) ? oldAnchors[old] : undefined
  const slug = addresses.find(a => a.id === id)?.slugs[lang]
  return slug && `/${lang}/documentation/${slug}`
}

/** Page suivie dans le site : son titre (ref="title") prend le focus et le lecteur d'écran l'annonce. La première garde le focus du navigateur. */
export function useDocsFocus() {
  const title = useTemplateRef<HTMLElement>('title'), first = useNuxtApp().isHydrating, route = useRoute()
  onMounted(() => { if (!first && !route.hash) title.value?.focus({ preventScroll: true }) })
}

/** Ferme la recherche ou le tiroir dès le début d'un changement d'adresse, retour en arrière compris. À la fin du chargement, une fenêtre
 *  que le lecteur vient de rouvrir se fermerait aussi. */
export function useDocsLeave(close: () => void) {
  const router = useRouter()
  let stop = () => {}
  onMounted(() => { stop = router.beforeEach(() => { close() }) })
  onBeforeUnmount(() => stop())
}

/** La section lue, marquée dans « Dans cette page » : la dernière dont le titre est passé sous l'en-tête. */
export function useDocsActive(toc: DocsHeading[]) {
  const active = ref('')
  let frame = 0
  const read = () => {
    frame = 0
    const end = innerHeight + scrollY >= document.documentElement.scrollHeight - 4
    active.value = (end ? toc.at(-1) : toc.findLast(h => (document.getElementById(h.id)?.getBoundingClientRect().top ?? 1e6) < 140))?.id ?? ''
  }
  const later = () => { frame ||= requestAnimationFrame(read) }
  if (toc.length > 1) {
    onMounted(() => { addEventListener('scroll', later, { passive: true }); later() })
    onBeforeUnmount(() => { removeEventListener('scroll', later); cancelAnimationFrame(frame) })
  }
  return active
}
