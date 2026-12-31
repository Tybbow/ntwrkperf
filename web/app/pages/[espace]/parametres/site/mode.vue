<script setup lang="ts">
// Mode du site : ce que voient les visiteurs à l'accueil (présentation ou liste des domaines).
import type { SiteInfo, SystemInfo } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.settings
useHead({ title: () => `${tr('menu.site.mode.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { refreshSite } = useSite()
const { data: site, error, refresh } = useAdminData<SiteInfo>('site')

type Mode = 'public' | 'internal' | 'private'
const current = (s: SiteInfo): Mode => (s.private ? 'private' : s.presentation ? 'public' : 'internal')
const choice = ref<Mode>('internal')
watch(site, (s) => { if (s) choice.value = current(s) }, { immediate: true })
const dirty = computed(() => !!site.value && choice.value !== current(site.value))
const { data: sys } = useAdminData<SystemInfo>('admin/system')

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function save() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/site', { method: 'PUT', body: choice.value === 'private' ? { private: true } : { private: false, presentation: choice.value === 'public' } })
    await Promise.all([refresh(), refreshSite()])
    message.value = L.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}

const OPTIONS = [
  { value: 'public', label: L.modePublic, help: L.modePublicHelp },
  { value: 'internal', label: L.modeInternal, help: L.modeInternalHelp },
  { value: 'private', label: tr('adx.mode.private'), help: tr('adx.mode.privateHelp') },
] as const
</script>

<template>
  <SettingsPanel :title="tr('menu.site.mode.label')" :intro="L.siteIntro" :help="settingsHelp.mode">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!site" />
    <form v-else class="sp-card" @submit.prevent="save">
      <div class="sp-card-head">{{ L.site }}</div>
      <div class="sp-card-body">
        <label v-for="o in OPTIONS" :key="o.value" class="sp-row opt">
          <input v-model="choice" type="radio" name="mode" :value="o.value" :disabled="o.value === 'private' && !!sys && !sys.accounts">
          <span class="sp-value">
            <strong>{{ o.label }}</strong> <span v-if="o.value === current(site)" class="sp-tag">{{ L.current }}</span>
            <span class="sp-note">{{ o.help }}</span>
          </span>
        </label>
      </div>
      <div class="sp-actions">
        <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? L.saving : L.save }}</button>
      </div>
    </form>
    <p v-if="sys && !sys.accounts" class="sp-msg sp-warn" role="status">{{ tr('adx.mode.needAccounts') }}</p>
    <p class="muted seo">{{ L.searchEngines }}</p>
  </SettingsPanel>
</template>

<style scoped>
.opt { grid-template-columns: auto minmax(0, 1fr); align-items: start; cursor: pointer; }
.opt input { margin: 4px 0 0; }
.seo { margin: 0; font-size: var(--step--1); }
</style>
