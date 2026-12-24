<script setup lang="ts">
// Journaux : niveau, fichiers (un seul ou un par service), rotation, espace libre minimum, et archive zip pour le support, avec
// anonymisation. Les réglages s'appliquent en moins de dix secondes à tous les services, sans redémarrage.
import type { LogsSettings } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.logs
useHead({ title: () => `${tr('menu.systeme.journaux.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { api, base } = useAdmin()
const { data, error } = useAdminData<LogsSettings>('settings/logs')

const form = reactive({ level: 'info', files: 'single', max_size_mb: 10, max_files: 5, min_free_unit: 'percent', min_free: 10 })
const stored = ref('')
function load(d: LogsSettings) {
  Object.assign(form, d.config)
  stored.value = JSON.stringify(form)
}
watch(data, (d) => { if (d) load(d) }, { immediate: true })
const dirty = computed(() => JSON.stringify(form) !== stored.value)

const saving = ref(false)
const { message, failed } = useFeedback() // les résultats s'affichent en notification
async function send(method: 'PUT' | 'DELETE') {
  saving.value = true
  message.value = ''
  failed.value = false
  try {
    data.value = await api<LogsSettings>('settings/logs', method === 'PUT' ? { method, body: { ...form } } : { method })
    load(data.value)
    message.value = method === 'PUT' ? S.saved : L.reset
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    saving.value = false
  }
}

// ---- archive pour le support ----
const anonymize = ref(true)
const preview = ref<string[] | null>(null)
const previewing = ref(false)
async function showPreview() {
  previewing.value = true
  try {
    preview.value = (await api<{ lines: string[] }>(`logs/preview?anonymize=${anonymize.value ? 1 : 0}`)).lines
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    previewing.value = false
  }
}
watch(anonymize, () => { preview.value = null })
const downloadHref = computed(() => `${base.value}/logs/download?anonymize=${anonymize.value ? 1 : 0}`)

const status = computed(() => data.value?.status)
const free = computed(() => {
  const s = status.value
  return s && s.disk_bytes ? { bytes: s.free_bytes, pct: Math.round((100 * s.free_bytes) / s.disk_bytes) } : null
})
// Les niveaux sont cumulatifs, du moins au plus bavard. Chaque description est une phrase, sous le libellé.
const LEVELS: { value: string, label: string, note: string }[] = [
  { value: 'none', label: L.levels.none, note: L.levels.noneNote },
  { value: 'error', label: L.levels.error, note: L.levels.errorNote },
  { value: 'warn', label: L.levels.warn, note: L.levels.warnNote },
  { value: 'info', label: L.levels.info, note: L.levels.infoNote },
  { value: 'debug', label: L.levels.debug, note: L.levels.debugNote },
  { value: 'trace', label: L.levels.trace, note: L.levels.traceNote },
]
</script>

<template>
  <SettingsPanel :title="tr('menu.systeme.journaux.label')" :intro="L.intro" :help="settingsHelp.journaux">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ L.state }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ L.folder }}</span><span class="sp-value"><template v-if="status?.dir"><code>{{ status.dir }}</code></template><span v-else class="sp-warn">{{ L.noFolder }}</span></span></div>
          <template v-if="status?.dir">
            <div class="sp-row"><span class="sp-label">{{ L.filesCount }}</span><span class="sp-value">{{ status.files.length }} · {{ fmtBytes(status.total_bytes) }}</span></div>
            <div v-if="free" class="sp-row"><span class="sp-label">{{ L.freeSpace }}</span><span class="sp-value" :class="status.low ? 'sp-bad' : ''">{{ fmtBytes(free.bytes) }} ({{ free.pct }} %)</span></div>
            <div v-if="status.low" class="sp-row"><span class="sp-label" /><span class="sp-value sp-bad">{{ L.low }}</span></div>
            <div v-if="status.lost" class="sp-row"><span class="sp-label">{{ L.lost }}</span><span class="sp-value sp-warn">{{ status.lost }} · {{ L.lostNote }}</span></div>
            <div v-if="status.files.length" class="files">
              <table class="grid-table">
                <thead><tr><th>{{ L.file }}</th><th class="r">{{ L.size }}</th><th>{{ L.modified }}</th></tr></thead>
                <tbody>
                  <tr v-for="f in [...status.files].reverse()" :key="f.name"><td class="mono">{{ f.name }}</td><td class="r num">{{ fmtBytes(f.size) }}</td><td class="muted"><LocalTime :iso="f.modified" /></td></tr>
                </tbody>
              </table>
            </div>
          </template>
        </div>
      </div>

      <form class="sp-card" @submit.prevent="send('PUT')">
        <div class="sp-card-head">{{ L.levelTitle }}</div>
        <div class="sp-card-body">
          <label v-for="l in LEVELS" :key="l.value" class="sp-row pick">
            <input v-model="form.level" type="radio" name="lg-level" :value="l.value">
            <span class="sp-value">{{ l.label }}<span class="muted lvl-note">{{ l.note }}</span></span>
          </label>
        </div>

        <div class="sp-card-head sub">{{ L.filesTitle }}</div>
        <div class="sp-card-body">
          <label class="sp-row pick"><input v-model="form.files" type="radio" name="lg-files" value="single"><span class="sp-value">{{ L.single }} <span class="muted">· {{ L.singleNote }}</span></span></label>
          <label class="sp-row pick"><input v-model="form.files" type="radio" name="lg-files" value="split"><span class="sp-value">{{ L.split }} <span class="muted">· {{ L.splitNote }}</span></span></label>
        </div>

        <div class="sp-card-head sub">{{ L.rotationTitle }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="lg-size">{{ L.maxSize }}</label>
            <div class="sp-value"><input id="lg-size" v-model.number="form.max_size_mb" type="number" min="1" max="1000" class="input short" required> {{ tr('unit.mb') }}</div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="lg-files-n">{{ L.maxFiles }}</label>
            <div class="sp-value"><input id="lg-files-n" v-model.number="form.max_files" type="number" min="2" max="50" class="input short" required></div>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="lg-free">{{ L.minFree }}</label>
            <div class="sp-value">
              <input id="lg-free" v-model.number="form.min_free" type="number" min="1" class="input short" required>
              <select v-model="form.min_free_unit" class="input unit" :aria-label="L.minFreeUnit">
                <option value="percent">%</option>
                <option value="gb">{{ tr('unit.gb') }}</option>
              </select>
            </div>
          </div>
        </div>
        <div class="sp-actions">
          <button type="submit" class="btn primary" :disabled="saving || !dirty">{{ saving ? S.saving : S.save }}</button>
          <ConfirmAction v-if="data.stored" :ask="tr('set.resetAsk')" :confirm="tr('set.resetConfirm')" :disabled="saving" @confirm="send('DELETE')">{{ S.reset }}</ConfirmAction>
        </div>
      </form>

      <div v-if="status?.dir" class="sp-card">
        <div class="sp-card-head">{{ L.supportTitle }}</div>
        <div class="sp-card-body">
          <p class="muted help">{{ L.supportHelp }}</p>
          <label class="sp-row pick"><input v-model="anonymize" type="checkbox"><span class="sp-value">{{ L.anonymize }} <span class="muted">· {{ L.anonymizeNote }}</span></span></label>
          <p v-if="!anonymize" class="sp-warn">{{ L.rawWarning }}</p>
          <div class="acts">
            <button type="button" class="btn" :disabled="previewing" @click="showPreview">{{ previewing ? L.previewing : L.preview }}</button>
            <a class="btn primary" :href="downloadHref" download>{{ L.download }}</a>
          </div>
          <pre v-if="preview" class="preview" :aria-label="L.previewLabel">{{ preview.length ? preview.join('\n') : L.previewEmpty }}</pre>
        </div>
      </div>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.pick { grid-template-columns: auto minmax(0, 1fr); cursor: pointer; }
.pick input { margin: 0; }
.sub { border-top: 1px solid var(--line); border-radius: 0; font-weight: 600; }
.short { width: 6rem; }
.unit { width: 5rem; margin-left: 8px; }
.files { padding: 4px 0 0; overflow-x: auto; }
.mono, code { font-family: var(--font-mono); font-size: var(--step--1); }
.help { margin: 0 0 10px; }
.acts { display: flex; flex-wrap: wrap; gap: 10px; margin-top: 12px; }
a.btn { text-decoration: none; display: inline-flex; align-items: center; }
.preview {
  margin: 14px 0 0; padding: 12px 14px; max-height: 18rem; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere;
  font-family: var(--font-mono); font-size: var(--step--1); line-height: 1.5; color: var(--ink-2);
  background: var(--paper); border: 1px solid var(--line); border-radius: var(--radius);
}
.lvl-note { display: block; margin-top: 2px; font-size: var(--step--1); }
</style>
