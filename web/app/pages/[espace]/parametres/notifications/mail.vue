<script setup lang="ts">
// Envoi des mails : serveur SMTP réglé ici (mot de passe chiffré en base), sinon celui du .env, et mail de test.
import type { MailInput, MailSettings } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.mail
useHead({ title: () => `${tr('menu.notifications.mail.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data: settings, error } = useAdminData<MailSettings>('settings/mail')

const draft = reactive<MailInput>({ host: '', port: 465, user: '', password: '', from: '', public_url: '', timezone: '' })
function load(s: MailSettings) {
  Object.assign(draft, { host: s.host, port: s.port, user: s.user, password: '', from: s.from, public_url: s.public_url, timezone: s.timezone })
}
watch(settings, (s) => { if (s) load(s) }, { immediate: true })
const dirty = computed(() => {
  const s = settings.value
  return !!s && (draft.password !== '' || draft.host !== s.host || Number(draft.port) !== s.port || draft.user !== s.user
    || draft.from !== s.from || draft.public_url !== s.public_url || draft.timezone !== s.timezone)
})
const body = () => ({ ...draft, port: Number(draft.port) || 465 })
// Le mot de passe enregistré ne vaut que pour son serveur, son port et son identifiant : ailleurs, il est à saisir, avant un essai aussi.
const otherAccount = computed(() => !!settings.value?.password_set && !!draft.user.trim() && !sameMailAccount(draft, settings.value))
const passwordField = ref<HTMLInputElement | null>(null)

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function send(method: 'PUT' | 'DELETE') {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    settings.value = await api<MailSettings>('settings/mail', method === 'PUT' ? { method, body: body() } : { method })
    load(settings.value)
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}

const testTo = ref('')
const testing = ref(false)
const { message: testMsg, failed: testFailed } = useFeedback()
async function sendTest() {
  if (passwordField.value && !passwordField.value.reportValidity()) return
  testing.value = true
  testMsg.value = ''
  testFailed.value = false
  try {
    const r = await api<{ to: string }>('settings/mail/test', { method: 'POST', body: { to: testTo.value.trim(), config: body() } })
    testMsg.value = L.testDone(r.to)
  } catch (e) {
    testFailed.value = true
    testMsg.value = apiError(e)
  } finally {
    testing.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="tr('menu.notifications.mail.label')" :intro="L.intro" :help="settingsHelp.mail">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!settings" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ tr('adx.cur') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ L.sending }}</span><span class="sp-value" :class="settings.configured ? 'sp-ok' : 'sp-warn'">{{ settings.configured ? L.on : L.off }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ L.origin }}</span><span class="sp-value"><span class="sp-tag">{{ settings.source === 'database' ? S.fromUi : L.noneSaved }}</span><span v-if="settings.source === 'env'" class="sp-note">{{ L.envNote }}</span></span></div>
          <div v-if="settings.error" class="sp-row"><span class="sp-label">{{ tr('adx.mail.state') }}</span><span class="sp-value sp-bad" role="alert">{{ L.unreadable }}</span></div>
        </div>
      </div>

      <form class="sp-card" @submit.prevent="send('PUT')">
        <div class="sp-card-head">{{ L.form }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="m-host">{{ L.host }}</label>
            <div class="sp-value"><input id="m-host" v-model="draft.host" class="input" placeholder="ssl0.ovh.net" autocomplete="off" spellcheck="false"><span class="sp-note">{{ L.hostNote }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="m-port">{{ L.port }}</label>
            <div class="sp-value"><input id="m-port" v-model.number="draft.port" type="number" min="1" max="65535" class="input short"><span class="sp-note">{{ L.portNote }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="m-user">{{ L.login }}</label>
            <div class="sp-value"><input id="m-user" v-model="draft.user" class="input" :placeholder="tr('adx.mail.phUser')" autocomplete="off" spellcheck="false"><span class="sp-note">{{ L.loginNote }}</span></div>
          </div>
          <div v-if="draft.user.trim()" class="sp-row">
            <label class="sp-label" for="m-pass">{{ L.password }}</label>
            <div class="sp-value">
              <input id="m-pass" ref="passwordField" v-model="draft.password" type="password" class="input" autocomplete="new-password" :placeholder="settings.password_set && !otherAccount ? '••••••••' : ''" :required="otherAccount || !!settings.error" aria-describedby="m-pass-note">
              <span id="m-pass-note" class="sp-note" :class="{ 'sp-warn': otherAccount }">{{ otherAccount ? L.passwordAgain : settings.password_set ? L.passwordKept : L.passwordNote }}</span>
              <span v-if="!settings.secrets_key" class="sp-note sp-warn">{{ L.noKey }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="m-from">{{ L.sender }}</label>
            <div class="sp-value"><input id="m-from" v-model="draft.from" class="input" :placeholder="tr('adx.mail.phFrom')" autocomplete="off" spellcheck="false"><span class="sp-note">{{ L.senderNote }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="m-url">{{ L.publicUrl }}</label>
            <div class="sp-value"><input id="m-url" v-model="draft.public_url" type="url" class="input" :placeholder="tr('adx.mail.phUrl')" autocomplete="off" spellcheck="false"><span class="sp-note">{{ L.publicUrlNote }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="m-tz">{{ L.timezone }}</label>
            <div class="sp-value"><input id="m-tz" v-model="draft.timezone" class="input" placeholder="Europe/Paris" autocomplete="off" spellcheck="false"><span class="sp-note">{{ L.timezoneNote }}</span></div>
          </div>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
          <ConfirmAction v-if="settings.source === 'database'" :ask="L.clearAsk" :confirm="L.clear" :disabled="saving" @confirm="send('DELETE')">{{ L.clear }}</ConfirmAction>
        </div>
      </form>

      <form class="sp-card" @submit.prevent="sendTest">
        <div class="sp-card-head">{{ L.test }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="test-to">{{ tr('adx.mail.recipient') }}</label>
            <div class="sp-value"><input id="test-to" v-model="testTo" type="email" class="input" required :placeholder="tr('adx.mail.phTest')"><span class="sp-note">{{ L.testNote }}</span></div>
          </div>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn" :disabled="testing || !testTo.trim() || !draft.host.trim()">{{ testing ? L.testSending : L.testSend }}</button>
        </div>
      </form>
    </template>
  </SettingsPanel>
</template>
