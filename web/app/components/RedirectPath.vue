<script setup lang="ts">
// Le parcours d'un test : combien de temps ont pris les redirections, ce que la surveillance retiendrait, et chaque étape dans son
// détail. Tout vient de la mesure elle-même (voir internal/probe/step.go), aucune requête n'est refaite pour l'afficher.
import type { PhaseKey, ProbeResult, ProbeStep } from '~/utils/types'

const props = defineProps<{ result: ProbeResult; limit?: number | null }>() // limit : le seuil du temps total saisi dans le formulaire
const { t } = useI18n()

const steps = computed(() => props.result.steps)
const hops = computed(() => props.result.redirects ?? 0)
const last = computed(() => steps.value.at(-1)!)
// path_ms et final_ms n'existent qu'après une redirection. Sans elle, le parcours est la seule requête.
const path = computed(() => props.result.path_ms ?? props.result.total_ms)
const final = computed(() => props.result.final_ms ?? props.result.total_ms)
const redirect = computed(() => props.result.redirect_ms ?? 0)
const onlyFinal = computed(() => props.result.measure_scope === 'final')
const share = computed(() => fmtShare(redirect.value, path.value))
const slow = computed(() => props.limit != null && props.result.total_ms > props.limit)
const stopped = computed(() => !!props.result.failed_phase)
const stopWord = computed(() => {
  const state = PHASES.map(p => props.result.phase_states?.[p.key]).find(s => s === 'interrupted' || s === 'failed')
  return t(state === 'interrupted' ? 'wf.interrupted' : 'wf.failed')
})

// Les colonnes : les cinq phases, et celle du proxy si une étape a ouvert un tunnel.
const columns = computed(() => phasesWith(steps.value.some(s => ran(s, 'proxy'))))
const stateOf = (s: ProbeStep, key: PhaseKey) => (key === 'proxy' && !s.via_proxy ? 'skipped' : s.phase_states?.[key] ?? 'measured')
const ran = (s: ProbeStep, key: PhaseKey) => stateOf(s, key) !== 'skipped'
const msOf = (s: ProbeStep, key: PhaseKey) => ({ dns: s.dns_ms, connect: s.connect_ms, proxy: s.proxy_ms ?? 0, tls: s.tls_ms, ttfb: s.ttfb_ms, download: s.download_ms })[key]
const reason = (s: ProbeStep, key: PhaseKey) => {
  const why = s.skip_reasons?.[key]
  return why ? t(`adx.probe.skip.${key === 'proxy' && why === 'plain_http' ? 'no_tunnel' : why}`) : ''
}

/** Une case du tableau : la durée sans son unité, ou « — » ; et ce que la durée ne dit pas, en infobulle et pour un lecteur d'écran. */
function cell(s: ProbeStep, key: PhaseKey) {
  const state = stateOf(s, key), text = state === 'skipped' || state === 'unavailable' ? '—' : fmtMillis(msOf(s, key))
  const note = state === 'measured' ? '' : t(`phase.state.${state}`, { ms: fmtMs(msOf(s, key)) })
  const why = state === 'skipped' ? reason(s, key) : ''
  return { text, note: why ? `${note} (${why})` : note, stop: state === 'failed' || state === 'interrupted' ? t(`wf.${state}`) : '' }
}

// Le pied du tableau : chaque phase sur tout le parcours, « — » si aucune étape ne l'a exécutée.
const sums = computed(() => columns.value.map((p) => {
  const seen = steps.value.filter(s => ran(s, p.key))
  return { key: p.key, label: p.label, text: seen.length ? fmtMillis(seen.reduce((n, s) => n + msOf(s, p.key), 0)) : '—' }
}))
const phaseSum = computed(() => steps.value.reduce((n, s) => n + phasesWith(true).reduce((m, p) => m + msOf(s, p.key), 0), 0))
const dashes = computed(() => steps.value.some(s => columns.value.some(p => !ran(s, p.key))))

