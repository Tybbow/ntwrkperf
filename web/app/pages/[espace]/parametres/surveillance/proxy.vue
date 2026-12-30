<script setup lang="ts">
// Proxy de sortie : par où passent les mesures, le test d'une URL, la recherche d'icônes, l'annuaire des noms de domaine et les
// connecteurs. Le mot de passe est chiffré en base et jamais réaffiché. « Revenir à l'environnement » retire ces réglages :
// HTTP_PROXY, HTTPS_PROXY et NO_PROXY s'appliquent de nouveau.
import type { ProxySettings } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.proxy
useHead({ title: () => `${tr('menu.surveillance.proxy.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data, error } = useAdminData<ProxySettings>('settings/proxy')

const form = reactive({ enabled: false, url: '', user: '', password: '', no_proxy: '', display: 'proxy' as ProxySettings['display'] })
const stored = ref('') // le formulaire tel qu'il a été chargé : sert à savoir s'il a changé
function load(d: ProxySettings) {
  Object.assign(form, { enabled: d.enabled, url: d.url ?? '', user: d.user ?? '', password: '', no_proxy: d.no_proxy ?? '', display: d.display })
  stored.value = JSON.stringify(form)
}
watch(data, (d) => { if (d) load(d) }, { immediate: true })
const dirty = computed(() => JSON.stringify(form) !== stored.value)
// Le mot de passe enregistré ne vaut que pour son proxy et son utilisateur : ailleurs, il est à saisir, avant un essai aussi.
const otherAccount = computed(() => !!data.value?.password_set && !!form.user.trim() && !sameProxyAccount(form, data.value))
const passwordField = ref<HTMLInputElement | null>(null)

const DISPLAYS = [
  { value: 'detailed', label: L.detailed, note: L.detailedNote },
  { value: 'proxy', label: L.one, note: L.oneNote },
  { value: 'none', label: L.none, note: L.noneNote },
] as const

const saving = ref(false)
const testing = ref(false)
const { message, failed } = useFeedback() // les résultats s'affichent en notification
const { toast } = useToasts()
async function save() {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    data.value = await api<ProxySettings>('settings/proxy', { method: 'PUT', body: { ...form } })
    load(data.value)
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
async function reset() {
  saving.value = true
  try {
    data.value = await api<ProxySettings>('settings/proxy', { method: 'DELETE' })
    load(data.value)
    message.value = L.reset
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
async function test() {
  if (passwordField.value && !passwordField.value.reportValidity()) return
  testing.value = true
  try {
    const r = await api<{ ok: boolean; message: string; connect_ms?: number; proxy_ms?: number }>('settings/proxy/test', { method: 'POST', body: { config: { ...form } } })
    const times = r.ok ? `${tr('adx.proxy.times', { c: fmtMs(r.connect_ms ?? 0), r: fmtMs(r.proxy_ms ?? 0) })}` : ''
    toast({ kind: r.ok ? 'ok' : 'error', title: r.ok ? L.testOk : L.testFailed, text: `${r.message}${times}`, ms: r.ok ? 5000 : 9000 })
  } catch (e) {
    toast({ kind: 'error', title: apiError(e) })
  } finally {
    testing.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="tr('menu.surveillance.proxy.label')" :intro="L.intro" :help="settingsHelp.proxy">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <p v-if="data.error" class="sp-msg sp-bad" role="alert">{{ data.error }}</p>
      <p v-else-if="!data.secrets_key" class="sp-msg sp-warn" role="alert">{{ L.noKey }}</p>

      <div class="sp-card">
        <div class="sp-card-head">{{ L.current }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ L.state }}</span><span class="sp-value"><span class="sp-tag">{{ data.active ? L.active : L.envOnly }}</span><span v-if="!data.active" class="muted note"> {{ L.envOnlyNote }}</span></span></div>
        </div>
      </div>

      <form class="sp-card" @submit.prevent="save">
        <div class="sp-card-head">{{ L.settings }}</div>
        <div class="sp-card-body">
          <label class="sp-row pick">
            <input v-model="form.enabled" type="checkbox">
            <span class="sp-value">{{ L.enable }}</span>
          </label>
          <div class="sp-row">
            <label class="sp-label" for="px-url">{{ L.url }}</label>
            <div class="sp-value"><input id="px-url" v-model="form.url" class="input mono" :placeholder="tr('adx.proxy.phUrl')" autocomplete="off" spellcheck="false" :required="form.enabled"></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="px-user">{{ L.user }}</label>
            <div class="sp-value"><input id="px-user" v-model="form.user" class="input" autocomplete="off" spellcheck="false"></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="px-pass">{{ L.password }}</label>
            <div class="sp-value">
              <input id="px-pass" ref="passwordField" v-model="form.password" type="password" class="input" autocomplete="new-password" :placeholder="data.password_set && !otherAccount ? L.keep : ''" :disabled="!form.user" :required="otherAccount || !!data.error" :aria-describedby="otherAccount ? 'px-pass-note' : undefined">
              <span v-if="otherAccount" id="px-pass-note" class="sp-note sp-warn">{{ L.passwordAgain }}</span>
            </div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="px-no">{{ L.noProxy }}</label>
            <div class="sp-value"><textarea id="px-no" v-model="form.no_proxy" class="input mono" rows="3" :placeholder="tr('adx.proxy.phNo')" spellcheck="false" /></div>
          </div>
        </div>

        <div class="sp-card-head sub">{{ L.displayTitle }}</div>
        <div class="sp-card-body">
          <label v-for="d in DISPLAYS" :key="d.value" class="sp-row pick">
            <input v-model="form.display" type="radio" name="px-display" :value="d.value">
            <span class="sp-value">{{ d.label }} <span class="muted">· {{ d.note }}</span></span>
          </label>
        </div>

        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
          <button type="button" class="btn" :disabled="testing || !form.url.trim()" @click="test">{{ testing ? L.testing : L.test }}</button>
          <ConfirmAction v-if="data.enabled || data.url" :ask="tr('adx.proxy.resetAsk')" :confirm="tr('set.resetConfirm')" :disabled="saving" @confirm="reset">{{ L.resetButton }}</ConfirmAction>
        </div>
      </form>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.pick { grid-template-columns: auto minmax(0, 1fr); cursor: pointer; }
.pick input { margin: 0; }
.sub { border-top: 1px solid var(--line); border-radius: 0; font-weight: 600; }
.note { margin-left: 8px; overflow-wrap: anywhere; }
.mono { font-family: var(--font-mono); font-size: var(--step--1); }
textarea.input { resize: vertical; min-height: 4.5rem; }
</style>
