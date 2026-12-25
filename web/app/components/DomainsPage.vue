<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'
import type { CountSeries, DomainSummary, Group, GroupOverview, Monitor, Overview, PeriodStats } from '~/utils/types'

const { t } = useI18n()
const { range, label: rangeLabel, carry } = useRange()
const route = useRoute()
const router = useRouter()
const bare = useBarePath()
const localePath = useLocalePath()

// Affichage et filtre de domaine dans l'adresse : /?vue=grille&domaine=wiki (partageable ; /domaines en mode public).
// Sans paramètre, le dernier affichage choisi (cookie) est repris. Par défaut, la liste. Les affichages proposés sont ceux du
// site, moins ceux que le compte a masqués (voir useViews) : une adresse qui demande un affichage absent montre celui par défaut.
// L'affichage décide aussi de ce qui est lu (plus bas).
const { available: views, fallback: defaultView } = useViews()
const saved = useCookie<string>('monitoring-vue', { default: () => '', maxAge: 60 * 60 * 24 * 365 })
const view = computed<View>(() => {
  const asked = route.query.vue ?? saved.value
  return isView(asked) && views.value.includes(asked) ? asked : defaultView.value
})
const { mode, withSubs, setWithSubs } = useDisplayMode()
const inGroups = computed(() => mode.value === 'groupes')

// Chaque adresse n'est lue que si ce qui est affiché s'en sert (option enabled) : ni au chargement, ni au changement de période,
// ni à l'actualisation. Quand elle redevient utile (autre affichage, autre mode), elle est relue tout de suite (watch plus bas).
//
// Les domaines sont rendus sur le serveur (la liste et ses liens sont dans le HTML ; la carte par groupe en dessine l'arbre). La
// vue d'ensemble et les historiques arrivent ensuite. La vue d'ensemble reste côté navigateur : le bandeau et la barre de gauche
// lisent la même adresse sans rendu serveur, et les deux manières de la lire ne s'accordent pas à l'hydratation.
const { data: overview, error: oErr, refresh: r1 } = useApi<Overview>('/api/overview')
const { data: domains, error: dErr, refresh: r2 } = useApi<DomainSummary[]>('/api/domains', { server: true })
// Les groupes : un sélecteur ne garde que les domaines d'un groupe. Aucun groupe, aucun sélecteur.
const { data: groups, refresh: r4 } = useApi<Group[]>('/api/groups', { server: true }) // même lecture que l'en-tête (rendu serveur)
// Affichage par groupe : l'état de chaque groupe d'après ses règles ET / OU (il ne dépend pas de la période : un changement de
// période ne le relit pas), et son historique (somme de ses domaines).
const { data: groupsOv, error: gOvErr, refresh: r5 } = useApi<GroupOverview[]>('/api/groups/overview', { enabled: inGroups })
const byGroup = computed(() => inGroups.value && (groupsOv.value?.length ?? 0) > 0)
// Les groupes arrivent après la page : tant qu'ils ne sont pas lus, la page attend au lieu d'afficher les domaines un instant.
const groupsPending = computed(() => inGroups.value && !groupsOv.value && !gOvErr.value)
const groupMode = computed(() => byGroup.value || groupsPending.value)
// Les historiques (la carte n'en montre aucun) et les URL de la carte (voir listReads). Seuls les comptes de chaque tranche
// servent aux historiques : fields=counts évite de calculer les moyennes et les p95 de tous les domaines.
const reads = computed(() => listReads({ view: view.value, inGroups: inGroups.value, groupMode: groupMode.value }))
const needDomainSeries = computed(() => reads.value.domainSeries)
const needGroupSeries = computed(() => reads.value.groupSeries)
const onMap = computed(() => reads.value.monitors)
const { data: series, refresh: r3 } = useApi<CountSeries[]>('/api/domains/series', {
  query: computed(() => ({ range: range.value, points: 48, fields: 'counts' })), enabled: needDomainSeries, exact: true,
})
const { data: groupSeries, refresh: r6 } = useApi<CountSeries[]>('/api/groups/series', {
  query: computed(() => ({ range: range.value, points: 48 })), enabled: needGroupSeries, exact: true,
})
// Les indicateurs de la période, en une lecture pour tous les domaines. Sur 24 h, /api/domains et /api/overview les portent déjà.
// Les taux (la même lecture que la barre de gauche) arrivent d'abord : ils se lisent dans les cumuls. Le p95 demande toutes les
// mesures de la période : il se lit à part, et au-delà de 7 jours une actualisation sur dix suffit (toutes les 5 minutes).
const onDay = computed(() => range.value === DEFAULT_RANGE)
const needStats = computed(() => !onDay.value || groupMode.value)
const needP95 = computed(() => !onDay.value && reads.value.p95)
const { data: stats, error: statsErr, refresh: r8 } = useApi<PeriodStats>('/api/domains/stats', {
  query: computed(() => ({ range: range.value, fields: 'counts' })), enabled: needStats, exact: true,
})
const { data: p95Stats, error: p95Err, refresh: r9 } = useApi<PeriodStats>('/api/domains/stats', {
  query: computed(() => ({ range: range.value })), enabled: needP95, exact: true,
})
const { tick } = useLiveState()
const refreshP95 = async () => { if (rangeMs(range.value) <= rangeMs('7d') || tick.value % 10 === 0) await r9() }
const { data: allMonitors, error: mErr, refresh: r7 } = useApi<Monitor[]>('/api/monitors', { enabled: onMap })
// La carte date l'état qu'elle montre (dernière réponse reçue) et signale une actualisation en échec : l'état affiché reste
// alors celui de cette date.
const mapAt = ref<number | null>(null)
watch([domains, groupsOv, allMonitors], () => { mapAt.value = Date.now() }, { immediate: true })
const mapStale = computed(() => !!(mErr.value || (inGroups.value && gOvErr.value)) && !!allMonitors.value)
watch(inGroups, (on) => { if (on) r5() })
watch(needDomainSeries, (on) => { if (on) r3() })
watch(needGroupSeries, (on) => { if (on) r6() })
watch(onMap, (on) => { if (on) r7() })
// Une période déjà lue resert telle quelle quand on change d'affichage.
watch(needStats, (on) => { if (on && !stats.value) r8() })
watch(needP95, (on) => { if (on && !p95Stats.value) r9() })
const { ids: mySpaceIds, failed: spacesFailed, load: loadSpaces } = useMySpaces()
// Mes sites : les domaines des espaces dont on est propriétaire. Tant que les espaces ne sont pas lus, rien n'est montré (et la
// phrase « aucun domaine » attend aussi : elle serait fausse un instant).
const mine = computed(() => mode.value === 'perso')
const { subs: mySubs, failed: subsFailed, load: loadSubs } = useMySubscriptions(computed(() => mine.value && withSubs.value))
// Une lecture échouée n'est pas une liste vide : « Mes sites » le dit, et la lecture est retentée à chaque actualisation.
const mineFailed = computed(() => mine.value && ((mySpaceIds.value === null && spacesFailed.value) || (withSubs.value && mySubs.value === null && subsFailed.value)))
const mineLoading = computed(() => mine.value && !mineFailed.value && (mySpaceIds.value === null || (withSubs.value && mySubs.value === null)))
// Actualisation : une adresse inutile à l'affichage n'est pas relue (voir enabled plus haut).
useLive(r1, r2, r3, r4, r5, r6, r7, r8, refreshP95, async () => { if (mine.value) await Promise.all([loadSpaces(), loadSubs()]) })

