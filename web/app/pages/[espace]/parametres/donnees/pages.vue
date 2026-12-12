<script setup lang="ts">
// Pages gardées : combien de temps la page d'une requête réussie est conservée, et la place que les pages prennent.
import type { TraceSettings } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.pages.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data, error } = useAdminData<TraceSettings>('settings/traces')

const hours = ref(48)
watch(data, (d) => { if (d) hours.value = d.keep_hours }, { immediate: true })
const dirty = computed(() => !!data.value && Number(hours.value) !== data.value.keep_hours)

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function save() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    data.value = await api<TraceSettings>('settings/traces', { method: 'PUT', body: { keep_hours: Number(hours.value) } })
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
const n = (v: number) => v.toLocaleString(langTag())
</script>

<template>
  <SettingsPanel :title="t('adx.pages.title')" :intro="t('adx.pages.intro')" :help="settingsHelp.pages">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.pages.space') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ t('adx.pages.count') }}</span><span class="sp-value">{{ n(data.count) }} <span class="muted">{{ t('adx.base.estimate') }}</span></span></div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.pages.diskSize') }}</span><span class="sp-value">{{ fmtBytes(data.bytes) }}</span></div>
        </div>
      </div>

      <form class="sp-card" @submit.prevent="save">
        <div class="sp-card-head">{{ t('adx.pages.retention') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="keep">{{ t('adx.pages.ok') }}</label>
            <div class="sp-value">
              <input id="keep" v-model.number="hours" type="number" min="1" :max="data.max_hours" step="1" class="input short" required> {{ t('adx.pages.hours') }}
              <span class="sp-note">{{ t('adx.pages.okNote', { def: data.default_hours, max: data.max_hours }) }}</span>
            </div>
          </div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.pages.failed') }}</span><span class="sp-value">{{ t('adx.pages.failedValue') }}<span class="sp-note">{{ t('adx.pages.failedNote') }}</span></span></div>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
        </div>
      </form>
    </template>
  </SettingsPanel>
</template>
