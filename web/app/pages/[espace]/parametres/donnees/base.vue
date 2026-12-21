<script setup lang="ts">
// Base de données : taille et volume des mesures, et la durée de conservation de chaque niveau de précision.
import type { AdminStats, RetentionSettings, TableSize } from '~/utils/types'

const { t: tl } = useI18n()
const S = settingsLabels
useHead({ title: () => `${tl('adx.base.title')} · ${S.title} · ${tl('adx.admin')} · ntwrkperf` })

const { data: st, error } = useAdminData<AdminStats>('admin/stats')
const n = (v: number) => v.toLocaleString('fr-FR')

const { data: tables } = useAdminData<TableSize[]>('admin/tables')
const { api } = useAdmin()
const { data: ret, error: retError } = useAdminData<RetentionSettings>('settings/retention')
const form = reactive({ raw_days: 40, hourly_days: 183, daily_days: 0 })
watch(ret, (r) => { if (r) Object.assign(form, { raw_days: r.raw_days, hourly_days: r.hourly_days, daily_days: r.daily_days }) }, { immediate: true })
const dirty = computed(() => !!ret.value && (!!ret.value.unreadable || Number(form.raw_days) !== ret.value.raw_days
  || Number(form.hourly_days) !== ret.value.hourly_days || Number(form.daily_days) !== ret.value.daily_days))
const saving = ref(false)
const { message, failed } = useFeedback() // le résultat s'affiche en notification
async function send(method: 'PUT' | 'DELETE') {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    ret.value = await api<RetentionSettings>('settings/retention', method === 'PUT'
      ? { method, body: { raw_days: Number(form.raw_days), hourly_days: Number(form.hourly_days), daily_days: Number(form.daily_days) } }
      : { method })
    message.value = S.saved
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}
// Raccourcir une durée efface des mesures à la purge suivante : on le demande avant. Horaires : 0 = aucun cumul ; jours : 0 = sans limite.
const shrinks = computed(() => {
  const r = ret.value
  if (!r) return false
  const daily = (v: number) => v || Infinity
  return Number(form.raw_days) < r.raw_days || Number(form.hourly_days) < r.hourly_days || daily(Number(form.daily_days)) < daily(r.daily_days)
})
const confirmSave = ref<{ start: () => void }>()
const submit = () => (shrinks.value ? confirmSave.value?.start() : send('PUT'))
const tiers = [
  { key: 'raw', label: 'adx.base.raw', grain: 'adx.base.grainRaw' },
  { key: 'hourly', label: 'adx.base.hourly', grain: 'adx.base.grainHourly' },
  { key: 'daily', label: 'adx.base.daily', grain: 'adx.base.grainDaily' },
] as const
const since = (iso: string | null) => (iso ? new Date(iso).toLocaleDateString(langTag()) : '—')
</script>