// Un seul objet de période pour toutes les vues, leurs tris et leurs infobulles (voir utils/periodRates.ts).
const rates = computed(() => (onDay.value
  ? ratesNow(domains.value ?? [])
  : ratesOver(domains.value ?? [], stats.value, p95Stats.value, { stats: !!statsErr.value, p95: !!p95Err.value })))
const NO_RATE: Rate = { uptime: null, source: 'urls', urls: null, p95: null }
const rate = (d: DomainSummary) => rates.value.get(d.id) ?? NO_RATE
const ratesFailed = computed(() => (needStats.value && !!statsErr.value && !stats.value) || (needP95.value && !!p95Err.value && !p95Stats.value))
// Des mesures brutes de la période ont été purgées : le p95 exact n'existe plus, et les bornes lues peuvent différer.
const p95Purged = computed(() => !!p95Stats.value?.coverage.resolutions.some(r => r !== 'raw'))
const seriesById = computed(() => new Map((series.value ?? []).map(s => [s.id, s])))
const groupSeriesById = computed(() => new Map((groupSeries.value ?? []).map(s => [s.id, s])))

// Une seule adresse canonique, quels que soient l'affichage, le tri et la page choisis (/domaines en mode public, / sinon).
const { isPublic } = useSite()
useSeoPage({
  title: () => t('dom.seoTitle'),
  description: () => t('dom.seoDescription'),
  path: () => (isPublic.value ? '/domaines' : '/'),
})

// Texte d'aide sous la liste : il explique la vue affichée (et se lit par les moteurs de recherche).
const howtoOf = (name: string) => ({ title: t(`dom.howto.${name}.title`), paras: [t(`dom.howto.${name}.p1`), t(`dom.howto.${name}.p2`, { scale: t('dom.howto.scale') })] })
const HOWTO_KEY: Record<View, string> = { liste: 'list', grille: 'grid', ruche: 'honeycomb', favicons: 'favicons', carte: 'map' }
const howto = computed(() => howtoOf(byGroup.value && view.value !== 'carte' ? 'group' : HOWTO_KEY[view.value]))
// La carte par groupe cherche aussi dans les domaines.
const searchLabel = computed(() => t(groupMode.value ? (view.value === 'carte' ? 'map.search' : 'dom.searchGroup') : 'dom.searchDomain'))
function setView(v: View) {
  saved.value = v
  router.replace({ query: { ...route.query, vue: v, page: undefined } })
}
const search = computed({
  get: () => (typeof route.query.domaine === 'string' ? route.query.domaine : ''),
  set: (v: string) => { router.replace({ query: { ...route.query, domaine: v || undefined, page: undefined } }) },
})
// Tri de la liste : /?tri=p95&ordre=desc (partageable). Les valeurs absentes vont toujours en dernier.
// Par défaut (« état ») : les domaines en panne, puis lents, puis sans données, puis en ligne, chacun par nom,
// comme la grille et la ruche : une panne reste en haut de la page 1 au lieu de se perdre dans l'alphabet.
type SortKey = 'etat' | 'domaine' | 'en-ligne' | 'historique' | 'p95' | 'dispo' | 'panne' | 'lente'
const COLUMNS: Array<{ key: SortKey, label: string, cls: string }> = [
  { key: 'domaine', label: 'dom.colDomain', cls: '' },
  { key: 'en-ligne', label: 'dom.colOnline', cls: 'r' },
  { key: 'historique', label: 'dom.colHistory', cls: 'hist' },
  { key: 'p95', label: 'dom.colP95', cls: 'r' },
  { key: 'dispo', label: 'dom.colUptimeRange', cls: 'r' },
  { key: 'panne', label: 'dom.colDown', cls: 'r' },
  { key: 'lente', label: 'dom.colSlow', cls: 'r' },
]
const sortKey = computed<SortKey>(() => COLUMNS.find(c => c.key === route.query.tri)?.key ?? 'etat')
const sortDir = computed<'asc' | 'desc'>(() => (route.query.ordre === 'desc' ? 'desc' : 'asc'))
function sortBy(key: SortKey) {
  const dir = key === sortKey.value && sortDir.value === 'asc' ? 'desc' : 'asc' // même colonne : on inverse
  router.replace({ query: { ...route.query, tri: key, ordre: dir === 'asc' ? undefined : dir, page: undefined } })
}
const ariaSort = (key: SortKey) => (key !== sortKey.value ? 'none' : sortDir.value === 'asc' ? 'ascending' : 'descending')

