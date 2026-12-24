// Rafraîchissement automatique (30 s) partagé par toutes les pages, avec pause.
//
// Une seule horloge, montée par la mise en page (useLiveClock) : toutes les 30 s, sauf en pause ou onglet masqué, `tick`
// avance. Les pages et les composants qui affichent des données vivantes s'y abonnent avec useLive : chaque page a donc
// son actualisation, même celles qui n'en déclaraient pas (Notifications, Documentation : la cloche et la barre de
// gauche continuent de vivre), et deux abonnés à la même adresse ne la lisent qu'une fois (voir useApi, dedupe 'defer').
const INTERVAL = 30_000

export function useLiveState() {
  const paused = useState('live-paused', () => false)
  // Dernière réponse réussie de l'API (lecture d'une page ou actualisation), et dernier échec : l'indicateur ne dit pas
  // « à jour » quand les lectures échouent (voir useApi).
  const lastUpdate = useState<number>('live-last', () => Date.now())
  const failedAt = useState<number>('live-failed', () => 0)
  const now = useState<number>('live-now', () => Date.now())
  const tick = useState<number>('live-tick', () => 0) // avance à chaque tour de l'horloge
  return { paused, lastUpdate, failedAt, now, tick, interval: INTERVAL }
}

/** L'horloge commune : à monter une seule fois, dans la mise en page. */
export function useLiveClock() {
  const { paused, now, tick } = useLiveState()
  let timer: ReturnType<typeof setInterval> | undefined
  let clock: ReturnType<typeof setInterval> | undefined
  let ticked = Date.now()
  const beat = () => {
    if (paused.value || document.visibilityState !== 'visible') return
    ticked = Date.now()
    tick.value++
  }
  // Retour sur un onglet resté masqué : relire tout de suite, un état (maintenance comprise) a pu changer entre-temps.
  const wake = () => { if (Date.now() - ticked >= INTERVAL) beat() }
  onMounted(() => {
    timer = setInterval(beat, INTERVAL)
    clock = setInterval(() => { now.value = Date.now() }, 1000)
    document.addEventListener('visibilitychange', wake)
  })
  onBeforeUnmount(() => {
    document.removeEventListener('visibilitychange', wake)
    clearInterval(timer)
    clearInterval(clock)
  })
}

/** Relit `refreshers` à chaque tour de l'horloge commune (le temps que le composant est affiché). La date de dernière mise à
 *  jour suit les réponses réussies (useApi), pas le simple déclenchement. */
export function useLive(...refreshers: Array<() => Promise<unknown>>) {
  const { tick } = useLiveState()

  async function refreshAll() {
    await Promise.all(refreshers.map(r => r()))
  }

  watch(tick, () => { refreshAll() }) // arrêté avec le composant
  return { refreshAll }
}
