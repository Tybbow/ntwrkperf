<script setup lang="ts">
// Serveur DNS de toutes les mesures. Choisi ici, il l'emporte sur DNS_SERVER du .env ; « Revenir au .env » le retire.
import type { DnsSettings } from '~/utils/types'

const S = settingsLabels
useHead({ title: () => `${tr('menu.surveillance.dns.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api } = useAdmin()
const { data, error } = useAdminData<DnsSettings>('settings/dns')

const CHOICES = [
  { value: 'cloudflare', label: 'Cloudflare', note: '1.1.1.1' },
  { value: 'google', label: 'Google', note: '8.8.8.8' },
  { value: 'systeme', label: 'adx.dns.machine', note: 'adx.dns.machineNote' },
  { value: 'custom', label: 'adx.dns.customIp', note: 'adx.dns.customNote' },
] as const
const choice = ref<string>('cloudflare')
const custom = ref('')
// Serveurs de secours : seulement si le principal ne répond pas (jamais pour un nom qui n'existe pas).
const SPARES = [{ value: '', label: 'adx.dns.none' }, ...CHOICES] as const
const spares = reactive([{ choice: '', custom: '' }, { choice: '', custom: '' }])
const KNOWN = ['cloudflare', 'google', 'systeme']
function load(d: DnsSettings) {
  const [first = 'systeme', ...rest] = d.value.split(',').map(v => v.trim())
  choice.value = KNOWN.includes(first) ? first : 'custom'
  custom.value = KNOWN.includes(first) ? '' : first
  spares.forEach((sp, i) => {
    const v = rest[i] ?? ''
    sp.choice = !v ? '' : KNOWN.includes(v) ? v : 'custom'
    sp.custom = !v || KNOWN.includes(v) ? '' : v
  })
}
watch(data, (d) => { if (d) load(d) }, { immediate: true })

const wanted = computed(() => [
  choice.value === 'custom' ? custom.value.trim() : choice.value,
  ...spares.map(sp => sp.choice === 'custom' ? sp.custom.trim() : sp.choice).filter(Boolean),
].join(','))
const dirty = computed(() => !!data.value && wanted.value !== data.value.value)
// Cloudflare et Google sont des noms propres ; les autres choix ont un libellé traduit (clé adx.dns.*).
const name = (l: string) => (l.startsWith('adx.') ? tr(l) : l)
const label = (v: string) => name(CHOICES.find(c => c.value === v)?.label ?? v)
const servers = computed(() => (data.value?.value ?? '').split(',').map(v => v.trim()).filter(Boolean))
const addresses = computed(() => (data.value?.address ?? '').split(',').filter(Boolean))

const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function send(value: string) {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    data.value = await api<DnsSettings>('settings/dns', { method: 'PUT', body: { value } })
    load(data.value)
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <SettingsPanel :title="tr('menu.surveillance.dns.label')" :intro="tr('adx.dns.intro')" :help="settingsHelp.dns">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ tr('adx.cur') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ tr('adx.dns.main') }}</span><span class="sp-value">{{ label(servers[0] ?? 'systeme') }}<span v-if="addresses[0] && addresses[0] !== 'systeme'" class="muted addr">({{ addresses[0] }})</span></span></div>
          <div v-for="(sv, i) in servers.slice(1)" :key="i" class="sp-row"><span class="sp-label">{{ tr('adx.dns.spare', { n: i + 1 }) }}</span><span class="sp-value">{{ label(sv) }}<span v-if="addresses[i + 1] && addresses[i + 1] !== 'systeme'" class="muted addr">({{ addresses[i + 1] }})</span></span></div>
          <div class="sp-row"><span class="sp-label">{{ tr('adx.dns.origin') }}</span><span class="sp-value"><span class="sp-tag">{{ data.source === 'interface' ? S.fromUi : S.fromEnv }}</span></span></div>
          <div v-if="data.source === 'interface'" class="sp-row"><span class="sp-label">{{ tr('adx.dns.envServer') }}</span><span class="sp-value">{{ data.env || tr('adx.dns.notDefined') }}</span></div>
        </div>
      </div>

      <form class="sp-card" @submit.prevent="send(wanted)">
        <div class="sp-card-head">{{ tr('adx.dns.mainServer') }}</div>
        <div class="sp-card-body">
          <label v-for="c in CHOICES" :key="c.value" class="sp-row pick">
            <input v-model="choice" type="radio" name="dns" :value="c.value">
            <span class="sp-value">{{ name(c.label) }} <span class="muted">· {{ name(c.note) }}</span></span>
          </label>
          <div v-if="choice === 'custom'" class="sp-row">
            <label class="sp-label" for="dns-ip">{{ tr('adx.dns.address') }}</label>
            <div class="sp-value"><input id="dns-ip" v-model="custom" class="input" placeholder="10.0.0.53" autocomplete="off" spellcheck="false" required></div>
          </div>
        </div>
        <div class="sp-card-head sub">{{ tr('adx.dns.spareServers') }} <span class="muted">{{ tr('adx.dns.spareOnly') }}</span></div>
        <div class="sp-card-body">
          <template v-for="(sp, i) in spares" :key="i">
            <div class="sp-row">
              <label class="sp-label" :for="`dns-sp-${i}`">{{ tr('adx.dns.spare', { n: i + 1 }) }}</label>
              <div class="sp-value">
                <select :id="`dns-sp-${i}`" v-model="sp.choice" class="input">
                  <option v-for="c in SPARES" :key="c.value" :value="c.value">{{ name(c.label) }}{{ 'note' in c ? ` · ${name(c.note)}` : '' }}</option>
                </select>
              </div>
            </div>
            <div v-if="sp.choice === 'custom'" class="sp-row">
              <label class="sp-label" :for="`dns-sp-ip-${i}`">{{ tr('adx.dns.address') }}</label>
              <div class="sp-value"><input :id="`dns-sp-ip-${i}`" v-model="sp.custom" class="input" placeholder="10.0.0.54" autocomplete="off" spellcheck="false" required></div>
            </div>
          </template>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
          <ConfirmAction v-if="data.source === 'interface'" :ask="tr('adx.dns.backEnvAsk')" :confirm="tr('set.resetConfirm')" :disabled="saving" @confirm="send('')">{{ tr('adx.dns.backEnv') }}</ConfirmAction>
        </div>
      </form>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.addr { margin-left: 6px; }
.pick { grid-template-columns: auto minmax(0, 1fr); cursor: pointer; }
.pick input { margin: 0; }
.sub { border-top: 1px solid var(--line); border-radius: 0; font-weight: 600; }
.sub .muted { font-weight: 400; margin-left: 6px; }
</style>
