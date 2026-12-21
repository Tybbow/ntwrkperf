<script setup lang="ts">
// Alertes : les réglages communs à toutes les URL (certificats, noms de domaine, sensibilité des lenteurs, garde-fou du
// réseau du checker, alertes du système). Les cases Panne et Lenteur
// de chaque URL sont dans la liste des URL.
import type { AlertSettings } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.alertes.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })

const route = useRoute()
const root = computed(() => `/${String(route.params.espace)}`)
const { api } = useAdmin()
const { data, error } = useAdminData<AlertSettings>('settings/alerts')

const KEYS = ['cert_alerts', 'cert_warn_days', 'cert_crit_days', 'baseline_factor', 'baseline_floor_ms', 'domain_alerts', 'domain_warn_days',
  'domain_crit_days', 'network_guard', 'network_targets', 'system_email'] as const
const form = reactive({ cert_alerts: true, cert_warn_days: 30, cert_crit_days: 7, baseline_factor: 3, baseline_floor_ms: 300,
  domain_alerts: true, domain_warn_days: 30, domain_crit_days: 7, network_guard: true, network_targets: '', system_email: '' })
function load(d: AlertSettings) {
  for (const k of KEYS) (form as Record<string, unknown>)[k] = d[k]
}
// Les champs numériques peuvent contenir du texte tant qu'on tape : on compare et on envoie des nombres.
const body = () => ({
  ...form, cert_warn_days: Number(form.cert_warn_days), cert_crit_days: Number(form.cert_crit_days),
  baseline_factor: Number(form.baseline_factor), baseline_floor_ms: Number(form.baseline_floor_ms),
  domain_warn_days: Number(form.domain_warn_days), domain_crit_days: Number(form.domain_crit_days),
})
watch(data, (d) => { if (d) load(d) }, { immediate: true })
const dirty = computed(() => {
  const d = data.value
  if (!d) return false
  const now = body() as Record<string, unknown>
  return KEYS.some(k => now[k] !== d[k])
})
const badDays = computed(() => Number(form.cert_crit_days) >= Number(form.cert_warn_days) || Number(form.domain_crit_days) >= Number(form.domain_warn_days))
// Un exemple chiffré qui suit les réglages : médiane 200 ms, pointes à 300 ms.
const example = computed(() => {
  const limit = 200 + Math.max(Number(form.baseline_floor_ms) || 0, (Number(form.baseline_factor) || 0) * 100)
  return t('adx.alertes.example', { limit })
})

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function run(call: () => Promise<AlertSettings>) {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    data.value = await call()
    load(data.value)
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
const save = () => run(() => api<AlertSettings>('settings/alerts', { method: 'PUT', body: body() }))
const reset = () => run(() => api<AlertSettings>('settings/alerts', { method: 'DELETE' }))
</script>

<template>
  <SettingsPanel :title="t('adx.alertes.title')" :intro="t('adx.alertes.intro')" :help="settingsHelp.alertes">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <form v-else class="forms" @submit.prevent="save">
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.alertes.slowness') }} <NuxtLink :to="`${root}/urls`" class="link">{{ t('adx.alertes.pickUrls') }}</NuxtLink></div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="al-factor">{{ t('adx.alertes.sensitivity') }}</label>
            <div class="sp-value">
              <input id="al-factor" v-model.number="form.baseline_factor" type="number" min="1" max="20" step="0.5" class="input short" required>
              <span class="sp-note">{{ t('adx.alertes.sensitivityNote') }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-floor">{{ t('adx.alertes.minGap') }}</label>
            <div class="sp-value">
              <input id="al-floor" v-model.number="form.baseline_floor_ms" type="number" min="0" max="600000" step="50" class="input short" required> ms
              <span class="sp-note">{{ example }}</span>
            </div>
          </div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.alertes.usualTime') }}</span><span class="sp-value"><span class="sp-note first">{{ t('adx.alertes.usualNote') }}</span></span></div>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.alertes.certificates') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.alertes.expiryAlert') }}</span>
            <div class="sp-value">
              <label class="check"><input v-model="form.cert_alerts" type="checkbox"> {{ t('adx.alertes.certWarnLabel') }}</label>
              <span class="sp-note">{{ t('adx.alertes.certNote') }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-warn">{{ t('adx.alertes.orange') }}</label>
            <div class="sp-value"><input id="al-warn" v-model.number="form.cert_warn_days" type="number" min="2" max="365" step="1" class="input short" required> {{ t('adx.alertes.daysLeft') }}<span class="sp-note">{{ t('adx.alertes.orangeNote30') }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-crit">{{ t('adx.alertes.red') }}</label>
            <div class="sp-value"><input id="al-crit" v-model.number="form.cert_crit_days" type="number" min="1" max="364" step="1" class="input short" required> {{ t('adx.alertes.daysLeft') }}<span class="sp-note">{{ t('adx.alertes.redNote') }}</span></div>
          </div>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.alertes.domains') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.alertes.expiryAlert') }}</span>
            <div class="sp-value">
              <label class="check"><input v-model="form.domain_alerts" type="checkbox"> {{ t('adx.alertes.domainWarnLabel') }}</label>
              <span class="sp-note">{{ t('adx.alertes.domainNote') }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-dwarn">{{ t('adx.alertes.orange') }}</label>
            <div class="sp-value"><input id="al-dwarn" v-model.number="form.domain_warn_days" type="number" min="2" max="365" step="1" class="input short" required> {{ t('adx.alertes.daysLeft') }}<span class="sp-note">{{ t('adx.alertes.orangeDefault30') }}</span></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-dcrit">{{ t('adx.alertes.red') }}</label>
            <div class="sp-value"><input id="al-dcrit" v-model.number="form.domain_crit_days" type="number" min="1" max="364" step="1" class="input short" required> {{ t('adx.alertes.daysLeft') }}<span class="sp-note">{{ t('adx.alertes.redNote') }}</span></div>
          </div>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.alertes.checkerNet') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.alertes.guard') }}</span>
            <div class="sp-value">
              <label class="check"><input v-model="form.network_guard" type="checkbox"> {{ t('adx.alertes.guardLabel') }}</label>
              <span class="sp-note">{{ t('adx.alertes.guardNote') }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="al-net">{{ t('adx.alertes.testAddr') }}</label>
            <div class="sp-value">
              <input id="al-net" v-model="form.network_targets" type="text" class="input" spellcheck="false" placeholder="1.1.1.1:443, 8.8.8.8:443, 9.9.9.9:443" maxlength="300">
              <span class="sp-note">{{ t('adx.alertes.testAddrNote') }}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.alertes.system') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="al-sys">{{ t('adx.alertes.emails') }}</label>
            <div class="sp-value">
              <input id="al-sys" v-model="form.system_email" type="text" class="input" spellcheck="false" :placeholder="t('adx.alertes.emailsPlaceholder')" maxlength="300" autocomplete="off">
              <span class="sp-note">{{ t('adx.alertes.emailsNote') }}</span>
            </div>
          </div>
        </div>
      </div>

      <div class="sp-actions bar">
        <button type="submit" class="btn primary" :disabled="saving || !dirty || badDays">{{ saving ? S.saving : S.save }}</button>
        <ConfirmAction v-if="data.stored" :ask="t('set.resetAsk')" :confirm="t('set.resetConfirm')" :disabled="saving" @confirm="reset">{{ S.reset }}</ConfirmAction>
        <p v-if="badDays" class="sp-msg sp-bad" role="alert">{{ t('adx.alertes.badDays') }}</p>
      </div>
    </form>
  </SettingsPanel>
</template>

<style scoped>
.forms { display: grid; gap: 28px; }
.link { font-weight: 400; font-size: var(--step--1); }
.check { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; }
.sp-note.first { margin-top: 0; }
.bar { position: sticky; bottom: 0; z-index: 2; padding: 12px 0; border-top: 1px solid var(--line); background: var(--paper); }
</style>
