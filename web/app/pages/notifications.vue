<script setup lang="ts">
// Notifications : tous les incidents (pannes et lenteurs, d'URL et de groupes), avec le nombre de non lues, une catégorie au choix, lu et
// suppression (une, ou toutes celles de la catégorie affichée). La liste se déroule au fil du défilement. L'état lu et supprimé est gardé
// dans ce navigateur, comme pour la cloche (le serveur ne le garde pas, même pour un compte connecté).
import type { GroupIncident, Incident } from '~/utils/types'
import { BASE_KEY, buildNotifications, CHANGE_EVENT, GONE_KEY, loadKeys, READ_KEY, saveKeys, type NotificationEntry } from '~/utils/notifications'

const { t } = useI18n()
useHead({ title: () => `${t('notif.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })

const LIMIT = 500 // incidents lus par type (les plus récents)
const PAGE = 20 // notifications ajoutées à chaque défilement
const { now } = useLiveState()
const { data: urls, error: urlError, refresh } = useApi<Incident[]>('/api/incidents', { query: { limit: LIMIT } })
const { data: groups, refresh: refreshGroups } = useApi<GroupIncident[]>('/api/groups/incidents', { query: { limit: LIMIT } })
useLive(refresh, refreshGroups)
const scoped = useNotificationScope() // « Aussi tout ce qui est public » (compte connecté)

// ---- lu / supprimé ----
const read = ref<Set<string>>(new Set())
const gone = ref<Set<string>>(new Set())
const baseline = ref('') // avant cette date, un incident résolu compte comme lu (pas de pile d'anciennes notifications à la première visite)
const isRead = (i: NotificationEntry) => read.value.has(i.key) || (!!i.resolved_at && i.started_at < baseline.value)
function reload() {
  read.value = new Set(loadKeys(READ_KEY) ?? [])
  gone.value = new Set(loadKeys(GONE_KEY) ?? [])
}
const all = computed<NotificationEntry[]>(() => scoped.scope(urls.value ? buildNotifications(urls.value, groups.value ?? []) : []).filter(i => !gone.value.has(i.key))
  .sort((a, b) => b.started_at.localeCompare(a.started_at)))

// ---- catégories ----
type Category = 'all' | 'down' | 'slow' | 'groups'
const CATEGORIES: Category[] = ['all', 'down', 'slow', 'groups']
const category = ref<Category>('all')
const unreadOnly = ref(false)
const inCategory = (i: NotificationEntry, c: Category) => c === 'all' || (c === 'groups' ? i.group : !i.group && i.kind === c)
const counts = computed(() => Object.fromEntries(CATEGORIES.map(c => [c, all.value.filter(i => inCategory(i, c)).length])) as Record<Category, number>)
const unreadCount = computed(() => all.value.filter(i => !isRead(i)).length)
const unreadIn = (c: Category) => all.value.filter(i => inCategory(i, c) && !isRead(i)).length
const shownAll = computed(() => all.value.filter(i => inCategory(i, category.value) && (!unreadOnly.value || !isRead(i))))

// ---- affichage progressif ----
const visible = ref(PAGE)
const shown = computed(() => shownAll.value.slice(0, visible.value))
watch([category, unreadOnly], () => { visible.value = PAGE })
const sentinel = ref<HTMLElement | null>(null)
let observer: IntersectionObserver | undefined
function watchSentinel() {
  observer?.disconnect()
  if (!sentinel.value || typeof IntersectionObserver === 'undefined') return
  observer = new IntersectionObserver((entries) => {
    if (entries.some(e => e.isIntersecting) && visible.value < shownAll.value.length) visible.value += PAGE
  }, { rootMargin: '300px' })
  observer.observe(sentinel.value)
}
// Quand la liste se réduit sans que le repère sorte de l'écran, il faut le re-observer pour qu'il redéclenche.
watch([sentinel, () => shown.value.length], () => nextTick(watchSentinel))

// ---- actions ----
function markRead(...keys: string[]) {
  const next = new Set(read.value)
  keys.forEach(k => next.add(k))
  read.value = next
  saveKeys(READ_KEY, next)
}
function remove(...keys: string[]) {
  const next = new Set(gone.value)
  keys.forEach(k => next.add(k))
  gone.value = next
  saveKeys(GONE_KEY, next)
}
// Les plus anciennes d'abord : si la liste gardée déborde, ce sont elles qui partent, pas les plus récentes.
const markAll = () => markRead(...shownAll.value.map(i => i.key).reverse())
function removeAll() {
  const n = shownAll.value.length
  if (n && confirm(t('notif.deleteAsk', { n }, n))) remove(...shownAll.value.map(i => i.key))
}

function onStorage(e: StorageEvent) {
  if (e.key === READ_KEY || e.key === GONE_KEY) reload()
}
onMounted(() => {
  reload()
  try {
    baseline.value = localStorage.getItem(BASE_KEY) ?? ''
    if (!baseline.value) localStorage.setItem(BASE_KEY, baseline.value = new Date().toISOString())
  } catch { baseline.value = new Date().toISOString() }
  window.addEventListener('storage', onStorage)
  window.addEventListener(CHANGE_EVENT, reload)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  window.removeEventListener('storage', onStorage)
  window.removeEventListener(CHANGE_EVENT, reload)
})
</script>

<template>
  <div class="notifs"><!-- le <main> est celui de la mise en page -->
    <header class="head">
      <div>
        <h1 class="headline">{{ t('notif.title') }}</h1>
        <p class="muted count" role="status" aria-live="polite">
          <ClientOnly>{{ unreadCount ? t('notif.unread', { n: unreadCount }, unreadCount) : t('notif.allRead') }}</ClientOnly>
        </p>
      </div>
      <div class="actions">
        <button type="button" class="btn" :disabled="!shownAll.some(i => !isRead(i))" @click="markAll">{{ t('bell.markAll') }}</button>
        <button type="button" class="btn danger" :disabled="!shownAll.length" @click="removeAll">{{ t('notif.deleteAll') }}</button>
      </div>
    </header>

    <div class="filters">
      <div class="tabs" role="group" :aria-label="t('notif.category')">
        <button v-for="c in CATEGORIES" :key="c" type="button" :aria-pressed="category === c" @click="category = c">
          {{ t(`notif.cat.${c}`) }}
          <span class="n num">{{ counts[c] }}</span>
          <span v-if="unreadIn(c)" class="dotu" :title="t('notif.unread', { n: unreadIn(c) }, unreadIn(c))" />
        </button>
      </div>
      <div class="opts">
        <label class="check"><input v-model="unreadOnly" type="checkbox">{{ t('notif.unreadOnly') }}</label>
        <label v-if="scoped.offered.value" class="check" :title="t('notif.publicHint')"><input type="checkbox" :checked="scoped.includePublic.value" @change="scoped.setPublic(($event.target as HTMLInputElement).checked)">{{ t('notif.public') }}</label>
      </div>
    </div>

    <p v-if="urlError" class="muted" role="alert">{{ t('load.failed') }}</p>
    <LoadingSpinner v-else-if="!urls" />
    <p v-else-if="!shownAll.length" class="muted empty">{{ all.length ? t('notif.emptyFiltered') : t('bell.empty') }}</p>
    <ul v-else class="list">
      <li v-for="i in shown" :key="i.key" :class="[i.kind, { unread: !isRead(i) }]">
        <NuxtLinkLocale :to="i.to" class="item" @click="markRead(i.key)">
          <span class="dot" aria-hidden="true" />
          <span class="body">
            <strong>{{ i.title }}</strong>
            <span class="detail">{{ i.detail }}</span>
            <span class="when">
              <ClientOnly>{{ fmtAgo(i.started_at, now) }}</ClientOnly>
              · {{ t(i.resolved_at ? 'bell.resolved' : 'bell.open') }}
            </span>
          </span>
        </NuxtLinkLocale>
        <button v-if="!isRead(i)" type="button" class="icon" :aria-label="t('bell.markReadLabel', { label: i.label })" :title="t('bell.markRead')" @click="markRead(i.key)">
          <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>
        </button>
        <button type="button" class="icon" :aria-label="t('notif.deleteLabel', { label: i.label })" :title="t('notif.delete')" @click="remove(i.key)">
          <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
        </button>
      </li>
    </ul>
    <div v-if="urls && shown.length < shownAll.length" ref="sentinel" class="more muted" aria-hidden="true">{{ t('notif.more', { shown: shown.length, total: shownAll.length }) }}</div>
    <p v-else-if="shownAll.length" ref="sentinel" class="more muted">{{ t('notif.end', { n: shownAll.length }, shownAll.length) }}</p>
    <p v-if="urls && ((urls.length >= LIMIT) || ((groups?.length ?? 0) >= LIMIT))" class="muted small">{{ t('notif.limit', { n: LIMIT }) }}</p>
  </div>
</template>

<style scoped>
.notifs { display: grid; gap: 18px; max-width: 880px; }
.head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 16px; }
.count { margin: 6px 0 0; }
.actions { display: flex; flex-wrap: wrap; gap: 10px; }
.btn { font: inherit; font-size: var(--step--1); cursor: pointer; padding: 7px 14px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); }
.btn.danger { color: var(--down); border-color: var(--down); }
.btn:disabled { opacity: 0.45; cursor: default; }
.opts { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 18px; }
.filters { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; }
.tabs { display: inline-flex; flex-wrap: wrap; gap: 2px; border: 1px solid var(--line); border-radius: 8px; padding: 2px; background: var(--surface); }
.tabs button { font: inherit; font-size: var(--step--1); cursor: pointer; border: 0; background: none; color: var(--ink-2); padding: 6px 12px; border-radius: 6px; display: inline-flex; align-items: center; gap: 6px; }
.tabs button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.n { opacity: 0.7; }
.dotu { width: 7px; height: 7px; border-radius: 50%; background: var(--down); }
.check { display: inline-flex; align-items: center; gap: 8px; font-size: var(--step--1); color: var(--ink-2); }
.list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.list li { display: flex; align-items: stretch; gap: 6px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.list li.unread { border-color: var(--ink-3); }
.item { flex: 1; min-width: 0; display: flex; gap: 12px; padding: 12px 14px; text-decoration: none; color: var(--ink); }
.dot { flex: none; width: 9px; height: 9px; margin-top: 6px; border-radius: 50%; background: var(--line); }
.down .dot { background: var(--down); }
.slow .dot { background: var(--degraded); }
li:not(.unread) .item { opacity: 0.7; }
.body { display: grid; gap: 2px; min-width: 0; }
.detail { color: var(--ink-2); font-size: var(--step--1); overflow-wrap: anywhere; }
.when { color: var(--ink-3); font-size: var(--step--1); }
.icon { flex: none; align-self: center; width: 32px; height: 32px; display: grid; place-items: center; cursor: pointer; color: var(--ink-2); background: none; border: 0; border-radius: 6px; }
.icon:hover { color: var(--ink); background: var(--surface-2); }
.more { text-align: center; margin: 8px 0 24px; font-size: var(--step--1); }
.empty { margin: 24px 0; }
.small { font-size: var(--step--1); margin: 0; }
</style>
