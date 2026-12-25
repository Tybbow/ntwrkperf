<script setup lang="ts">
// Cloche de notifications : les incidents ouverts, avec lu / non lu, et une fenêtre qui s'affiche
// quelques secondes quand un nouvel incident apparaît (rouge pour une panne, jaune pour une lenteur). Les fenêtres sont
// celles de la pile partagée (ToastStack), comme les confirmations de l'administration.
// L'état « lu » est gardé dans ce navigateur (localStorage), y compris pour un compte connecté : le serveur ne le garde pas.
import type { GroupIncident, Incident } from '~/utils/types'
import { buildNotifications, loadKeys, READ_KEY, type NotificationEntry } from '~/utils/notifications'

const { t } = useI18n()
const SHOWN = 10 // notifications listées dans la cloche

const { now } = useLiveState()
const scoped = useNotificationScope() // « Aussi tout ce qui est public » (compte connecté)
type Entry = NotificationEntry
const { data: urls, error: urlError, refresh } = useApi<Incident[]>('/api/incidents', { query: { limit: 30 } })
const { data: groupIncidents, error: groupError, refresh: refreshGroups } = useApi<GroupIncident[]>('/api/groups/incidents', { query: { limit: 30 } })
// Rien ne s'affiche avant que les deux listes soient là : sinon les incidents de groupe, qui arrivent un instant après, passeraient pour nouveaux.
const data = computed<Entry[] | null>(() => {
  if (!urls.value || (!groupIncidents.value && !groupError.value)) return null
  return scoped.scope(buildNotifications(urls.value, groupIncidents.value ?? [])).filter(i => !gone.value.has(i.key)) // sans celles que la page Notifications a supprimées
})
useLive(refresh, refreshGroups) // relues à chaque tour de l'horloge, sur toutes les pages

// ---- lu / non lu (supprimées : depuis la page Notifications) ----
const { read, gone, markRead, setRead } = useNotificationMarks()
const loadSaved = () => loadKeys(READ_KEY)
const list = computed(() => (data.value ?? []).slice().sort((a, b) => b.started_at.localeCompare(a.started_at)).slice(0, SHOWN))
const unread = computed(() => (data.value ?? []).filter(i => !read.value.has(i.key)).length)
const markAll = () => markRead(...(data.value ?? []).slice().sort((a, b) => a.started_at.localeCompare(b.started_at)).map(i => i.key))

// ---- fenêtres temporaires ----
const { toast } = useToasts()
const seen = new Set<string>() // incidents déjà vus : l'identifiant ne dit plus lequel est le plus récent
let ready = false
let groupsSeen = false // les incidents de groupe ont été lus au moins une fois

function show(i: Entry) {
  toast({ id: i.key, kind: i.kind, to: i.to, onOpen: () => markRead(i.key), title: i.title, text: i.detail })
}

watch(data, (incidents) => {
  if (!incidents) return
  if (!ready) {
    // Premier chargement : rien ne s'affiche. Au tout premier usage, les incidents déjà résolus comptent comme lus.
    const saved = loadSaved()
    if (saved) read.value = new Set(saved)
    else setRead(incidents.filter(i => i.resolved_at).map(i => i.key))
    incidents.forEach(i => seen.add(i.key))
    ready = true
    groupsSeen = !!groupIncidents.value
    return
  }
  // Les incidents de groupe arrivent après un échec de leur lecture : ceux qui existaient déjà ne sont pas nouveaux.
  if (!groupsSeen && groupIncidents.value) {
    incidents.filter(i => i.group).forEach(i => seen.add(i.key))
    groupsSeen = true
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
onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
})
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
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
      <label v-if="scoped.offered.value" class="scope"><input type="checkbox" :checked="scoped.includePublic.value" @change="scoped.setPublic(($event.target as HTMLInputElement).checked)">{{ t('notif.public') }}</label>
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
      <!-- Une lecture en échec n'est pas une liste vide : « aucune notification » serait faux. -->
      <p v-else-if="urlError && !urls" class="empty-n" role="alert">{{ t('bell.failed') }}</p>
      <p v-else-if="!groupError" class="empty-n">{{ t('bell.empty') }}</p>
      <p v-if="groupError" class="empty-n" role="alert">{{ t('bell.groupsFailed') }}</p>
      <footer class="panel-foot">
        <NuxtLinkLocale to="/notifications" @click="close()">{{ t('bell.seeAll') }}</NuxtLinkLocale>
      </footer>
    </section>

  </div>
</template>

<style scoped>
.scope { display: flex; align-items: center; gap: 8px; padding: 8px 14px; font-size: var(--step--1); color: var(--ink-2); border-bottom: 1px solid var(--line-soft); cursor: pointer; }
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
/* Téléphone : le panneau se cale sur le bandeau, pas sur la cloche, pour rester entier à l'écran. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .bell { position: static; }
  .bell-btn { width: 44px; height: 44px; }
  .panel { top: 56px; right: var(--gutter); width: min(380px, calc(100% - 2 * var(--gutter))); }
  .items { max-height: min(420px, calc(100dvh - 220px)); }
}
</style>
