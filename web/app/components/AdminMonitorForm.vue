<script setup lang="ts">
// Formulaire d'une URL surveillée, pour l'ajout et pour la modification (reprend les champs de l'ancienne page d'ajout).
// À la modification, l'adresse, la méthode et les codes attendus restent ceux de l'URL : l'historique mesuré va avec eux.
// Avec `space`, c'est le mode avancé de « Mes URL » : les réglages que l'API interdit à une URL d'espace (méthodes autres que
// GET et HEAD, corps, en-têtes, identifiant, IP imposée, certificat non vérifié, icône saisie, groupes) n'y sont pas, ni
// « Garder la page de chaque requête », réglage de stockage de l'administration.
import type { Credential, Group, Monitor, MonitorDefaults, ProbeResult } from '~/utils/types'
import type { HeaderRow } from '~/components/HeadersEditor.vue'

const props = defineProps<{ monitor?: Monitor; space?: { id: string; minInterval: number; cancelTo: string; url?: string; name?: string; defaults?: MonitorDefaults } }>()
const emit = defineEmits<{ saved: [Monitor] }>()
const L = adminLabels.form
const route = useRoute()
const space = props.space
const { api: adminApi, base } = useAdmin()
const api = space ? accountApi : adminApi
const { isPublic } = useSite()
const editing = computed(() => !!props.monitor)
const m = props.monitor

// À l'ajout, le formulaire part des valeurs par défaut de la plateforme : « Mes URL » les a déjà lues avec les espaces, l'administration
// les lit à l'ouverture (plus bas).
const start = m ?? space?.defaults ?? ORIGINAL_DEFAULTS

const METHODS = space ? ['GET', 'HEAD'] : ['GET', 'HEAD', 'POST', 'PUT', 'PATCH']
const { t } = useI18n()

const form = reactive({
  url: m?.url ?? (space?.url || (typeof route.query.url === 'string' ? route.query.url : '')),
  name: m?.name ?? space?.name ?? '',
  icon_url: m?.icon_url ?? '',
  icon_found: false, // adresse venue de la recherche automatique et non d'une saisie
  group_ids: [] as string[], // à l'ajout : les groupes que le domaine de l'URL rejoint
  method: m?.method ?? 'GET',
  interval_seconds: m ? m.interval_seconds : Math.max(start.interval_seconds, space?.minInterval ?? 0),
  is_public: false, // ajout dans un espace seulement
  fetch_icon: true,
  timeout_seconds: start.timeout_seconds,
  expected_status: m?.expected_status ?? '',
  expected_body: m?.expected_body ?? '',
  body_not_contains: m?.body_not_contains ?? '',
  body_regex: m?.body_regex ?? '',
  json_checks: m?.json_checks ?? '',
  expected_headers: m?.expected_headers ?? '',
  maintenance_word: m?.maintenance_word ?? '',
  // Requête
  headers: Object.entries(m?.headers ?? {}).map(([name, value]): HeaderRow => ({ name, value })),
  browser_headers: start.browser_headers !== false,
  body: m?.body ?? '',
  body_type: m?.body_type ?? '',
  target_ip: m?.target_ip ?? '',
  ip_version: m?.ip_version ?? '',
  insecure_tls: m?.insecure_tls ?? false,
  credential_id: m?.credential_id ?? null as string | null,
  follow_redirects: start.follow_redirects,
  measure_scope: start.measure_scope,
  trace_all: m?.trace_all ?? false,
  is_home: m?.is_home ?? false,
  alert: alertFormFrom(start),
})

