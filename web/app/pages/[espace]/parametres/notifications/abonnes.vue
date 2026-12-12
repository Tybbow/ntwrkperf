<script setup lang="ts">
// Abonnés aux alertes : la liste, l'ajout d'une adresse à tous les domaines, le retrait.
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

const removing = ref<string | null>(null)
const busy = ref(false)
const { toast } = useToasts()
async function remove(id: string) {
  busy.value = true
  try {
    await api(`subscribers/${id}`, { method: 'DELETE' })
    removing.value = null
    await refresh()
  } catch (e) {
    toast({ kind: 'error', title: apiError(e) })
  } finally {
    busy.value = false
  }
}
const domainsOf = (s: Subscriber) => {
  if (s.all_domains) return L.allDomains
  const parts = [...s.domains.map(d => d.name), ...(s.groups ?? []).map(g => `${L.groupWord} ${g.name}`)]
  return parts.join(', ') || '—'
}
</script>

<template>
  <SettingsPanel :title="tr('menu.notifications.abonnes.label')" :intro="L.subscribersIntro" :help="settingsHelp.abonnes">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!subscribers" />
    <template v-else>
      <div v-if="settings?.configured" class="sp-card">
        <div class="sp-card-head">{{ tr('adx.abonnes.subscribeAddress') }}</div>
        <div class="sp-card-body pad"><SubscribeForm all :label="L.subscribeAll" @done="refresh()" /></div>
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
          <SubscribeForm v-if="groupId" :key="groupId" :group-id="groupId" :group-name="groupName" :label="L.subscribeGroup" @done="refresh()" />
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ L.subscribers }} <span class="muted count">{{ L.addresses(subscribers.length) }}</span></div>
        <div v-if="subscribers.length" class="scroll">
          <table class="grid-table subs">
            <thead>
              <tr><th>{{ L.cols.address }}</th><th>{{ L.cols.state }}</th><th>{{ L.cols.domains }}</th><th>{{ L.cols.since }}</th><th /></tr>
            </thead>
            <tbody>
              <tr v-for="s in subscribers" :key="s.id">
                <td class="email">{{ s.email }}</td>
                <td :class="s.confirmed ? 'sp-ok' : 'sp-warn'">{{ s.confirmed ? L.confirmed : L.pending }}</td>
                <td>{{ domainsOf(s) }}</td>
                <td class="muted nowrap"><ClientOnly>{{ fmtAgo(s.created_at, now) }}</ClientOnly></td>
                <td class="r">
                  <span v-if="removing === s.id" class="acts">
                    <button type="button" class="btn danger" :disabled="busy" @click="remove(s.id)">{{ L.removeConfirm }}</button>
                    <button type="button" class="btn" :disabled="busy" @click="removing = null">{{ L.cancel }}</button>
                  </span>
                  <button v-else type="button" class="btn" @click="removing = s.id">{{ L.remove }}</button>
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
.subs td { vertical-align: middle; }
.email { font-weight: 600; overflow-wrap: anywhere; }
.acts { display: inline-flex; gap: 8px; }
.r { text-align: right; }
.nowrap { white-space: nowrap; }
.none { margin: 0; padding: 18px; }
.pad-msg { padding: 0 18px 14px; }
</style>
