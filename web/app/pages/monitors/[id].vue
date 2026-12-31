<script setup lang="ts">
import type { Bucket, Check, CodeCount, ErrorGroup, MeasureScope, Monitor, ScopeChange, Series, Stats } from '~/utils/types'
import type { Span } from '~/utils/zoom'

const { t } = useI18n()
const route = useRoute()
const { home, certWarnDays, certCritDays } = useSite()
// Identifiant : 10 chiffres ou lettres ; tout autre texte donne une page introuvable.
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
const { current, range, label: rangeLabel } = useRange()
const { now } = useLiveState()
const q = computed(() => ({ range: range.value }))

const { data: m, error, refresh: r1 } = useApi<Monitor>(() => `/api/monitors/${id.value}`)
const { data: stats, error: statsErr, refresh: r2 } = useApi<Stats>(() => `/api/monitors/${id.value}/stats`, { query: q, exact: true })
const { data: series, error: seriesErr, refresh: r3 } = useApi<Series>(() => `/api/monitors/${id.value}/series`, {
  query: computed(() => ({ range: range.value, points: 120 })), exact: true,
})
const { data: errors, error: errorsErr, refresh: r4 } = useApi<ErrorGroup[]>(() => `/api/monitors/${id.value}/errors`, { query: q, exact: true })
const { data: codes, refresh: r6 } = useApi<CodeCount[]>(() => `/api/monitors/${id.value}/codes`, { query: q, exact: true })
const { data: checks, refresh: r5 } = useApi<Check[]>(() => `/api/monitors/${id.value}/checks`, { query: { limit: 25 } })
useLive(r1, r2, r3, r4, r6, refreshChecks, refreshRaw, loadFiltered)
// Hors des moteurs de recherche, comme dans le plan du site : la page à trouver est celle du domaine.
useHead({ title: computed(() => m.value ? `${m.value.name} · ntwrkperf` : 'ntwrkperf'), meta: [{ name: 'robots', content: 'noindex' }] })
// La fiche se lit dans le navigateur. Le serveur vérifie seulement que l'URL existe, pour répondre 404 (ou 503) et non 200.
if (import.meta.server) {
  const event = useRequestEvent(), read = useRequestFetch()
  onServerPrefetch(() => read(`/api/monitors/${id.value}`).then(() => {}, (e: { statusCode?: number }) => {
    if (event) setResponseStatus(event, e.statusCode ?? 503)
  }))
}

// ---- historique brut paginé ----
const older = ref<Check[]>([])
const loadingMore = ref(false)
const exhausted = ref(false)
const allChecks = computed(() => [...(checks.value ?? []), ...older.value])
// Le proxy est une colonne et une couche de plus, seulement quand les requêtes affichées en ont un.
const tablePhases = computed(() => phasesWith(checksUseProxy(allChecks.value)))
// Actualisation : sans page supplémentaire, les 25 dernières sont relues ; avec, seules les nouvelles requêtes s'ajoutent en
// tête, et ce qui a été chargé avec « Voir plus » reste (on ne perd pas sa place dans l'historique toutes les 30 s).
async function refreshChecks() {
  const newest = allChecks.value[0]
  if (!older.value.length || !newest) return r5()
  const mid = id.value
  const page = await $fetch<Check[]>(`/api/monitors/${mid}/checks`, { query: { from: newest.checked_at, limit: 1000 } })
  if (mid !== id.value) return
  const known = new Set(allChecks.value.map(c => c.id))
  const fresh = page.filter(c => !known.has(c.id))
  if (fresh.length) checks.value = [...fresh, ...(checks.value ?? [])]
}
watch(id, () => {
  older.value = []
  exhausted.value = false
})
async function loadMore() {
  const last = allChecks.value.at(-1)
  if (!last) return
  const mid = id.value // une réponse arrivée après le passage à une autre URL est écartée
  loadingMore.value = true
  try {
    const page = await $fetch<Check[]>(`/api/monitors/${mid}/checks`, { query: { limit: 50, before: last.checked_at, before_id: last.id } })
    if (mid !== id.value) return
    older.value.push(...page)
    if (page.length < 50) exhausted.value = true
  } finally {
    loadingMore.value = false
  }
}

// ---- page reçue ----
// Le bouton « Page » ouvre la réponse gardée d'une requête, en mode public comme en mode interne.
const traceOf = ref<Check | null>(null)
const hasTrace = computed(() => allChecks.value.some(c => c.trace))
// L'adresse contactée a changé depuis la requête d'avant (le DNS a répondu autre chose) : à rapprocher des erreurs.
const ipChanged = (i: number) => {
  const here = allChecks.value[i]?.ip, before = allChecks.value[i + 1]?.ip
  return !!here && !!before && here !== before
}

// ---- phrase d'état ----
const sentence = computed(() => {
  const x = m.value
  if (!x) return ''
  const dur = x.status_since ? fmtDuration(x.status_since, now.value) : ''
  switch (x.status) {
    case 'down': return dur ? t('mon.s.downSince', { dur }) : t('mon.s.down')
    case 'degraded': return t('mon.s.slow', { phases: x.violations.map(k => violationLabel(k, x.last_check?.via_proxy)).join(', ') })
    case 'up': return dur ? t('mon.s.upSince', { dur }) : t('mon.s.up')
    case 'paused': return t(x.suspended ? 'mon.s.suspended' : 'mon.s.paused')
    case 'maintenance': return t(x.planned ? 'mon.s.planned' : 'mon.s.detected')
    default: if (x.awaiting) return t('mon.s.awaiting')
      return x.last_check ? t('mon.s.noResult', { dur: fmtDuration(x.last_check.checked_at, now.value) }) : t('mon.s.waiting')
  }
})
const detail = computed(() => {
  const x = m.value
  // En maintenance planifiée : un échec technique reste visible, avec sa cause.
  if (x?.status === 'maintenance') return x.planned && x.last_check && !x.last_check.success ? t('mon.plannedFailure', { cause: failureCause(x.last_check) }) : ''
  if (x?.status === 'down') return `${failureCause(x.last_check)}.`
  if (x?.status === 'nodata' && x.last_check) return t('mon.checkerDue', { n: x.interval_seconds })
  return ''
})

const failures = computed(() => stats.value ? stats.value.checks - stats.value.successes : 0)
// Trois parts des requêtes (disponibles, indisponibles, en maintenance) qui font 100 %.
const uptimeTone = computed(() => {
  const u = stats.value?.up_pct
  return u == null ? null : u < 95 ? 'down' : u < 99.5 ? 'degraded' : 'up'
})
// Une valeur tirée des résumés (p95, moyenne tronquée) est précédée de « ≈ ».
const estimate = (v: number | null | undefined) => (stats.value?.estimated && v != null ? `≈ ${fmtMs(v)}` : fmtMs(v))
// « … » tant que les statistiques de la période choisie ne sont pas là, « — » si elles n'arriveront pas.
const metric = (text: (s: Stats) => string) => (stats.value ? text(stats.value) : statsErr.value ? '—' : '…')
const downTone = computed(() => ((stats.value?.down_pct ?? 0) > 0 ? 'down' : null))
const sizeLine = computed(() => [{
  name: t('mon.m.avgSize'),
  points: (series.value?.buckets ?? []).map(b => [b.t, curveBucket(b).avg_size_bytes] as [string, number | null]),
  maint: new Set((series.value?.buckets ?? []).filter(drawnFromMaintenance).map(b => b.t)),
}])
// Taille au début et à la fin de la période, et variation en %.
const sizeChange = computed(() => {
  const v = (series.value?.buckets ?? []).map(b => b.avg_size_bytes).filter((x): x is number => x != null)
  const first = v[0] ?? null, last = v.at(-1) ?? null
  let pct = '—'
  if (first && last != null) {
    const d = ((last - first) / first) * 100
    pct = `${d > 0 ? '+' : d < 0 ? '−' : ''}${new Intl.NumberFormat(langTag(), { style: 'percent', maximumFractionDigits: 1 }).format(Math.abs(d) / 100)}`
  }
  return { first, last, pct }
})
// ---- graphique : données affichées ----
const show = reactive({ min: false, avg: true, max: false })
const choices = [
  { key: 'min', label: 'mon.min' }, { key: 'avg', label: 'mon.avg' }, { key: 'max', label: 'mon.max' },
] as const
function toggle(k: 'min' | 'avg' | 'max') {
  if (rawOn.value) { // les données brutes et Minimum / Moyenne / Maximum s'excluent : ce choix quitte les données brutes
    for (const c of choices) show[c.key] = c.key === k
    raw.value = false
    return
  }
  if (show[k] && Object.values(show).filter(Boolean).length === 1) return // au moins une donnée
  show[k] = !show[k]
}
// p95 et moyenne tronquée n'ont de sens qu'avec assez de requêtes par intervalle :
// à partir de 24 h (12 par intervalle), et seulement si la fréquence est d'une minute ou moins.
// Ils s'effacent aussi quand Minimum et Maximum sont tous deux affichés.
const showExtras = computed(() =>
  !rawOn.value && current.value.ms >= 24 * 3600_000 && (m.value?.interval_seconds ?? Infinity) <= 60 && !(show.min && show.max))
