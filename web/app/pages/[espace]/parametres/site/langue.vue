<script setup lang="ts">
// Langue par défaut du site : celle des visiteurs dont le navigateur n'en annonce aucune de gérée, des mails sans langue
// connue, des alertes du système et de l'administration. Chaque visiteur peut choisir la sienne dans l'en-tête.
import { LOCALES } from '#shared/locales'
import type { SiteInfo } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.settings
useHead({ title: () => `${tr('menu.site.langue.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { refreshSite } = useSite()
const { data: site, error, refresh } = useAdminData<SiteInfo>('site')

const choice = ref('fr')
watch(site, (s) => { if (s) choice.value = s.language || 'fr' }, { immediate: true })
const dirty = computed(() => !!site.value && choice.value !== (site.value.language || 'fr'))

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function save() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/site', { method: 'PUT', body: { language: choice.value } })
    await Promise.all([refresh(), refreshSite()])
    message.value = L.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="tr('menu.site.langue.label')" :intro="tr('adx.langue.intro')" :help="settingsHelp.langue">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!site" />
    <form v-else class="sp-card" @submit.prevent="save">
      <div class="sp-card-head">{{ tr('help.langue.0.term') }}</div>
      <div class="sp-card-body">
        <label v-for="l in LOCALES" :key="l.code" class="sp-row opt">
          <input v-model="choice" type="radio" name="language" :value="l.code">
          <span class="sp-value">
            <strong :lang="l.code">{{ l.name }}</strong> <span v-if="l.code === (site.language || 'fr')" class="sp-tag">{{ L.current }}</span>
          </span>
        </label>
      </div>
      <div class="sp-actions">
        <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? L.saving : L.save }}</button>
      </div>
    </form>
  </SettingsPanel>
</template>

<style scoped>
.opt { grid-template-columns: auto minmax(0, 1fr); align-items: center; cursor: pointer; }
.opt input { margin: 0; }
</style>