const headersMap = () => Object.fromEntries(form.headers.filter(h => h.name.trim()).map(h => [h.name.trim(), h.value]))
// Réglages de la requête et vérifications de la réponse, communs à l'ajout et à la modification.
// Les réglages qu'une URL d'espace n'a pas ne sont pas envoyés du tout : l'API les refuserait, ou les effacerait pour rien.
const requestPayload = () => space ? spaceRequest() : ({
  headers: headersMap(),
  browser_headers: form.browser_headers,
  body: hasBody.value ? form.body : '',
  body_type: hasBody.value ? form.body_type : '',
  target_ip: form.target_ip.trim(),
  ip_version: form.ip_version,
  insecure_tls: form.insecure_tls,
  trace_all: form.trace_all,
  credential_id: form.credential_id,
  expected_body: form.expected_body,
  body_not_contains: form.body_not_contains,
  body_regex: form.body_regex.trim(),
  json_checks: form.json_checks.trim(),
  expected_headers: form.expected_headers.trim(),
  maintenance_word: form.maintenance_word.trim(),
})
const spaceRequest = () => ({
  browser_headers: form.browser_headers,
  ip_version: form.ip_version,
  expected_body: form.expected_body,
  body_not_contains: form.body_not_contains,
  body_regex: form.body_regex.trim(),
  json_checks: form.json_checks.trim(),
  expected_headers: form.expected_headers.trim(),
  maintenance_word: form.maintenance_word.trim(),
})

const createPayload = () => space
  ? {
      ...editPayload(),
      url: form.url.trim(),
      method: form.method,
      expected_status: form.expected_status.trim(),
      space_id: space.id || undefined, // à la modification, inconnu : le test se fait aux règles de son propre espace
    }
  : ({
  url: form.url.trim(),
  name: form.name.trim(),
  icon_url: form.icon_found ? '' : form.icon_url.trim(), // trouvée : le serveur refait la recherche à l'ajout
  group_ids: form.group_ids,
  method: form.method,
  interval_seconds: Number(form.interval_seconds),
  timeout_seconds: Number(form.timeout_seconds),
  expected_status: form.expected_status.trim(),
  follow_redirects: form.follow_redirects,
  measure_scope: form.measure_scope,
  is_home: form.is_home,
  ...requestPayload(),
  ...alertPayload(form.alert),
})
const editPayload = (): Record<string, unknown> => ({
  ...alertPayload(form.alert),
  ...requestPayload(),
  follow_redirects: form.follow_redirects,
  measure_scope: form.measure_scope,
  is_home: form.is_home,
  interval_seconds: Number(form.interval_seconds),
  timeout_seconds: Number(form.timeout_seconds),
  name: form.name.trim(),
  ...(space ? {} : { icon_url: form.icon_found && form.icon_url.trim() !== (m?.icon_url ?? '') ? '' : form.icon_url.trim() }),
})

// Adresse vérifiée à la sortie du champ, pour signaler l'erreur sous le champ plutôt qu'au clic.
const urlTouched = ref(false)
const urlError = computed(() => {
  const v = form.url.trim()
  if (editing.value || !urlTouched.value || !v) return ''
  try {
    const u = new URL(v)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') return L.urlHttp
    if (!u.hostname) return L.urlHost
    return ''
  } catch {
    return L.urlIncomplete
  }
})

// Un corps ne s'envoie qu'avec POST, PUT et PATCH.
const hasBody = computed(() => ['POST', 'PUT', 'PATCH'].includes(form.method))

// Identifiants enregistrés, à choisir dans la liste. Une liste qui ne se charge pas (clé absente…) laisse « Aucun ».
const credentials = ref<Credential[]>([])
onMounted(async () => {
  if (space) return
  try { credentials.value = await api<Credential[]>('credentials') } catch { /* liste vide */ }
})

// Les groupes existants, à cocher à l'ajout : le domaine de l'URL y est versé. À la modification, rien : les groupes sont ceux du
// domaine, et se gèrent dans l'onglet Groupes.
const groups = ref<Group[]>([])
onMounted(async () => {
  if (editing.value || space) return
  try { groups.value = await api<Group[]>('groups') } catch { /* pas de groupes */ }
})

