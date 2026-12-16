<script setup lang="ts">
// Certificat et TLS d'une URL https : ce que l'inspection quotidienne du checker a relevé (chaîne, version et suite négociées,
// versions acceptées, constats) et les derniers changements de certificat. Voir internal/probe/tlsinspect.go.
import type { MonitorTls, TlsFinding } from '~/utils/types'

const props = defineProps<{ monitorId: string }>()
const { t, te } = useI18n()
const { now } = useLiveState()
const { data, error } = useApi<MonitorTls>(() => `/api/monitors/${props.monitorId}/tls`)

const report = computed(() => data.value?.report ?? null)
const serious = computed(() => (report.value?.findings ?? []).filter(f => f.level !== 'info'))
const findings = computed(() => report.value?.findings ?? [])
const ALL_VERSIONS = ['TLS 1.0', 'TLS 1.1', 'TLS 1.2', 'TLS 1.3']
const OLD = new Set(['TLS 1.0', 'TLS 1.1'])

const findingTitle = (f: TlsFinding) => (te(`tls.f.${f.code}.title`) ? t(`tls.f.${f.code}.title`) : f.code)
const findingText = (f: TlsFinding) => (te(`tls.f.${f.code}.text`) ? t(`tls.f.${f.code}.text`, { detail: f.detail ?? '' }) : f.detail ?? '')
const role = (i: number, n: number) => (i === 0 ? t('tls.leaf') : i === n - 1 && n > 2 ? t('tls.root') : t('tls.intermediate', { n: i }))
const daysLeft = (iso: string) => Math.floor((new Date(iso).getTime() - now.value) / 86_400_000)
const daysText = (iso: string) => { const n = daysLeft(iso); return n < 0 ? t('tls.expiredSince', { n: -n }) : t('tls.until', { n }) }
const alpnName = (a: string) => (a === 'h2' ? 'HTTP/2' : a === 'http/1.1' ? 'HTTP/1.1' : a)
const keyText = (c: { key_algorithm: string; key_bits?: number; signature_algorithm: string }) =>
  `${c.key_algorithm}${c.key_bits ? ` ${c.key_bits} bits` : ''} · ${c.signature_algorithm}`
const short = (sha: string) => (sha.length > 16 ? `${sha.slice(0, 8)}…${sha.slice(-8)}` : sha)
</script>