// Valeur triée de chaque colonne. « En ligne » : part des URL en ligne (3 / 4 passe avant 1 / 1 en ordre croissant, c'est le plus malade).
// « Historique » : nombre de tranches de la période où il y a eu une panne ou une lenteur.
const sortValue: Record<SortKey, (d: DomainSummary) => string | number | null> = {
  'etat': d => statusRank[d.status],
  'domaine': d => d.name,
  'en-ligne': (d) => { const active = d.monitors - d.counts.paused; return active > 0 ? d.counts.up / active : null },
  'historique': (d) => {
    const s = seriesById.value.get(d.id)
    return s ? s.buckets.filter(b => bucketParts(b).failures > 0 || b.violations > 0).length : null
  },
  'p95': d => rate(d).p95 ?? null,
  'dispo': d => rate(d).uptime ?? null,
  'panne': d => d.counts.down,
  'lente': d => d.counts.degraded,
}
const listed = computed(() => {
  const get = sortValue[sortKey.value]
  const sign = sortDir.value === 'asc' ? 1 : -1
  return [...shown.value].sort((a, b) => {
    const x = get(a), y = get(b)
    if (x == null || y == null) return x == null && y == null ? a.name.localeCompare(b.name) : x == null ? 1 : -1
    const c = typeof x === 'string' ? x.localeCompare(y as string, langTag(), { numeric: true }) : x - (y as number)
    return c ? c * sign : a.name.localeCompare(b.name, langTag(), { numeric: true })
  })
})

// Pagination de la liste et de la grille : /?page=2&par=50 (partageable). La taille choisie est mémorisée (cookie).
// Chercher, trier ou changer d'affichage ramène à la première page. La ruche et les favicons ne sont pas paginés : ils montrent tout.
const PER_PAGE = [25, 50, 100] as const
const isPerPage = (n: number) => (PER_PAGE as readonly number[]).includes(n)
const savedPer = useCookie<number>('monitoring-par', { default: () => 25, maxAge: 60 * 60 * 24 * 365 })
const perPage = computed(() => {
  const q = Number(route.query.par)
  return isPerPage(q) ? q : isPerPage(Number(savedPer.value)) ? Number(savedPer.value) : 25
})
const pageCount = computed(() => Math.max(1, Math.ceil(shown.value.length / perPage.value)))
const page = computed(() => { // page demandée, ramenée dans les bornes (un domaine peut disparaître entre deux actualisations)
  const p = Math.floor(Number(route.query.page))
  return Math.min(Number.isFinite(p) && p >= 1 ? p : 1, pageCount.value)
})
const onPage = <T>(items: T[]) => items.slice((page.value - 1) * perPage.value, page.value * perPage.value)
const listedPage = computed(() => onPage(listed.value))
const shownPage = computed(() => onPage(shown.value))

const listTop = ref<HTMLElement>()
function setPage(p: number) {
  router.replace({ query: { ...route.query, page: p > 1 ? p : undefined } })
  // La barre est sous la liste : on remonte au début de la page suivante.
  const smooth = !window.matchMedia('(prefers-reduced-motion: reduce)').matches
  nextTick(() => listTop.value?.scrollIntoView({ block: 'start', behavior: smooth ? 'smooth' : 'auto' }))
}
function setPerPage(n: number) {
  savedPer.value = n
  router.replace({ query: { ...route.query, par: n === 25 ? undefined : n, page: undefined } })
}

// Infobulle de la disponibilité : d'où vient le chiffre et la moyenne des URL.
const uptimeHint = (d: DomainSummary) => rate(d).source === 'home'
  ? t('dom.hintHome', { pct: orWait(rate(d).urls, fmtPct) })
  : t('dom.hintUrls')
// Groupe choisi : /?groupe=<identifiant> (partageable). Un groupe qui n'existe plus est ignoré.
const group = computed(() => (groups.value ?? []).find(g => g.id === route.query.groupe) ?? null)
// ?groupe=aucun : les domaines qui ne sont dans aucun groupe (l'entrée « Sans groupe » de l'affichage par groupe).
const noGroup = computed(() => route.query.groupe === 'aucun' && (groups.value?.length ?? 0) > 0)
const groupId = computed({
  get: () => (noGroup.value ? 'aucun' : group.value?.id ?? ''),
  set: (v: string) => { router.replace({ query: { ...route.query, groupe: v || undefined, page: undefined } }) },
})
const shown = computed(() => {
  const q = search.value.trim().toLowerCase()
  const members = group.value ? new Set(group.value.all_domain_ids ?? group.value.domain_ids) : null // avec ses sous-groupes
  const grouped = noGroup.value ? new Set((groups.value ?? []).flatMap(g => g.domain_ids)) : null
  const spaces = mine.value ? new Set(mySpaceIds.value ?? []) : null
  // Y compris mes abonnements : les domaines suivis directement, et ceux des groupes suivis.
  const followed = new Set<string>()
  if (mine.value && withSubs.value && mySubs.value) {
    for (const id of mySubs.value.domains) followed.add(id)
    for (const g of groups.value ?? []) if (mySubs.value.groups.includes(g.id)) for (const id of g.all_domain_ids ?? g.domain_ids) followed.add(id)
  }
  const all = mine.value && withSubs.value && !!mySubs.value?.all // abonné à tous les domaines
  return (domains.value ?? []).filter(d => d.name.toLowerCase().includes(q) && (!members || members.has(d.id)) && (!grouped || !grouped.has(d.id)) && (!spaces || all || (!!d.space_id && spaces.has(d.space_id)) || followed.has(d.id)))
})

