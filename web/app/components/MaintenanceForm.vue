<script setup lang="ts">
// Créer ou modifier une maintenance : ponctuelle ou récurrente, sans syntaxe cron. Les occurrences annoncées sont celles que
// le serveur exécutera (même calcul). Modifier : « cette occurrence » seule, ou « cette occurrence et les suivantes ».
import type { MaintenanceMode, MaintenancePreview, MaintenanceRule, MaintenanceSeries, Occurrence } from '~/utils/types'

const props = defineProps<{
  monitorId: string
  target: string // « GET https://… » : l'URL concernée, déjà choisie
  edit?: { series: MaintenanceSeries; occurrence: Occurrence } | null
  account?: boolean // depuis « Mes URL » : l'API d'un compte, et non celle de l'administration
}>()
const emit = defineEmits<{ saved: []; cancel: [] }>()
const { t } = useI18n()
const api = props.account ? accountApi : useAdmin().api

const browserZone = Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
const zones = Intl.supportedValuesOf?.('timeZone') ?? [browserZone]
const series = props.edit?.series
const occurrence = props.edit?.occurrence
const recurring = !!series && series.rule.kind !== 'once'
const scope = ref<'one' | 'following'>('one')

const zone = series?.timezone ?? browserZone
// Une heure ronde à venir, pour une création.
const soon = zonedParts(Math.ceil((Date.now() + 5 * 60000) / 3600000) * 3600000, zone)
const at = occurrence ? zonedParts(occurrence.starts_at, zone) : soon
const rule = series?.rule
const startMinutes = occurrence ? Math.round((Date.parse(occurrence.ends_at) - Date.parse(occurrence.starts_at)) / 60000) : 30
const form = reactive({
  name: occurrence?.name ?? '',
  note: occurrence?.note ?? '',
  kind: (recurring ? 'recurring' : 'once') as 'once' | 'recurring',
  immediate: false,
  date: at.date,
  time: at.time,
  endBy: 'duration' as 'duration' | 'date',
  duration: startMinutes % 60 === 0 ? startMinutes / 60 : startMinutes,
  unit: (startMinutes % 60 === 0 ? 'h' : 'min') as 'min' | 'h',
  endDate: at.date,
  endTime: '',
  timezone: zone,
  mode: (occurrence?.mode ?? 'observe') as MaintenanceMode,
  frequency: (recurring ? rule!.kind : 'weekly') as 'daily' | 'weekly' | 'monthly',
  weekdays: rule?.weekdays ? [...rule.weekdays] : [((new Date(`${at.date}T12:00:00Z`).getUTCDay() + 6) % 7) + 1],
  monthBy: (rule?.rank ? 'rank' : 'day') as 'day' | 'rank',
  day: rule?.day ?? Number(at.date.slice(8)),
  rank: rule?.rank ?? Math.min(4, Math.ceil(Number(at.date.slice(8)) / 7)),
  weekday: rule?.weekday ?? ((new Date(`${at.date}T12:00:00Z`).getUTCDay() + 6) % 7) + 1,
  end: (rule?.until ? 'until' : rule?.count ? 'count' : 'never') as 'never' | 'until' | 'count',
  until: rule?.until ?? '',
  count: series?.remaining ?? rule?.count ?? 10,
})
// « Cette occurrence et les suivantes » modifie la règle ; « cette occurrence » n'en change que la date, la durée et le mode.
const single = computed(() => !!props.edit && (!recurring || scope.value === 'one'))
const isRecurring = computed(() => !single.value && form.kind === 'recurring')
watch(scope, (s) => { // l'heure de la règle pour toute la suite, celle de l'occurrence (peut-être déplacée) pour elle seule
  if (!recurring || !rule) return
  form.time = s === 'following' ? rule.time : at.time
})

const minutes = computed(() => Math.round(Number(form.duration) * (form.unit === 'h' ? 60 : 1)) || 0)
const byEndDate = computed(() => !isRecurring.value && form.endBy === 'date')
const immediate = computed(() => !props.edit && !isRecurring.value && form.immediate)