const hl = ref<string | null>(null) // série survolée dans la légende
const only = ref<string[]>([]) // séries choisies par clic dans la légende (vide = toutes)
function pick(name: string) {
  only.value = only.value.includes(name) ? only.value.filter(n => n !== name) : [...only.value, name]
}

// ---- filtre par code HTTP ----
// Deux niveaux : une classe (2xx…5xx) puis, une fois choisie, des codes précis de cette classe. Les boutons suivent
// les codes réellement reçus sur la période. Sans filtre, le graphique montre tout.
const CLASS_LABEL = (c: number) => (c === 0 ? t('mon.codeNone') : `${c}xx`)
const classOf = (code: number) => Math.floor(code / 100)
const pickedClasses = ref<number[]>([])
const pickedCodes = ref<number[]>([])
const codeClasses = computed(() => {
  const n = new Map<number, number>()
  for (const c of codes.value ?? []) n.set(classOf(c.code), (n.get(classOf(c.code)) ?? 0) + c.count)
  return [...n].sort((a, b) => a[0] - b[0]).map(([cl, count]) => ({ cl, count }))
})
const codesShown = computed(() => (codes.value ?? []).filter(c => pickedClasses.value.includes(classOf(c.code)) && c.code !== 0))
function toggleClass(cl: number) {
  if (pickedClasses.value.includes(cl)) {
    pickedClasses.value = pickedClasses.value.filter(x => x !== cl)
    pickedCodes.value = pickedCodes.value.filter(c => classOf(c) !== cl)
  } else pickedClasses.value = [...pickedClasses.value, cl]
}
const toggleCode = (code: number) => {
  pickedCodes.value = pickedCodes.value.includes(code) ? pickedCodes.value.filter(c => c !== code) : [...pickedCodes.value, code]
}
const clearCodes = () => { pickedClasses.value = []; pickedCodes.value = [] }
// Pour chaque classe choisie : ses codes précis s'il y en a de cochés, sinon toute la classe.
const statusParam = computed(() => pickedClasses.value.flatMap((cl) => {
  const own = pickedCodes.value.filter(c => classOf(c) === cl)
  return own.length ? own.map(String) : [`${cl}xx`]
}).join(','))
// Le filtre actif, préparé une fois : il s'applique à chaque mesure brute.
const matchesStatus = computed(() => {
  const parts = statusParam.value ? statusParam.value.split(',') : []
  const classes = new Set(parts.filter(p => p.endsWith('xx')).map(p => Number(p[0])))
  const exact = new Set(parts.filter(p => !p.endsWith('xx')).map(Number))
  return (code: number) => !parts.length || classes.has(classOf(code)) || exact.has(code)
})
// Un code qui n'a plus été reçu sur la nouvelle période ne reste pas coché.
watch(codes, (list) => {
  if (!list) return // la lecture de la nouvelle période est en cours
  const have = new Set(list.map(c => c.code))
  const cls = new Set([...have].map(classOf))
  pickedCodes.value = pickedCodes.value.filter(c => have.has(c))
  pickedClasses.value = pickedClasses.value.filter(cl => cls.has(cl))
})
// Le graphique moyenné se relit côté serveur avec le filtre ; les bandes d'historique restent sur toutes les requêtes.
// La réponse garde la demande à laquelle elle répond : ni l'ancienne période, ni le graphique sans filtre ne s'affichent à sa place.
const filterKey = computed(() => `${id.value} ${range.value} ${statusParam.value}`)
const filterRead = shallowRef<{ key: string; series: Series } | null>(null)
const filtered = computed(() => (filterRead.value?.key === filterKey.value ? filterRead.value.series : null))
const filterFailed = ref(false)
let filterRun = 0
async function loadFiltered() {
  const run = ++filterRun
  const status = statusParam.value, key = filterKey.value
  filterFailed.value = false
  if (!status || rawOn.value) { filterRead.value = null; return }
  try {
    const s = await $fetch<Series>(`/api/monitors/${id.value}/series`, { query: { range: range.value, points: 120, status } })
    if (run === filterRun) filterRead.value = { key, series: s }
  } catch {
    if (run === filterRun) filterFailed.value = !filtered.value // une actualisation manquée garde le graphique déjà là
  }
}