// ---- affichage par groupe ----
// Chaque groupe se lit comme un domaine : un état, des décomptes, la part des contrôles réussis de ses domaines sur la période et un
// historique. Cette part n'est pas une disponibilité du groupe : elle ne suit pas ses règles ET / OU, et l'intitulé le dit.
interface GroupRow extends GroupOverview { success: number | null | undefined; depth: number; path: string }
// Rangés en arbre : chaque groupe suivi de ses sous-groupes, et entre frères, ce qui ne va pas d'abord. « Sans groupe » en dernier.
// Une recherche montre les groupes qui correspondent, à plat, avec leur chemin.
const groupRows = computed<GroupRow[]>(() => {
  const q = search.value.trim().toLowerCase()
  const list = groupsOv.value ?? []
  const byStatus = (a: GroupOverview, b: GroupOverview) => statusRank[a.status] - statusRank[b.status] || a.name.localeCompare(b.name, langTag(), { numeric: true })
  const tree = groupTree(list.filter(g => !g.ungrouped), byStatus)
  const items = [...tree, ...list.filter(g => g.ungrouped).map(g => ({ group: g, depth: 0, path: [g.name] }))]
  return items
    .filter(it => it.group.name.toLowerCase().includes(q))
    .map(({ group: g, depth, path }) => {
      // « Sans groupe » vient de l'API avec son nom français : on l'affiche dans la langue de la page.
      const name = g.ungrouped ? t('dom.noGroup') : g.name
      return { ...g, name, depth: q ? 0 : depth, path: g.ungrouped ? name : path.join(' › '), success: successRate(g.domain_ids, stats.value, !!statsErr.value) }
    })
})
// Le filtre par groupe : l'arbre, chaque sous-groupe en retrait.
const groupOptions = computed(() => groupTree(groups.value ?? []).map(it => ({ id: it.group.id, label: `${'\u00a0\u00a0\u00a0'.repeat(it.depth)}${it.depth ? '↳ ' : ''}${it.group.name}` })))
// Lien d'un groupe : la liste de ses domaines (filtre ?groupe=), dans l'affichage par domaine.
function groupLink(g: { id: string; ungrouped?: boolean }): RouteLocationRaw {
  return { path: bare.value, query: { ...carry.value, groupe: g.ungrouped ? 'aucun' : g.id, affichage: 'domaines' } }
}
// La ruche et les favicons ne montrent qu'un niveau de groupes à la fois : les groupes du premier niveau, puis, en cliquant
// sur un groupe qui a des sous-groupes (?groupe=<id>), les siens. Une recherche les montre tous, à plat, avec leur chemin.
const searching = computed(() => !!search.value.trim())
const level = computed(() => (groupMode.value && !searching.value ? group.value : null))
const levelRows = computed(() => {
  if (searching.value) return groupRows.value
  const parent = level.value?.id ?? null
  return groupRows.value.filter(g => (g.ungrouped ? !parent : (g.parent_id ?? null) === parent))
})
// Le chemin du niveau affiché (« Production › Europe »), chaque étape étant un lien vers son niveau.
const levelPath = computed(() => {
  const out: Group[] = []
  const all = groups.value ?? []
  for (let g = level.value; g && out.length < 5; g = g.parent_id ? all.find(x => x.id === g!.parent_id) ?? null : null) out.unshift(g)
  return out
})
const levelLink = (id?: string): RouteLocationRaw => ({ path: bare.value, query: { ...route.query, groupe: id, page: undefined } })
// La ruche et les favicons savent dessiner des domaines : on leur donne les groupes sous cette forme.
const groupsAsDomains = computed<DomainSummary[]>(() => levelRows.value.map(g => ({
  id: g.id, name: searching.value ? g.path : g.name, created_at: '', monitors: g.monitors, status: g.status, counts: g.counts, open_incidents: g.open_incident ? 1 : 0,
  uptime_24h: null, uptime_source: 'home', uptime_urls_24h: null, p95_total_24h: null, tls_expiry: null, domain_expiry: null, icon_v: 0,
})))
const groupRates = computed(() => new Map(levelRows.value.map((g): [string, Rate] => [g.id, { uptime: g.success, source: 'home', urls: null, p95: null }])))
// Un groupe qui a des sous-groupes ouvre leur niveau ; sinon, la liste de ses domaines.
const groupTo = (d: DomainSummary): RouteLocationRaw => (groupRows.value.some(g => g.parent_id === d.id)
  ? levelLink(d.id)
  : groupLink({ id: d.id, ungrouped: groupRows.value.find(g => g.id === d.id)?.ungrouped }))
