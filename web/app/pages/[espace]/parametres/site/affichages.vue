<script setup lang="ts">
// Affichages de la liste des domaines et des groupes : ceux que le site propose et celui par défaut. Chacun masque ensuite
// ceux qu'il ne veut pas voir, dans son navigateur (voir useViews).
import type { SiteInfo } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.settings
useHead({ title: () => `${tr('menu.site.affichages.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { refreshSite } = useSite()
const { data: site, error, refresh } = useApi<SiteInfo>('/api/site')
const LABEL = VIEW_LABEL

const chosen = ref<View[]>([...ALL_VIEWS])
const def = ref<View>('liste')
const reset = (s: SiteInfo | null | undefined) => {
  if (!s) return
  chosen.value = (s.views ?? ALL_VIEWS).filter(isView)
  def.value = isView(s.default_view) ? s.default_view : 'liste'
}
watch(site, s => reset(s), { immediate: true })
// Décocher l'affichage par défaut en choisit un autre parmi ceux qui restent.
watch(chosen, (list) => { if (list.length && !list.includes(def.value)) def.value = list[0]! })
const dirty = computed(() => !!site.value && (
  chosen.value.join() !== ALL_VIEWS.filter(v => (site.value!.views ?? ALL_VIEWS).includes(v)).join() || def.value !== (site.value.default_view ?? 'liste')))

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function save() {
  if (!chosen.value.length) return
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    const views = ALL_VIEWS.filter(v => chosen.value.includes(v))
    await api('settings/site', { method: 'PUT', body: { views, default_view: def.value } })
    await Promise.all([refresh(), refreshSite()])
    message.value = L.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
// La couche des dépendances de la carte : proposée, ou coupée (les dépendances déclarées sont gardées).
const deps = ref(true)
watch(site, (s) => { if (s) deps.value = s.dependencies !== false }, { immediate: true })
async function saveDeps() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/site', { method: 'PUT', body: { dependencies: deps.value } })
    await Promise.all([refresh(), refreshSite()])
    message.value = L.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
// Tous les comptes revoient tous les affichages proposés (ils les avaient masqués dans « Mon compte »).
const asking = ref(false)
async function resetUsers() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    await api('settings/site', { method: 'PUT', body: { reset_user_views: true } })
    message.value = tr('adx.affichages.resetDone')
    asking.value = false
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="tr('menu.site.affichages.label')" :intro="tr('adx.affichages.intro')" :help="settingsHelp.affichages">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!site" />
    <form v-else class="sp-card" @submit.prevent="save">
      <div class="sp-card-head">{{ tr('adx.affichages.offered') }}</div>
      <div class="sp-card-body">
        <div v-for="v in ALL_VIEWS" :key="v" class="sp-row opt">
          <label class="pick"><input v-model="chosen" type="checkbox" :value="v"><strong>{{ tr(LABEL[v]) }}</strong></label>
          <label class="def" :class="{ off: !chosen.includes(v) }">
            <input v-model="def" type="radio" name="default-view" :value="v" :disabled="!chosen.includes(v)">{{ tr('adx.affichages.default') }}
          </label>
        </div>
        <p v-if="!chosen.length" class="sp-msg sp-bad">{{ tr('adx.affichages.needOne') }}</p>
      </div>
      <div class="sp-actions">
        <button type="submit" class="btn primary" :disabled="saving || !dirty || !chosen.length">{{ saving ? L.saving : L.save }}</button>
      </div>
    </form>
    <form v-if="site" class="sp-card" @submit.prevent="saveDeps">
      <div class="sp-card-head">{{ tr('adx.affichages.depsTitle') }}</div>
      <div class="sp-card-body">
        <label class="pick"><input v-model="deps" type="checkbox"><strong>{{ tr('adx.affichages.depsLabel') }}</strong></label>
        <p class="muted">{{ tr('adx.affichages.depsHelp') }}</p>
      </div>
      <div class="sp-actions">
        <button type="submit" class="btn primary" :disabled="saving || deps === (site.dependencies !== false)">{{ saving ? L.saving : L.save }}</button>
      </div>
    </form>
    <div v-if="site" class="sp-card">
      <div class="sp-card-head">{{ tr('adx.affichages.usersTitle') }}</div>
      <div class="sp-card-body">
        <p class="muted">{{ tr('adx.affichages.usersHelp') }}</p>
      </div>
      <div class="sp-actions">
        <template v-if="asking">
          <span class="muted">{{ tr('adx.affichages.resetAsk') }}</span>
          <button type="button" class="btn danger" :disabled="saving" @click="resetUsers">{{ tr('adx.affichages.resetConfirm') }}</button>
          <button type="button" class="btn" @click="asking = false">{{ tr('adm.groups.cancel') }}</button>
        </template>
        <button v-else type="button" class="btn" :disabled="saving" @click="asking = true">{{ tr('adx.affichages.reset') }}</button>
      </div>
    </div>
  </SettingsPanel>
</template>

<style scoped>
.opt { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.pick, .def { display: inline-flex; align-items: center; gap: 8px; cursor: pointer; }
.def { font-size: var(--step--1); color: var(--ink-2); }
.def.off { opacity: .45; cursor: default; }
input { margin: 0; }
</style>
