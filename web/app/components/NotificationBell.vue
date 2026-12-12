<script setup lang="ts">
// Cloche de notifications : les incidents ouverts, avec lu / non lu, et une fenêtre qui s'affiche
// quelques secondes quand un nouvel incident apparaît (rouge pour une panne, jaune pour une lenteur). Les fenêtres sont
// celles de la pile partagée (ToastStack), comme les confirmations de l'administration.
// L'état « lu » est gardé dans ce navigateur (localStorage) : il n'y a pas de compte utilisateur.
import type { GroupIncident, Incident } from '~/utils/types'

const { t } = useI18n()
const SHOWN = 10 // notifications listées dans la cloche
const STORE = 'monitoring-notifications-lues'

const { lastUpdate, now } = useLiveState()
// Une entrée de la cloche : l'incident d'une URL ou celui d'un groupe entier. La clé des groupes est préfixée : leurs identifiants
// ne sont pas ceux des incidents d'URL.
interface Entry {
  key: string
  kind: 'down' | 'slow'
  started_at: string
  resolved_at: string | null
  title: string // « Panne : Accueil », « Lenteur du groupe : Production »
  detail: string
  to: string
  label: string // pour les lecteurs d'écran : ce que marque le bouton
}
const { data: urls, refresh } = useApi<Incident[]>('/api/incidents', { query: { limit: 30 } })
const { data: groupIncidents, error: groupError, refresh: refreshGroups } = useApi<GroupIncident[]>('/api/groups/incidents', { query: { limit: 30 } })
// Rien ne s'affiche avant que les deux listes soient là : sinon les incidents de groupe, qui arrivent un instant après, passeraient pour nouveaux.
const data = computed<Entry[] | null>(() => {
  if (!urls.value || (!groupIncidents.value && !groupError.value)) return null
  const fromUrls = urls.value.map<Entry>(i => ({
    key: i.id, kind: i.kind, started_at: i.started_at, resolved_at: i.resolved_at, to: `/monitors/${i.monitor_id}`, label: i.monitor_name,
    title: t(i.kind === 'slow' ? 'bell.titleSlow' : 'bell.titleDown', { name: i.monitor_name }), detail: `${i.domain}${i.last_error ? ` · ${errorText(i.last_error)}` : ''}`,
  }))
  const fromGroups = (groupIncidents.value ?? []).map<Entry>(i => ({
    key: `g${i.id}`, kind: i.kind, started_at: i.started_at, resolved_at: i.resolved_at, to: `/domaines?groupe=${i.group_id}&affichage=domaines`,
    label: t('bell.groupLabel', { name: i.group_name }), title: t(i.kind === 'slow' ? 'bell.groupSlow' : 'bell.groupDown', { name: i.group_name }), detail: i.detail,
  }))
  return [...fromUrls, ...fromGroups]
})
watch(lastUpdate, () => { refresh(); refreshGroups() }) // relues à chaque actualisation automatique

// ---- lu / non lu ----
const read = ref<Set<string>>(new Set())
function save() {
  try { localStorage.setItem(STORE, JSON.stringify([...read.value].slice(-300))) } catch { /* stockage indisponible */ }
}
function loadSaved(): string[] | null {
  try {
    const raw = localStorage.getItem(STORE)
    return raw ? JSON.parse(raw) : null
  } catch { return null }
}
const list = computed(() => (data.value ?? []).slice().sort((a, b) => b.started_at.localeCompare(a.started_at)).slice(0, SHOWN))
const unread = computed(() => (data.value ?? []).filter(i => !read.value.has(i.key)).length)
function markRead(...ids: string[]) {
  const next = new Set(read.value)
  ids.forEach(id => next.add(id))
  read.value = next
  save()
}
const markAll = () => markRead(...(data.value ?? []).map(i => i.key))

// ---- fenêtres temporaires ----
const { toast } = useToasts()
const seen = new Set<string>() // incidents déjà vus : l'identifiant ne dit plus lequel est le plus récent
let ready = false

function show(i: Entry) {
  toast({ id: i.key, kind: i.kind, to: i.to, onOpen: () => markRead(i.key), title: i.title, text: i.detail })
}

watch(data, (incidents) => {
  if (!incidents) return
  if (!ready) {
    // Premier chargement : rien ne s'affiche. Au tout premier usage, les incidents déjà résolus comptent comme lus.
    const saved = loadSaved()
    if (saved) read.value = new Set(saved)
    else { read.value = new Set(incidents.filter(i => i.resolved_at).map(i => i.key)); save() }
    incidents.forEach(i => seen.add(i.key))
    ready = true
    return
  }
  // Ensuite, chaque incident jamais vu déclenche une fenêtre, du plus ancien au plus récent.
  incidents.filter(i => !seen.has(i.key)).sort((a, b) => a.started_at.localeCompare(b.started_at)).forEach(show)
  incidents.forEach(i => seen.add(i.key))
}, { immediate: true })

// ---- panneau ----
const open = ref(false)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)
function close(refocus = false) {
  open.value = false
  if (refocus) button.value?.focus()
}
function onDocClick(e: MouseEvent) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) close()
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && open.value) close(true)
}
function onStorage(e: StorageEvent) {
  if (e.key === STORE) read.value = new Set(loadSaved() ?? []) // marqué lu dans un autre onglet
}
onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
  window.addEventListener('storage', onStorage)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
  window.removeEventListener('storage', onStorage)
})