/** Ce qu'une étape a fait, au-delà du tableau. Une information absente de la mesure n'a pas de ligne. */
function facts(s: ProbeStep): [string, string][] {
  const L = adminLabels.form, rows: [string, string][] = [[L.method, s.method]]
  const add = (label: string, value: string | undefined | null) => { if (value) rows.push([label, value]) }
  const ms = (v: number | undefined) => (v == null ? '' : fmtMs(v))
  add(L.protocol, s.proto)
  add(L.ip, s.ip && (s.via_proxy ? t('adx.probe.viaProxy', { ip: s.ip }) : s.ip))
  add(L.dnsServer, s.dns_server && dnsLabel(s.dns_server))
  add(t('adx.probe.location'), s.location && maskedText(s.location))
  add('TLS', s.tls_version)
  add(t('mon.cert'), s.cert && t('adx.probe.cert', { name: s.cert.subject, issuer: s.cert.issuer, date: new Date(s.cert.not_after).toLocaleDateString(langTag()) }))
  if (s.via_proxy) add(t('adx.probe.proxyTcp'), ran(s, 'connect') ? ms(s.connect_ms) : '')
  add(t('adx.probe.proxyTls'), ms(s.proxy_tls_ms))
  add(t('adx.probe.proxyConnect'), ms(s.proxy_connect_ms))
  const byReason = new Map<string, string[]>()
  for (const p of columns.value.filter(p => !ran(s, p.key))) byReason.set(reason(s, p.key), [...(byReason.get(reason(s, p.key)) ?? []), p.label])
  const off = [...byReason].map(([why, phases]) => (why ? t('adx.probe.because', { phases: phases.join(', '), reason: why }) : phases.join(', ')))
  add(t('adx.probe.skippedPhases', [...byReason.values()].flat().length), off.join('. '))
  add(t('adx.probe.send'), ms(s.send_ms))
  add(t('adx.probe.unattributed'), s.send_ms ? t('adx.probe.sendIncluded', { ms: fmtMs(s.residual_ms) }) : fmtMs(s.residual_ms))
  add(t('adx.probe.informational'), s.informational?.join(', '))
  return rows
}

// L'étape où la requête s'est arrêtée est ouverte d'emblée.
const open = ref<Set<number>>(new Set())
watch(() => props.result, () => { open.value = new Set(stopped.value ? [last.value.step] : []) }, { immediate: true })
function toggle(n: number) {
  const next = new Set(open.value)
  if (!next.delete(n)) next.add(n)
  open.value = next
}
// La ligne entière s'ouvre au clic, sauf quand on y sélectionne du texte.
const onRow = (n: number, e: MouseEvent) => { if (!getSelection()?.toString() || (e.target as HTMLElement).closest('.tog')) toggle(n) }
const title = computed(() => (hops.value
  ? `${t('adx.probe.details')} — ${t('scope.hops', { n: hops.value }, hops.value)} · ${fmtMs(redirect.value)}` : t('adx.probe.detailsOne')))
</script>