// ---- données brutes : une requête = un point, sans moyenne (toutes les périodes) ----
// Choix conservé dans l'URL (?data=raw) pour pouvoir partager le lien.
const router = useRouter()
const raw = computed({
  get: () => route.query.data === 'raw',
  set: (on: boolean) => router.replace({ query: { ...route.query, data: on ? 'raw' : undefined }, hash: route.hash }),
})
const rawOn = computed(() => raw.value)
const rawChecks = shallowRef<Check[]>([]) // du plus ancien au plus récent
// Pendant un geste sur le cadre de la barre, le repère ne bouge pas : ce qui s'affiche est ce qui était là à son début. Les
// actualisations arrivent comme d'habitude et s'appliquent au relâchement, sans lecture de plus (voir startMove).
const frozen = shallowRef<{ series?: Series; filtered: Series | null; checks: Check[]; window?: Span } | null>(null)
const seriesSeen = computed(() => (frozen.value ? frozen.value.series : series.value))
const filteredSeen = computed(() => (frozen.value ? frozen.value.filtered : filtered.value))
const checksSeen = computed(() => frozen.value?.checks ?? rawChecks.value)
const windowSeen = computed(() => (frozen.value ? frozen.value.window : rawWindow.value))
const rawTimes = computed(() => Float64Array.from(checksSeen.value, c => Date.parse(c.checked_at)))
const rawLoading = ref(false)
const rawFailed = ref(false)
// Fenêtre affichée : toute la période demandée, même là où il n'y a pas encore de requête (comme en mode moyenné).
const rawWindow = shallowRef<Span>()
// Toutes les pages d'une fenêtre de temps, de la plus récente à la plus ancienne (1000 requêtes au plus par appel). Une page
// reprend après la date et l'identifiant de la dernière reçue : deux requêtes de même date ne se perdent pas entre deux pages.
// Un chargement est fait de plusieurs requêtes : elles portent son identifiant et leur rang, pour les retrouver dans les
// journaux (niveau Trace). getRandomValues marche aussi en HTTP, à la différence de randomUUID.
function newLoad() {
  const id = Array.from(crypto.getRandomValues(new Uint8Array(8)), b => b.toString(16).padStart(2, '0')).join('')
  let page = 0
  return () => ({ 'X-Load-ID': id, 'X-Load-Page': String(++page) })
}
async function fetchWindow(mid: string, from: string, before?: string, load = newLoad()): Promise<Check[]> {
  const rows: Check[] = []
  let beforeId: string | undefined
  for (;;) {
    const page = await $fetch<Check[]>(`/api/monitors/${mid}/checks`, { query: { from, before, before_id: beforeId, limit: 1000 }, headers: load() })
    rows.push(...page)
    if (page.length < 1000) return rows
    before = page[page.length - 1]!.checked_at
    beforeId = page[page.length - 1]!.id
  }
}
// Une période longue se lit par fenêtres d'un jour, plusieurs à la fois : 30 jours à une requête toutes les 10 s font
// 259 000 lignes, soit 260 appels qui, l'un après l'autre, attendent chacun la réponse du précédent.
const WINDOW_MS = 86400_000
const PARALLEL = 6
async function fetchWindows(mid: string, start: number, end: number): Promise<Check[]> {
  const cuts: number[] = []
  for (let t = start; t < end; t += WINDOW_MS) cuts.push(t)
  const results: Check[][] = new Array(cuts.length)
  const load = newLoad()
  let next = 0
  await Promise.all(Array.from({ length: Math.min(PARALLEL, cuts.length) }, async () => {
    while (next < cuts.length) {
      const i = next++
      const from = new Date(cuts[i]!).toISOString()
      // La dernière fenêtre n'a pas de borne haute : elle va jusqu'à maintenant. Les autres s'arrêtent où la suivante
      // commence (from inclus, before exclu : ni trou ni doublon).
      const before = i + 1 < cuts.length ? new Date(cuts[i + 1]!).toISOString() : undefined
      results[i] = await fetchWindow(mid, from, before, load)
    }
  }))
  return results.flatMap(r => r.reverse()) // du plus ancien au plus récent
}
let rawRun = 0 // une lecture plus récente rend la précédente caduque (période ou URL changée pendant le chargement)
async function fetchRaw(full: boolean) {
  const run = ++rawRun
  const mid = id.value // l'URL de cette lecture, même si la page passe à une autre pendant le chargement
  const end = Date.now()
  const start = end - current.value.ms
  rawLoading.value = full
  try {
    const last = full ? undefined : rawChecks.value.at(-1)
    const rows = full ? await fetchWindows(mid, start, end)
      : (await fetchWindow(mid, last?.checked_at ?? new Date(start).toISOString())).reverse() // reprise : ce qui est arrivé depuis
    if (run !== rawRun) return
    rawChecks.value = mergeChecks(full ? [] : rawChecks.value, rows, start) // la dernière requête déjà connue revient dans la page
    rawWindow.value = { start, end }
    rawFailed.value = false
  } catch {
    // Une lecture incomplète n'affiche rien plutôt qu'une période trouée. Une actualisation manquée, elle, garde ce qui est là.
    if (run === rawRun && full) rawFailed.value = true
  } finally {
    if (run === rawRun) rawLoading.value = false
  }
}
async function refreshRaw() {
  if (!rawOn.value || rawLoading.value) return
  await fetchRaw(rawFailed.value)
}
watch([rawOn, range, id], ([on]) => {
  rawRun++ // la lecture en cours ne vaut plus rien
  rawChecks.value = []
  rawWindow.value = undefined
  rawFailed.value = false
  rawLoading.value = on
  // Le rendu serveur montre l'attente sans rien lire : ses lectures n'arriveraient jamais au navigateur, qui les referait.
  if (on && import.meta.client) fetchRaw(true)
}, { immediate: true }) // immédiat : une adresse ouverte avec ?data=raw charge tout de suite les données brutes
// Point sans requête : l'intervalle reste dans la courbe (le graphique le trace à 0 quand un filtre est actif).
const emptyBucket = (t: string): Bucket => ({
  t, checks: 0, successes: 0, violations: 0, avg_dns_ms: null, avg_connect_ms: null, avg_proxy_ms: null, avg_tls_ms: null, avg_ttfb_ms: null,
  avg_download_ms: null, avg_total_ms: null, p95_total_ms: null, trim_mean_total_ms: null, min_total_ms: null, max_total_ms: null,
  avg_size_bytes: null,
})
const rawBucket = (c: Check): Bucket => {
  // Un code écarté par le filtre garde sa place dans le temps : le graphique ne relie pas ses voisins.
  if (!matchesStatus.value(c.status_code)) return emptyBucket(c.checked_at)
  // Une requête sans réponse (délai dépassé…) garde les phases atteintes : on voit où elle a bloqué.
  const ok = c.success || c.total_ms > 0
  return {
    t: c.checked_at, checks: 1, successes: c.success ? 1 : 0, violations: 0, planned: c.planned_id ? 1 : 0, planned_fail: c.planned_id && !c.success ? 1 : 0,
    maintenance: c.maintenance && !c.planned_id ? 1 : 0, // comme l'API : l'infobulle dit que la mesure est en maintenance
    avg_dns_ms: ok ? c.dns_ms : null, avg_connect_ms: ok ? c.connect_ms : null, avg_proxy_ms: ok ? (c.proxy_ms ?? 0) : null, avg_tls_ms: ok ? c.tls_ms : null,
    avg_ttfb_ms: ok ? c.ttfb_ms : null, avg_download_ms: ok ? c.download_ms : null, avg_total_ms: ok ? c.total_ms : null,
    p95_total_ms: null, trim_mean_total_ms: null, min_total_ms: null, max_total_ms: null, avg_size_bytes: c.size_bytes,
  }
}
// Un changement de périmètre coupe la courbe : de part et d'autre, les durées ne couvrent pas les mêmes requêtes. indexAt donne le
// rang du premier intervalle du nouveau périmètre ; plusieurs changements au même endroit n'en font qu'un.
function cutsBy(changes: ScopeChange[] | undefined, indexAt: (ms: number) => number) {
  const cuts = new Map<number, MeasureScope[]>()
  for (const c of changes ?? []) {
    const i = indexAt(Date.parse(c.at)), known = cuts.get(i)
    if (known) known.push(c.to)
    else cuts.set(i, [c.from, c.to])
  }
  return cuts
}
// En moyenne, la tranche du changement est déjà celle du nouveau périmètre (l'API écarte les autres mesures) : la coupure est à son début.
function withCuts(s: Series | null | undefined): Bucket[] {
  if (!s?.scope_changes?.length) return s?.buckets ?? []
  const at = s.buckets.map(b => Date.parse(b.t)), half = (s.step_seconds * 1000) / 2
  const cuts = cutsBy(s.scope_changes, ms => firstFrom(at, ms + 1) - 1)
  return s.buckets.flatMap((b, i) => (i > 0 && cuts.has(i) ? [{ ...emptyBucket(new Date(at[i]! - half).toISOString()), gap: true as const, cut: cuts.get(i) }, b] : [b]))
}
// La cadence de l'URL, en nombres : relire la fiche sans qu'elle change ne refait pas les points (ni le graphique).
const intervalMs = computed(() => (m.value?.interval_seconds ?? 60) * 1000)
const timeoutMs = computed(() => (m.value?.timeout_seconds ?? 0) * 1000)
// Les mesures brutes et leurs instants, avec un intervalle vide au milieu de chaque trou.
const rawPoints = computed(() => {
  const at = rawTimes.value, buckets: Bucket[] = [], times: number[] = []
  const gaps = gapsAfter(at, intervalMs.value, timeoutMs.value)
  const cuts = cutsBy(seriesSeen.value?.scope_changes, ms => firstFrom(at, ms))
  checksSeen.value.forEach((c, i) => {
    const cut = i > 0 ? cuts.get(i) : undefined
    if (gaps.has(i) || cut) {
      const middle = Math.round((at[i - 1]! + at[i]!) / 2)
      buckets.push({ ...emptyBucket(new Date(middle).toISOString()), gap: true, cut })
      times.push(middle)
    }
    buckets.push(rawBucket(c))
    times.push(at[i]!)
  })
  return { buckets, times }
})
const chartBuckets = computed<Bucket[]>(() => rawOn.value ? rawPoints.value.buckets : withCuts(statusParam.value ? filteredSeen.value : seriesSeen.value))

