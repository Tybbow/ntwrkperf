<script setup lang="ts">
// Valeurs proposées à l'ajout d'une URL : la requête d'un côté, les alertes de l'autre. Le nombre maximal de redirections est à part :
// il vaut pour toutes les URL.
import type { MonitorDefaults } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.form
useHead({ title: () => `${tr('menu.surveillance.valeurs-par-defaut.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data, error } = useAdminData<MonitorDefaults>('settings/defaults')

const tab = ref<'request' | 'alerts'>('request')
const form = reactive({
  interval_seconds: 300, timeout_seconds: 10, follow_redirects: false, measure_scope: 'path' as 'path' | 'final', max_redirects: 9, browser_headers: true,
  alert: alertFormFrom(),
})
function load(d: MonitorDefaults) {
  form.interval_seconds = d.interval_seconds
  form.timeout_seconds = d.timeout_seconds
  form.follow_redirects = d.follow_redirects
  form.measure_scope = d.measure_scope
  form.max_redirects = d.max_redirects
  form.browser_headers = d.browser_headers
  form.alert = alertFormFrom(d)
}
const stored = ref('') // le formulaire tel qu'il a été chargé : « Enregistrer » attend un changement
watch(data, (d) => { if (d) { load(d); stored.value = JSON.stringify(form) } }, { immediate: true })
const dirty = computed(() => JSON.stringify(form) !== stored.value)

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function run(fn: () => Promise<MonitorDefaults>) {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    const d = await fn()
    data.value = d
    load(d)
    stored.value = JSON.stringify(form)
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
const save = () => run(() => api<MonitorDefaults>('settings/defaults', {
  method: 'PUT',
  body: {
    interval_seconds: Number(form.interval_seconds), timeout_seconds: Number(form.timeout_seconds),
    follow_redirects: form.follow_redirects, measure_scope: form.measure_scope, max_redirects: Number(form.max_redirects),
    browser_headers: form.browser_headers, ...alertPayload(form.alert),
  },
}))
const reset = () => run(() => api<MonitorDefaults>('settings/defaults', { method: 'DELETE' }))
</script>

<template>
  <SettingsPanel :title="tr('adx.defaults.title')" :intro="tr('adx.defaults.intro')" :help="settingsHelp['valeurs-par-defaut']">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <form v-else @submit.prevent="save">
      <div class="sp-tabs" role="tablist">
        <button type="button" role="tab" :aria-selected="tab === 'request'" @click="tab = 'request'">{{ tr('adx.defaults.tabRequest') }}</button>
        <button type="button" role="tab" :aria-selected="tab === 'alerts'" @click="tab = 'alerts'">{{ tr('adx.defaults.tabAlerts') }}</button>
      </div>
      <div class="sp-card flat">
        <div v-show="tab === 'request'" class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="d-int">{{ L.frequency }}</label>
            <div class="sp-value"><input id="d-int" v-model.number="form.interval_seconds" type="number" min="5" max="86400" step="1" class="input short" required></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="d-to">{{ L.timeout }}</label>
            <div class="sp-value"><input id="d-to" v-model.number="form.timeout_seconds" type="number" min="1" max="300" class="input short" required></div>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ L.redirects }}</span>
            <div class="sp-value follow">
              <label><input v-model="form.follow_redirects" type="checkbox"> {{ tr('adx.defaults.enabled') }}</label>
              <ScopeField v-if="form.follow_redirects" v-model="form.measure_scope" name="default-scope" />
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="d-redirects">{{ tr('adx.defaults.maxRedirects') }}</label>
            <div class="sp-value">
              <input id="d-redirects" v-model.number="form.max_redirects" type="number" min="1" max="10" step="1" class="input short" required aria-describedby="d-redirects-note">
              <span id="d-redirects-note" class="sp-note">{{ tr('adx.defaults.maxRedirectsNote') }}</span>
            </div>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ tr('adx.defaults.browserHeaders') }}</span>
            <label class="sp-value"><input v-model="form.browser_headers" type="checkbox"> {{ tr('adx.defaults.sent') }}</label>
          </div>
        </div>
        <div v-show="tab === 'alerts'" class="sp-card-body pad">
          <AlertFields :form="form.alert" />
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
          <ConfirmAction v-if="data.stored" :ask="tr('set.resetAsk')" :confirm="tr('set.resetConfirm')" :disabled="saving" @confirm="reset">{{ S.reset }}</ConfirmAction>
          <span v-else class="muted state">{{ tr('adx.base.original') }}</span>
        </div>
      </div>
    </form>
  </SettingsPanel>
</template>

<style scoped>
.state { font-size: var(--step--1); }
.flat { border-top: 0; border-radius: 0 0 var(--radius) var(--radius); }
</style>