<template>
  <div class="path">
    <template v-if="hops">
      <p class="kept">
        {{ t('adx.probe.kept', { ms: fmtMs(result.total_ms), scope: t(`scope.short.${result.measure_scope}`) }) }}
        <span v-if="slow && result.status_code" class="deg-t">{{ t('adx.probe.over', { limit: fmtMs(limit) }) }}</span>
      </p>
      <dl class="sums">
        <div class="metric"><dt>{{ t('adx.probe.path') }}</dt><dd class="num">{{ fmtMs(path) }}<span v-if="!onlyFinal" class="tag">{{ t('adx.probe.tag') }}</span></dd></div>
        <div class="metric"><dt>{{ t('adx.probe.redirects') }}</dt><dd class="num">{{ fmtMs(redirect) }}</dd></div>
        <div class="metric">
          <dt>{{ t('adx.probe.final') }}</dt>
          <dd class="num">{{ fmtMs(final) }}<span v-if="onlyFinal" class="tag">{{ t('adx.probe.tag') }}</span><span v-if="stopped" class="tag bad">{{ stopWord }}</span></dd>
        </div>
        <div class="metric"><dt>{{ t('adx.probe.share') }}</dt><dd class="num">{{ share }}</dd></div>
      </dl>
      <div class="split" role="img" :aria-label="t('adx.probe.split', { redirects: fmtMs(redirect), final: fmtMs(final) })">
        <span v-for="s in steps" :key="s.step" :class="{ last: s === last, out: onlyFinal && s !== last }" :style="{ flex: `${Math.max(s.total_ms, path * 0.002)} 1 0` }"
              :title="`${t('adx.probe.step')} ${s.step} : ${fmtMs(s.total_ms)}`" />
      </div>
      <p class="split-key">
        <span><i :class="{ out: onlyFinal }" aria-hidden="true" />{{ t(onlyFinal ? 'adx.probe.keyOut' : 'adx.probe.keyRedirects') }}</span>
        <span><i class="last" aria-hidden="true" />{{ t('adx.probe.keyFinal') }}</span>
      </p>
    </template>

    <details class="steps" :open="stopped">
      <summary>{{ title }}</summary>
      <div class="body">
        <table class="grid-table st">
          <caption class="visually-hidden">{{ t('adx.probe.caption') }}</caption>
          <thead>
            <tr>
              <th>{{ t('adx.probe.step') }}</th><th>{{ t('adx.probe.dest') }}</th><th class="r">HTTP</th>
              <th v-for="p in columns" :key="p.key" class="r" :title="p.hint">{{ p.label }}</th><th class="r">{{ t('dp.colTotal') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="s in steps" :key="s.step">
              <tr class="step" :class="{ ko: s.failed_phase, open: open.has(s.step) }" @click="onRow(s.step, $event)">
                <td class="n">
                  <button type="button" class="tog" :aria-expanded="open.has(s.step)" :aria-controls="`etape-${s.step}`">
                    <span class="word">{{ t('adx.probe.step') }}&nbsp;</span>{{ s.step }}<span class="visually-hidden">, {{ t('adx.probe.more') }}</span>
                  </button>
                </td>
                <td class="url">
                  <span class="num"><span v-if="s.method !== 'GET'" class="muted">{{ s.method }} </span>{{ maskedText(readableUrl(s.url)) }}</span>
                  <span v-if="hops && onlyFinal && s === last" class="tag">{{ t('adx.probe.tag') }}</span>
                </td>
                <td class="r num http" data-label="HTTP" :class="{ 'down-t': !s.status_code }" :title="s.status_code ? undefined : t('adx.probe.noAnswer')">
                  {{ s.status_code || '—' }}<span v-if="!s.status_code" class="visually-hidden">{{ t('adx.probe.noAnswer') }}</span>
                </td>
                <td v-for="{ p, c } in columns.map(p => ({ p, c: cell(s, p.key) }))" :key="p.key" class="r num" :data-label="p.label" :class="{ 'down-t': c.stop, na: c.text === '—' }" :title="c.note || undefined">
                  {{ c.text }}<span v-if="c.stop" class="stop">{{ c.stop }}</span><span v-else-if="c.note" class="visually-hidden">{{ c.note }}</span>
                </td>
                <td class="r num total" :data-label="t('dp.colTotal')">{{ fmtMillis(s.total_ms) }}</td>
              </tr>
              <tr v-show="open.has(s.step)" :id="`etape-${s.step}`" class="more">
                <td :colspan="columns.length + 4">
                  <div class="cols">
                    <p v-if="s.error" class="err">{{ errorAt(errorText(s.error), { failed_phase: s.failed_phase }) }}</p>
                    <div>
                      <h4>{{ t('adx.probe.request') }}</h4>
                      <dl class="facts"><template v-for="[a, b] in facts(s)" :key="a"><dt>{{ a }}</dt><dd>{{ b }}</dd></template></dl>
                    </div>
                    <div>
                      <h4>{{ adminLabels.form.resultHeaders }}</h4>
                      <ul v-if="s.headers?.length" class="heads"><li v-for="(h, i) in s.headers" :key="i"><b>{{ h.name }}:</b> {{ maskedText(h.value) }}</li></ul>
                      <p v-else class="muted none">{{ t('adx.probe.noAnswer') }}</p>
                    </div>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
          <tfoot v-if="hops">
            <tr>
              <td class="n" colspan="3">{{ t('adx.probe.path') }}<span v-if="!onlyFinal" class="tag">{{ t('adx.probe.tag') }}</span></td>
              <td v-for="x in sums" :key="x.key" class="r num" :data-label="x.label">{{ x.text }}</td>
              <td class="r num total" :data-label="t('dp.colTotal')">{{ fmtMillis(path) }}</td>
            </tr>
          </tfoot>
        </table>
        <p class="sum">{{ t('adx.probe.sum', { sum: fmtMs(phaseSum), rest: fmtMs(path - phaseSum) }) }}{{ dashes ? ` ${t('adx.probe.dash')}` : '' }}</p>
      </div>
    </details>
  </div>
</template>

<style scoped>
.kept { margin: 0 0 20px; color: var(--ink-2); max-width: 78ch; }
.sums { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px 24px; margin: 0; }
.metric { display: flex; flex-direction: column; min-width: 0; }
.metric dt { flex: 1; font-size: var(--step--1); line-height: 1.35; color: var(--ink-2); }
.metric dd { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 10px; margin: 4px 0 0; font-size: var(--step-2); line-height: 1.15; }
.tag { padding: 0 7px; border-radius: 4px; background: var(--ink); color: var(--paper); font-family: var(--font); font-size: 0.75rem; font-weight: 600; line-height: 1.5; letter-spacing: 0; white-space: nowrap; }
.tag.bad { background: none; color: var(--down); box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--down) 60%, transparent); }
.split { display: flex; gap: 2px; height: 12px; margin: 16px 0 0; }
.split span { min-width: 3px; border-radius: 2px; background: var(--ink-3); }
.split .last, .split-key .last { background: var(--ink); }
.split .out, .split-key .out { background: repeating-linear-gradient(135deg, var(--line-strong) 0 3px, transparent 3px 6px); box-shadow: inset 0 0 0 1px var(--line-strong); }
.split-key { display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 8px 0 0; font-size: var(--step--1); color: var(--ink-2); }
.split-key i { display: inline-block; width: 14px; height: 8px; margin-right: 6px; border-radius: 1px; background: var(--ink-3); }

