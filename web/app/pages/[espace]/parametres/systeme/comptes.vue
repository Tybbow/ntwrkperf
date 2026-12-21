<script setup lang="ts">
// Comptes : l'administrateur crée un compte par adresse mail, la personne reçoit un lien d'invitation et choisit son mot de passe.
import type { SystemInfo, UserAccount, UserGroup } from '~/utils/types'

const { t, locale } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('menu.systeme.comptes.label')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { api } = useAdmin()
const { data: users, error, refresh } = useAdminData<UserAccount[]>('users')
const { data: groups } = useAdminData<UserGroup[]>('user-groups')
const { data: sys } = useAdminData<SystemInfo>('admin/system')
const { message, failed } = useFeedback()

const email = ref('')
const picked = ref<string[]>([])
const invite = ref<{ email: string; url?: string; sent: boolean } | null>(null)
const editing = ref<string | null>(null)
const draft = ref<string[]>([])
const copied = ref(false)
const busy = ref(false)

async function run(fn: () => Promise<unknown>, ok?: string) {
  busy.value = true
  try { await fn(); await refresh(); failed.value = false; if (ok) message.value = ok } catch (e: any) { failed.value = true; message.value = e?.data?.statusMessage || e?.statusMessage || t('adm.common.error') } finally { busy.value = false }
}
const absolute = (u?: string) => (u && u.startsWith('/') && import.meta.client ? location.origin + u : u)

const create = () => run(async () => {
  const r = await api<{ user: UserAccount; mail_sent: boolean; invite_url?: string }>('users', { method: 'POST', body: { email: email.value, groups: picked.value } })
  invite.value = { email: r.user.email, sent: r.mail_sent, url: absolute(r.invite_url) }
  email.value = ''
  picked.value = []
})
const startEdit = (u: UserAccount) => { editing.value = u.id; draft.value = u.groups.map(g => g.id) }
const save = (u: UserAccount) => run(async () => { await api(`users/${u.id}`, { method: 'PATCH', body: { groups: draft.value } }); editing.value = null }, t('set.saved'))
const resend = (u: UserAccount) => run(async () => {
  const r = await api<{ mail_sent: boolean; invite_url?: string }>(`users/${u.id}/invite`, { method: 'POST' })
  invite.value = { email: u.email, sent: r.mail_sent, url: absolute(r.invite_url) }
})
const remove = (u: UserAccount) => run(() => api(`users/${u.id}`, { method: 'DELETE' }))
async function copy() {
  if (!invite.value?.url) return
  await navigator.clipboard?.writeText(invite.value.url).catch(() => null)
  copied.value = true
  setTimeout(() => { copied.value = false }, 2000)
}
const when = (iso?: string) => (iso ? new Date(iso).toLocaleString(langTag(), { dateStyle: 'short', timeStyle: 'short' }) : t('adx.users.never'))
void locale
</script>

<template>
  <SettingsPanel :title="t('menu.systeme.comptes.label')" :intro="t('adx.users.intro')" :help="settingsHelp.comptes">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!users || !groups" />
    <template v-else>
      <p v-if="sys && !sys.accounts" class="sp-msg sp-warn" role="status">{{ t('adx.users.disabled') }}</p>


      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.users.list') }}</div>
        <div class="sp-card-body">
          <p v-if="!users.length" class="muted sp-row">{{ t('adx.users.empty') }}</p>
          <div v-for="u in users" :key="u.id" class="user sp-row">
            <div>
              <strong>{{ u.email }}</strong>
              <span class="sp-tag" :class="u.pending ? 'sp-warn' : ''">{{ u.pending ? t('adx.users.pending') : t('adx.users.active') }}</span>
              <span v-if="u.admin" class="sp-tag">{{ t('adx.users.admin') }}</span>
              <small class="sp-note">{{ t('adx.users.lastLogin', { date: when(u.last_login_at) }) }}</small>
              <template v-if="editing === u.id">
                <span class="picks">
                  <label v-for="g in groups" :key="g.id" class="pick"><input v-model="draft" type="checkbox" :value="g.id">{{ g.name }}</label>
                </span>
              </template>
              <small v-else class="sp-note">{{ u.groups.map(g => g.name).join(', ') || t('adx.users.noGroup') }}</small>
            </div>
            <div class="acts">
              <template v-if="editing === u.id">
                <button type="button" class="btn primary" :disabled="busy" @click="save(u)">{{ S.save }}</button>
                <button type="button" class="btn" @click="editing = null">{{ t('adx.users.cancel') }}</button>
              </template>
              <template v-else>
                <button type="button" class="btn" @click="startEdit(u)">{{ t('adx.users.editGroups') }}</button>
                <button v-if="u.pending" type="button" class="btn" :disabled="busy" @click="resend(u)">{{ t('adx.users.resend') }}</button>
                <ConfirmAction :ask="t('adx.users.deleteAsk', { email: u.email })" :confirm="t('adx.users.delete')" :disabled="busy" @confirm="remove(u)">{{ t('adx.users.delete') }}</ConfirmAction>
              </template>
            </div>
          </div>
        </div>
      </div>
      <form class="sp-card" @submit.prevent="create">
        <div class="sp-card-head">{{ t('adx.users.add') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="u-email">{{ t('adx.users.email') }}</label>
            <span class="sp-value"><input id="u-email" v-model="email" type="email" class="input" required maxlength="254" autocomplete="off"></span>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.users.groups') }}</span>
            <span class="sp-value picks">
              <label v-for="g in groups" :key="g.id" class="pick"><input v-model="picked" type="checkbox" :value="g.id">{{ g.name }}</label>
            </span>
          </div>
        </div>
        <div class="sp-actions"><button type="submit" class="btn primary" :disabled="busy || !email || (sys && !sys.accounts)">{{ t('adx.users.create') }}</button></div>
      </form>
      <div v-if="invite" class="sp-card" role="status">
        <div class="sp-card-body pad">
          <p v-if="invite.sent" class="sp-ok">{{ t('adx.users.inviteSent', { email: invite.email }) }}</p>
          <template v-else>
            <p class="sp-warn">{{ t('adx.users.inviteLink', { email: invite.email }) }}</p>
            <p class="link"><code>{{ invite.url }}</code></p>
            <button type="button" class="btn" @click="copy">{{ copied ? t('adx.users.copied') : t('adx.users.copy') }}</button>
          </template>
        </div>
      </div>

    </template>
  </SettingsPanel>
</template>

<style scoped>
.picks { display: flex; flex-wrap: wrap; gap: 6px 16px; }
.pick { display: inline-flex; align-items: center; gap: 6px; font-size: var(--step--1); }
.user { grid-template-columns: minmax(0, 1fr) auto; align-items: start; }
.user .sp-tag { margin-left: 8px; }
.user .sp-note { display: block; }
.acts { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
.link { margin: 8px 0; overflow-wrap: anywhere; }
</style>
