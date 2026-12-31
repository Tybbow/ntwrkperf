<script setup lang="ts">
// Abonnés aux alertes : la liste avec l'état de chaque abonnement, l'ajout d'une adresse à tous les domaines ou à un groupe,
// l'autorisation d'un abonnement suspendu, le retrait.
import type { Group, MailSettings, Subscriber } from '~/utils/types'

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
/** Ce que suit une adresse ; off : l'abonnement est suspendu. */
function followed(s: Subscriber): { name: string; off?: boolean }[] {
  const own: { name: string; off?: boolean }[] = [...s.domains.map(d => ({ name: d.name, off: d.suspended })), ...(s.groups ?? []).map(g => ({ name: `${L.groupWord} ${g.name}`, off: g.suspended }))]
  if (s.hidden_domains) own.push({ name: tr('adx.hiddenDomains', { n: s.hidden_domains }, s.hidden_domains) })
  if (!s.all_domains) return own
  if (s.all_limited) return [{ name: tr('adx.abonnes.allLimited') }, ...own]
  return s.all_suspended ? [{ name: L.allDomains, off: true }, ...own] : [{ name: L.allDomains }]
}
</script>

<template>
  <SettingsPanel :title="tr('menu.notifications.abonnes.label')" :intro="L.subscribersIntro" :help="settingsHelp.abonnes">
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
        <div class="sp-card-head">{{ L.subscribers }} <span class="muted count">{{ L.addresses(subscribers.length) }}</span></div>
        <div v-if="subscribers.length" class="scroll">
          <table class="grid-table subs">
            <thead>
              <tr><th>{{ L.cols.address }}</th><th>{{ L.cols.state }}</th><th>{{ L.cols.domains }}</th><th>{{ L.cols.since }}</th></tr>
            </thead>
            <tbody v-for="s in subscribers" :key="s.id">
              <tr>
                <td class="email">{{ s.email }}</td>
                <td :class="s.confirmed ? 'sp-ok' : 'sp-warn'">{{ s.confirmed ? L.confirmed : L.pending }}</td>
                <td>
                  <template v-for="(f, i) in followed(s)" :key="i">{{ i ? ', ' : '' }}{{ f.name }}<span v-if="f.off" class="sp-warn"> ({{ tr('adx.abonnes.suspended') }})</span></template>
                  <template v-if="!followed(s).length">—</template>
                </td>
                <td class="muted nowrap"><ClientOnly>{{ fmtAgo(s.created_at, now) }}</ClientOnly></td>
              </tr>
              <tr class="do">
                <td colspan="4">
                  <div class="acts">
                    <ConfirmAction v-if="s.suspended" :ask="tr('adx.abonnes.authorizeAsk', { email: s.email })" :confirm="tr('adx.abonnes.authorizeConfirm')" :disabled="busy" @confirm="authorize(s, true)">{{ tr('adx.abonnes.authorize') }}</ConfirmAction>
                    <ConfirmAction v-if="s.authorized" :ask="tr('adx.abonnes.revokeAsk', { email: s.email })" :confirm="tr('adx.abonnes.revokeConfirm')" :disabled="busy" @confirm="authorize(s, false)">{{ tr('adx.abonnes.revoke') }}</ConfirmAction>
                    <ConfirmAction :ask="tr('adx.abonnes.removeAsk', { email: s.email })" :confirm="L.removeConfirm" :disabled="busy" @confirm="change(s.id, { method: 'DELETE' })">{{ L.remove }}</ConfirmAction>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-else class="empty none">{{ L.none }}</p>
      </div>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.count { font-weight: 400; font-size: var(--step--1); }
.pick { display: grid; gap: 4px; max-width: 360px; margin-bottom: 14px; font-size: var(--step--1); color: var(--ink-2); }
.scroll { overflow-x: auto; padding: 0 18px 8px; }
.subs td { vertical-align: top; }
.subs tr:not(.do) td { border-bottom: 0; }
.do td { padding-top: 0; }
.email { min-width: 9rem; font-weight: 600; overflow-wrap: anywhere; }
.acts { display: flex; flex-wrap: wrap; gap: 8px; max-width: calc(100vw - 72px); } /* sur mobile, visible sans faire défiler le tableau */
.nowrap { white-space: nowrap; }
.none { margin: 0; padding: 18px; }
.pad-msg { padding: 0 18px 14px; }
</style>