.steps { margin: 28px 0 36px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.steps summary { position: relative; padding: 14px 18px 14px 40px; font-weight: 600; cursor: pointer; list-style: none; overflow-wrap: anywhere; }
.steps summary::-webkit-details-marker { display: none; }
.steps summary::before, .tog::before { content: ''; border: solid var(--ink-2); border-width: 0 2px 2px 0; transform: rotate(-45deg); transition: transform 150ms; }
.steps summary::before { position: absolute; left: 18px; top: 21px; width: 7px; height: 7px; }
.steps[open] > summary::before, .tog[aria-expanded='true']::before { transform: rotate(45deg); }
.steps summary:hover { text-decoration: underline; text-underline-offset: 3px; }
.body { padding: 8px 18px 18px; border-top: 1px solid var(--line-soft); }

.st td, .st th { font-size: var(--step--1); padding-top: 9px; padding-bottom: 9px; vertical-align: top; }
.st th:first-child { width: 4.5rem; }
.st .url { min-width: 13rem; overflow-wrap: anywhere; }
.st .url .tag { display: inline-block; margin-top: 3px; }
.st .na { color: var(--ink-3); cursor: help; }
.st .stop { display: block; font-family: var(--font); font-size: 0.75rem; letter-spacing: 0; line-height: 1.35; }
.step { cursor: pointer; transition: background-color 120ms; }
.step:hover { background: var(--surface-2); }
.step.open > td { border-bottom-color: transparent; }
.step.ko > td:first-child { box-shadow: inset 3px 0 0 var(--down); padding-left: 10px; }
.tog { display: inline-flex; align-items: center; min-height: 24px; margin: -2px 0; padding: 0 4px 0 0; border: 0; background: none; color: var(--ink); font: 600 var(--step--1) var(--font-mono); cursor: pointer; }
.tog::before { width: 6px; height: 6px; margin: 0 8px 0 2px; }
.tog:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 3px; }
.word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
.st tfoot td { border-top: 1px solid var(--line); border-bottom: 0; font-weight: 600; }
.st tfoot .tag { margin-left: 8px; }
.st .more > td { padding: 4px 0 20px; }
.cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.15fr); gap: 16px 40px; padding: 4px 0 0 22px; }
.cols h4 { margin: 0 0 6px; font-size: var(--step--1); font-weight: 600; }
.cols .err { grid-column: 1 / -1; margin: 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
.facts { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 5px 16px; margin: 0; }
.facts dt { color: var(--ink-2); }
.facts dd { margin: 0; overflow-wrap: anywhere; }
.heads { display: grid; gap: 4px; margin: 0; padding: 0; list-style: none; font-family: var(--font-mono); font-size: 0.75rem; line-height: 1.5; }
.heads li { overflow-wrap: anywhere; }
.heads b { font-weight: 500; color: var(--ink-2); }
.none { margin: 0; }
.sum { margin: 12px 0 0; max-width: 82ch; font-size: var(--step--1); color: var(--ink-2); }
.down-t { color: var(--down); font-weight: 600; }
.deg-t { color: var(--degraded); font-weight: 600; }

@media (max-width: 1180px) { .facts { grid-template-columns: minmax(0, 1fr); gap: 0; } .facts dd { margin-bottom: 6px; } }
/* Téléphone et tablette : une fiche par étape, quatre colonnes, chaque valeur sous son intitulé. */
@media (max-width: 860px) {
  .sums { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .st, .st tbody, .st tfoot, .st .more, .st .more > td { display: block; }
  .st thead { display: none; }
  .st .step, .st tfoot tr { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; padding: 12px 0; border-bottom: 1px solid var(--line-soft); }
  .st .step > td, .st tfoot td { display: block; min-width: 0; padding: 0; border: 0; text-align: left; }
  .st .step.open { border-bottom-color: transparent; }
  .st .step.ko { padding-left: 12px; box-shadow: inset 3px 0 0 var(--down); }
  .st .step.ko > td:first-child { padding-left: 0; box-shadow: none; }
  .st td[data-label]::before { content: attr(data-label); display: block; font: var(--step--1) / 1.3 var(--font); letter-spacing: 0; color: var(--ink-3); }
  .st .n { grid-column: span 2; }
  .st tfoot .n { grid-column: 1 / -1; }
  .st .url { grid-column: 1 / -1; order: 1; min-width: 0; }
  .st .step > td[data-label]:not(.http, .total) { order: 2; }
  .st tfoot tr { border-bottom: 0; border-top: 1px solid var(--line); }
  .st .more { border-bottom: 1px solid var(--line-soft); }
  .st .more > td { padding: 0 0 16px; border: 0; }
  .cols { grid-template-columns: minmax(0, 1fr); padding-left: 0; }
  .tog { min-height: 32px; }
  .word { position: static; width: auto; height: auto; clip-path: none; }
}
@media (max-width: 640px) { .metric dd { font-size: var(--step-1); } }
</style>