// À l'ajout dans l'administration, les valeurs par défaut choisies dans Paramètres préremplissent le formulaire.
onMounted(async () => {
  if (editing.value || space) return
  try {
    const d = await api<MonitorDefaults>('settings/defaults')
    form.interval_seconds = d.interval_seconds
    form.timeout_seconds = d.timeout_seconds
    form.follow_redirects = d.follow_redirects
    form.measure_scope = d.measure_scope
    form.browser_headers = d.browser_headers
    form.alert = alertFormFrom(d)
  } catch { /* valeurs d'origine */ }
})

// Trois panneaux repliés (connexion, réponse attendue, alertes) : chaque résumé dit ce qui s'appliquera si on ne l'ouvre pas.
const panels = reactive({ connection: false, expected: false, alerts: false })
// L'action « Alerte » de la liste des URL mène ici : le volet des alertes s'ouvre et vient à l'écran.
onMounted(() => {
  if (useRoute().hash !== '#alertes') return
  panels.alerts = true
  nextTick(() => document.getElementById('alertes')?.scrollIntoView({ block: 'start' }))
})
type Panel = keyof typeof panels
const connectionSummary = computed(() => {
  const bits = []
  if (form.target_ip.trim()) bits.push(tr('adx.form.connIp', { ip: form.target_ip.trim() }))
  if (form.ip_version) bits.push(tr('adx.form.connIpv', { v: form.ip_version }))
  if (form.insecure_tls) bits.push(tr('adx.form.connInsecure'))
  return bits.length ? bits.join(', ') : tr('adx.form.connDefault')
})
const expectedSummary = computed(() => {
  const bits = [form.expected_status ? tr('mon.expectedCode', { n: form.expected_status }) : tr('mon.expectedDefault')]
  if (form.expected_body.trim() || form.body_not_contains.trim() || form.body_regex.trim() || form.json_checks.trim() || form.expected_headers.trim()) bits.push(tr('adx.form.expChecks'))
  if (form.maintenance_word.trim()) bits.push(tr('adx.form.expMaintenance', { w: form.maintenance_word.trim() }))
  if (form.follow_redirects) bits.push(tr('adx.form.expRedirects'), tr(`scope.short.${form.measure_scope}`))
  return bits.join(', ')
})
// À la modification : les durées à venir ne couvriront plus la même chose que celles déjà mesurées.
const newScope = computed(() => !!m && scopeOf(m) !== scopeOf(form))
const alertsSummary = computed(() => {
  const a = form.alert
  if (!a.alert_enabled && !a.alert_slow) return tr('adx.form.alertsOff')
  const bits = []
  if (a.alert_enabled) bits.push(tr('mon.alerts.down'))
  if (a.alert_slow) bits.push(tr('mon.alerts.slow'))
  return tr('adx.form.alertsSummary', { what: bits.join(tr('mon.alerts.and')), n: a.failure_threshold }, Number(a.failure_threshold))
})
// Un champ refusé par le navigateur (valeur hors limites…) ouvre le panneau qui le contient.
function openInvalid(e: Event) {
  const key = (e.target as HTMLElement).closest<HTMLElement>('[data-panel]')?.dataset.panel as Panel | undefined
  if (key) panels[key] = true
}

// Icône du domaine : l'image enregistrée, et ce qu'on explique sous le champ selon son origine.
const iconSrc = computed(() => (m?.icon_v ? `${space ? '/api' : base.value}/domains/${m.domain_id}/icon?v=${m.icon_v}` : ''))
const iconHint = computed(() => {
  if (!m) return undefined
  if (!m.icon_v) return tr('adx.form.iconNone')
  return tr(m.icon_manual ? 'adx.form.iconManual' : 'adx.form.iconFound')
})

const error = ref('')
const { toast } = useToasts() // la confirmation d'une modification s'affiche en notification
const testing = ref(false)
const saving = ref(false)
const result = ref<ProbeResult | null>(null)
let tested = { timeout: 0, status: '' } // le délai maximum et les codes acceptés du dernier test : le formulaire peut changer ensuite