// Calculé ici et non dans la page affichée : elle est redessinée à chaque image pendant un geste sur la barre.
const chartProxy = computed(() => bucketsUseProxy(chartBuckets.value))
const chartCut = computed(() => chartBuckets.value.some(b => b.cut))
// Un clic sur un code relit le graphique tout de suite (sans attendre l'actualisation de 30 s).
watch([statusParam, range, id, () => rawOn.value], loadFiltered, { immediate: true })
// Ce que le graphique attend, ou pourquoi il est vide.
const chartState = computed(() => {
  if (rawOn.value) return rawFailed.value ? 'failed' : rawLoading.value ? 'loading' : ''
  if (statusParam.value) return filtered.value ? '' : filterFailed.value ? 'failed' : 'loading'
  return series.value ? '' : seriesErr.value ? 'failed' : 'loading'
})

// ---- zoom horizontal (voir utils/zoom.ts) ----
// Il ne touche ni à la période, ni à l'adresse, ni aux lectures : seules les bornes affichées changent.
const zooms = shallowRef<readonly Span[]>([])
const zoomNote = ref<'' | 'moved' | 'lost'>('')
const view = computed(() => zooms.value.at(-1) ?? null)
const step = computed(() => (seriesSeen.value?.step_seconds ?? 0) * 1000)
const overview = computed<Span | undefined>(() => { // toute la période, en tranches entières
  const b = seriesSeen.value?.buckets
  return b?.length ? { start: Date.parse(b[0]!.t), end: Date.parse(b.at(-1)!.t) + step.value } : undefined
})
// La période que le graphique peut montrer, et que couvre la barre d'historique : la même échelle pour les deux.
const domain = computed(() => (rawOn.value ? windowSeen.value : overview.value))
function setZooms(list: readonly Span[]) {
  zooms.value = list
  zoomNote.value = ''
}
const zoomTo = (s: Span) => { if (domain.value) setZooms(pushZoom(zooms.value, s, domain.value)) }
// « Zoom précédent » et « Réinitialiser » disparaissent avec le dernier zoom : le focus reste sur le graphique au lieu de revenir
// en haut de la page.
const chartEl = ref<{ focus: () => void; keepScale: () => void }>()
async function unzoom(list: readonly Span[]) {
  setZooms(list)
  await nextTick()
  if (!view.value) chartEl.value?.focus()
}
watch([id, range, rawOn], () => setZooms([]), { flush: 'sync' })
watch(domain, (d) => { // la période avance à chaque actualisation
  if (!d) return
  const next = followZooms(zooms.value, d)
  zooms.value = next.zooms
  if (next.lost) zoomNote.value = 'lost'
  else if (next.moved) zoomNote.value = 'moved'
})
// ---- déplacer et étirer le cadre sur la barre d'historique (voir StripWindow) ----
// `zooms` reste la seule source : `preview` ne vit que le temps du geste, et la validation ajoute une entrée, comme un
// glissement sur le graphique. Les statistiques lisent la plage validée : elles ne sont refaites qu'à la fin.
const preview = shallowRef<Span | null>(null)
const gesture = { preview } // passé tel quel au graphique : la page ne lit pas `preview` en s'affichant
const shownView = computed(() => preview.value ?? view.value)
const strip = ref<{ pointAt: (clientX: number) => void; clear: () => void }>()
function startMove() {
  frozen.value = { series: series.value, filtered: filtered.value, checks: rawChecks.value, window: rawWindow.value }
}
function endMove(span: Span | null) {
  if (span && view.value && (span.start !== view.value.start || span.end !== view.value.end)) {
    chartEl.value?.keepScale()
    zoomTo(span) // avant de dégeler : la période nouvelle s'applique ensuite à cette plage (followZooms)
  }
  preview.value = null
  frozen.value = null
}
watch([id, range, rawOn], () => endMove(null), { flush: 'sync' })
const stripWindow = computed(() => {
  const v = shownView.value, d = domain.value
  if (!v || !d) return null
  const at = (ms: number) => Math.min(1, Math.max(0, (ms - d.start) / (d.end - d.start)))
  return { from: at(v.start), to: at(v.end) }
})
// Les durées d'une sélection ne réunissent que des mesures comparables à son dernier périmètre, comme celles de la période.
const compares = computed(() => {
  const origin = m.value?.scope_origin, s = seriesSeen.value
  if (!origin || !view.value) return undefined
  const scope = scopeBefore(view.value.end, s?.scope_changes, s?.measure_scope ?? origin)
  return (c: Check) => comparable(c, scope, origin)
})
const selection = computed(() => (view.value && rawOn.value
  ? selectionStats(checksSeen.value, rawTimes.value, view.value.start, view.value.end, matchesStatus.value, compares.value) : null))
const selectionCounts = computed(() => {
  const v = view.value
  if (!v || rawOn.value || !seriesSeen.value) return null
  // Les tranches que la plage touche : le cadre de la barre peut en couper une.
  const touched = (s: Series | null | undefined) => s?.buckets.filter(b => Date.parse(b.t) + step.value > v.start && Date.parse(b.t) < v.end)
  const sum = (list: Bucket[] | undefined, of: (b: Bucket) => number) => (list ? list.reduce((n, b) => n + of(b), 0) : null)
  const kept = touched(statusParam.value ? filteredSeen.value : seriesSeen.value)
  return { checks: sum(touched(seriesSeen.value), b => b.checks)!, matching: sum(kept, b => b.checks), failures: sum(kept, b => bucketParts(b).failures) }
})
const partialSlices = computed(() => {
  const v = view.value, o = overview.value
  return !rawOn.value && !!v && !!o && !!step.value && ((v.start - o.start) % step.value !== 0 || (v.end - o.start) % step.value !== 0)
})
// Les mesures brutes les plus anciennes sont purgées : une sélection qui commence avant elles n'est couverte qu'en partie.
const rawFrom = computed(() => {
  const c = stats.value?.coverage
  if (!view.value || !rawOn.value || !c || c.resolutions.every(r => r === 'raw')) return null
  const from = Date.parse(c.segments.find(s => s.resolution === 'raw')?.from ?? c.effective_to)
  return from > view.value.start ? from : null
})

