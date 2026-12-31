<script setup lang="ts">
// Mes URL : l'espace d'un compte. Ses URL (privées, ou publiques) s'ajoutent (ajouter.vue), se modifient et se planifient en
// maintenance ([id]/), se mettent en pause et se suppriment ; d'autres personnes y sont invitées comme « user » (elles lisent) ou
// « admin » (elles gèrent les URL et invitent).
import type { DomainSummary, Monitor, SpaceInfo, SpaceMember } from '~/utils/types'

const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => `${t('acc.space.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })
definePageMeta({ middleware: 'account' })

const { user, unavailable, loadUser } = useUser()
const spaces = ref<SpaceInfo[]>([])
const limits = ref({ max_urls: 10, min_interval: 60 })
const route = useRoute()
const space = ref(String(route.query.espace ?? '')) // au retour d'une page d'une URL, l'espace qu'on avait choisi
const domains = ref<DomainSummary[]>([])
const monitors = ref<Monitor[]>([])
const members = ref<SpaceMember[]>([])
const ready = ref(false)
const busy = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification (haut à droite)
const invite = ref<{ email: string; url?: string; sent?: boolean } | null>(null)

const guest = reactive({ email: '', role: 'user' as 'user' | 'admin' })
const every = (s: number) => everyLabel(t, s)

const mine = computed(() => spaces.value.find(s => s.id === space.value))
const isAdmin = computed(() => mine.value?.role === 'admin')
const spaceLabel = (s: SpaceInfo) => (s.owner ? t('acc.space.own') : t('acc.space.of', { name: s.name }))
// Domaines dont on voit les URL (la flèche à côté du nom). Un seul domaine : ses URL sont montrées d'emblée.
const opened = ref<Set<string>>(new Set())
const isOpen = (id: string) => opened.value.has(id)
function toggle(id: string) {
  const next = new Set(opened.value)
  if (!next.delete(id)) next.add(id)
  opened.value = next
}
const urlsOf = (domainId: string) => monitors.value.filter(m => m.domain_id === domainId)

function fail(e: any) {
  failed.value = true
  message.value = e?.data?.statusMessage || e?.statusMessage || t('acc.space.error')
}
async function run(fn: () => Promise<unknown>, ok?: string) {
  busy.value = true
  message.value = ''
  failed.value = false
  try { await fn(); if (ok) message.value = ok } catch (e) { fail(e) } finally { busy.value = false }
}

// loadSpace lit l'espace choisi. Une réponse arrivée après le choix d'un autre espace est écartée.
async function loadSpace() {
  const id = space.value
  if (!id) return
  const [ds, ms] = await Promise.all([$fetch<DomainSummary[]>('/api/domains'), $fetch<Monitor[]>('/api/monitors')])
  if (space.value !== id) return
  domains.value = ds.filter(d => d.space_id === id)
  if (domains.value.length === 1 && !opened.value.size) opened.value = new Set([domains.value[0]!.id])
  const ids = new Set(domains.value.map(d => d.id))
  monitors.value = ms.filter(m => ids.has(m.domain_id))
  const list = isAdmin.value || mine.value ? await $fetch<SpaceMember[]>(`/api/spaces/${id}/members`).catch(() => []) : []
  if (space.value === id) members.value = list
}
async function load() {
  const r = await $fetch<{ spaces: SpaceInfo[]; limits: { max_urls: number; min_interval: number } }>('/api/spaces')
  spaces.value = r.spaces
  limits.value = r.limits
  if (!spaces.value.some(s => s.id === space.value)) space.value = spaces.value[0]?.id ?? ''
  await loadSpace()
}

// unknown : l'API ne répond pas, on ne sait pas si la session est encore valide : pas de renvoi vers la connexion. La connexion
// est vérifiée par le middleware « account » ; « Réessayer » la relit.
const unknown = ref(false)
async function start(retry = false) {
  unknown.value = false
  await loadUser(retry)
  if (!user.value) {
    if (unavailable.value) {
      unknown.value = true
      return
    }
    return navigateTo({ path: localePath('/connexion'), query: { suite: '/mes-urls' } })
  }
  await load().catch(fail)
  ready.value = true
}
onMounted(() => start())

const setPublic = (d: DomainSummary, on: boolean) => run(async () => { await $fetch(`/api/domains/${d.id}`, { method: 'PATCH', body: { is_public: on } }); await loadSpace() }, t('acc.space.saved'))
const setEnabled = (m: Monitor, on: boolean) => run(async () => { await $fetch(`/api/monitors/${m.id}`, { method: 'PATCH', body: { enabled: on } }); await loadSpace() })
const setAlert = (m: Monitor, field: 'alert_enabled' | 'alert_slow', on: boolean) => run(async () => { await $fetch(`/api/monitors/${m.id}`, { method: 'PATCH', body: { [field]: on } }); await loadSpace() })
// Un domaine disparaît avec sa dernière URL : le supprimer, c'est supprimer toutes ses URL (et leurs mesures).
const removeDomain = (d: DomainSummary) => {
  const urls = urlsOf(d.id)
  if (!confirm(t('acc.space.deleteDomainAsk', { name: d.name, n: urls.length }))) return
  run(async () => {
    try {
      await $fetch(`/api/domains/${d.id}`, { method: 'DELETE' }) // le domaine et toutes ses URL, d'un bloc
    } finally {
      await load() // même après une erreur : la liste montre ce qui est vraiment en base
    }
  }, t('acc.space.domainDeleted'))
}
const removeUrl = (m: Monitor) => { if (confirm(t('acc.space.deleteAsk', { url: m.url }))) run(async () => { await $fetch(`/api/monitors/${m.id}`, { method: 'DELETE' }); await load() }) }

const inviteGuest = () => run(async () => {
  const r = await $fetch<{ user: { email: string }; created?: boolean; mail_sent?: boolean; invite_url?: string }>(`/api/spaces/${space.value}/members`, { method: 'POST', body: { email: guest.email, role: guest.role } })
  invite.value = r.invite_url ? { email: r.user.email, url: location.origin + r.invite_url.replace(/^https?:\/\/[^/]+/, '') } : { email: r.user.email, sent: !!r.mail_sent }
  guest.email = ''
  await loadSpace()
})
const setRole = (m: SpaceMember, role: string) => run(async () => { await $fetch(`/api/spaces/${space.value}/members/${m.user_id}`, { method: 'PATCH', body: { role } }); await loadSpace() }, t('acc.space.saved'))
const removeMember = (m: SpaceMember) => { if (confirm(t('acc.space.removeAsk', { email: m.email }))) run(async () => { await $fetch(`/api/spaces/${space.value}/members/${m.user_id}`, { method: 'DELETE' }); await loadSpace() }) }
</script>

<template>
  <div class="mine"><!-- le <main> est celui de la mise en page -->
    <header>
      <h1 class="headline">{{ t('acc.space.title') }}</h1>
      <p class="muted">{{ t('acc.space.intro') }}</p>
    </header>
    <p v-if="unknown" class="unknown" role="alert">
      {{ t('acc.unknown') }} <button type="button" class="btn" @click="start(true)">{{ t('acc.retry') }}</button>
    </p>
    <LoadingSpinner v-else-if="!ready" />
    <template v-else-if="mine">
      <label v-if="spaces.length > 1" class="field inline">
        <span>{{ t('acc.space.space') }}</span>
        <select v-model="space" @change="loadSpace().catch(fail)"><option v-for="s in spaces" :key="s.id" :value="s.id">{{ spaceLabel(s) }}</option></select>
      </label>
      <p class="muted small">{{ t('acc.space.quota', { n: mine.urls, max: limits.max_urls }) }} · {{ t('acc.space.limits', { s: limits.min_interval }) }}</p>
      <p v-if="mine.suspended_at" class="suspended" role="status">{{ t('acc.space.suspended', { date: fmtDateTime(mine.suspended_at) }) }}</p>

      <p v-if="isAdmin" class="addline">
        <NuxtLinkLocale :to="{ path: '/mes-urls/ajouter', query: { espace: space } }" class="btn primary">{{ t('acc.space.add') }}</NuxtLinkLocale>
      </p>

      <section class="card">
        <h2>{{ t('acc.space.domains') }}</h2>
        <p v-if="!domains.length" class="muted">{{ t('acc.space.empty') }}</p>
        <p v-else-if="isAdmin" class="muted small note">
          {{ t('acc.space.alertsNote') }} <NuxtLinkLocale to="/compte">{{ t('acc.space.alertsNoteLink') }}</NuxtLinkLocale>
        </p>
        <div v-for="d in domains" :key="d.id" class="dom">
          <div class="dhead">
            <button
              type="button" class="toggle" :aria-expanded="isOpen(d.id)" :aria-controls="`urls-${d.id}`"
              :aria-label="t('acc.space.toggleUrls', { name: d.name })" @click="toggle(d.id)"
            >
              <svg class="chev" :class="{ open: isOpen(d.id) }" width="14" height="14" viewBox="0 0 16 16" aria-hidden="true"><path d="M5 3l5 5-5 5" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" /></svg>
              <strong>{{ d.name }}</strong>
            </button>
            <span class="tag" :class="d.is_public ? 'pub' : ''">{{ d.is_public ? t('acc.space.public') : t('acc.space.private') }}</span>
            <span class="muted small">{{ t('acc.space.nUrls', urlsOf(d.id).length) }}</span>
            <NuxtLinkLocale :to="`/domains/${d.id}`" class="small">{{ t('acc.space.openDomain') }}</NuxtLinkLocale>
            <span v-if="isAdmin" class="acts">
              <button type="button" class="btn" :disabled="busy" @click="setPublic(d, !d.is_public)">{{ d.is_public ? t('acc.space.makePrivate') : t('acc.space.makePublic') }}</button>
              <button type="button" class="btn bad" :disabled="busy" @click="removeDomain(d)">{{ t('acc.space.deleteDomain') }}</button>
            </span>
          </div>
          <ul v-show="isOpen(d.id)" :id="`urls-${d.id}`" class="urls">
            <li v-for="m in urlsOf(d.id)" :key="m.id">
              <StatusDot :status="m.enabled ? (m.status ?? 'nodata') : 'paused'" />
              <NuxtLinkLocale :to="`/monitors/${m.id}`" class="u">{{ m.name && m.name !== m.url ? m.name : m.url }}</NuxtLinkLocale>
              <span class="muted small">{{ every(m.interval_seconds) }}</span>
              <span v-if="isAdmin" class="acts">
                <span class="mail">{{ t('acc.space.alertsByMail') }}</span>
                <label class="check"><input type="checkbox" :checked="m.alert_enabled" :disabled="busy" @change="setAlert(m, 'alert_enabled', ($event.target as HTMLInputElement).checked)">{{ t('acc.space.alertDown') }}</label>
                <label class="check"><input type="checkbox" :checked="m.alert_slow" :disabled="busy" @change="setAlert(m, 'alert_slow', ($event.target as HTMLInputElement).checked)">{{ t('acc.space.alertSlow') }}</label>
                <NuxtLinkLocale :to="`/mes-urls/${m.id}`" class="btn">{{ t('acc.space.edit') }}</NuxtLinkLocale>
                <NuxtLinkLocale :to="`/mes-urls/${m.id}/maintenance`" class="btn">{{ t('acc.space.maintenance') }}</NuxtLinkLocale>
                <button type="button" class="btn" :disabled="busy" @click="setEnabled(m, !m.enabled)">{{ m.enabled ? t('acc.space.pause') : t('acc.space.resume') }}</button>
                <button type="button" class="btn bad" :disabled="busy" @click="removeUrl(m)">{{ t('acc.space.delete') }}</button>
              </span>
            </li>
          </ul>
        </div>
      </section>

      <section class="card">
        <h2>{{ t('acc.space.members') }}</h2>
        <ul class="urls">
          <li v-for="m in members" :key="m.user_id">
            <strong>{{ m.email }}</strong>
            <span v-if="m.owner" class="tag">{{ t('acc.space.owner') }}</span>
            <span v-if="m.pending" class="tag">{{ t('acc.space.pending') }}</span>
            <span v-if="isAdmin && !m.owner" class="acts">
              <select :value="m.role" :aria-label="t('acc.space.role')" @change="setRole(m, ($event.target as HTMLSelectElement).value)">
                <option value="user">{{ t('acc.space.roleUser') }}</option><option value="admin">{{ t('acc.space.roleAdmin') }}</option>
              </select>
              <button type="button" class="btn" :disabled="busy" @click="removeMember(m)">{{ t('acc.space.remove') }}</button>
            </span>
            <span v-else class="muted small">{{ m.role === 'admin' ? t('acc.space.roleAdminShort') : t('acc.space.roleUserShort') }}</span>
          </li>
        </ul>
        <form v-if="isAdmin" class="grid" @submit.prevent="inviteGuest">
          <label class="field"><span>{{ t('acc.space.inviteEmail') }}</span><input v-model="guest.email" type="email" required maxlength="254"></label>
          <label class="field"><span>{{ t('acc.space.role') }}</span>
            <select v-model="guest.role"><option value="user">{{ t('acc.space.roleUser') }}</option><option value="admin">{{ t('acc.space.roleAdmin') }}</option></select>
          </label>
          <button type="submit" class="btn primary" :disabled="busy || !guest.email">{{ t('acc.space.invite') }}</button>
        </form>
        <p v-if="invite" class="msg" :class="invite.url ? 'bad' : 'ok'" role="status">
          {{ invite.url ? t('acc.space.inviteLink', { email: invite.email }) : t(invite.sent ? 'acc.space.inviteSent' : 'acc.space.memberAdded', { email: invite.email }) }}
          <code v-if="invite.url" class="link">{{ invite.url }}</code>
        </p>
      </section>
    </template>
  </div>
</template>

<style scoped>
.suspended { padding: 12px 16px; border: 1px solid var(--degraded); border-radius: var(--radius); background: var(--surface); }
.unknown { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.mine { display: grid; grid-template-columns: minmax(0, 1fr); gap: 20px; max-width: 880px; }
.card { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; padding: 18px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.card h2 { margin: 0; font-size: var(--step-1); }
.grid { display: flex; flex-wrap: wrap; gap: 12px; align-items: end; }
.field { display: grid; grid-template-columns: minmax(0, 1fr); gap: 6px; max-width: 100%; font-size: var(--step--1); color: var(--ink-2); }
.field select { min-width: 0; max-width: 100%; }
.field.inline { display: flex; align-items: center; gap: 10px; }
.field input, .field select, .acts select, .inline select { font: inherit; color: var(--ink); background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 8px 10px; }
.check { display: inline-flex; align-items: center; gap: 6px; font-size: var(--step--1); }
.btn { font: inherit; font-size: var(--step--1); cursor: pointer; padding: 6px 12px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn.bad { color: var(--down); border-color: var(--down); }
.btn:disabled { opacity: 0.5; cursor: default; }
.dom + .dom { border-top: 1px solid var(--line-soft); padding-top: 12px; }
.dhead { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.toggle { display: inline-flex; align-items: center; gap: 8px; font: inherit; color: var(--ink); background: none; border: 0; padding: 4px 6px; margin-left: -6px; border-radius: 6px; cursor: pointer; }
.toggle:hover { background: var(--surface-2); }
.toggle:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.chev { transition: transform 150ms; color: var(--ink-2); }
.chev.open { transform: rotate(90deg); }
@media (prefers-reduced-motion: reduce) { .chev { transition: none; } }
.urls { list-style: none; margin: 10px 0 2px 22px; padding: 0 0 0 12px; border-left: 1px solid var(--line-soft); display: grid; gap: 8px; }
.urls li { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.urls li strong { min-width: 0; overflow-wrap: anywhere; }
.u { color: var(--ink); overflow-wrap: anywhere; }
.acts { display: inline-flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 8px; margin-left: auto; }
a.btn { display: inline-flex; align-items: center; text-decoration: none; }
.addline { margin: 0; }
.note { max-width: 75ch; text-wrap: pretty; }
.mail { font-size: var(--step--1); color: var(--ink-3); }
/* Téléphone : les actions sous le nom, sur toute la largeur. */
@media (max-width: 640px) {
  .acts { width: 100%; margin-left: 0; justify-content: flex-start; }
  .acts .btn, .acts .check { min-height: 44px; }
}
.tag { padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); color: var(--ink-2); }
.tag.pub { color: var(--up); border-color: var(--up); }
.small { font-size: var(--step--1); margin: 0; }
.msg { margin: 0; font-size: var(--step--1); }
.msg.ok { color: var(--up); }
.msg.bad { color: var(--down); }
.link { display: block; margin-top: 6px; overflow-wrap: anywhere; }
</style>