function payload() {
  const r: MaintenanceRule = { kind: 'once', date: form.date, time: form.time, duration_minutes: byEndDate.value ? 0 : minutes.value }
  if (isRecurring.value) {
    r.kind = form.frequency
    if (form.frequency === 'weekly') r.weekdays = [...form.weekdays].sort()
    if (form.frequency === 'monthly') {
      if (form.monthBy === 'day') r.day = Number(form.day)
      else { r.rank = Number(form.rank); r.weekday = Number(form.weekday) }
    }
    if (form.end === 'until') r.until = form.until
    if (form.end === 'count') r.count = Number(form.count)
  }
  return {
    name: form.name, note: form.note, mode: form.mode, timezone: form.timezone, rule: r, immediate: immediate.value,
    ...(byEndDate.value ? { end_date: form.endDate, end_time: form.endTime } : {}),
  }
}
// Assez de champs remplis pour demander un aperçu.
const complete = computed(() => {
  if (!immediate.value && (!form.date || !form.time)) return false
  if (byEndDate.value ? !form.endDate || !form.endTime : minutes.value < 1) return false
  if (isRecurring.value && form.frequency === 'weekly' && !form.weekdays.length) return false
  if (isRecurring.value && form.end === 'until' && !form.until) return false
  return !!form.timezone
})

const preview = ref<MaintenancePreview | null>(null)
const problem = ref('')
let timer: ReturnType<typeof setTimeout> | undefined
let asked = 0
async function ask() {
  const turn = ++asked
  if (!complete.value) { preview.value = null; problem.value = ''; return }
  try {
    const p = await api<MaintenancePreview>(`monitors/${props.monitorId}/maintenance/preview`, {
      method: 'POST', body: { ...payload(), replaces: series?.id },
    })
    if (turn === asked) { preview.value = p; problem.value = '' }
  } catch (e) {
    if (turn === asked) { preview.value = null; problem.value = maintenanceError(apiError(e)) }
  }
}
watch(() => JSON.stringify(payload()), () => { clearTimeout(timer); timer = setTimeout(ask, 350) })
onMounted(() => { ask(); document.getElementById('mnt-name')?.focus() })
onBeforeUnmount(() => clearTimeout(timer))

// Une clé par formulaire ouvert : deux envois ne créent qu'une programmation (crypto.randomUUID n'existe pas en http).
const requestKey = [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('')
const saving = ref(false)
const error = ref('')
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  const base = `monitors/${props.monitorId}/maintenance`
  try {
    if (!props.edit) await api(base, { method: 'POST', body: { ...payload(), request_key: requestKey } })
    else if (single.value) await api(`${base}/${series!.id}/occurrences/${Math.floor(Date.parse(occurrence!.original_start) / 1000)}`, { method: 'PATCH', body: payload() })
    else await api(`${base}/${series!.id}`, { method: 'PATCH', body: { ...payload(), request_key: requestKey, from: occurrence!.original_start } })
    emit('saved')
  } catch (e) {
    error.value = maintenanceError(apiError(e))
  } finally {
    saving.value = false
  }
}
const MODES = ['observe', 'suspend'] as const
</script>