async function test() {
  error.value = ''
  testing.value = true
  try {
    // Un test ne range rien dans un groupe, et ne publie ni ne cherche d'icône.
    const { group_ids: _groups, is_public: _public, fetch_icon: _icon, ...probeBody } = createPayload() as Record<string, unknown>
    tested = { timeout: Number(form.timeout_seconds), status: form.expected_status.trim() }
    result.value = await api<ProbeResult>('probe', { method: 'POST', body: probeBody })
  } catch (e) {
    result.value = null
    error.value = apiError(e)
  } finally {
    testing.value = false
  }
}

async function save() {
  error.value = ''
  saving.value = true
  try {
    const saved = editing.value
      ? await api<Monitor>(`monitors/${m!.id}`, { method: 'PATCH', body: editPayload() })
      : await api<Monitor>('monitors', { method: 'POST', body: space ? { ...createPayload(), is_public: form.is_public, fetch_icon: form.fetch_icon } : createPayload() })
    emit('saved', saved)
    if (editing.value) toast({ kind: 'ok', title: L.saved, text: saved.name, to: `/monitors/${saved.id}`, ms: 5000 })
  } catch (e) {
    error.value = apiError(e)
  } finally {
    saving.value = false
  }
}

// Les phases du résultat du test, comparées aux seuils saisis dans le formulaire.
const limitOf = (key: string) => {
  const v = String((form.alert as Record<string, unknown>)[`max_${key}_ms`] ?? '').trim()
  return v === '' ? null : Number(v.replace(',', '.'))
}
const rows = computed(() => {
  const c = result.value
  return c ? phasesWith(checksUseProxy([c])).map(p => ({ key: p.key, label: p.label, text: phaseText(c, p), note: phaseNote(c, p), slow: overLimit(c, p.key, limitOf) })) : []
})
const totalSlow = computed(() => !!result.value && overLimit(result.value, 'total', limitOf))
// « Réponse HTTP 200 en 500 ms · 2 redirections » : la durée du parcours, quel que soit le temps retenu pour la surveillance. L'erreur
// d'un parcours arrêté en route donne déjà l'étape.
const verdict = computed(() => {
  const c = result.value
  if (!c) return ''
  const what = c.maintenance ? tr('adx.form.verdictMaint', { code: c.status_code, word: form.maintenance_word.trim() })
    : c.success ? tr('adx.form.verdictOk', { code: c.status_code, ms: fmtMs(c.path_ms ?? c.total_ms) })
      : errorAt(c.error === 'timeout' ? tr('err.timeoutOf', { s: tested.timeout }) : errorText(c.error), c)
  return c.redirects && !c.failed_phase ? `${what} · ${tr('scope.hops', { n: c.redirects }, c.redirects)}` : what
})
// L'adresse redirige et le suivi est désactivé. Rien à signaler si le code reçu est l'un de ceux que l'on a choisi d'accepter.
const unfollowed = computed(() => !!result.value?.redirect_ignored && !(result.value.success && tested.status))
</script>

