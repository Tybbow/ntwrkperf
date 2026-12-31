<script setup lang="ts">
// Mes abonnements : les domaines et les groupes dont le compte reçoit les alertes par mail, à son adresse (déjà vérifiée : pas de
// mail de confirmation). Deux rectangles et des flèches, comme la composition d'un groupe. Les flèches préparent le choix, le
// bouton l'enregistre, et une notification le confirme.
import type { DomainSummary, Group } from '~/utils/types'
import type { ShuttleLabels } from '~/components/ItemShuttle.vue'

const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => `${t('subs.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })
definePageMeta({ middleware: 'account' })

interface Subs { domain_ids: string[]; group_ids: string[]; all: boolean; mail_configured: boolean }
const { user, unavailable, loadUser } = useUser()
const domains = ref<DomainSummary[]>([])
const groups = ref<Group[]>([])
const saved = ref<Subs | null>(null)
const chosenDomains = ref<string[]>([])
const chosenGroups = ref<string[]>([])
const ready = ref(false)
const busy = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
const tab = ref<'domains' | 'groups'>('domains')

const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every(x => b.includes(x))
// Ce que le compte voit de ses abonnements : ceux hors de son périmètre (ou supprimés) ne sont ni proposés ni comparés, et le
// serveur les garde à l'enregistrement.
const visibleDomains = (ids: string[]) => ids.filter(id => domains.value.some(d => d.id === id))
const visibleGroups = (ids: string[]) => ids.filter(id => groups.value.some(g => g.id === id))
const dirty = computed(() => !!saved.value && (!sameSet(chosenDomains.value, visibleDomains(saved.value.domain_ids))
  || !sameSet(chosenGroups.value, visibleGroups(saved.value.group_ids))))

async function load() {
  const [ds, gs, subs] = await Promise.all([$fetch<DomainSummary[]>('/api/domains'), $fetch<Group[]>('/api/groups'), $fetch<Subs>('/api/auth/subscriptions')])
  domains.value = ds
  groups.value = gs
  saved.value = subs
  chosenDomains.value = visibleDomains(subs.domain_ids)
  chosenGroups.value = visibleGroups(subs.group_ids)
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
    return navigateTo({ path: localePath('/connexion'), query: { suite: '/mes-abonnements' } })
  }
  await load().catch(() => { failed.value = true; message.value = t('acc.space.error') })
  ready.value = true
}
onMounted(() => start())

async function save() {
  busy.value = true
  message.value = ''
  try {
    saved.value = await $fetch<Subs>('/api/auth/subscriptions', { method: 'PUT', body: { domain_ids: chosenDomains.value, group_ids: chosenGroups.value } })
    setMySubscriptions(saved.value)
    failed.value = false
    message.value = t('subs.saved')
  } catch (e: any) {
    failed.value = true
    message.value = e?.data?.statusMessage || e?.statusMessage || t('acc.space.error')
  } finally {
    busy.value = false
  }
}
function cancel() {
  if (!saved.value) return
  chosenDomains.value = visibleDomains(saved.value.domain_ids)
  chosenGroups.value = visibleGroups(saved.value.group_ids)
}

const labels = (kind: 'domains' | 'groups'): ShuttleLabels => ({
  available: t(`subs.${kind}.available`),
  chosen: t('subs.chosen'),
  search: t('subs.search'),
  selectAll: t('subs.selectAll'),
  deselectAll: t('subs.deselectAll'),
  noMatch: t('subs.noMatch'),
  emptyAvailable: t(`subs.${kind}.emptyAvailable`),
  emptyChosen: t('subs.emptyChosen'),
  add: t('subs.add'),
  take: t('subs.take'),
  count: n => t('subs.count', n),
  shownOf: (shown, total) => t('subs.shownOf', { shown, total }),
  selected: n => t('subs.selected', n),
})
// Un domaine d'espace ne se propose plus : son abonnement n'enverrait rien. Celui d'avant reste visible, pour le retirer.
const held = (id: string) => !!saved.value?.domain_ids.includes(id)
const domainItems = computed(() => domains.value.filter(d => !d.space_id || held(d.id))
  .map(d => ({ id: d.id, name: d.space_id ? t('subs.useless', { name: d.name }) : d.name })))
const spaceDomains = computed(() => domains.value.some(d => d.space_id))
const groupItems = computed(() => groups.value.map(g => ({ id: g.id, name: g.name })))

// Des modifications non enregistrées ne se perdent pas sans prévenir.
onBeforeRouteLeave(() => !dirty.value || window.confirm(t('subs.leave')))
const warnUnload = (e: BeforeUnloadEvent) => { if (dirty.value) e.preventDefault() }
onMounted(() => window.addEventListener('beforeunload', warnUnload))
onBeforeUnmount(() => window.removeEventListener('beforeunload', warnUnload))
</script>

<template>
  <div class="subs"><!-- le <main> est celui de la mise en page -->
    <h1 class="headline">{{ t('subs.title') }}</h1>
    <p class="muted">{{ t('subs.intro', { email: user?.email ?? '' }) }}</p>
    <p v-if="unknown" class="unknown" role="alert">
      {{ t('acc.unknown') }} <button type="button" class="btn" @click="start(true)">{{ t('acc.retry') }}</button>
    </p>
    <LoadingSpinner v-else-if="!ready" />
    <template v-else>
      <p v-if="saved && !saved.mail_configured" class="warn" role="status">{{ t('subs.noMail') }}</p>
      <p v-if="saved?.all" class="muted small">{{ t('subs.all') }}</p>

      <div class="tabs" role="tablist" :aria-label="t('subs.title')">
        <button id="tab-domains" type="button" role="tab" :aria-selected="tab === 'domains'" aria-controls="panel-domains" @click="tab = 'domains'">
          {{ t('subs.tabDomains') }} <span class="n">{{ chosenDomains.length }}</span>
        </button>
        <button id="tab-groups" type="button" role="tab" :aria-selected="tab === 'groups'" aria-controls="panel-groups" @click="tab = 'groups'">
          {{ t('subs.tabGroups') }} <span class="n">{{ chosenGroups.length }}</span>
        </button>
      </div>
      <section v-show="tab === 'domains'" id="panel-domains" role="tabpanel" aria-labelledby="tab-domains">
        <ItemShuttle v-model="chosenDomains" :items="domainItems" :labels="labels('domains')" :disabled="busy" />
        <p v-if="spaceDomains" class="muted small space-note">
          <i18n-t keypath="subs.spaces" scope="global">
            <template #account><NuxtLinkLocale to="/compte">{{ t('dp.spaceAlertsLink') }}</NuxtLinkLocale></template>
          </i18n-t>
        </p>
      </section>
      <section v-show="tab === 'groups'" id="panel-groups" role="tabpanel" aria-labelledby="tab-groups">
        <p v-if="!groups.length" class="muted">{{ t('subs.noGroups') }}</p>
        <ItemShuttle v-else v-model="chosenGroups" :items="groupItems" :labels="labels('groups')" :disabled="busy" />
      </section>

      <div class="save-row">
        <button type="button" class="btn primary" :disabled="busy || !dirty" @click="save">{{ busy ? t('subs.saving') : t('subs.save') }}</button>
        <button v-if="dirty" type="button" class="btn" :disabled="busy" @click="cancel">{{ t('subs.cancel') }}</button>
        <span v-if="dirty" class="unsaved">{{ t('subs.unsaved') }}</span>
      </div>
    </template>
  </div>
</template>

<style scoped>
.unknown { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.subs { display: grid; gap: 16px; max-width: 980px; }
.small { margin: 0; font-size: var(--step--1); }
.space-note { margin-top: 10px; }
.warn { margin: 0; color: var(--degraded); font-size: var(--step--1); }
.tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--line); }
.tabs button { font: inherit; color: var(--ink-2); background: none; border: 0; border-bottom: 2px solid transparent; padding: 8px 14px; cursor: pointer; margin-bottom: -1px; }
.tabs button:hover { color: var(--ink); }
.tabs button[aria-selected='true'] { color: var(--ink); border-bottom-color: var(--ink); }
.tabs button:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
.n { font-family: var(--font-mono); font-size: var(--step--1); color: var(--ink-3); margin-left: 4px; }
.save-row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 12px; }
.btn { font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
.unsaved { font-size: var(--step--1); color: var(--degraded); }
</style>