<template>
  <form class="mf" :aria-label="edit ? t('maint.form.editTitle') : t('maint.create')" @submit.prevent="save">
    <h2 class="section-title">{{ edit ? t('maint.form.editTitle') : t('maint.create') }}</h2>
    <p class="muted small target">{{ target }}</p>

    <fieldset v-if="recurring" class="choice">
      <legend>{{ t('maint.form.scope') }}</legend>
      <label><input v-model="scope" type="radio" value="one"> {{ t('maint.form.scopeOne') }}</label>
      <label><input v-model="scope" type="radio" value="following"> {{ t('maint.form.scopeFollowing') }}</label>
    </fieldset>

    <div class="row2">
      <label class="field"><span>{{ t('maint.form.name') }}</span>
        <input id="mnt-name" v-model="form.name" class="input" type="text" maxlength="120" required autocomplete="off">
      </label>
      <label class="field"><span>{{ t('maint.form.note') }}</span>
        <textarea v-model="form.note" class="input" rows="2" maxlength="2000" aria-describedby="mnt-note-help" />
        <span id="mnt-note-help" class="help">{{ t('maint.form.noteHelp') }}</span>
      </label>
    </div>

    <fieldset v-if="!edit" class="choice">
      <legend>{{ t('maint.form.type') }}</legend>
      <label><input v-model="form.kind" type="radio" value="once"> {{ t('maint.form.once') }}</label>
      <label><input v-model="form.kind" type="radio" value="recurring"> {{ t('maint.form.recurring') }}</label>
    </fieldset>

    <template v-if="isRecurring">
      <div class="row3">
        <label class="field"><span>{{ t('maint.form.frequency') }}</span>
          <select v-model="form.frequency" class="input">
            <option value="daily">{{ t('maint.form.daily') }}</option>
            <option value="weekly">{{ t('maint.form.weekly') }}</option>
            <option value="monthly">{{ t('maint.form.monthly') }}</option>
          </select>
        </label>
        <label class="field"><span>{{ t('maint.form.from') }}</span><input v-model="form.date" class="input" type="date" required></label>
        <label class="field"><span>{{ t('maint.form.startTime') }}</span><input v-model="form.time" class="input" type="time" required></label>
      </div>
      <fieldset v-if="form.frequency === 'weekly'" class="choice">
        <legend>{{ t('maint.form.weekdays') }}</legend>
        <label v-for="d in 7" :key="d"><input v-model="form.weekdays" type="checkbox" :value="d"> {{ weekdayName(d) }}</label>
      </fieldset>
      <fieldset v-if="form.frequency === 'monthly'" class="choice column">
        <legend>{{ t('maint.form.monthBy') }}</legend>
        <label><input v-model="form.monthBy" type="radio" value="day"> {{ t('maint.form.byDay') }}
          <input v-model.number="form.day" class="input short" type="number" min="1" max="31" :disabled="form.monthBy !== 'day'" :aria-label="t('maint.form.byDay')">
        </label>
        <label><input v-model="form.monthBy" type="radio" value="rank"> {{ t('maint.form.byRank') }}
          <select v-model.number="form.rank" class="input short" :disabled="form.monthBy !== 'rank'" :aria-label="t('maint.form.rank')">
            <option v-for="r in [1, 2, 3, 4]" :key="r" :value="r">{{ t(`maint.rank.${r}`) }}</option>
            <option :value="-1">{{ t('maint.rank.last') }}</option>
          </select>
          <select v-model.number="form.weekday" class="input short" :disabled="form.monthBy !== 'rank'" :aria-label="t('maint.form.weekday')">
            <option v-for="d in 7" :key="d" :value="d">{{ weekdayName(d) }}</option>
          </select>
        </label>
        <p v-if="form.monthBy === 'day' && form.day > 28" class="help">{{ t('maint.form.shortMonths') }}</p>
      </fieldset>
    </template>
    <template v-else>
      <label v-if="!edit" class="check"><input v-model="form.immediate" type="checkbox"> {{ t('maint.form.immediate') }}</label>
      <div v-if="!immediate" class="row3">
        <label class="field"><span>{{ t('maint.form.startDate') }}</span><input v-model="form.date" class="input" type="date" required></label>
        <label class="field"><span>{{ t('maint.form.startTime') }}</span><input v-model="form.time" class="input" type="time" required></label>
      </div>
      <fieldset class="choice">
        <legend>{{ t('maint.form.end') }}</legend>
        <label><input v-model="form.endBy" type="radio" value="duration"> {{ t('maint.form.byDuration') }}</label>
        <label><input v-model="form.endBy" type="radio" value="date"> {{ t('maint.form.byEndDate') }}</label>
      </fieldset>
    </template>

    <div class="row3">
      <template v-if="!byEndDate">
        <label class="field"><span>{{ t('maint.form.duration') }}</span><input v-model.number="form.duration" class="input" type="number" min="1" step="1" required></label>
        <label class="field"><span>{{ t('maint.form.unit') }}</span>
          <select v-model="form.unit" class="input"><option value="min">{{ t('unit.min') }}</option><option value="h">{{ t('unit.h') }}</option></select>
        </label>
      </template>
      <template v-else>
        <label class="field"><span>{{ t('maint.form.endDate') }}</span><input v-model="form.endDate" class="input" type="date" required></label>
        <label class="field"><span>{{ t('maint.form.endTime') }}</span><input v-model="form.endTime" class="input" type="time" required></label>
      </template>
      <label class="field"><span>{{ t('maint.form.timezone') }}</span>
        <input v-model="form.timezone" class="input" type="text" list="mnt-zones" required autocomplete="off" spellcheck="false">
        <datalist id="mnt-zones"><option v-for="z in zones" :key="z" :value="z" /></datalist>
      </label>
    </div>

    <fieldset v-if="isRecurring" class="choice">
      <legend>{{ t('maint.form.seriesEnd') }}</legend>
      <label><input v-model="form.end" type="radio" value="never"> {{ t('maint.form.never') }}</label>
      <label><input v-model="form.end" type="radio" value="until"> {{ t('maint.form.until') }}
        <input v-model="form.until" class="input mid" type="date" :disabled="form.end !== 'until'" :aria-label="t('maint.form.until')">
      </label>
      <label><input v-model="form.end" type="radio" value="count"> {{ t('maint.form.after') }}
        <input v-model.number="form.count" class="input short" type="number" min="1" max="1000" :disabled="form.end !== 'count'" :aria-label="t('maint.form.after')">
        {{ t('maint.form.occurrences') }}
      </label>
    </fieldset>

    <fieldset class="choice column">
      <legend>{{ t('maint.form.mode') }}</legend>
      <label v-for="m in MODES" :key="m" class="mode">
        <input v-model="form.mode" type="radio" :value="m">
        <span><strong>{{ t(`maint.mode.${m}`) }}</strong><span class="help">{{ t(`maint.mode.${m}Help`) }}</span></span>
      </label>
    </fieldset>

    <section class="preview" aria-live="polite">
      <h3>{{ isRecurring ? t('maint.form.nextOnes') : t('maint.form.preview') }}</h3>
      <p v-if="problem" class="err">{{ problem }}</p>
      <p v-else-if="!preview" class="muted small">{{ t('maint.form.previewWait') }}</p>
      <template v-else>
        <p class="small">{{ t('maint.form.lasting', { duration: fmtMinutes(preview.duration_minutes), zone: form.timezone }) }}</p>
        <ul>
          <li v-for="(s, i) in preview.slots" :key="i" :class="{ skipped: s.skipped }">
            <template v-if="s.skipped">{{ t(`maint.form.${s.skipped}`, { date: s.date }) }}</template>
            <template v-else>
              <span class="num">{{ fmtZoned(s.start, form.timezone) }} → {{ fmtZoned(s.end, form.timezone) }}</span>
              <span class="muted small"> UTC{{ s.offset }}<template v-if="s.repeats">, {{ t('maint.form.repeats') }}</template></span>
            </template>
          </li>
        </ul>
        <p v-if="preview.overlaps.length" class="warn">{{ t('maint.form.overlaps', { list: preview.overlaps.map(o => `${o.name} (${fmtZoned(o.start, form.timezone)})`).join(', ') }) }}</p>
      </template>
    </section>

    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <div class="actions">
      <button type="submit" class="btn primary" :disabled="saving || !!problem">{{ saving ? t('maint.form.saving') : edit ? t('maint.form.save') : t('maint.create') }}</button>
      <button type="button" class="btn" :disabled="saving" @click="emit('cancel')">{{ t('adm.urls.cancel') }}</button>
    </div>
  </form>