<template>
  <div>
    <form class="form" @submit.prevent="save" @invalid.capture="openInvalid">
      <section class="grp">
        <div v-if="editing" class="field wide">
          <span>{{ L.urlFixed }}</span>
          <p class="fixed">{{ form.method }} {{ form.url }}</p>
        </div>
        <label v-else class="field wide">
          <span>{{ L.url }}</span>
          <input v-model="form.url" type="url" class="input" :placeholder="tr('adx.form.phUrl')" required autofocus
                 :aria-invalid="urlError ? 'true' : undefined" aria-describedby="url-error" @blur="urlTouched = true">
          <span id="url-error" class="field-err" aria-live="polite">{{ urlError }}</span>
        </label>
        <label class="field wide">
          <span>{{ editing ? L.nameEdit : L.name }}</span>
          <input v-model="form.name" type="text" class="input" :placeholder="L.namePlaceholder">
        </label>
        <IconField
          v-if="!space" v-model="form.icon_url" v-model:found="form.icon_found" :page-url="form.url" :auto="!editing"
          :stored="iconSrc" :note="iconHint" class="wide"
        />
        <template v-else-if="!editing">
          <label class="check wide home">
            <input v-model="form.is_public" type="checkbox">
            <span>{{ t('acc.space.makePublicOnAdd') }}</span>
          </label>
          <label class="check wide home">
            <input v-model="form.fetch_icon" type="checkbox">
            <span>{{ t('acc.space.fetchIcon') }}<span class="help">{{ t('acc.space.fetchIconHint') }}</span></span>
          </label>
        </template>
        <fieldset v-if="!editing && groups.length" class="field wide groups-field">
          <legend>{{ L.groups }}</legend>
          <GroupPicker v-model="form.group_ids" :groups="groups" />
          <span class="help">{{ L.groupsHelp }}</span>
        </fieldset>
        <label class="check wide home">
          <input v-model="form.is_home" type="checkbox">
          <span><strong>{{ L.home }}</strong><span class="help">{{ L.homeHelp }}</span></span>
        </label>
        <label class="field">
          <span>{{ L.frequency }}</span>
          <input v-model.number="form.interval_seconds" type="number" :min="space?.minInterval ?? 5" max="86400" step="1" inputmode="numeric" class="input" required>
          <span class="help">{{ space ? t('acc.space.frequencyHelp', { s: space.minInterval }) : L.frequencyHelp }}</span>
        </label>
      </section>

      <section class="grp">
        <h2 class="section-title wide">{{ L.request }}</h2>
        <label v-if="!editing" class="field">
          <span>{{ L.method }}</span>
          <select v-model="form.method" class="input">
            <option v-for="x in METHODS" :key="x">{{ x }}</option>
          </select>
        </label>
        <label class="field">
          <span>{{ L.timeout }}</span>
          <input v-model="form.timeout_seconds" type="number" min="1" max="300" class="input" required>
        </label>

        <div class="field wide">
          <template v-if="!space">
            <span>{{ L.headers }}</span>
            <HeadersEditor v-model="form.headers" />
          </template>
          <label class="check sub">
            <input v-model="form.browser_headers" type="checkbox">
            <span>{{ L.browserHeaders }}<span class="help">{{ space ? t('acc.space.browserHeadersHelp') : L.browserHeadersHelp }}</span></span>
          </label>
        </div>

        <template v-if="hasBody">
          <label class="field">
            <span>{{ L.bodyType }}</span>
            <select v-model="form.body_type" class="input">
              <option value="">{{ L.bodyNone }}</option>
              <option v-for="(label, k) in L.bodyTypes" :key="k" :value="k">{{ label }}</option>
            </select>
          </label>
          <label class="field wide">
            <span>{{ L.body }}</span>
            <textarea v-model="form.body" class="input mono" rows="5" spellcheck="false" autocomplete="off" />
            <span class="help">{{ L.bodyHelp }}</span>
          </label>
        </template>

        <label v-if="!space" class="field wide">
          <span>{{ L.credential }}</span>
          <select v-model="form.credential_id" class="input">
            <option :value="null">{{ L.credentialNone }}</option>
            <option v-for="c in credentials" :key="c.id" :value="c.id">{{ c.name }} ({{ adminLabels.credentials.kindShort[c.kind] }})</option>
          </select>
          <span class="help">{{ L.credentialHelp }}</span>
        </label>
      </section>

      <div class="panels">
        <details class="panel" data-panel="connection" :open="panels.connection" @toggle="panels.connection = ($event.target as HTMLDetailsElement).open">
          <summary>
            <span class="panel-title">{{ L.connection }}</span>
            <span class="panel-sum muted">{{ connectionSummary }}</span>
          </summary>
          <div class="panel-body">
            <section class="grp">
              <label v-if="!space" class="field">
                <span>{{ L.targetIp }}</span>
                <input v-model="form.target_ip" type="text" class="input mono" :placeholder="L.targetIpPlaceholder" autocomplete="off" spellcheck="false">
              </label>
              <label class="field">
                <span>{{ L.ipVersion }}</span>
                <select v-model="form.ip_version" class="input">
                  <option value="">{{ L.ipAuto }}</option>
                  <option value="4">IPv4</option>
                  <option value="6">IPv6</option>
                </select>
              </label>
              <p v-if="!space" class="help wide">{{ L.targetIpHelp }}</p>
              <label v-if="!space" class="check wide home">
                <input v-model="form.insecure_tls" type="checkbox">
                <span>{{ L.insecureTls }}<span class="help">{{ L.insecureTlsHelp }}</span></span>
              </label>
            </section>
          </div>
        </details>

        <details class="panel" data-panel="expected" :open="panels.expected" @toggle="panels.expected = ($event.target as HTMLDetailsElement).open">
          <summary>
            <span class="panel-title">{{ L.expected }}</span>
            <span class="panel-sum muted">{{ expectedSummary }}</span>
          </summary>
          <div class="panel-body">
            <section class="grp">
              <label v-if="!editing" class="field">
                <span>{{ L.status }}</span>
                <input v-model="form.expected_status" type="text" class="input" :placeholder="L.statusPlaceholder" autocomplete="off" spellcheck="false">
              </label>
              <p v-if="!editing" class="help wide">{{ L.statusHelp }}</p>
              <label class="field wide">
                <span>{{ L.text }}</span>
                <input v-model="form.expected_body" type="text" class="input" :placeholder="L.textPlaceholder">
              </label>
              <label class="field wide">
                <span>{{ L.notText }}</span>
                <input v-model="form.body_not_contains" type="text" class="input" :placeholder="L.textPlaceholder">
                <span class="help">{{ L.notTextHelp }}</span>
              </label>
              <label class="field wide">
                <span>{{ L.regex }}</span>
                <input v-model="form.body_regex" type="text" class="input mono" :placeholder="L.textPlaceholder" autocomplete="off" spellcheck="false">
                <span class="help">{{ L.regexHelp }}</span>
              </label>
              <label class="field wide">
                <span>{{ L.jsonChecks }}</span>
                <textarea v-model="form.json_checks" class="input mono" rows="3" spellcheck="false" autocomplete="off" />
                <span class="help">{{ L.jsonChecksHelp }}</span>
              </label>
              <label class="field wide">
                <span>{{ L.respHeaders }}</span>
                <textarea v-model="form.expected_headers" class="input mono" rows="2" spellcheck="false" autocomplete="off" />
                <span class="help">{{ L.respHeadersHelp }}</span>
              </label>
              <label class="field wide">
                <span>{{ L.maintenance }}</span>
                <input v-model="form.maintenance_word" type="text" class="input" :placeholder="L.maintenancePlaceholder" autocomplete="off" maxlength="200">
                <span class="help">{{ L.maintenanceHelp }}</span>
              </label>
              <label class="check wide home">
                <input v-model="form.follow_redirects" type="checkbox">
                <span>{{ L.redirects }}<span v-if="!space" class="help">{{ L.redirectsHelp }}</span></span>
              </label>
              <ScopeField v-if="form.follow_redirects" v-model="form.measure_scope" name="measure-scope" class="wide under-check" />
              <p v-if="newScope" class="wide under-check new-scope" role="status">{{ tr('scope.newNote') }}</p>
              <label v-if="!space" class="check wide home">
                <input v-model="form.trace_all" type="checkbox" :disabled="isPublic">
                <span>{{ L.traceAll }}<span class="help">{{ isPublic ? L.traceAllPublic : L.traceAllHelp }}</span></span>
              </label>
            </section>
          </div>
        </details>

        <details id="alertes" class="panel" data-panel="alerts" :open="panels.alerts" @toggle="panels.alerts = ($event.target as HTMLDetailsElement).open">
          <summary>
            <span class="panel-title">{{ L.alerts }}</span>
            <span class="panel-sum muted">{{ alertsSummary }}</span>
          </summary>
          <div class="panel-body">
            <AlertFields :form="form.alert" />
          </div>
        </details>
      </div>

      <p v-if="error" class="err" role="alert">{{ error }}</p>

      <div class="actions">
        <button type="submit" class="btn primary" :disabled="saving">
          {{ editing ? (saving ? L.saving : L.save) : (saving ? L.adding : L.add) }}
        </button>
        <button type="button" class="btn" :disabled="testing || !form.url" @click="test">{{ testing ? L.testing : L.test }}</button>
        <NuxtLink :to="space?.cancelTo ?? `/${$route.params.espace}/urls`" class="btn">{{ adminLabels.urls.cancel }}</NuxtLink>
      </div>
    </form>

    <section v-if="result" class="result" aria-live="polite">
      <h2 class="section-title">{{ L.testResult }}</h2>
      <p class="verdict" :class="result.maintenance ? 'mt' : result.success ? 'ok' : 'ko'">{{ verdict }}</p>
      <p v-if="unfollowed" class="ignored">{{ tr('adx.probe.ignored', { dest: maskedText(result.steps[0]?.location ?? '') }) }}</p>
      <RedirectPath v-if="result.redirects || result.failed_phase" :result="result" :limit="limitOf('total')" />
      <template v-if="result.status_code">
        <div class="table-scroll">
          <table class="grid-table checks">
            <caption class="rt-cap">{{ result.redirects ? tr('adx.probe.measureKept', { scope: tr(`scope.short.${result.measure_scope}`) }) : L.measure }}</caption>
            <thead>
              <tr>
                <th class="r">{{ L.code }}</th>
                <th v-for="r in rows" :key="r.key" class="r">{{ r.label }}</th>
                <th class="r">{{ L.total }}</th><th class="r">{{ L.size }}</th><th>{{ L.ip }}</th><th>{{ L.dnsServer }}</th><th>{{ L.result }}</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td class="r num" :class="{ slow: !result.success }">{{ result.status_code }}</td>
                <td v-for="r in rows" :key="r.key" class="r num" :class="{ slow: r.slow }" :title="r.note">{{ r.text }}</td>
                <td class="r num" :class="{ slow: totalSlow }">{{ fmtMs(result.total_ms) }}</td>
                <td class="r num">{{ fmtBytes(result.size_bytes) }}</td>
                <td class="mono nowrap">{{ result.ip || '—' }}</td>
                <td class="nowrap">{{ result.dns_server ? dnsLabel(result.dns_server) : '—' }}</td>
                <td :class="result.success ? 'muted' : 'slow'">{{ result.maintenance ? 'Maintenance' : result.success ? 'OK' : errorText(result.error) }}</td>
              </tr>
            </tbody>
          </table>
        </div>

        <table class="grid-table rt">
          <caption class="rt-cap">{{ tr('adx.form.responseCap') }}</caption>
          <tbody>
            <tr v-if="result.response?.proto"><th scope="row">{{ L.protocol }}</th><td>{{ result.response.proto }}</td></tr>
            <tr>
              <th scope="row">{{ L.pageTitle }}</th>
              <td v-if="result.response?.title" class="wrap">{{ result.response.title }}</td>
              <td v-else class="muted">{{ L.noTitle }}</td>
            </tr>
          </tbody>
        </table>

        <table v-if="result.response?.headers.length" class="grid-table rt">
          <caption class="rt-cap">{{ L.resultHeaders }}</caption>
          <thead><tr><th scope="col">{{ L.resultHeaderName }}</th><th scope="col">{{ L.resultHeaderValue }}</th></tr></thead>
          <tbody>
            <tr v-for="(h, i) in result.response.headers" :key="i">
              <th scope="row" class="hname">{{ h.name }}</th><td class="wrap hval">{{ maskedText(h.value) }}</td>
            </tr>
          </tbody>
        </table>
      </template>
    </section>
  </div>