const label = computed(() => unread.value ? t('bell.labelUnread', { n: unread.value }, unread.value) : t('bell.label'))
function open1(i: Entry) { markRead(i.key); close() }
</script>

<template>
  <div ref="root" class="bell">
    <button ref="button" type="button" class="bell-btn" :aria-label="label" :aria-expanded="open" aria-controls="notif-panel" @click="open = !open">
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M6 9a6 6 0 1 1 12 0c0 6 2.5 7.5 2.5 7.5h-17S6 15 6 9Z" />
        <path d="M10 20a2 2 0 0 0 4 0" />
      </svg>
      <span v-if="unread" class="count num" aria-hidden="true">{{ unread > 9 ? '9+' : unread }}</span>
    </button>

    <section v-if="open" id="notif-panel" class="panel" :aria-label="t('bell.label')">
      <header class="panel-head">
        <h2>{{ t('bell.label') }}</h2>
        <button type="button" class="link" :disabled="!unread" @click="markAll">{{ t('bell.markAll') }}</button>
      </header>
      <ul v-if="list.length" class="items">
        <li v-for="i in list" :key="i.key" :class="[i.kind, { unread: !read.has(i.key) }]">
          <NuxtLinkLocale :to="i.to" class="item" @click="open1(i)">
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
          <button v-if="!read.has(i.key)" type="button" class="check" :aria-label="t('bell.markReadLabel', { label: i.label })" :title="t('bell.markRead')" @click="markRead(i.key)">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m5 12.5 4.5 4.5L19 7.5" /></svg>
          </button>
        </li>
      </ul>
      <p v-else class="empty-n">{{ t('bell.empty') }}</p>
      <footer class="panel-foot">
        <NuxtLinkLocale :to="{ path: '/incidents', query: { status: 'all', range: '30d' } }" @click="close()">{{ t('bell.seeAll') }}</NuxtLinkLocale>
      </footer>
    </section>

  </div>
</template>

<style scoped>
.bell { position: relative; }
.bell-btn {
  position: relative; display: grid; place-items: center; width: 38px; height: 34px; padding: 0; cursor: pointer;
  color: var(--ink-2); background: none; border: 1px solid transparent; border-radius: var(--radius);
  transition: color 150ms, background-color 150ms;
}
.bell-btn:hover, .bell-btn[aria-expanded='true'] { color: var(--ink); background: var(--surface-2); }
.count {
  position: absolute; top: 0; right: 0; min-width: 17px; height: 17px; padding: 0 4px; display: grid; place-items: center;
  font-size: 0.6875rem; font-weight: 700; line-height: 1; color: var(--paper); background: var(--down); border-radius: 9px;
  box-shadow: var(--glow-down);
}

.panel {
  position: absolute; top: calc(100% + 8px); right: 0; z-index: 30; width: min(380px, calc(100vw - 24px));
  background: var(--surface); border: 1px solid var(--line); border-radius: 10px;
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.6); overflow: hidden;
}
.panel-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 14px; border-bottom: 1px solid var(--line); }
.panel-head h2 { font-family: var(--font-mono); font-size: var(--step-0); }
.link { font: inherit; font-size: var(--step--1); color: var(--focus); background: none; border: 0; padding: 2px 0; cursor: pointer; }
.link:hover:not(:disabled) { text-decoration: underline; }
.link:disabled { color: var(--ink-3); cursor: default; }
.items { list-style: none; margin: 0; padding: 0; max-height: min(420px, 60vh); overflow-y: auto; }
.items li { display: flex; align-items: flex-start; border-bottom: 1px solid var(--line-soft); }
.item { flex: 1; min-width: 0; display: flex; gap: 12px; padding: 12px 6px 12px 14px; color: var(--ink-2); text-decoration: none; }
.item:hover { background: var(--surface-2); }
.dot { width: 9px; height: 9px; margin-top: 7px; flex: none; border-radius: 50%; background: transparent; border: 2px solid var(--nodata); }
.body { display: grid; gap: 2px; min-width: 0; }
.body strong { font-weight: 500; overflow-wrap: anywhere; }
.detail { font-size: var(--step--1); overflow-wrap: anywhere; }
.when { font-size: var(--step--1); color: var(--ink-3); }
/* Non lue : pastille pleine et lumineuse, titre en clair. Lue : tout s'éteint. */
.unread .item { color: var(--ink); }
.unread .body strong { font-weight: 600; }
.unread.down .dot { background: var(--down); border-color: var(--down); box-shadow: var(--glow-down); }
.unread.slow .dot { background: var(--degraded); border-color: var(--degraded); box-shadow: var(--glow-degraded); }
.check {
  flex: none; width: 36px; height: 36px; margin: 8px 8px 0 0; display: grid; place-items: center; cursor: pointer;
  color: var(--ink-3); background: none; border: 0; border-radius: var(--radius);
}
.check:hover { color: var(--ink); background: var(--surface-2); }
.empty-n { margin: 0; padding: 28px 14px; text-align: center; color: var(--ink-2); }
.panel-foot { padding: 10px 14px; border-top: 1px solid var(--line); text-align: center; }
.panel-foot a { font-size: var(--step--1); color: var(--ink); }
</style>
