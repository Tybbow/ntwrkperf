<script setup lang="ts">
// Fenêtre du certificat d'un domaine (tous ses hôtes https : www, l'apex, un autre port…) ou d'une URL. D'abord, s'il y en a
// plusieurs, les destinations https des contrôles, redirections comprises : en choisir une montre son détail. Puis le résumé de la
// chaîne en tableau, le détail de chaque certificat (validité, émis par, émis pour, empreinte), la configuration TLS (version et
// suite négociées, versions acceptées, constats) et les derniers changements de certificat. Un hôte où mène une redirection n'est
// pas inspecté : on ne montre que le certificat relevé pendant les contrôles.
import type { DestCert, MonitorTls, TlsFinding } from '~/utils/types'

const props = defineProps<{ domainId?: string; monitorId?: string; name: string }>()
const emit = defineEmits<{ close: [] }>()
const { t, te } = useI18n()
const { now } = useLiveState()
const { certWarnDays } = useSite()
const dialog = ref<HTMLDialogElement>()

const hosts = ref<TlsHost[] | null>(null)
const failed = ref(false)
const pick = ref(0)
const cur = computed(() => hosts.value?.[pick.value] ?? null)
const report = computed(() => cur.value?.report ?? null)
const cert = computed(() => cur.value?.certificate)
const opened = ref(new Set<number>([0])) // certificats dépliés dans le détail

onMounted(async () => {
  dialog.value?.showModal()
  try {
    hosts.value = props.domainId
      ? await $fetch<TlsHost[]>(`/api/domains/${props.domainId}/tls`)
      : urlHosts(await $fetch<MonitorTls & { destinations: DestCert[] }>(`/api/monitors/${props.monitorId}/tls`))
  } catch {
    failed.value = true
  }
})
watch(pick, () => { opened.value = new Set([0]) })
const outside = (e: MouseEvent) => { if (e.target === dialog.value) emit('close') }
const flip = (i: number) => { const s = new Set(opened.value); if (s.has(i)) s.delete(i); else s.add(i); opened.value = s }

const days = (iso: string) => Math.floor((new Date(iso).getTime() - now.value) / 86_400_000)
const role = (i: number, n: number) => (i === 0 ? t('tls.leaf') : i === n - 1 && n > 2 ? t('tls.root') : t('tls.intermediate', { n: i }))
const state = (c: { not_after: string; refused?: boolean }) => certState(c.not_after, certWarnDays.value, now.value, c.refused)
const STATE_DOT = { valid: 'up', expiring: 'degraded', expired: 'down', refused: 'down' } as const
const STATE_INK = { valid: '', expiring: 'deg-t', expired: 'down-t', refused: 'down-t' } as const
// Une ligne par destination : le certificat vu par le dernier contrôle, sinon celui de l'inspection.
const rows = computed(() => (hosts.value ?? []).map((h) => {
  const leaf = h.report?.chain[0]
  return { h, issuer: h.certificate?.issuer ?? (leaf?.issuer_org || leaf?.issuer), cert: h.certificate ?? leaf }
}))
const findingTitle = (f: TlsFinding) => (te(`tls.f.${f.code}.title`) ? t(`tls.f.${f.code}.title`) : f.code)
const findingText = (f: TlsFinding) => (te(`tls.f.${f.code}.text`) ? t(`tls.f.${f.code}.text`, { detail: f.detail ?? '' }) : f.detail ?? '')
const ALL_VERSIONS = ['TLS 1.0', 'TLS 1.1', 'TLS 1.2', 'TLS 1.3']
const alpnName = (a: string) => (a === 'h2' ? 'HTTP/2' : a === 'http/1.1' ? 'HTTP/1.1' : a)
const short = (sha: string) => (sha.length > 16 ? `${sha.slice(0, 8)}…${sha.slice(-8)}` : sha)
const hostLabel = (h: TlsHost) => (h.port === '443' ? h.host : `${h.host}:${h.port}`) + (h.target_ip ? ` → ${h.target_ip}` : '')
const dash = (v?: string) => v || '—'
</script>