<template>
  <section class="block tls">
    <div class="block-head">
      <h2 class="section-title">{{ t('tls.title') }}</h2>
      <p v-if="data?.checked_at" class="muted small">
        <ClientOnly>{{ t('tls.checked', { ago: fmtAgo(data.checked_at, now) }) }}</ClientOnly>
        <template v-if="report?.via_proxy"> · {{ t('tls.viaProxy') }}</template>
      </p>
    </div>
    <p class="muted hint">{{ t('tls.hint') }}</p>

    <p v-if="error" class="muted">{{ t('tls.unavailable') }}</p>
    <p v-else-if="data && !data.checked_at" class="muted">{{ t('tls.pending') }}</p>
    <p v-if="data?.last_error" class="deg-t">{{ t('tls.lastError', { error: data.last_error }) }}</p>

    <template v-if="report">
      <div class="summary">
        <dl class="conf">
          <dt>{{ t('tls.negotiated') }}</dt>
          <dd><span class="mono">{{ report.version }}</span> · <span class="mono small">{{ report.cipher }}</span><template v-if="report.alpn"> · {{ alpnName(report.alpn) }}</template></dd>
          <dt>{{ t('tls.accepted') }}</dt>
          <dd class="versions">
            <span
              v-for="v in ALL_VERSIONS" :key="v" class="ver"
              :class="{ on: report.accepted.includes(v), old: OLD.has(v) && report.accepted.includes(v) }"
              :title="report.accepted.includes(v) ? t('tls.versionOn') : t('tls.versionOff')"
            >{{ v }}</span>
          </dd>
          <template v-if="report.ip"><dt>{{ t('tls.ip') }}</dt><dd class="mono">{{ report.ip }}</dd></template>
        </dl>

        <div class="findings">
          <h3 class="sub">{{ t('tls.findings') }}</h3>
          <p v-if="!serious.length" class="up-t">{{ t('tls.nothing') }}</p>
          <ul v-if="findings.length" class="flist">
            <li v-for="f in findings" :key="f.code" :class="f.level">
              <StatusDot :status="f.level === 'crit' ? 'down' : f.level === 'warn' ? 'degraded' : 'nodata'" />
              <div>
                <strong>{{ findingTitle(f) }}</strong>
                <span class="muted">{{ findingText(f) }}</span>
              </div>
            </li>
          </ul>
          <p class="muted small">{{ t('tls.notChecked') }}</p>
        </div>
      </div>

      <h3 class="sub">{{ t('tls.chain', { n: report.chain.length }) }}</h3>
      <ol class="chain">
        <li v-for="(c, i) in report.chain" :key="c.sha256">
          <details :open="i === 0">
            <summary>
              <span class="role">{{ role(i, report.chain.length) }}</span>
              <strong>{{ c.subject || '—' }}</strong>
              <span v-if="c.subject_org" class="muted"> · {{ c.subject_org }}</span>
              <span class="muted small" :class="{ 'deg-t': daysLeft(c.not_after) < 30, 'down-t': daysLeft(c.not_after) < 0 }">
                · <ClientOnly>{{ daysText(c.not_after) }}</ClientOnly>
              </span>
            </summary>
            <dl class="conf cert">
              <dt>{{ t('tls.issuer') }}</dt><dd>{{ c.issuer }}<span v-if="c.issuer_org" class="muted"> · {{ c.issuer_org }}</span></dd>
              <dt>{{ t('tls.validity') }}</dt>
              <dd><LocalTime :iso="c.not_before" mode="date" /> → <LocalTime :iso="c.not_after" mode="date" /></dd>
              <template v-if="c.sans?.length"><dt>{{ t('tls.sans') }}</dt><dd class="sans">{{ c.sans.join(', ') }}</dd></template>
              <dt>{{ t('tls.key') }}</dt><dd>{{ keyText(c) }}</dd>
              <dt>SHA-256</dt><dd class="mono sha">{{ c.sha256 }}</dd>
            </dl>
          </details>
        </li>
      </ol>
    </template>

    <template v-if="data?.changes?.length">
      <h3 class="sub">{{ t('tls.changes') }}</h3>
      <ul class="changes">
        <li v-for="c in data.changes" :key="c.changed_at + c.new_sha256">
          <LocalTime :iso="c.changed_at" />
          <span>
            <template v-if="c.old_issuer && c.old_issuer !== c.new_issuer">
              <strong class="deg-t">{{ t('tls.newAuthority', { from: c.old_issuer, to: c.new_issuer }) }}</strong>
            </template>
            <template v-else>{{ t('tls.renewed', { by: c.new_issuer }) }}</template>
            <span class="muted mono small"> {{ short(c.old_sha256) }} → {{ short(c.new_sha256) }}</span>
          </span>
        </li>
      </ul>
    </template>
  </section>
</template>

<style scoped>
.tls { margin-top: 48px; }
.block-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px 24px; flex-wrap: wrap; margin-bottom: 4px; }
.hint { margin: 0 0 16px; }
.small { font-size: var(--step--1); }
.mono { font-family: var(--font-mono); }
.sub { font-size: var(--step-0); font-weight: 600; margin: 24px 0 8px; }
.summary { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 16px 40px; }
@media (max-width: 860px) { .summary { grid-template-columns: 1fr; } }
.summary .sub { margin-top: 0; }
.conf { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0; align-content: start; }
.conf dt { color: var(--ink-2); }
.conf dd { margin: 0; min-width: 0; overflow-wrap: anywhere; }
.versions { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 6px; }
.ver { font-family: var(--font-mono); font-size: var(--step--1); padding: 1px 7px; border: 1px solid var(--line); border-radius: 3px; color: var(--ink-2); text-decoration: line-through; opacity: .6; }
.ver.on { text-decoration: none; opacity: 1; color: var(--ink); border-color: var(--line-strong, var(--line)); }
.ver.old { color: var(--degraded); border-color: var(--degraded); }
.flist { list-style: none; margin: 0 0 8px; padding: 0; display: grid; gap: 10px; }
.flist li { display: flex; gap: 10px; align-items: baseline; }
.flist li div { display: grid; gap: 2px; }
.flist li.crit strong { color: var(--down); }
.flist li.warn strong { color: var(--degraded); }
.flist li.info strong { color: var(--ink-2); font-weight: 500; }
.up-t { color: var(--up); }
.deg-t { color: var(--degraded); }
.down-t { color: var(--down); }
.chain { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
.chain details { border: 1px solid var(--line); border-radius: 4px; padding: 8px 12px; }
.chain summary { cursor: pointer; }
.chain .cert { margin-top: 10px; }
.role { font-family: var(--font-mono); font-size: var(--step--1); color: var(--ink-2); margin-right: 8px; }
.sha { font-size: var(--step--1); }
.sans { font-size: var(--step--1); }
.changes { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
.changes li { display: flex; gap: 12px; flex-wrap: wrap; }
</style>
