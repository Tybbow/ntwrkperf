<script setup lang="ts">
// Abonnés aux alertes : chaque adresse avec ce que ses abonnements couvrent (calculé par le serveur, chaque domaine une fois),
// l'ajout d'une adresse à tous les domaines ou à un groupe, l'autorisation d'un abonnement suspendu, le retrait.
import type { Group, MailSettings, Subscriber } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
const L = adminLabels.mail
useHead({ title: () => `${tr('menu.notifications.abonnes.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data: settings } = useAdminData<MailSettings>('settings/mail')
const { data: subscribers, error, refresh } = useAdminData<Subscriber[]>('subscribers')
const { data: groups } = useAdminData<Group[]>('groups')
const { now } = useLiveState()
const groupId = ref('') // groupe choisi pour abonner une adresse
const groupName = computed(() => (groups.value ?? []).find(g => g.id === groupId.value)?.name)

const busy = ref(false)
const { toast } = useToasts()
async function change(id: string, options: { method: 'DELETE' } | { method: 'PATCH'; body: { authorized: boolean } }, done?: string) {
  busy.value = true
  try {
    await api(`subscribers/${id}`, options)
    await refresh()
    if (done) toast({ kind: 'ok', title: done, ms: 5000 })
  } catch (e) {
    toast({ kind: 'error', title: apiError(e) })
  } finally {
    busy.value = false
  }
}
const authorize = (s: Subscriber, authorized: boolean) =>
  change(s.id, { method: 'PATCH', body: { authorized } }, tr(authorized ? 'adx.abonnes.authorizeDone' : 'adx.abonnes.revokeDone', { email: s.email }))

type Filter = 'all' | 'account' | 'address' | 'pending' | 'suspended'
const search = ref('')
const filter = ref<Filter>('all')
const open = ref<string | null>(null)
// Les noms des domaines venus des groupes ne sont lus qu'à l'ouverture d'un détail.
const inherited = ref<string[]>([])
async function toggle(s: Subscriber) {
  open.value = open.value === s.id ? null : s.id
  inherited.value = []
  if (!open.value || !s.coverage?.inherited) return
  try {
    const [r] = await api<Subscriber[]>('subscribers', { query: { id: s.id } })
    if (open.value === s.id) inherited.value = r?.coverage?.inherited_names ?? []
  } catch (e) {
    toast({ kind: 'error', title: apiError(e) })
  }
}
const keep: Record<Filter, (s: Subscriber) => boolean> = {
  all: () => true, account: s => !!s.account, address: s => !s.account, pending: s => !s.confirmed, suspended: s => !!s.suspended,
}
const shown = computed(() => {
  const q = search.value.trim().toLowerCase()
  return (subscribers.value ?? []).filter(s => s.email.includes(q) && keep[filter.value](s))
})

const kind = (s: Subscriber) => {
  if (!s.all_domains) return t('adx.abonnes.selection')
  if (s.all_limited) return t('adx.abonnes.allLimited')
  return t('adx.abonnes.global') + (s.all_suspended ? ` (${t('adx.abonnes.suspended')})` : '')
}
type Entry = { name: string; suspended?: boolean }
const names = (list: Entry[]) => list.map(x => (x.suspended ? `${x.name} (${t('adx.abonnes.suspended')})` : x.name)).join(', ')
const chosenDomains = (s: Subscriber) => names(s.domains.filter(d => !d.space))
const chosenGroups = (s: Subscriber) => names(s.groups ?? [])
// Les domaines d'un espace : les privés ne sont que comptés, les publics ont leur nom ailleurs sur le site.
const spaces = (s: Subscriber) => (s.hidden_domains ?? 0) + s.domains.filter(d => d.space).length
</script>

<template>
  <SettingsPanel wide :title="tr('menu.notifications.abonnes.label')" :intro="L.subscribersIntro" :help="settingsHelp.abonnes">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!subscribers" />
    <template v-else>
      <div v-if="settings?.configured" class="sp-card">
        <div class="sp-card-head">{{ tr('adx.abonnes.subscribeAddress') }}</div>
        <div class="sp-card-body pad"><SubscribeForm admin all :label="L.subscribeAll" @done="refresh()" /></div>
      </div>

      <div v-if="settings?.configured && groups?.length" class="sp-card">
        <div class="sp-card-head">{{ L.subscribeGroup }}</div>
        <div class="sp-card-body pad">
          <label class="pick">
            <span>{{ L.pickGroup }}</span>
            <select v-model="groupId" class="input">
              <option value="">{{ L.pickGroupNone }}</option>
              <option v-for="g in groups" :key="g.id" :value="g.id">{{ g.name }}</option>
            </select>
          </label>
          <SubscribeForm v-if="groupId" :key="groupId" admin :group-id="groupId" :group-name="groupName" :label="L.subscribeGroup" @done="refresh()" />
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ L.subscribers }} <span class="muted count" role="status">{{ subscribers.length ? t('adx.usage.shown', { n: fmtInt(shown.length), total: fmtInt(subscribers.length) }) : L.addresses(0) }}</span></div>
        <p v-if="!subscribers.length" class="empty none">{{ L.none }}</p>
        <div v-else class="sp-card-body pad">
          <div class="tools">
            <label class="grow"><span>{{ t('adx.abonnes.search') }}</span><input v-model="search" type="search" class="input" :placeholder="t('adx.users.email')"></label>
            <div class="filters" role="group" :aria-label="t('adx.abonnes.filter')">
              <button v-for="k in (['all', 'account', 'address', 'pending', 'suspended'] as const)" :key="k" type="button" class="btn" :class="{ on: filter === k }" :aria-pressed="filter === k" @click="filter = k">{{ t(`adx.abonnes.filters.${k}`) }}</button>
            </div>
          </div>
          <p v-if="!shown.length" class="muted">{{ t('adx.abonnes.noMatch') }}</p>
          <template v-else>
            <div class="scroll">
              <table class="grid-table stack nohead list">
                <thead>
                  <tr>
                    <th>{{ L.cols.address }}</th><th>{{ L.cols.state }}</th><th>{{ t('adx.abonnes.subscription') }}</th><th class="r">{{ t('adx.usage.domains') }}</th>
                    <th class="r">{{ t('adx.abonnes.groups') }}</th><th class="r">{{ t('adx.abonnes.urls') }}</th><th>{{ L.cols.since }}</th>
                  </tr>
                </thead>
                <tbody>
                  <template v-for="s in shown" :key="s.id">
                    <tr>
                      <td class="wide">
                        <span class="mail">{{ s.email }}</span>
                        <span class="tags"><span class="tag">{{ t(s.account ? 'adx.abonnes.account' : 'adx.abonnes.noAccount') }}</span></span>
                        <button type="button" class="btn sm more-btn" :aria-expanded="open === s.id" :aria-label="t('adx.usage.detailOf', { email: s.email })" @click="toggle(s)">{{ t(open === s.id ? 'adx.usage.close' : 'adx.usage.detail') }}</button>
                      </td>
                      <td :data-label="L.cols.state">
                        <span :class="s.confirmed ? 'sp-ok' : 'sp-warn'">{{ s.confirmed ? L.confirmed : L.pending }}</span>
                        <span v-if="s.suspended" class="sp-warn line">{{ t('adx.abonnes.suspended') }}</span>
                        <span v-else-if="s.authorized" class="muted line">{{ t('adx.abonnes.granted') }}</span>
                      </td>
                      <td :data-label="t('adx.abonnes.subscription')">{{ kind(s) }}</td>
                      <td class="r num" :data-label="t('adx.usage.domains')">
                        {{ fmtInt(s.coverage?.domains ?? 0) }}
                        <span v-if="s.coverage?.inherited" class="muted line">{{ t('adx.abonnes.byGroup', { n: fmtInt(s.coverage.inherited) }) }}</span>
                      </td>
                      <td class="r num" :data-label="t('adx.abonnes.groups')">{{ fmtInt(s.coverage?.groups ?? 0) }}</td>
                      <td class="r num" :data-label="t('adx.abonnes.urls')">{{ fmtInt(s.coverage?.urls ?? 0) }}</td>
                      <td class="muted" :data-label="L.cols.since"><ClientOnly>{{ fmtAgo(s.created_at, now) }}</ClientOnly></td>
                    </tr>
                    <tr v-if="open === s.id" class="more">
                      <td colspan="7" class="wide">
                        <dl class="dl">
                          <div><dt>{{ t('adx.abonnes.chosenDomains') }}</dt><dd>{{ s.all_domains && !s.all_suspended ? t(s.all_limited ? 'adx.abonnes.allLimited' : 'adx.abonnes.every') : chosenDomains(s) || t('adx.usage.none') }}</dd></div>
                          <div><dt>{{ t('adx.abonnes.chosenGroups') }}</dt><dd>{{ chosenGroups(s) || t('adx.usage.none') }}</dd></div>
                          <div v-if="s.coverage?.inherited">
                            <dt>{{ t('adx.abonnes.inherited') }}</dt>
                            <dd>{{ inherited.join(', ') || '…' }}<span class="muted line">{{ t('adx.abonnes.inheritedNote') }}</span></dd>
                          </div>
                          <div v-if="spaces(s)">
                            <dt>{{ t('adx.abonnes.spaces') }}</dt>
                            <dd class="sp-warn">{{ t('adx.abonnes.spaceCount', { n: fmtInt(spaces(s)) }, spaces(s)) }}</dd>
                          </div>
                        </dl>
                        <div class="acts">
                          <ConfirmAction v-if="s.suspended" :ask="tr('adx.abonnes.authorizeAsk', { email: s.email })" :confirm="tr('adx.abonnes.authorizeConfirm')" :disabled="busy" @confirm="authorize(s, true)">{{ tr('adx.abonnes.authorize') }}</ConfirmAction>
                          <ConfirmAction v-if="s.authorized" :ask="tr('adx.abonnes.revokeAsk', { email: s.email })" :confirm="tr('adx.abonnes.revokeConfirm')" :disabled="busy" @confirm="authorize(s, false)">{{ tr('adx.abonnes.revoke') }}</ConfirmAction>
                          <ConfirmAction :ask="tr('adx.abonnes.removeAsk', { email: s.email })" :confirm="L.removeConfirm" :disabled="busy" @confirm="change(s.id, { method: 'DELETE' })">{{ L.remove }}</ConfirmAction>
                        </div>
                      </td>
                    </tr>
                  </template>
                </tbody>
              </table>
            </div>
            <p class="muted note">{{ t('adx.abonnes.urlsNote') }}</p>
          </template>
        </div>
      </div>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.count { font-weight: 400; font-size: var(--step--1); }
.pick { display: grid; gap: 4px; max-width: 360px; margin-bottom: 14px; font-size: var(--step--1); color: var(--ink-2); }
.tools { display: flex; flex-wrap: wrap; align-items: end; gap: 10px 14px; margin-bottom: 14px; }
.tools label { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.tools .grow { flex: 1 1 220px; }
.filters { display: flex; flex-wrap: wrap; gap: 6px; }
.filters .btn.on { border-color: var(--ink-2); background: var(--surface-2); }
/* relative : le libellé masqué d'une colonne reste dans la zone qui défile au lieu d'élargir la page. */
.scroll { position: relative; overflow-x: auto; }
.list th { white-space: normal; vertical-align: bottom; }
.list td { vertical-align: top; }
.mail { display: block; font-weight: 600; overflow-wrap: break-word; }
.line { display: block; font-size: var(--step--1); }
.tags { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
.tag { padding: 0 6px; border: 1px solid var(--line); border-radius: var(--radius); font-size: var(--step--1); color: var(--ink-2); white-space: nowrap; }
.more-btn { margin-top: 6px; }
.dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(240px, 1fr)); gap: 10px 20px; margin: 0; padding: 4px 0 10px; font-size: var(--step--1); }
.dl dt { color: var(--ink-3); }
.dl dd { margin: 2px 0 0; overflow-wrap: anywhere; }
.acts { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; max-width: calc(100vw - 72px); } /* sur mobile, visible sans faire défiler le tableau */
.note { margin: 10px 0 0; font-size: var(--step--1); }
.none { margin: 0; padding: 18px; }
</style>