<template>
  <!-- Dans le <body> : la fenêtre ne dépend plus de l'endroit où l'on a cliqué (lien d'une tuile, ligne de liste…), ni pour
       ses clics (fermer ne suit plus le lien) ni pour la taille de son texte. -->
  <Teleport to="body">
    <dialog ref="dialog" class="tlsdlg" aria-labelledby="tls-title" @close="emit('close')" @click="outside">
      <header class="top">
        <div>
          <h2 id="tls-title" class="title">{{ t('tls.dlgTitle', { name }) }}</h2>
          <p v-if="cur?.checked_at" class="sub muted"><ClientOnly>{{ t('tls.checked', { ago: fmtAgo(cur.checked_at, now) }) }}</ClientOnly><template v-if="report?.via_proxy"> · {{ t('tls.viaProxy') }}</template></p>
          <p v-else-if="cert" class="sub muted"><ClientOnly>{{ t('tls.seen', { ago: fmtAgo(cert.seen_at, now) }) }}</ClientOnly></p>
        </div>
        <button type="button" class="close" @click="dialog?.close()">{{ t('tls.close') }}</button>
      </header>

      <div class="body">
        <p v-if="failed" class="muted">{{ t('tls.unavailable') }}</p>
        <LoadingSpinner v-else-if="!hosts" />
        <p v-else-if="!hosts.length" class="muted">{{ t('tls.noHttps') }}</p>
        <template v-else>
          <section v-if="hosts.length > 1" class="panel">
            <h3 id="tls-dest" class="panel-title">{{ t('tls.destinations') }}</h3>
            <div class="table-scroll">
              <table class="grid-table chain stack nohead" aria-labelledby="tls-dest">
                <thead>
                  <tr><th>{{ t('tls.host') }}</th><th>{{ t('tls.issuer') }}</th><th class="r">{{ t('tls.daysLeft') }}</th><th>{{ t('tls.state') }}</th></tr>
                </thead>
                <tbody>
                  <tr v-for="({ h, issuer, cert: c }, i) in rows" :key="hostLabel(h)" class="dest" :class="{ on: pick === i }" @click="pick = i">
                    <td class="wide">
                      <button type="button" class="pick" :aria-pressed="pick === i">{{ hostLabel(h) }}</button>
                      <span v-if="h.redirect" class="muted small after">{{ t('tls.afterRedirect') }}</span>
                    </td>
                    <td class="wide" :data-label="t('tls.issuer')">{{ dash(issuer) }}</td>
                    <td class="r num half" :data-label="t('tls.daysLeft')"><ClientOnly>{{ c ? days(c.not_after) : '—' }}</ClientOnly></td>
                    <td class="half" :data-label="t('tls.state')"><span v-if="c" class="st"><StatusDot :status="STATE_DOT[state(c)]" />{{ t(`tls.st.${state(c)}`) }}</span><template v-else>—</template></td>
                  </tr>
                </tbody>
              </table>
            </div>
          </section>
          <p v-if="cur && !cur.checked_at && !cur.redirect" class="muted">{{ t('tls.pending') }}</p>
          <p v-if="cur?.last_error" class="deg-t">{{ t('tls.lastError', { error: cur.last_error }) }}</p>

          <!-- Sans inspection : le certificat relevé pendant les contrôles -->
          <section v-if="cur && cert && !report" class="panel">
            <h3 class="panel-title">{{ hostLabel(cur) }}</h3>
            <div class="cols">
              <dl class="kv">
                <dt>{{ t('tls.issuer') }}</dt><dd>{{ dash(cert.issuer) }}</dd>
                <dt>{{ t('tls.expiresOn') }}</dt><dd><LocalTime :iso="cert.not_after" /></dd>
                <dt>{{ t('tls.daysLeft') }}</dt><dd :class="STATE_INK[state(cert)]"><ClientOnly>{{ days(cert.not_after) }}</ClientOnly></dd>
              </dl>
              <dl class="kv">
                <dt>{{ t('tls.state') }}</dt><dd>{{ t(`tls.st.${state(cert)}`) }}</dd>
                <dt>SHA-256</dt><dd class="mono sha">{{ cert.sha256 }}</dd>
                <template v-if="cur.monitors.length"><dt>{{ t('tls.usedBy') }}</dt><dd class="small">{{ cur.monitors.map(m => m.name || m.url).join(', ') }}</dd></template>
              </dl>
            </div>
            <p v-if="cur.redirect" class="muted small note">{{ t('tls.redirectOnly') }}</p>
          </section>

          <template v-if="report">
            <!-- Résumé de la chaîne -->
            <section class="panel">
              <h3 class="panel-title">{{ t('tls.summary') }}</h3>
              <div class="table-scroll">
                <table class="grid-table chain stack nohead">
                  <thead>
                    <tr>
                      <th>{{ t('tls.order') }}</th><th>{{ t('tls.cn') }}</th><th>{{ t('tls.issuer') }}</th>
                      <th class="r">{{ t('tls.daysLeft') }}</th><th>{{ t('tls.state') }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(c, i) in report.chain" :key="c.sha256">
                      <td class="muted mono small wide">{{ role(i, report.chain.length) }}</td>
                      <td class="wide"><strong>{{ c.subject || '—' }}</strong></td>
                      <td class="wide" :data-label="t('tls.issuer')">{{ c.issuer }}</td>
                      <td class="r num half" :data-label="t('tls.daysLeft')"><ClientOnly>{{ days(c.not_after) }}</ClientOnly></td>
                      <td class="half" :data-label="t('tls.state')"><span class="st"><StatusDot :status="STATE_DOT[state(c)]" />{{ t(`tls.st.${state(c)}`) }}</span></td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </section>

            <!-- Détail de chaque certificat -->
            <section v-for="(c, i) in report.chain" :key="`d-${c.sha256}`" class="panel">
              <button type="button" class="panel-head" :aria-expanded="opened.has(i)" @click="flip(i)">
                <span><span class="muted mono small">{{ role(i, report.chain.length) }}</span> · <strong>{{ c.subject || '—' }}</strong></span>
                <span class="chev" aria-hidden="true">{{ opened.has(i) ? '−' : '+' }}</span>
              </button>
              <div v-if="opened.has(i)" class="cols">
                <dl class="kv">
                  <dt class="grp">{{ t('tls.validity') }}</dt><dd class="grp" />
                  <dt>{{ t('tls.issuedOn') }}</dt><dd><LocalTime :iso="c.not_before" /></dd>
                  <dt>{{ t('tls.expiresOn') }}</dt><dd><LocalTime :iso="c.not_after" /></dd>
                  <dt>{{ t('tls.daysLeft') }}</dt><dd :class="STATE_INK[state(c)]"><ClientOnly>{{ days(c.not_after) }}</ClientOnly></dd>
                  <dt class="grp">{{ t('tls.issuer') }}</dt><dd class="grp" />
                  <dt>{{ t('tls.cnLong') }}</dt><dd>{{ dash(c.issuer) }}</dd>
                  <dt>{{ t('tls.org') }}</dt><dd>{{ dash(c.issuer_org) }}</dd>
                  <dt>{{ t('tls.ou') }}</dt><dd>{{ dash(c.issuer_ou) }}</dd>
                </dl>
                <dl class="kv">
                  <dt class="grp">{{ t('tls.issuedTo') }}</dt><dd class="grp" />
                  <dt>{{ t('tls.cnLong') }}</dt><dd>{{ dash(c.subject) }}</dd>
                  <dt>{{ t('tls.sans') }}</dt><dd class="small">{{ c.sans?.length ? c.sans.join(', ') : '—' }}</dd>
                  <dt>{{ t('tls.org') }}</dt><dd>{{ dash(c.subject_org) }}</dd>
                  <dt>{{ t('tls.ou') }}</dt><dd>{{ dash(c.subject_ou) }}</dd>
                  <dt>SHA-256</dt><dd class="mono sha">{{ c.sha256 }}</dd>
                  <dt>{{ t('tls.signature') }}</dt><dd>{{ c.signature_algorithm }}</dd>
                  <dt>{{ t('tls.key') }}</dt><dd>{{ c.key_algorithm }}{{ c.key_bits ? ` ${c.key_bits} bits` : '' }}</dd>
                </dl>
              </div>
            </section>

            <!-- Configuration TLS -->
            <section class="panel">
              <h3 class="panel-title">{{ t('tls.config') }}</h3>
              <div class="cols">
                <dl class="kv">
                  <dt>{{ t('tls.negotiated') }}</dt>
                  <dd><span class="mono">{{ report.version }}</span> · <span class="mono small">{{ report.cipher }}</span><template v-if="report.alpn"> · {{ alpnName(report.alpn) }}</template></dd>
                  <dt>{{ t('tls.accepted') }}</dt>
                  <dd class="versions">
                    <span v-for="v in ALL_VERSIONS" :key="v" class="ver" :class="{ on: report.accepted.includes(v), old: (v === 'TLS 1.0' || v === 'TLS 1.1') && report.accepted.includes(v) }">{{ v }}</span>
                  </dd>
                  <template v-if="report.ip"><dt>{{ t('tls.ip') }}</dt><dd class="mono">{{ report.ip }}</dd></template>
                  <template v-if="cur?.monitors?.length"><dt>{{ t('tls.usedBy') }}</dt><dd class="small">{{ cur.monitors.map(m => m.name || m.url).join(', ') }}</dd></template>
                </dl>
                <div>
                  <p v-if="!report.findings.some(f => f.level !== 'info')" class="up-t">{{ t('tls.nothing') }}</p>
                  <ul v-if="report.findings.length" class="flist">
                    <li v-for="f in report.findings" :key="f.code" :class="f.level">
                      <StatusDot :status="f.level === 'crit' ? 'down' : f.level === 'warn' ? 'degraded' : 'nodata'" />
                      <div><strong>{{ findingTitle(f) }}</strong><span class="muted small">{{ findingText(f) }}</span></div>
                    </li>
                  </ul>
                  <p class="muted small">{{ t('tls.notChecked') }}</p>
                </div>
              </div>
            </section>

            <section v-if="cur?.changes?.length" class="panel">
              <h3 class="panel-title">{{ t('tls.changes') }}</h3>
              <ul class="changes">
                <li v-for="c in cur.changes" :key="c.changed_at + c.new_sha256">
                  <LocalTime :iso="c.changed_at" />
                  <span>
                    <strong v-if="c.old_issuer && c.old_issuer !== c.new_issuer" class="deg-t">{{ t('tls.newAuthority', { from: c.old_issuer, to: c.new_issuer }) }}</strong>
                    <template v-else>{{ t('tls.renewed', { by: c.new_issuer }) }}</template>
                    <span class="muted mono small"> {{ short(c.old_sha256) }} → {{ short(c.new_sha256) }}</span>
                  </span>
                </li>
              </ul>
            </section>
          </template>
        </template>
      </div>
    </dialog>
  </Teleport>
</template>

<style scoped>
.tlsdlg {
  width: min(1040px, 95vw); max-height: 88vh; max-width: none; padding: 0; overflow: hidden; /* seul le corps défile, l'en-tête reste */ border: 1px solid var(--line);
  border-radius: var(--radius); background: var(--surface); color: var(--ink); flex-direction: column;
  font-family: var(--font-sans); font-size: var(--step-0); line-height: 1.5;
}
.tlsdlg[open] { display: flex; }
.tlsdlg::backdrop { background: rgb(0 0 0 / 0.65); }
.top { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; padding: 18px 22px 12px; border-bottom: 1px solid var(--line-soft); }
.top > div { min-width: 0; }
.title { margin: 0; font-size: var(--step-1); font-weight: 600; overflow-wrap: anywhere; }
.sub { margin: 4px 0 0; font-size: var(--step--1); }
.close { font: inherit; font-size: var(--step--1); cursor: pointer; background: none; border: 1px solid var(--line); color: var(--ink); border-radius: 8px; padding: 6px 12px; }
.close:hover { border-color: var(--ink-2); }
.body { flex: 1 1 auto; min-height: 0; overflow: auto; padding: 16px 22px 22px; display: grid; grid-template-columns: minmax(0, 1fr); align-content: start; gap: 14px; }
.body > p { margin: 0; }
.small { font-size: var(--step--1); }
.mono { font-family: var(--font-mono); }
/* Choix de la destination : toute la ligne se clique, le bouton de l'hôte sert au clavier. */
.dest { cursor: pointer; }
.dest:hover { background: var(--surface); }
.dest.on { background: var(--surface-2); box-shadow: inset 3px 0 0 var(--ink); }
.pick { font: inherit; font-weight: 600; color: inherit; text-align: left; background: none; border: 0; padding: 0; cursor: pointer; overflow-wrap: anywhere; }
.pick:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; border-radius: 2px; }
.after { display: block; }
.note { margin: 0; padding: 0 14px 14px; }
.panel { border: 1px solid var(--line); border-radius: var(--radius); background: var(--paper); }
.panel-title { margin: 0; padding: 10px 14px; font-size: var(--step-0); font-weight: 600; border-bottom: 1px solid var(--line-soft); background: var(--surface-2); }
.panel-head { display: flex; justify-content: space-between; align-items: center; width: 100%; padding: 10px 14px; font: inherit; color: inherit; text-align: left; background: var(--surface-2); border: 0; border-radius: var(--radius); cursor: pointer; }
.panel-head[aria-expanded='true'] { border-bottom: 1px solid var(--line-soft); border-radius: var(--radius) var(--radius) 0 0; }
.panel-head:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
.chev { font-family: var(--font-mono); color: var(--ink-2); }
.table-scroll { overflow-x: auto; }
.chain { width: 100%; }
.chain th, .chain td { padding: 8px 14px; }
.st { display: inline-flex; align-items: center; gap: 6px; }
.cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 8px 32px; padding: 12px 14px 14px; }
@media (max-width: 760px) { .cols { grid-template-columns: 1fr; } }
/* Téléphone et tablette : un bloc par certificat de la chaîne (voir .stack). */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .chain.stack td.half { grid-column: span 2; }
  .chain.stack tbody tr { padding: 10px 14px; }
}
.kv { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 6px 16px; margin: 0; align-content: start; }
.kv dt { color: var(--ink-2); }
.kv dd { margin: 0; overflow-wrap: anywhere; }
.kv .grp { font-weight: 600; color: var(--ink); margin-top: 6px; }
.kv dt.grp:first-child, .kv dt.grp:first-child + dd { margin-top: 0; }
.sha { font-size: var(--step--1); }
.versions { display: flex; flex-wrap: wrap; align-items: flex-start; gap: 6px; }
.ver { font-family: var(--font-mono); font-size: var(--step--1); padding: 1px 7px; border: 1px solid var(--line); border-radius: 3px; color: var(--ink-2); text-decoration: line-through; opacity: .6; }
.ver.on { text-decoration: none; opacity: 1; color: var(--ink); }
.ver.old { color: var(--degraded); border-color: var(--degraded); }
.flist { list-style: none; margin: 0 0 8px; padding: 0; display: grid; gap: 10px; }
.flist li { display: flex; gap: 10px; align-items: baseline; }
.flist li div { display: grid; gap: 2px; }
.flist li.crit strong { color: var(--down); }
.flist li.warn strong { color: var(--degraded); }
.flist li.info strong { color: var(--ink-2); font-weight: 500; }
.up-t { color: var(--up); margin: 0 0 8px; }
.deg-t { color: var(--degraded); }
.down-t { color: var(--down); }
.changes { list-style: none; margin: 0; padding: 12px 14px; display: grid; gap: 6px; }
.changes li { display: flex; gap: 12px; flex-wrap: wrap; }
</style>