</template>

<style scoped>
.form { display: grid; gap: 40px; max-width: 760px; }
.grp { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px 20px; align-content: start; }
.grp.one { display: block; }
.grp.one .section-title { margin-bottom: 16px; }
.wide { grid-column: 1 / -1; }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.fixed { margin: 0; padding: 9px 12px; color: var(--ink); background: var(--surface); border: 1px dashed var(--line); border-radius: var(--radius); overflow-wrap: anywhere; font-size: var(--step-0); }
.check { display: flex; align-items: center; gap: 8px; }
.groups-field { margin: 0; padding: 0; border: 0; }
.groups-field legend { padding: 0; margin-bottom: 4px; }
.check.sub { align-items: flex-start; margin-top: 8px; }
.check.sub input { margin-top: 4px; }
.help { display: block; margin: 0; font-size: var(--step--1); color: var(--ink-2); max-width: 70ch; }
.grp > p.help { margin-top: -8px; }
.mono { font-family: var(--font-mono); font-size: var(--step--1); }
textarea.input { resize: vertical; min-height: 4.5em; }
.home { align-items: flex-start; }
.home input { margin-top: 4px; }
.under-check { margin-left: 28px; }
.new-scope { padding: 10px 12px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface-2); color: var(--ink); font-size: var(--step--1); max-width: 70ch; margin-top: 0; margin-bottom: 0; }
.home .help { display: block; margin-top: 2px; font-size: var(--step--1); color: var(--ink-2); max-width: 70ch; }
.field-err { min-height: 0; color: var(--down); font-weight: 600; }
.field-err:empty { display: none; }
.input[aria-invalid='true'] { border-color: var(--down); }
.panels { display: grid; gap: 12px; }
.panel { border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.panel summary { display: grid; gap: 2px; padding: 14px 18px 14px 40px; cursor: pointer; list-style: none; position: relative; }
.panel summary::-webkit-details-marker { display: none; }
.panel summary::before {
  content: ''; position: absolute; left: 18px; top: 20px; width: 7px; height: 7px;
  border-right: 2px solid var(--ink-2); border-bottom: 2px solid var(--ink-2); transform: rotate(-45deg); transition: transform 150ms;
}
.panel[open] summary::before { transform: rotate(45deg); }
.panel summary:hover .panel-title { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
.panel-title { font-weight: 600; color: var(--ink); }
.panel-sum { font-size: var(--step--1); }
.panel-body { padding: 20px 18px 24px; border-top: 1px solid var(--line-soft); }
.actions { display: flex; gap: 12px; flex-wrap: wrap; }
.err { margin: 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
.result { margin-top: 48px; max-width: 960px; }
.table-scroll { overflow-x: auto; margin-bottom: 32px; }
.checks td, .checks th { font-size: var(--step--1); padding-top: 9px; padding-bottom: 9px; }
.nowrap { white-space: nowrap; }
.verdict { font-size: var(--step-1); font-weight: 600; margin: 8px 0 16px; overflow-wrap: anywhere; }
.verdict.ok { color: var(--up); }
.verdict.ko { color: var(--down); }
.verdict.mt { color: var(--maint); }
.ignored { margin: 0 0 20px; color: var(--ink-2); max-width: 78ch; overflow-wrap: anywhere; }
.rt { margin: 0 0 32px; }
.rt-cap { text-align: left; font-weight: 600; color: var(--ink); padding: 0 0 8px; }
.rt th[scope='row'] { text-align: left; font-weight: 400; color: var(--ink-2); padding: 10px 24px 10px 0; border-bottom: 1px solid var(--line-soft); vertical-align: top; width: 15rem; overflow-wrap: anywhere; }
.rt td { padding: 10px 0; }
.rt .total th, .rt .total td { font-weight: 600; color: var(--ink); }
.rt .wrap { overflow-wrap: anywhere; }
.rt .hname { font-family: var(--font-mono); font-size: var(--step--1); }
.rt .hval { font-family: var(--font-mono); font-size: var(--step--1); }
.slow { color: var(--degraded); font-weight: 600; }
@media (max-width: 720px) { .grp { grid-template-columns: 1fr; } }
@media (max-width: 640px) { .rt th[scope='row'] { width: 8rem; padding-right: 12px; } }
</style>