// Les icônes des premiers domaines de chaque groupe (quatre au plus), pour la tuile du mur de favicons.
const groupIcons = computed(() => {
  const withIcon = new Map((domains.value ?? []).filter(d => d.icon_v > 0).map(d => [d.id, d.icon_v]))
  return new Map(groupRows.value.map(g => [g.id, g.domain_ids.filter(id => withIcon.has(id)).slice(0, 4).map(id => ({ id, v: withIcon.get(id)! }))]))
})
const groupTally = (g: GroupOverview) => `${g.counts.up} / ${g.monitors - g.counts.paused}`

const subline = computed(() => {
  const o = overview.value
  if (!o) return ''
  const bits = [t('dom.sub.urlsOnDomains', { urls: t('dom.nUrls', { n: o.monitors }, o.monitors), domains: t('dom.nDomains', { n: o.domains }, o.domains) })]
  const up = onDay.value ? o.uptime_24h : stats.value?.uptime_pct
  if (up != null) bits.push(t('dom.sub.uptime', { range: rangeLabel.value, pct: fmtPct(up) }))
  if (o.counts.nodata && (o.counts.up || o.counts.down || o.counts.degraded)) bits.push(t('dom.sub.nodata', { n: o.counts.nodata }))
  if (o.counts.maintenance) bits.push(t('dom.sub.maint', { n: o.counts.maintenance }))
  if (o.counts.paused) bits.push(t('dom.sub.paused', { n: o.counts.paused }))
  if (o.open_incidents) bits.push(t('dom.sub.incidents', { n: o.open_incidents }, o.open_incidents))
  return bits.join(' ')
})

// Aucun domaine à montrer : la phrase dit pourquoi (recherche, groupe choisi, ou « sans groupe »).
const noMatch = computed(() => {
  const bits: string[] = []
  if (search.value) bits.push(t('dom.fSearch', { search: search.value }))
  if (mine.value) bits.push(t(withSubs.value ? 'dom.fMineSubs' : 'dom.fMine'))
  if (group.value) bits.push(t('dom.fGroup', { group: group.value.name }))
  else if (noGroup.value) bits.push(t('dom.fNoGroup'))
  return bits.length ? t('dom.noMatch', { filters: bits.join(' ') }) : t('dom.noMatchAny')
})

function tally(d: DomainSummary) {
  const active = d.monitors - d.counts.paused
  return `${d.counts.up} / ${active}`
}
</script>