// ---- export CSV ----
// 1 h à 24 h : chaque requête, assemblée ici. Au-delà : les résumés par heure ou par jour, que l'API envoie déjà prêts
// (elle les garde bien après les mesures brutes).
const EXPORTS = [
  { key: '1', label: 'mon.exp.1h', hours: 1 }, { key: '6', label: 'mon.exp.6h', hours: 6 },
  { key: '24', label: 'mon.exp.24h', hours: 24 },
  { key: '7d', label: 'mon.exp.7d', range: '7d', precision: 'hour' }, { key: '30d', label: 'mon.exp.30d', range: '30d', precision: 'hour' },
  { key: 'last_month', label: 'mon.exp.lastMonth', range: 'last_month', precision: 'day' },
  { key: '365d', label: 'mon.exp.365d', range: '365d', precision: 'day' },
]
const exportKey = ref('1')
const exportChoice = computed(() => EXPORTS.find(e => e.key === exportKey.value) ?? EXPORTS[0]!)
const exportHours = computed(() => exportChoice.value.hours ?? 1)
const exporting = ref(false)
async function exportCsv() {
  const choice = exportChoice.value
  if (choice.precision) { // résumés : l'API fait le fichier
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone
    const a = document.createElement('a')
    a.href = `/api/monitors/${id.value}/export?range=${choice.range}&precision=${choice.precision}&format=csv&tz=${encodeURIComponent(tz)}`
    a.click()
    return
  }
  exporting.value = true
  try {
    const from = new Date(Date.now() - exportHours.value * 3600_000).toISOString()
    const name = m.value?.name ?? 'requetes' // le fichier reste celui de cette URL, même si la page change pendant l'export
    const rows = await fetchWindow(id.value, from) // l'API renvoie au plus 1000 requêtes par appel : fetchWindow remonte le temps
    const url = URL.createObjectURL(new Blob([checksCsv(rows.reverse())], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `${name}-${exportHours.value}h.csv`.replace(/[^\w.-]+/g, '_')
    a.click()
    URL.revokeObjectURL(url)
  } finally {
    exporting.value = false
  }
}

// ---- redirections ----
/** Ce que les redirections ont pris, et si la mesure les compte. '' sans redirection. */
function redirectLine(c: Check): string {
  if (!c.redirects) return c.redirect_ignored ? t('scope.ignored') : ''
  const ms = fmtMs(c.redirect_ms), n = c.redirects
  return c.measure_scope === 'final' ? t('scope.inFinal', { n, ms }, n) : t('scope.inPath', { n, ms, share: fmtShare(c.redirect_ms ?? 0, c.path_ms ?? c.total_ms) }, n)
}
// L'historique dit où le périmètre a changé, entre deux requêtes qui l'ont enregistré.
const newScope = (i: number) => {
  const to = allChecks.value[i]?.measure_scope, from = allChecks.value[i + 1]?.measure_scope
  return from && to && from !== to ? `${t('scope.cut')} (${t(`scope.short.${from}`)} → ${t(`scope.short.${to}`)})` : ''
}

// Icône du domaine, à côté du nom de l'URL.
const iconSrc = computed(() => `/api/domains/${m.value?.domain_id}/icon?v=${m.value?.icon_v}`)

const thresholds = computed(() => {
  const x = m.value
  if (!x) return []
  return [...PHASES.map(p => ({ label: p.label, v: p.limit(x) })), { label: t('iss.totalTime'), v: x.max_total_ms }].filter(th => th.v != null)
})
// D'où vient l'adresse : le DNS n'a été interrogé que si un serveur DNS est noté dans la mesure. Sans lui, l'adresse est
// celle imposée à l'URL (IP à contacter) ou écrite dans l'URL elle-même.
const ipOrigin = computed(() => {
  const c = m.value?.last_check
  if (!c?.ip) return ''
  if (c.dns_server) return t('mon.ipDns')
  return m.value?.target_ip && m.value.target_ip === c.ip ? t('mon.ipForced') : t('mon.ipNoDns')
})
// Le certificat qui prend fin le premier parmi les destinations https de l'URL ; à défaut, celui de la dernière mesure.
const certEnd = computed(() => m.value?.tls?.not_after ?? m.value?.last_check?.tls_expiry)
const certDays = computed(() => daysUntil(certEnd.value, now.value))
const alertsText = computed(() => {
  const x = m.value
  if (!x || (!x.alert_enabled && !x.alert_slow)) return t('mon.alerts.off')
  const what = [x.alert_enabled ? t('mon.alerts.down') : '', x.alert_slow ? t('mon.alerts.slow') : ''].filter(Boolean).join(t('mon.alerts.and'))
  return t('mon.alerts.text', { what, n: x.failure_threshold }, x.failure_threshold)
})

// Prochain poll : le checker relance l'URL à intervalle fixe, donc dernière requête + fréquence.
// Juste après l'échéance, la requête est en cours (jusqu'au délai max) ou pas encore affichée (actualisation toutes les 30 s).
// Au-delà, elle aurait dû arriver : le checker est peut-être arrêté.
const nextPoll = computed(() => {
  const x = m.value
  if (!x) return null
  if (!x.enabled) return { text: t('mon.next.paused'), late: false }
  if (x.planned?.mode === 'suspend') return { text: t('mon.next.suspended', { time: fmtDateTime(x.planned.ends_at) }), late: false }
  if (!x.last_check) return { text: t('mon.next.imminent'), late: false }
  const at = new Date(x.last_check.checked_at).getTime() + x.interval_seconds * 1000
  const left = (at - now.value) / 1000
  if (left > 0) return { text: t('mon.next.in', { t: fmtSeconds(left) }), late: false }
  if (-left <= x.timeout_seconds + 35) return { text: t('mon.next.running'), late: false }
  return { text: t('mon.next.late', { t: fmtSeconds(-left) }), late: true }
})
</script>

<template>
  <div>
    <LoadError v-if="error" :error="error" />
    <LoadingSpinner v-else-if="!m" />
    <template v-else>
      <nav class="crumbs" :aria-label="t('mon.crumbs')">
        <NuxtLinkLocale :to="{ path: home, query: route.query }">{{ t('nav.domains') }}</NuxtLinkLocale>
        <span aria-hidden="true">/</span>
        <NuxtLinkLocale :to="{ path: `/domains/${m.domain_id}`, query: route.query }">{{ m.domain }}</NuxtLinkLocale>
      </nav>

      <header class="head" :class="m.status">
        <div class="title">
          <img v-if="m.icon_v" :src="iconSrc" class="icon-prev" alt="" width="32" height="32" :title="t(m.icon_manual ? 'mon.iconManual' : 'mon.iconFound')">
          <h1 class="headline">{{ m.name }}</h1>
        </div>
        <p class="url"><span class="method">{{ m.method }}</span> <a :href="m.url" target="_blank" rel="noopener noreferrer">{{ readableUrl(m.url) }}</a></p>
        <div class="state">
          <StatusDot :status="m.status" size="md" />
          <div>
            <p v-if="m.last_check?.maintenance" class="maint" role="status">{{ t('mon.maint', { word: m.maintenance_word || t('mon.maintDefault') }) }}</p>
            <p class="sentence">{{ sentence }}</p>
            <p v-if="m.planned && m.status !== 'paused'" class="stage"><ClientOnly>{{ t(m.planned.mode === 'suspend' ? 'mon.plannedSuspend' : 'mon.plannedObserve', { time: fmtDateTime(m.planned.ends_at) }) }}</ClientOnly></p>
            <p v-else-if="m.planned" class="stage">{{ t('mon.plannedPaused') }}</p>
            <p v-if="detail" class="detail">{{ detail }}</p>
            <p v-if="outageStage(m)" class="stage">{{ outageStage(m) }}</p>
          </div>
        </div>
      </header>

      <!-- Seulement quand la période lue n'est pas celle demandée (mesures brutes purgées) ; ne concerne que ces statistiques,
           pas les graphiques, qui sont découpés en tranches entières. -->
      <PeriodNote v-if="stats?.coverage" :coverage="stats.coverage" :since="stats.since" :until="stats.until" />
      <p v-if="statsErr && !stats" class="down-t" role="alert">{{ t('load.periodFailed', { range: rangeLabel }) }}</p>
      <p id="metrics-scope" class="muted scope">{{ t('mon.metricsLabel', { range: rangeLabel }) }}</p>
      <dl class="metrics" aria-labelledby="metrics-scope">
        <Metric :label="t('mon.m.uptime')" :value="metric(s => fmtPct(s.up_pct))" :tone="uptimeTone" :hint="t('mon.m.uptimeHint', { range: rangeLabel })" />
        <Metric :label="t('mon.m.downtime')" :value="metric(s => fmtPct(s.down_pct))" :tone="downTone" :hint="t('mon.m.downtimeHint', { range: rangeLabel })" />
        <Metric v-if="stats?.maintenance_unknown" :label="t('mon.m.maintenance')" :value="t('mon.m.maintenanceUnknown')" :hint="t('mon.m.maintenanceUnknownHint')" />
        <Metric v-else :label="t('mon.m.maintenance')" :value="metric(s => fmtPct(s.maintenance_pct))" :hint="t('mon.m.maintenanceHint', { range: rangeLabel })" />
        <Metric :label="t('mon.m.median')" :value="metric(s => fmtMs(s.p50_total_ms))" :hint="t('mon.m.medianHint')" />
        <Metric :label="t('mon.m.trim')" :value="metric(s => estimate(s.trim_mean_total_ms))" :hint="stats?.estimated ? t('mon.m.estimatedHint') : t('mon.m.trimHint')" />
        <Metric label="p95" :value="metric(s => estimate(s.p95_total_ms))" :hint="stats?.estimated ? t('mon.m.estimatedHint') : t('mon.m.p95Hint')" />
        <Metric label="p99" :value="metric(s => fmtMs(s.p99_total_ms))" :hint="t('mon.m.p99Hint')" />
        <Metric :label="t('mon.m.failures')" :value="metric(s => `${failures} / ${s.checks}`)" :tone="failures ? 'down' : null" />
        <Metric :label="t('mon.m.avgSize')" :value="metric(s => fmtBytes(s.avg_size_bytes))" />
      </dl>
      <ScopeNote v-if="stats" :stats="stats" />

      <section class="block">
        <div class="block-head">
          <h2 class="section-title">{{ t('mon.latency') }}</h2>
        </div>
        <div class="chart-tools">
          <div class="pickers">
          <div class="picker" role="group" :aria-label="t('mon.dataShown')">
            <button v-for="c in choices" :key="c.key" type="button" :aria-pressed="!rawOn && show[c.key]" @click="toggle(c.key)">{{ t(c.label) }}</button>
          </div>
          <div class="picker" role="group" :aria-label="t('mon.precision')">
            <button type="button" :aria-pressed="raw" :title="t('mon.rawHint')" @click="raw = !raw">{{ rawLoading ? t('mon.rawLoading') : t('mon.raw') }}</button>
          </div>
          </div>
          <div v-if="codeClasses.length" class="codes">
            <div class="picker" role="group" :aria-label="t('mon.codeFilter')">
              <button type="button" :aria-pressed="!pickedClasses.length" :title="t('mon.codeAllHint')" @click="clearCodes">{{ t('mon.codeAll') }}</button>
              <button v-for="c in codeClasses" :key="c.cl" type="button" :aria-pressed="pickedClasses.includes(c.cl)"
                      :title="t('mon.codeCount', { n: c.count }, c.count)" @click="toggleClass(c.cl)">{{ CLASS_LABEL(c.cl) }}</button>
            </div>
            <div v-if="codesShown.length" class="picker" role="group" :aria-label="t('mon.codePrecise')">
              <button v-for="c in codesShown" :key="c.code" type="button" :aria-pressed="pickedCodes.includes(c.code)"
                      :title="t('mon.codeCount', { n: c.count }, c.count)" @click="toggleCode(c.code)">{{ c.code }}</button>
            </div>
          </div>
          <div class="legend-line">
            <PhaseLegend :avg="rawOn || show.avg" :min="!rawOn && show.min" :max="!rawOn && show.max" :p95="showExtras" :trim="showExtras"
                         :selected="only" :proxy="chartProxy" :cut="chartCut" @hover="hl = $event" @toggle="pick" />
            <ChartHelp />
          </div>
        </div>
        <ZoomBar :domain="domain" :view="view" :step="rawOn ? 0 : step" :note="zoomNote" @select="zoomTo" />
        <LatencyChart ref="chartEl" :buckets="chartBuckets" :threshold="m.max_total_ms" :highlight="hl" :only="only"
                      :times="rawOn ? rawPoints.times : undefined" :domain="domain" :view="view" :gesture="gesture" :scope="`${id} ${range} ${rawOn}`"
                      :step="rawOn ? 0 : step" :state="chartState"
                      :avg="rawOn || show.avg" :min="!rawOn && show.min" :max="!rawOn && show.max" :p95="showExtras" :trim="showExtras"
                      :zero-empty="!!statusParam"
                      @select="zoomTo" @back="unzoom(zooms.slice(0, -1))" @reset="unzoom([])">
          <div class="strip-wrap">
            <StripWindow :shown="shownView" :view="view" :domain="domain" :min="rawOn ? MIN_SPAN : step" :step="step || 60000" :scope="`${id} ${range} ${rawOn}`"
                         @start="startMove" @move="preview = $event" @end="endMove" @hover="strip?.pointAt($event)" @leave="strip?.clear()">
              <HistoryStrip ref="strip" :buckets="seriesSeen?.buckets ?? []" :height="16" fit interactive :active="stripWindow" :planned="seriesSeen?.planned"
                            :bounds="domain" :quiet="!!preview" />
            </StripWindow>
            <div class="strip-axis faint" v-if="seriesSeen?.buckets.length">
              <LocalTime :iso="domain ? new Date(domain.start).toISOString() : seriesSeen.buckets[0]!.t" />
              <span v-if="seriesSeen.planned?.length || seriesSeen.buckets.some(b => b.maintenance || b.planned)" class="key"><span class="sw" aria-hidden="true" />{{ t('mon.m.maintenance') }}</span>
              <span>{{ t('mon.now') }}</span>
            </div>
          </div>
          <template #after>
            <SelectionStats :view="shownView" :step="rawOn ? 0 : step" :stats="selection" :counts="selectionCounts" :filtered="!!statusParam" :raw-from="rawFrom"
                            :pending="!!preview" :partial="partialSlices" />
          </template>
        </LatencyChart>
      </section>

      <div class="two">
        <section class="block">
          <h2 class="section-title">{{ t('mon.lastRequest') }}</h2>
          <template v-if="m.last_check">
            <p class="muted hint">
              <ClientOnly>{{ t('mon.lastLine', { ago: fmtAgo(m.last_check.checked_at, now), code: m.last_check.status_code || t('mon.noCode'), size: fmtBytes(m.last_check.size_bytes) }) }}</ClientOnly>
            </p>
            <p v-if="redirectLine(m.last_check)" class="muted hint after">{{ redirectLine(m.last_check) }}</p>
            <p v-if="!m.last_check.status_code" class="down-t fail">{{ errorAt(errorText(m.last_check.error), m.last_check) }}</p>
            <Waterfall v-if="m.last_check.total_ms" :check="m.last_check" :monitor="m" />
          </template>
          <p v-else class="empty">{{ t('mon.noRequest', { n: m.interval_seconds }) }}</p>
        </section>

        <section class="block">
          <h2 class="section-title">{{ t('mon.conf') }}</h2>
          <dl class="conf">
            <dt>{{ t('mon.pollRow') }}</dt>
            <dd>
              {{ t('mon.pollEvery', { n: m.interval_seconds }) }}<template v-if="nextPoll">,
                <span :class="{ 'deg-t': nextPoll.late }"><ClientOnly>{{ nextPoll.text }}</ClientOnly></span></template>
            </dd>
            <dt>{{ t('mon.timeout') }}</dt><dd>{{ m.timeout_seconds }} s</dd>
            <dt>{{ t('scope.title') }}</dt><dd>{{ t(`scope.${scopeOf(m)}`) }}</dd>
            <dt>{{ t('mon.expectedResponse') }}</dt><dd>{{ m.expected_status ? t('mon.expectedCode', { n: m.expected_status }) : t('mon.expectedDefault') }}</dd>
            <dt>{{ t('mon.expectedText') }}</dt><dd>{{ m.expected_body ? t('mon.quoted', { text: m.expected_body }) : t('mon.none') }}</dd>
            <dt>{{ t('mon.alertsRow') }}</dt><dd>{{ alertsText }}</dd>
            <template v-if="m.baseline || (m.alert_slow && m.scope_origin)">
              <dt>{{ t('mon.baseline') }}</dt>
              <dd v-if="m.baseline?.ready"><span class="muted">{{ t('mon.baselineText', { p50: fmtMs(m.baseline.p50_ms), n: m.baseline.samples, after: fmtMs(m.baseline.slow_after_ms), extra: m.max_total_ms != null ? t('mon.baselineExtra') : '' }) }}</span></dd>
              <dd v-else class="muted">{{ t(m.scope_origin ? 'scope.relearning' : 'mon.baselineLearning') }}</dd>
            </template>
            <template v-if="m.maintenance_word"><dt>{{ t('mon.maintenanceRow') }}</dt><dd>{{ t('mon.maintenanceIf', { word: m.maintenance_word }) }}</dd></template>
            <dt>{{ t('mon.thresholds') }}</dt>
            <dd>
              <template v-if="thresholds.length"><span v-for="th in thresholds" :key="th.label" class="thr">{{ th.label }} {{ fmtMs(th.v) }}</span></template>
              <template v-else>{{ t('mon.none') }}</template>
            </dd>
            <dt>{{ t('mon.dnsServer') }}</dt><dd>{{ dnsLabel(m.last_check?.dns_server) }}</dd>
            <dt>{{ t('mon.ipAddress') }}</dt><dd>{{ m.last_check?.ip || '—' }}<span v-if="ipOrigin" class="muted"> ({{ ipOrigin }})</span></dd>
            <dt>{{ t('mon.cert') }}</dt>
            <dd :class="certDays != null && certDays < certWarnDays ? (certDays < certCritDays ? 'down-t' : 'deg-t') : ''">
              <template v-if="certEnd">
                <template v-if="m.tls?.host">{{ m.tls.host }}, </template>
                <i18n-t :keypath="certDays! < 0 ? 'mon.certExpired' : 'mon.certExpires'" tag="span">
                  <template #date><LocalTime :iso="certEnd" mode="date" /></template>
                  <template #n>{{ certDays }}</template>
                </i18n-t>
              </template>
              <template v-else>—</template>
              <TlsLock v-if="m.tls" :summary="m.tls" :monitor-id="m.id" :name="readableUrl(m.url)" />
            </dd>
          </dl>
        </section>
      </div>

      <section class="block">
        <h2 class="section-title">{{ t('mon.errors', { range: rangeLabel }) }}</h2>
        <table v-if="errors?.length" class="grid-table errs stack nohead">
          <thead><tr><th>{{ t('mon.errError') }}</th><th class="r">{{ t('mon.errCount') }}</th><th class="hide-sm">{{ t('mon.errFirst') }}</th><th>{{ t('mon.errLast') }}</th></tr></thead>
          <tbody>
            <tr v-for="e in errors" :key="e.error + e.status_code">
              <td class="down-t main-cell">{{ errorText(e.error) }}</td>
              <td class="r num" :data-label="t('mon.errCount')">{{ e.count }}</td>
              <td class="muted hide-sm half" :data-label="t('mon.errFirst')"><LocalTime :iso="e.first" /></td>
              <td class="muted half" :data-label="t('mon.errLast')"><LocalTime :iso="e.last" /></td>
            </tr>
          </tbody>
        </table>
        <p v-else-if="errors" class="muted">{{ t('mon.noErrors') }}</p>
        <p v-else-if="errorsErr" class="down-t" role="alert">{{ t('load.periodFailed', { range: rangeLabel }) }}</p>
        <p v-else class="muted">{{ t('mon.rawLoading') }}</p>
      </section>

      <section class="block">
        <h2 class="section-title">{{ t('mon.sizeTitle', { range: rangeLabel }) }}</h2>
        <p class="muted hint">{{ t('mon.sizeHint') }}</p>
        <div class="size">
          <table class="grid-table size-table">
            <tbody>
              <tr><th scope="row">{{ t('mon.sizeStart') }}</th><td class="r num">{{ fmtBytes(sizeChange.first) }}</td></tr>
              <tr><th scope="row">{{ t('mon.sizeEnd') }}</th><td class="r num">{{ fmtBytes(sizeChange.last) }}</td></tr>
              <tr><th scope="row">{{ t('mon.sizeChange') }}</th><td class="r num">{{ sizeChange.pct }}</td></tr>
            </tbody>
          </table>
          <MultiLineChart :lines="sizeLine" :height="180" :format="fmtBytes" />
        </div>
      </section>

      <section class="block">
        <div class="block-head">
          <h2 class="section-title">{{ t('mon.requests') }}</h2>
          <div class="export">
            <label for="export-range" class="muted">{{ t('mon.exportLabel') }}</label>
            <select id="export-range" v-model="exportKey">
              <option v-for="e in EXPORTS" :key="e.key" :value="e.key">{{ t(e.label) }}</option>
            </select>
            <button type="button" :disabled="exporting" @click="exportCsv">{{ exporting ? t('mon.exporting') : t('mon.exportCsv') }}</button>
          </div>
        </div>
        <div class="table-scroll">
          <table class="grid-table checks">
            <thead>
              <tr>
                <th>{{ t('mon.colTime') }}</th><th class="hide-sm">{{ t('mon.ipAddress') }}</th><th class="r">{{ t('dp.colCode') }}</th>
                <th v-for="p in tablePhases" :key="p.key" class="r hide-sm">{{ p.label }}</th>
                <th class="r">{{ t('dp.colTotal') }}</th><th class="r hide-sm">{{ t('dp.colSize') }}</th><th>{{ t('mon.colResult') }}</th>
                <th v-if="hasTrace"><span class="visually-hidden">{{ t('mon.colPage') }}</span></th>
              </tr>
            </thead>
            <tbody>
              <template v-for="(c, i) in allChecks" :key="c.id">
              <tr>
                <td class="nowrap"><LocalTime :iso="c.checked_at" /></td>
                <td class="ip hide-sm" :class="{ changed: ipChanged(i) }"
                    :title="ipChanged(i) ? t('mon.ipChanged', { ip: allChecks[i + 1]!.ip }) : undefined">{{ c.ip || '—' }}</td>
                <td class="r num" :class="{ 'down-t': !c.success && !c.planned_id }">{{ c.status_code || '—' }}</td>
                <td v-for="p in tablePhases" :key="p.key" class="r num hide-sm"
                    :class="{ 'deg-t': overLimit(c, p.key, limitsFor(m, c)), 'down-t': !c.planned_id && failedPhase(c) === p.key }" :title="phaseNote(c, p)">{{ phaseText(c, p) }}</td>
                <td class="r num">{{ fmtMs(c.total_ms) }}</td>
                <td class="r num hide-sm">{{ fmtBytes(c.size_bytes) }}</td>
                <td :class="c.maintenance || c.planned_id ? 'maint-t' : c.success ? 'muted' : 'down-t'">{{ c.maintenance ? t('mon.resultMaintenance') : c.success ? t('mon.resultOk') : errorAt(errorText(c.error), c) }}<span v-if="c.redirects"> · <button type="button" class="hops" :data-redirects="c.id">{{ t('scope.hops', { n: c.redirects }, c.redirects) }}</button></span><span v-if="c.planned_id"> · {{ t('mon.resultPlanned') }}</span></td>
                <td v-if="hasTrace" class="r">
                  <button v-if="c.trace" type="button" class="page-btn" :aria-label="t('mon.pageLabel', { time: fmtDateTime(c.checked_at) })" @click="traceOf = c">{{ t('mon.pageBtn') }}</button>
                </td>
              </tr>
              <tr v-if="newScope(i)" class="scope-row"><td :colspan="tablePhases.length + 7">{{ newScope(i) }}</td></tr>
              </template>
            </tbody>
          </table>
          <RedirectTip :checks="allChecks" />
        </div>
        <TraceDialog v-if="traceOf" :monitor-id="m.id" :check="traceOf" @close="traceOf = null" />
        <button v-if="allChecks.length && !exhausted" type="button" class="more" :disabled="loadingMore" @click="loadMore">
          {{ loadingMore ? t('mon.rawLoading') : t('mon.loadMore') }}
        </button>
      </section>
    </template>
  </div>
</template>

<style scoped>
.crumbs { display: flex; gap: 8px; font-size: var(--step--1); color: var(--ink-2); margin-bottom: 8px; }
.head { margin-bottom: 36px; }
.url { margin: 10px 0 0; color: var(--ink-2); overflow-wrap: anywhere; }
.method { font-weight: 650; font-stretch: 85%; color: var(--ink-3); }
.state { display: flex; gap: 14px; align-items: flex-start; margin-top: 24px; padding: 16px 0 0; border-top: 3px solid var(--state, var(--line)); max-width: 70ch; }
.state :deep(.dot) { margin-top: 0.45em; }
.head.down { --state: var(--down); }
.head.maintenance { --state: var(--maint); }
.head.degraded { --state: var(--degraded); }
.head.up { --state: var(--up); }
.head.down .state { box-shadow: 0 -8px 16px -12px var(--down); }
.head.down .sentence { text-shadow: var(--glow-down); }
.head.degraded .state { box-shadow: 0 -8px 16px -12px var(--degraded); }
.sentence { margin: 0; font-family: var(--font-mono); font-size: var(--step-2); font-weight: 600; letter-spacing: -0.02em; line-height: 1.2; }
.detail { margin: 6px 0 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
.stage { margin: 6px 0 0; color: var(--ink-2); font-size: var(--step--1); }
.scope { margin: 0 0 10px; font-size: var(--step--1); }
.metrics { display: grid; grid-template-columns: repeat(9, minmax(0, 1fr)); gap: 16px 14px; margin: 0 0 8px; }
.block { margin-top: 48px; }
.block-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; margin-bottom: 4px; }
.hint { margin: 4px 0 16px; font-size: var(--step--1); }
.hint.after { margin-top: -12px; }
.legend-line { display: flex; align-items: center; gap: 10px; margin-left: auto; } /* la légende puis le « ? » restent calés à droite, au bord du graphique */
.chart-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 24px; margin: 12px 0 12px; }
.pickers { display: flex; gap: 6px; }
.codes { display: flex; flex-wrap: wrap; gap: 6px; }
/* La légende reste à droite ; les boutons de gauche gardent leur place, seuls les codes précis s'ajoutent à droite de « Tous ». */
.picker { display: flex; gap: 2px; border: 1px solid var(--line); border-radius: 8px; padding: 2px; background: var(--surface); }
.picker button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 4px 12px; border-radius: 6px; cursor: pointer; font-stretch: 90%;
}
.picker button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.picker button:hover:not([aria-pressed='true']) { color: var(--ink); }
.export { display: flex; align-items: center; gap: 8px; font-size: var(--step--1); }
.export select, .export button {
  font: inherit; font-size: var(--step--1); color: var(--ink); background: var(--surface);
  border: 1px solid var(--line); border-radius: 8px; padding: 6px 10px; cursor: pointer;
}
.export button:hover:not(:disabled), .export select:hover { border-color: var(--ink-2); }
.export button:disabled { opacity: 0.6; cursor: wait; }
.picker button:disabled { opacity: 0.4; cursor: not-allowed; }
.strip-wrap { margin-top: 4px; }
.strip-axis .key { display: inline-flex; align-items: center; gap: 6px; color: var(--ink-2); }
.strip-axis .sw { width: 10px; height: 10px; border-radius: 2px; background: var(--maint); }
.strip-axis { display: flex; flex-wrap: wrap; justify-content: space-between; gap: 0 16px; font-size: var(--step--1); margin-top: 6px; }
.two { display: grid; grid-template-columns: 1.2fr 1fr; gap: 0 64px; }
.conf { display: grid; grid-template-columns: max-content 1fr; gap: 8px 20px; margin: 16px 0 0; }
.conf dt { color: var(--ink-2); }
.conf dd { margin: 0; min-width: 0; overflow-wrap: anywhere; } /* un nom d'hôte long se coupe */
.title { display: flex; align-items: center; gap: 14px; }
/* Fond clair : les favicons sont dessinés pour un onglet clair, plusieurs disparaîtraient sur du noir. */
.icon-prev { flex: none; box-sizing: content-box; padding: 3px; border-radius: 6px; background: #d9d7d3; object-fit: contain; }
.thr { display: inline-block; margin-right: 14px; white-space: nowrap; }
.down-t { color: var(--down); }
.fail { margin: 0 0 10px; font-weight: 600; overflow-wrap: anywhere; }
.deg-t { color: var(--degraded); font-weight: 600; }
.table-scroll { overflow-x: auto; }
.checks td, .checks th { font-size: var(--step--1); padding-top: 9px; padding-bottom: 9px; }
.nowrap { white-space: nowrap; }
.maint { margin: 0 0 4px; font-weight: 600; color: var(--maint); }
.maint-t { color: var(--maint); font-weight: 600; }
.ip { font-family: var(--font-mono); white-space: nowrap; color: var(--ink-2); }
.ip.changed { color: var(--degraded); font-weight: 600; text-decoration: underline dotted; text-underline-offset: 3px; }
.hops {
  position: relative; padding: 0; border: 0; background: none; color: var(--ink-2); font: inherit; font-weight: 400; cursor: help;
  text-decoration: underline dotted; text-underline-offset: 3px;
}
.hops:hover { color: var(--ink); }
.hops:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 3px; }
@media (pointer: coarse) { .hops::after { content: ''; position: absolute; inset: -9px; } }
.scope-row td { border-bottom-style: dashed; border-bottom-color: var(--line-strong); color: var(--ink); font-weight: 600; }
.page-btn { font: inherit; font-size: var(--step--1); color: var(--ink); background: none; border: 1px solid var(--line); border-radius: 6px; padding: 2px 10px; cursor: pointer; }
.page-btn:hover { border-color: var(--ink-2); }
.size { display: grid; grid-template-columns: 200px 1fr; gap: 0 32px; align-items: start; }
.size-table th { padding: 14px 12px 14px 0; font-weight: 500; border-bottom: 1px solid var(--line-soft); }
.size-table td { font-weight: 600; }
.more {
  margin-top: 16px; font: inherit; background: none; border: 1px solid var(--line); color: var(--ink);
  border-radius: 8px; padding: 8px 14px; cursor: pointer;
}
.more:hover { border-color: var(--ink-2); }
.more:disabled { opacity: 0.6; cursor: wait; }
@media (max-width: 1180px) { .metrics { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 20px 24px; } .two { grid-template-columns: 1fr; } .size { grid-template-columns: 1fr; } }
@media (max-width: 720px) {
  .pickers, .export { flex-wrap: wrap; }
  .export select { min-width: 0; max-width: 100%; }
  .picker button, .export select, .export button, .page-btn { min-height: 40px; }
  .hide-sm { display: none; }
  .headline { font-size: var(--step-3); overflow-wrap: anywhere; }
  .metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
/* Téléphone et tablette : une fiche par erreur (voir .stack). */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) { .errs.stack td.half { grid-column: span 2; } }
@media (max-width: 640px) { .checks th, .checks td { padding-right: 8px; } } /* les cinq colonnes restent visibles à 390 px */
</style>
