<script setup lang="ts">
// Inscription et connexion : qui peut créer un compte, la connexion par Google et Microsoft (clés d'accès saisies ici, secret chiffré
// avec SECRETS_KEY et jamais réaffiché), et les limites des espaces personnels.
interface Provider { enabled: boolean; client_id: string; secret_set: boolean }
interface Settings {
  signup_open: boolean; local: boolean; google: Provider; microsoft: Provider
  max_urls: number; min_interval: number; invites_per_day: number
  defaults: { max_urls: number; min_interval: number; invites_per_day: number }
  mail_configured: boolean
}
const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('menu.systeme.inscription.label')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { api } = useAdmin()
const { data, error, refresh } = useAdminData<Settings>('settings/accounts')
const { message, failed } = useFeedback()

const form = reactive({
  signup_open: false, local: true, max_urls: 10, min_interval: 60, invites_per_day: 20,
  google: { enabled: false, client_id: '', secret: '' }, microsoft: { enabled: false, client_id: '', secret: '' },
})
watch(data, (d) => {
  if (!d) return
  Object.assign(form, { signup_open: d.signup_open, local: d.local, max_urls: d.max_urls, min_interval: d.min_interval, invites_per_day: d.invites_per_day })
  form.google = { enabled: d.google.enabled, client_id: d.google.client_id, secret: '' }
  form.microsoft = { enabled: d.microsoft.enabled, client_id: d.microsoft.client_id, secret: '' }
}, { immediate: true })

const origin = computed(() => (import.meta.client ? location.origin : ''))
const redirect = (p: string) => `${origin.value}/api/auth/oidc/${p}/callback`
const saving = ref(false)
async function save() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/accounts', { method: 'PUT', body: { ...form } })
    await refresh()
    message.value = t('set.saved')
  } catch (e: any) {
    failed.value = true
    message.value = e?.data?.statusMessage || e?.statusMessage || t('adm.common.error')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="t('menu.systeme.inscription.label')" :intro="t('adx.signup.intro')" :help="settingsHelp.inscription">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <form v-else class="sp-form" @submit.prevent="save">
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.signup.who') }}</div>
        <div class="sp-card-body">
          <label class="sp-row opt"><input v-model="form.signup_open" type="checkbox"><span class="sp-value"><strong>{{ t('adx.signup.open') }}</strong><span class="sp-note">{{ t('adx.signup.openHelp') }}</span></span></label>
          <label class="sp-row opt"><input v-model="form.local" type="checkbox"><span class="sp-value"><strong>{{ t('adx.signup.local') }}</strong><span class="sp-note">{{ t('adx.signup.localHelp') }}</span><span v-if="form.local && form.signup_open && !data.mail_configured" class="sp-note sp-warn">{{ t('adx.signup.needMail') }}</span></span></label>
        </div>
      </div>

      <div v-for="p in (['google', 'microsoft'] as const)" :key="p" class="sp-card">
        <div class="sp-card-head">{{ p === 'google' ? 'Google' : 'Microsoft' }} <span v-if="form[p].enabled" class="sp-tag">{{ t('adx.signup.active') }}</span></div>
        <div class="sp-card-body">
          <label class="sp-row opt"><input v-model="form[p].enabled" type="checkbox"><span class="sp-value"><strong>{{ t('adx.signup.enable') }}</strong><span class="sp-note">{{ t(p === 'google' ? 'adx.signup.googleHelp' : 'adx.signup.microsoftHelp') }}</span></span></label>
          <div class="sp-row"><label class="sp-label" :for="`${p}-id`">{{ t('adx.signup.clientId') }}</label><span class="sp-value"><input :id="`${p}-id`" v-model="form[p].client_id" class="input" maxlength="300" autocomplete="off"></span></div>
          <div class="sp-row"><label class="sp-label" :for="`${p}-secret`">{{ t('adx.signup.clientSecret') }}</label><span class="sp-value"><input :id="`${p}-secret`" v-model="form[p].secret" type="password" class="input" maxlength="600" autocomplete="new-password" :placeholder="data[p].secret_set ? t('adx.signup.secretKept') : ''"><span class="sp-note">{{ data[p].secret_set ? t('adx.signup.secretSet') : t('adx.signup.secretMissing') }}</span></span></div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.signup.redirect') }}</span><span class="sp-value"><code>{{ redirect(p) }}</code><span class="sp-note">{{ t('adx.signup.redirectHelp') }}</span></span></div>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.signup.limits') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><label class="sp-label" for="l-urls">{{ t('adx.signup.maxUrls') }}</label><span class="sp-value"><input id="l-urls" v-model.number="form.max_urls" type="number" min="1" max="1000" class="input short"><span class="sp-note">{{ t('adx.signup.default', { n: data.defaults.max_urls }) }}</span></span></div>
          <div class="sp-row"><label class="sp-label" for="l-int">{{ t('adx.signup.minInterval') }}</label><span class="sp-value"><input id="l-int" v-model.number="form.min_interval" type="number" min="5" max="86400" class="input short"><span class="sp-note">{{ t('adx.signup.default', { n: data.defaults.min_interval }) }}</span></span></div>
          <div class="sp-row"><label class="sp-label" for="l-inv">{{ t('adx.signup.invites') }}</label><span class="sp-value"><input id="l-inv" v-model.number="form.invites_per_day" type="number" min="0" max="1000" class="input short"><span class="sp-note">{{ t('adx.signup.default', { n: data.defaults.invites_per_day }) }}</span></span></div>
        </div>
        <div class="sp-actions"><button type="submit" class="btn primary" :disabled="saving">{{ saving ? S.saving : S.save }}</button></div>
      </div>
    </form>
  </SettingsPanel>
</template>

<style scoped>
.sp-form { display: grid; gap: 28px; }
.opt { grid-template-columns: auto minmax(0, 1fr); align-items: start; cursor: pointer; }
.opt input { margin: 4px 0 0; }
code { overflow-wrap: anywhere; }
</style>