<template>
  <SettingsPanel :title="tl('adx.base.title')" :intro="tl('adx.base.intro')" :help="settingsHelp.base">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!st" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ tl('adx.base.content') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ tl('adx.base.dbSize') }}</span><span class="sp-value">{{ fmtBytes(st.database_bytes) }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ tl('adx.base.checksStored') }}</span><span class="sp-value">{{ n(st.checks.total) }} <span class="muted">{{ tl('adx.base.estimate') }}</span></span></div>
          <div class="sp-row"><span class="sp-label">{{ tl('adx.base.checks24') }}</span><span class="sp-value">{{ n(st.checks.last_24h) }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ tl('adx.base.domains') }}</span><span class="sp-value">{{ n(st.domains) }}</span></div>
          <div class="sp-row"><span class="sp-label">URL</span><span class="sp-value">{{ n(st.monitors.total) }} <span class="muted">{{ tl('adx.base.urlsDetail', { active: n(st.monitors.active), paused: n(st.monitors.paused) }) }}</span></span></div>
          <div class="sp-row"><span class="sp-label">{{ tl('adx.base.incidents') }}</span><span class="sp-value">{{ tl('adx.base.incidentsOpen', { open: n(st.incidents.open) }) }} <span class="muted">{{ tl('adx.base.incidents24', { n: n(st.incidents.last_24h) }) }}</span></span></div>
        </div>
      </div>
      <p v-if="retError" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
      <LoadingSpinner v-else-if="!ret" />
      <template v-else>
        <form class="sp-card" @submit.prevent="submit">
          <div class="sp-card-head">{{ tl('adx.base.retention') }}</div>
          <div class="sp-card-body">
            <p v-if="ret.unreadable" class="sp-msg sp-bad" role="alert">{{ tl('adx.base.unreadable') }}</p>
            <div class="sp-row">
              <label class="sp-label" for="raw">{{ tl('adx.base.raw') }}</label>
              <div class="sp-value">
                <input id="raw" v-model.number="form.raw_days" type="number" min="2" max="3650" step="1" class="input short" required> {{ tl('adx.base.days') }}
                <span class="sp-note">{{ tl('adx.base.rawNote', { n: ret.defaults.raw_days }) }}</span>
              </div>
            </div>
            <div class="sp-row">
              <label class="sp-label" for="hourly">{{ tl('adx.base.hourly') }}</label>
              <div class="sp-value">
                <input id="hourly" v-model.number="form.hourly_days" type="number" min="0" max="3650" step="1" class="input short" required> {{ tl('adx.base.days') }}
                <span class="sp-note">{{ tl('adx.base.hourlyNote', { n: ret.defaults.hourly_days }) }}</span>
              </div>
            </div>
            <div class="sp-row">
              <label class="sp-label" for="daily">{{ tl('adx.base.daily') }}</label>
              <div class="sp-value">
                <input id="daily" v-model.number="form.daily_days" type="number" min="0" max="36500" step="1" class="input short" required> {{ tl('adx.base.days') }}
                <span class="sp-note">{{ tl('adx.base.dailyNote') }}</span>
              </div>
            </div>
            <div class="sp-row"><span class="sp-label">{{ tl('adx.base.incidents') }}</span><span class="sp-value">{{ tl('adx.base.incidentsKept') }}</span></div>
          </div>
          <div class="sp-actions">
            <ConfirmAction v-if="shrinks" ref="confirmSave" primary :ask="tl('adx.base.shrinkAsk')" :confirm="S.save" :disabled="saving" @confirm="send('PUT')">{{ S.save }}</ConfirmAction>
            <button v-else type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
            <ConfirmAction v-if="ret.stored" :ask="tl('adx.base.originalAsk')" :confirm="tl('set.resetConfirm')" :disabled="saving" @confirm="send('DELETE')">{{ tl('adx.base.original') }}</ConfirmAction>
          </div>
        </form>
      </template>
      <div v-if="tables?.length" class="sp-card">
        <div class="sp-card-head">{{ tl('adx.base.tables') }}</div>
        <div class="sp-card-body">
          <div v-for="t in tables" :key="t.name" class="sp-row tbl">
            <span class="sp-label"><code>{{ t.name }}</code></span>
            <span class="sp-value size">{{ fmtBytes(t.bytes) }}</span>
            <span class="sp-value sp-note">{{ tl('adx.base.rows', { n: n(t.rows) }) }}</span>
          </div>
        </div>
      </div>
      <div v-if="ret && !retError" class="sp-card">
        <div class="sp-card-head">{{ tl('adx.base.tiersTitle') }}</div>
        <div class="sp-card-body">
          <div v-for="t in tiers" :key="t.key" class="sp-row">
            <span class="sp-label">{{ tl(t.label) }}</span>
            <span class="sp-value">{{ tl('adx.base.rows', { n: n(ret.usage[t.key].rows) }) }} · {{ fmtBytes(ret.usage[t.key].bytes) }}
              <span class="sp-note">{{ tl('adx.base.since', { grain: tl(t.grain), date: since(ret.usage[t.key].oldest) }) }}</span></span>
          </div>
        </div>
      </div>
    </template>
  </SettingsPanel>
</template>

<style scoped>
/* Tables : nom, taille, lignes sur une seule ligne (trois colonnes), pour aplatir la carte. */
.tbl { grid-template-columns: minmax(0, 1fr) 90px 130px; padding: 7px 0; }
.tbl .sp-value { text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
@media (max-width: 640px) { .tbl { grid-template-columns: minmax(0, 1fr) auto; } .tbl .sp-note { grid-column: 1 / -1; text-align: left; } }
</style>