</template>

<style scoped>
.mf { display: grid; gap: 16px; max-width: 760px; margin: 0 0 40px; padding: 20px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.target { margin: -10px 0 0; overflow-wrap: anywhere; }
.row2 { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; align-items: start; }
.row3 { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; align-items: start; }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); min-width: 0; }
.field .input { width: 100%; min-width: 0; }
textarea.input { resize: vertical; }
.help { display: block; margin: 0; font-size: var(--step--1); color: var(--ink-2); }
.check { display: flex; align-items: center; gap: 8px; font-size: var(--step--1); }
.choice { display: flex; flex-wrap: wrap; gap: 8px 20px; margin: 0; padding: 0; border: 0; font-size: var(--step--1); }
.choice.column { display: grid; }
.choice legend { padding: 0; margin-bottom: 6px; color: var(--ink-2); }
.choice label { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 8px; min-height: 28px; }
.choice .mode { display: flex; flex-wrap: nowrap; align-items: flex-start; }
.mode input { margin-top: 4px; }
.short { width: auto; max-width: 130px; }
.mid { width: auto; }
.preview { padding: 12px 14px; border-left: 3px solid var(--maint); background: var(--paper); }
.preview h3 { margin: 0 0 6px; font-size: var(--step--1); }
.preview p { margin: 0 0 6px; }
.preview ul { margin: 0; padding: 0; list-style: none; font-size: var(--step--1); }
.preview li { padding: 2px 0; }
.preview li.skipped, .warn { color: var(--degraded); }
.warn { font-size: var(--step--1); margin-top: 8px; }
.small { font-size: var(--step--1); }
.err { color: var(--down); font-weight: 600; margin: 0; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; }
@media (max-width: 640px) {
  .mf { grid-template-columns: minmax(0, 1fr); padding: 14px; }
  .row2, .row3 { grid-template-columns: minmax(0, 1fr); }
  .short, .mid { max-width: 100%; }
}
</style>