<template>
  <div>
    <LoadError v-if="oErr || dErr" :error="oErr || dErr" />
    <template v-else>
      <section class="hero" aria-live="polite">
        <StatusDot v-if="overview" :status="overview.status" size="md" class="hero-dot" />
        <h1 class="headline">{{ t(groupMode ? 'dom.titleGroup' : 'dom.titleDomain') }}</h1>
        <p class="muted sub">{{ subline }}</p>
      </section>

      <section v-if="domains?.length" ref="listTop" class="domains">
        <div class="tools">
          <input v-model="search" type="search" class="search" :placeholder="searchLabel" :aria-label="searchLabel">
          <label v-if="mine" class="subs-opt"><input type="checkbox" :checked="withSubs" @change="setWithSubs(($event.target as HTMLInputElement).checked)">{{ t('dom.withSubs') }}</label>
          <select v-if="groups?.length && !groupMode" v-model="groupId" class="group-select" :aria-label="t('dom.filterGroup')">
            <option value="">{{ t('dom.allGroups') }}</option>
            <option value="aucun">{{ t('dom.noGroup') }}</option>
            <option v-for="o in groupOptions" :key="o.id" :value="o.id">{{ o.label }} ({{ (groups.find(g => g.id === o.id)?.all_domain_ids ?? []).length }})</option>
          </select>
          <div class="toggle" role="group" :aria-label="t('dom.display')">
            <button v-for="v in views" :key="v" type="button" :aria-pressed="view === v" @click="setView(v)">{{ t(VIEW_LABEL[v]) }}</button>
          </div>
        </div>
        <p v-if="ratesFailed" class="note-bad" role="alert">{{ t('load.periodFailed', { range: rangeLabel }) }}</p>
        <template v-if="view !== 'carte' && stats && !onDay">
          <PeriodNote :coverage="stats.coverage" :since="stats.since" :until="stats.until" />
          <p v-if="p95Purged && !groupMode" class="muted small">{{ t('dom.p95Purged') }}</p>
        </template>
        <!-- Affichage par groupe : une entrée par groupe, dans les mêmes quatre vues. Un clic ouvre la liste de ses domaines. -->
        <p v-if="groupsPending" class="muted">…</p>
        <template v-else-if="byGroup">
          <!-- La carte cherche elle-même, dans les groupes et les domaines, et garde les ancêtres qui situent un résultat. -->
          <ImpactMap
            v-if="view === 'carte'" :domains="domains ?? []" :monitors="allMonitors ?? null" :groups="groups ?? []" :overview="groupsOv ?? []"
            :ungrouped-label="t('dom.noGroup')" :group-to="groupLink" :search="search" :computed-at="mapAt" :stale="mapStale"
          />
          <p v-else-if="!groupRows.length" class="muted">{{ search ? t('dom.noGroupMatchSearch', { search }) : t('dom.noGroupMatch') }}</p>
          <template v-else-if="view === 'ruche' || view === 'favicons'">
            <nav v-if="level" class="level" :aria-label="t('dom.levelNav')">
              <NuxtLink :to="localePath(levelLink())">{{ t('dom.allGroups') }}</NuxtLink>
              <template v-for="g in levelPath" :key="g.id">
                <span aria-hidden="true">›</span>
                <NuxtLink v-if="g.id !== level.id" :to="localePath(levelLink(g.id))">{{ g.name }}</NuxtLink>
                <strong v-else>{{ g.name }}</strong>
              </template>
              <NuxtLink class="level-all" :to="localePath(groupLink({ id: level.id }))">{{ t('dom.levelDomains', { name: level.name }) }}</NuxtLink>
            </nav>
            <p v-if="!levelRows.length" class="muted">{{ t('dom.noSubgroups') }}</p>
            <HoneycombView v-else-if="view === 'ruche'" :domains="groupsAsDomains" :query="carry" :rates="groupRates" :series="groupSeriesById" group :to="groupTo" />
            <FaviconWall v-else :domains="groupsAsDomains" :query="carry" :rates="groupRates" :series="groupSeriesById" group :to="groupTo" :icons="groupIcons" />
          </template>
          <ul v-else-if="view === 'grille'" class="cards">
            <li v-for="g in groupRows" :key="g.id" class="card" :class="`st-${g.status}`" @click="navigateTo(localePath(groupLink(g)))">
              <div class="card-head one">
                <span class="dname">
                  <StatusDot :status="g.status" />
                  <NuxtLink :to="localePath(groupLink(g))" @click.stop>{{ g.path }}</NuxtLink>
                </span>
                <span class="muted tally">{{ t('dom.nDomains', { n: g.domains }, g.domains) }} · {{ t('dom.tallyOnline', { tally: groupTally(g) }) }}</span>
              </div>
              <dl class="figures">
                <div><dt :title="t('dom.hintGroup')">{{ t('dom.colSuccessRange', { range: rangeLabel }) }}</dt><dd class="num">{{ orWait(g.success, fmtPct) }}</dd></div>
                <div><dt>{{ t('dom.incident') }}</dt><dd class="num" :class="{ 'down-t': g.open_incident === 'down', 'deg-t': g.open_incident === 'slow' }">{{ g.open_incident === 'down' ? t('dom.incidentDown') : g.open_incident === 'slow' ? t('dom.incidentSlow') : '—' }}</dd></div>
                <div><dt>{{ t('dom.colDomainsDown') }}</dt><dd class="num" :class="{ 'down-t': g.domains_down }">{{ g.domains_down }}</dd></div>
                <div><dt>{{ t('dom.colDomainsSlow') }}</dt><dd class="num" :class="{ 'deg-t': g.domains_degraded }">{{ g.domains_degraded }}</dd></div>
              </dl>
              <div class="card-hist">
                <HistoryStrip :buckets="groupSeriesById.get(g.id)?.buckets ?? []" :height="18" fit />
                <span class="muted cap">{{ t('dom.historyCap', { range: rangeLabel }) }}</span>
              </div>
            </li>
          </ul>
          <div v-else class="table-scroll">
            <table class="grid-table stack nohead">
              <thead>
                <tr>
                  <th>{{ t('dom.colGroup') }}</th>
                  <th class="r">{{ t('dom.colDomains') }}</th>
                  <th class="r">{{ t('dom.colOnline') }}</th>
                  <th class="hist">{{ t('dom.colHistory', { range: rangeLabel }) }}</th>
                  <th class="r" :title="t('dom.hintGroup')">{{ t('dom.colSuccessRange', { range: rangeLabel }) }}</th>
                  <th class="r">{{ t('dom.colDomainsDown') }}</th>
                  <th class="r">{{ t('dom.colDomainsSlow') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="g in groupRows" :key="g.id" class="clickable" :class="`st-${g.status}`" @click="navigateTo(localePath(groupLink(g)))">
                  <td class="wide">
                    <span class="dname" :style="{ paddingLeft: `${g.depth * 22}px` }">
                      <span v-if="g.depth" class="sub-mark" aria-hidden="true">↳</span>
                      <StatusDot :status="g.status" />
                      <NuxtLink :to="localePath(groupLink(g))" @click.stop>{{ g.name }}</NuxtLink>
                      <span v-if="g.open_incident" class="muted small">{{ g.open_incident === 'down' ? t('dom.openDown') : t('dom.openSlow') }}</span>
                    </span>
                  </td>
                  <td class="r num" :data-label="t('dom.colDomains')">{{ g.domains }}</td>
                  <td class="r num" :data-label="t('dom.colOnline')">{{ groupTally(g) }}</td>
                  <td class="hist wide"><HistoryStrip v-if="groupSeriesById.get(g.id)" :buckets="groupSeriesById.get(g.id)!.buckets" /></td>
                  <td class="r num" :data-label="t('dom.colSuccessRange', { range: rangeLabel })">{{ orWait(g.success, fmtPct) }}</td>
                  <td class="r num" :class="{ 'down-t': g.domains_down }" :data-label="t('dom.colDomainsDown')">{{ g.domains_down }}</td>
                  <td class="r num" :class="{ 'deg-t': g.domains_degraded }" :data-label="t('dom.colDomainsSlow')">{{ g.domains_degraded }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
        <template v-else>
        <p v-if="!shown.length && mineFailed" class="muted" role="alert">{{ t('load.unavailable') }}</p>
        <p v-else-if="!shown.length && mineLoading" class="muted">…</p>
        <p v-else-if="!shown.length && mine && !search && !group && !noGroup" class="muted">
          {{ t(withSubs ? 'dom.mineEmptySubs' : 'dom.mineEmpty') }} <NuxtLinkLocale to="/mes-urls">{{ t('dom.mineAdd') }}</NuxtLinkLocale><template v-if="withSubs"> · <NuxtLinkLocale to="/mes-abonnements">{{ t('dom.mineSubsLink') }}</NuxtLinkLocale></template>
        </p>
        <p v-else-if="!shown.length" class="muted">{{ noMatch }}</p>
        <ImpactMap v-else-if="view === 'carte'" :domains="shown" :monitors="allMonitors ?? null" :computed-at="mapAt" :stale="mapStale" />
        <HoneycombView v-else-if="view === 'ruche'" :domains="shown" :query="carry" :rates="rates" :series="seriesById" />
        <FaviconWall v-else-if="view === 'favicons'" :domains="shown" :query="carry" :rates="rates" :series="seriesById" />
        <ul v-else-if="view === 'grille'" class="cards">
          <li v-for="d in shownPage" :key="d.id" class="card" :class="`st-${d.status}`" @click="navigateTo(localePath({ path: `/domains/${d.id}`, query: carry }))">
            <div class="card-head">
              <span class="dname">
                <StatusDot :status="d.status" />
                <NuxtLinkLocale :to="{ path: `/domains/${d.id}`, query: carry }" @click.stop>{{ d.name }}</NuxtLinkLocale>
                <TlsLock :summary="d.tls" :domain-id="d.id" :name="d.name" />
              </span>
              <span class="muted tally">{{ t('dom.tallyOnline', { tally: tally(d) }) }}</span>
              <DomainIcon :d="d" :size="32" class="card-icon" />
            </div>
            <dl class="figures">
              <div><dt>{{ t('dom.colUptimeRange', { range: rangeLabel }) }}</dt><dd class="num" :title="uptimeHint(d)">{{ orWait(rate(d).uptime, fmtPct) }}</dd></div>
              <div><dt>{{ t('dom.colP95', { range: rangeLabel }) }}</dt><dd class="num">{{ orWait(rate(d).p95, fmtMs) }}</dd></div>
              <div><dt>{{ t('dom.colDown') }}</dt><dd class="num"><DomainIssues :domain-id="d.id" kind="down" :count="d.counts.down" /></dd></div>
              <div><dt>{{ t('dom.colSlow') }}</dt><dd class="num"><DomainIssues :domain-id="d.id" kind="degraded" :count="d.counts.degraded" /></dd></div>
            </dl>
            <div class="card-hist">
              <HistoryStrip :buckets="seriesById.get(d.id)?.buckets ?? []" :height="18" fit />
              <span class="muted cap">{{ t('dom.historyCap', { range: rangeLabel }) }}</span>
            </div>
          </li>
        </ul>
        <div v-else class="table-scroll">
          <table class="grid-table stack">
            <thead>
              <tr>
                <th v-for="c in COLUMNS" :key="c.key" :class="c.cls" :aria-sort="ariaSort(c.key)">
                  <button type="button" class="sort" :class="{ on: sortKey === c.key }" @click="sortBy(c.key)">
                    {{ t(c.label, { range: rangeLabel }) }}
                    <span class="arrow" aria-hidden="true">{{ sortKey === c.key ? (sortDir === 'asc' ? '▲' : '▼') : '▲' }}</span>
                  </button>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="d in listedPage" :key="d.id" class="clickable" :class="`st-${d.status}`" @click="navigateTo(localePath({ path: `/domains/${d.id}`, query: carry }))">
                <td class="main-cell">
                  <span class="dname">
                    <StatusDot :status="d.status" />
                    <DomainIcon :d="d" />
                    <NuxtLinkLocale :to="{ path: `/domains/${d.id}`, query: carry }" @click.stop>{{ d.name }}</NuxtLinkLocale>
                    <TlsLock :summary="d.tls" :domain-id="d.id" :name="d.name" />
                  </span>
                </td>
                <td class="r num" :data-label="t('dom.colOnline')">{{ tally(d) }}</td>
                <td class="hist wide">
                  <HistoryStrip v-if="seriesById.get(d.id)" :buckets="seriesById.get(d.id)!.buckets" />
                </td>
                <td class="r num" :data-label="t('dom.colP95', { range: rangeLabel })">{{ orWait(rate(d).p95, fmtMs) }}</td>
                <td class="r num" :title="uptimeHint(d)" :data-label="t('dom.colUptimeRange', { range: rangeLabel })">{{ orWait(rate(d).uptime, fmtPct) }}</td>
                <td class="r num" :data-label="t('dom.colDown')"><DomainIssues :domain-id="d.id" kind="down" :count="d.counts.down" /></td>
                <td class="r num" :data-label="t('dom.colSlow')"><DomainIssues :domain-id="d.id" kind="degraded" :count="d.counts.degraded" /></td>
              </tr>
            </tbody>
          </table>
        </div>
        <PaginationBar
          v-if="shown.length && (view === 'liste' || view === 'grille')" :total="shown.length" :page="page" :per-page="perPage" :options="PER_PAGE"
          @update:page="setPage" @update:per-page="setPerPage"
        />
        </template>
      </section>

      <LoadingSpinner v-else-if="!domains" />
      <div v-else class="empty">
        <strong>{{ t('dom.emptyTitle') }}</strong>
        {{ t('dom.emptyText') }}
      </div>

      <section v-if="domains?.length" class="howto">
        <h2 class="section-title">{{ howto.title }}</h2>
        <p v-for="(para, i) in howto.paras" :key="i">{{ fr(para) }}</p>
        <i18n-t keypath="dom.howto.docs" tag="p">
          <template #link><NuxtLinkLocale to="/documentation">{{ t('dom.howto.docsLink') }}</NuxtLinkLocale></template>
        </i18n-t>
      </section>
    </template>
  </div>
</template>

<style scoped>
.howto { margin-top: 56px; padding-top: 32px; border-top: 1px solid var(--line-soft); }
.howto p { margin: 12px 0 0; max-width: 75ch; color: var(--ink-2); text-wrap: pretty; }
.table-scroll { overflow-x: auto; }
.note-bad { margin: 0 0 12px; color: var(--down); }
.level { display: flex; flex-wrap: wrap; align-items: baseline; gap: 6px 10px; margin: 0 0 16px; font-size: var(--step--1); color: var(--ink-2); }
.level strong { color: var(--ink); }
.level-all { margin-left: auto; }
.domains { scroll-margin-top: 72px; } /* sous le bandeau collant, au changement de page */
.tools { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; margin: 0 0 20px; }
.search {
  font: inherit; width: min(100%, 340px); margin: 0; padding: 9px 12px; color: var(--ink);
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
}
.search::placeholder { color: var(--ink-3); }
.group-select {
  font: inherit; max-width: min(100%, 260px); margin: 0; padding: 9px 12px; color: var(--ink);
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
}
.subs-opt { display: inline-flex; align-items: center; gap: 8px; font-size: var(--step--1); color: var(--ink-2); white-space: nowrap; }
.group-select:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.search:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.toggle { display: flex; flex-wrap: wrap; max-width: 100%; gap: 2px; margin-left: auto; border: 1px solid var(--line); border-radius: var(--radius); padding: 2px; background: var(--surface); }
.toggle button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 6px 14px; border-radius: 6px; cursor: pointer;
}
.toggle button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.toggle button:hover:not([aria-pressed='true']) { color: var(--ink); }
.cards { list-style: none; margin: 0; padding: 0; display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px; }
@media (max-width: 1100px) { .cards { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (max-width: 820px) { .cards { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 520px) { .cards { grid-template-columns: 1fr; } }
.card {
  display: grid; gap: 14px; padding: 14px 16px; cursor: pointer; background: var(--surface);
  border: 1px solid var(--line); border-radius: var(--radius); transition: border-color 150ms, box-shadow 150ms;
}
.card:hover { border-color: var(--ink-3); }
/* Une carte en panne ou lente s'allume. Les autres restent sombres. */
.card.st-maintenance { border-color: color-mix(in srgb, var(--maint) 60%, transparent); }
.card.st-down { border-color: color-mix(in srgb, var(--down) 70%, transparent); box-shadow: 0 0 18px -6px rgb(255 93 93 / 0.55); }
.card.st-degraded { border-color: color-mix(in srgb, var(--degraded) 60%, transparent); box-shadow: 0 0 18px -8px rgb(242 179 61 / 0.5); }
.card-head { display: grid; grid-template-columns: minmax(0, 1fr) auto; column-gap: 12px; row-gap: 2px; }
/* L'icône occupe le coin en haut à droite, sur la hauteur du nom et du compteur. */
.card-icon { grid-column: 2; grid-row: 1 / span 2; align-self: start; }
.card-head.one { grid-template-columns: minmax(0, 1fr); } /* groupe : le nom prend toute la largeur, le décompte dessous */
.card-head .dname { min-width: 0; }
.card-head .dname a { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tally { font-size: var(--step--1); }
.figures { display: grid; grid-template-columns: 1fr 1fr; gap: 10px 16px; margin: 0; }
.figures dt { font-size: var(--step--1); color: var(--ink-2); }
.figures dd { margin: 0; font-size: var(--step-1); }
.card-hist { display: grid; gap: 4px; }
.cap { font-size: var(--step--1); }
.dname { display: inline-flex; align-items: center; gap: 10px; font-weight: 500; font-size: 1rem; }
.dname a { text-decoration: none; }
.dname a:hover { text-decoration: underline; }
.hist { width: 34%; min-width: 180px; }
/* En-têtes triables : un bouton qui garde l'aspect d'un titre de colonne. */
.sort {
  display: inline-flex; align-items: center; gap: 6px; padding: 0; border: 0; background: none; cursor: pointer;
  font: inherit; color: inherit; white-space: nowrap;
}
.sort:hover, .sort.on { color: var(--ink); }
.sort:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; border-radius: 3px; }
.arrow { font-size: 0.6em; opacity: 0; }
.sort:hover .arrow, .sort:focus-visible .arrow { opacity: 0.4; }
.sort.on .arrow { opacity: 1; }
/* Liste des domaines compacte : cellules resserrées, texte à 1 rem. */
.table-scroll .grid-table td { padding-top: 5px; padding-bottom: 5px; font-size: 1rem; }
.sub-mark { color: var(--ink-3); margin-right: 2px; }
/* Téléphone et tablette : recherche, groupe et affichage sur les mêmes bords, les cinq affichages sur toute la largeur. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .tools { gap: 8px; }
  .search { flex: 1 1 260px; width: auto; min-height: 44px; }
  .group-select { flex: 1 1 200px; max-width: 100%; min-height: 44px; }
  .subs-opt { min-height: 44px; }
  .toggle { flex: 1 1 100%; flex-wrap: nowrap; margin-left: 0; }
  .toggle button { flex: 1 1 auto; min-width: 0; min-height: 40px; padding: 0 4px; white-space: nowrap; }
  .table-scroll .grid-table td { font-size: var(--step-0); }
  .dname { display: flex; min-width: 0; min-height: 28px; }
  .dname a { min-width: 0; overflow-wrap: anywhere; }
  .hist { min-width: 0; }
  .sort { min-height: 36px; }
  .sort .arrow { font-size: 0.7em; }
  .level-all { margin-left: 0; flex-basis: 100%; }
  .domains { scroll-margin-top: 120px; }
}
@media (max-width: 640px) {
  .tools { flex-direction: column; align-items: stretch; }
  .search, .group-select { flex: none; width: 100%; }
  .toggle { flex: none; }
}
</style>
