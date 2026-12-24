// Couleurs des graphiques lues dans les variables CSS, mises à jour si le thème (clair/sombre) change.
const NAMES = ['--font', '--ink', '--ink-2', '--ink-3', '--line', '--line-soft', '--surface', '--paper',
  '--phase-dns', '--phase-connect', '--phase-proxy', '--phase-tls', '--phase-ttfb', '--phase-download',
  '--up', '--degraded', '--down', '--maint'] as const

export function useChartColors() {
  const colors = ref<Record<string, string>>({})
  const read = () => { colors.value = Object.fromEntries(NAMES.map(n => [n, cssVar(n)])) }
  let mq: MediaQueryList | undefined
  onMounted(() => {
    read()
    mq = window.matchMedia('(prefers-color-scheme: dark)')
    mq.addEventListener('change', read)
  })
  onBeforeUnmount(() => mq?.removeEventListener('change', read))
  return colors
}

/**
 * Points d'une courbe. Un point isolé (sans voisin avant ni après, par exemple le premier poll d'une URL) reste visible :
 * sans voisin il n'y a pas de trait à tracer, et la courbe resterait invisible. Les autres sont transparents (voir hoverDot).
 */
export function withDots<T extends string | number>(points: Array<[T, number | null]>) {
  return points.map(([t, v], i) =>
    v != null && points[i - 1]?.[1] == null && points[i + 1]?.[1] == null
      ? { value: [t, v], itemStyle: { opacity: 1 } }
      : { value: [t, v] })
}

/**
 * Au-delà de ce nombre de points, les ronds ne sont plus créés d'avance : sur un axe de temps, ECharts en dessine un par
 * point, même transparent, et 250 000 ronds bloquent la page plusieurs secondes à chaque mouvement de souris. ECharts
 * n'en crée alors qu'un, sous la souris. Les points isolés ne se voient plus, mais à cette densité ils font moins d'un pixel.
 */
export const DOT_LIMIT = 2000

/**
 * Rond de survol : n'apparaît que sous la souris (le tooltip « axis » met en évidence le point le plus proche de chaque
 * série). Petit rond plein, sans contour. À étaler dans une série en ligne. « points » : nombre de points de la série.
 */
export function hoverDot(color: string, points: number, dotColor = color, size = 6) {
  const all = points <= DOT_LIMIT // sinon, aucun rond au repos : celui créé sous la souris peut rester opaque
  return {
    symbol: 'circle', symbolSize: size, showSymbol: all,
    itemStyle: { color, opacity: all ? 0 : 1, borderWidth: 0 }, // « color » : celle de la pastille de l'infobulle
    emphasis: { scale: 1, itemStyle: { color: dotColor, opacity: 1, borderWidth: 0 } },
  }
}

/** Base commune des options ECharts (axes, grille, police). */
export function baseOption(c: Record<string, string>) {
  return {
    animation: false,
    textStyle: { fontFamily: c['--font'] || 'system-ui, sans-serif', color: c['--ink-2'] }, // police du thème
    grid: { left: 8, right: 16, top: 16, bottom: 8, containLabel: true },
    tooltip: {
      trigger: 'axis',
      backgroundColor: c['--surface'],
      borderColor: c['--line'],
      textStyle: { color: c['--ink'], fontSize: 13 },
      axisPointer: { type: 'line', lineStyle: { color: c['--ink-3'] } },
    },
    xAxis: {
      type: 'time',
      axisLine: { lineStyle: { color: c['--line'] } },
      axisTick: { show: false },
      axisLabel: { color: c['--ink-2'], hideOverlap: true },
      splitLine: { show: false },
    },
    yAxis: {
      type: 'value',
      axisLabel: { color: c['--ink-2'] },
      splitLine: { lineStyle: { color: c['--line-soft'] } },
    },
  }
}
