<script setup lang="ts">
// Nombre d'URL en panne ou lentes d'un domaine. Au survol (ou au focus clavier), une fenêtre
// liste ces URL avec ce qui compte pour comprendre : depuis quand, code ou erreur, temps hors seuil.
import type { DomainPeriodStats, Monitor, PeriodURL } from '~/utils/types'

const props = defineProps<{ domainId: string; kind: 'down' | 'degraded'; count: number }>()
const { t } = useI18n()
const { now } = useLiveState()
const { range, label: rangeLabel } = useRange()
const MAX = 4

const open = ref(false)
const items = ref<Monitor[] | null>(null)
const period = ref<{ range: string; urls: Map<string, PeriodURL> } | null>(null) // les chiffres de la période choisie
const failed = ref(false)
const pos = reactive({ left: 0, top: 0, above: false })
const anchor = ref<HTMLElement | null>(null)

async function show() {
  const el = anchor.value
  if (!el) return
  const r = el.getBoundingClientRect()
  const W = 340
  pos.left = Math.max(8, Math.min(r.right - W, window.innerWidth - W - 8))
  pos.above = r.bottom + 300 > window.innerHeight && r.top > 300
  pos.top = pos.above ? r.top - 8 : r.bottom + 8
  open.value = true
  try {
    const asked = range.value
    const [all, st] = await Promise.all([
      $fetch<Monitor[]>('/api/monitors', { query: { domain_id: props.domainId } }),
      $fetch<DomainPeriodStats>(`/api/domains/${props.domainId}/stats`, { query: { range: asked } }).catch(() => null), // la cause compte plus que ce chiffre
    ])
    period.value = st && { range: asked, urls: new Map(st.urls.map(u => [u.id, u])) }
    const hit = all.filter(m => m.status === props.kind)
    // La liste n'indique pas depuis quand l'état dure : le détail de chaque URL affichée le donne.
    const shown = await Promise.all(hit.slice(0, MAX).map(m => $fetch<Monitor>(`/api/monitors/${m.id}`).catch(() => m)))
    items.value = [...shown, ...hit.slice(MAX)]
    failed.value = false
  } catch {
    failed.value = true
  }
}
const hide = () => { open.value = false }
const figures = (m: Monitor) => (period.value?.range === range.value ? period.value.urls.get(m.id) : undefined)

const title = computed(() => t(props.kind === 'down' ? 'iss.titleDown' : 'iss.titleSlow'))

/** Phases au-delà du seuil sur le dernier check : « TTFB 1,28 s (seuil 500 ms) ». */
function slowPhases(m: Monitor) {
  const c = m.last_check
  if (!c) return []
  return m.violations.map(k => {
    const p = PHASES.find(x => x.key === k), label = violationLabel(k, c.via_proxy)
    // Par un proxy, le seuil de la connexion porte aussi sur la réponse du proxy.
    return p ? { label, value: p.check(c) + (k === 'connect' ? c.proxy_ms ?? 0 : 0), limit: p.limit(m) } : { label, value: c.total_ms, limit: m.max_total_ms }
  })
}
</script>

<template>
  <span ref="anchor" class="issue" :class="[kind, { on: count > 0 }]" :tabindex="count > 0 ? 0 : undefined"
        @mouseenter="count > 0 && show()" @mouseleave="hide" @focus="count > 0 && show()" @blur="hide" @click.stop>
    {{ count }}
    <ClientOnly>
      <Teleport to="body">
        <div v-if="open" class="pop" role="tooltip" :class="{ above: pos.above }" :style="{ left: `${pos.left}px`, top: `${pos.top}px` }">
          <p class="pop-title">{{ title }}</p>
          <p v-if="failed" class="muted">{{ t('iss.loadFail') }}</p>
          <p v-else-if="!items" class="muted">{{ t('iss.loading') }}</p>
          <p v-else-if="!items.length" class="muted">{{ t('iss.none') }}</p>
          <ul v-else>
            <li v-for="m in items.slice(0, MAX)" :key="m.id">
              <strong>{{ m.name }}</strong>
              <span class="url">{{ readableUrl(m.url) }}</span>
              <template v-if="kind === 'down'">
                <span class="t-down">{{ failureCause(m.last_check) }}</span>
                <span class="muted">{{ t('iss.downSince', { duration: fmtDuration(m.status_since ?? m.last_check?.checked_at, now), range: rangeLabel, pct: fmtPct(figures(m)?.uptime_pct) }) }}</span>
                <span v-if="outageStage(m)" class="muted">{{ outageStage(m) }}</span>
              </template>
              <template v-else>
                <span v-for="s in slowPhases(m)" :key="s.label" class="t-degraded">
                  {{ s.label }} {{ fmtMs(s.value) }} <span class="muted">{{ t('iss.threshold', { limit: fmtMs(s.limit) }) }}</span>
                </span>
                <span class="muted">{{ t('iss.total', { total: fmtMs(m.last_check?.total_ms), range: rangeLabel, p95: fmtMs(figures(m)?.p95_total_ms) }) }}</span>
              </template>
              <span class="muted">{{ t('iss.lastRequest', { ago: fmtAgo(m.last_check?.checked_at, now) }) }}</span>
            </li>
          </ul>
          <p v-if="items && items.length > MAX" class="muted more">{{ t('iss.more', { n: items.length - MAX }) }}</p>
        </div>
      </Teleport>
    </ClientOnly>
  </span>
</template>

<style scoped>
.issue.on { cursor: help; text-decoration: underline dotted; text-underline-offset: 4px; }
.issue.on.down { color: var(--down); font-weight: 600; }
.issue.on.degraded { color: var(--degraded); font-weight: 600; }
.issue:focus-visible { outline: 2px solid var(--focus); outline-offset: 3px; border-radius: 3px; }
.pop {
  position: fixed; z-index: 50; width: 340px; padding: 12px 14px; text-align: left; font-weight: 400; font-size: var(--step--1);
  color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 10px;
  box-shadow: 0 8px 28px rgb(0 0 0 / 0.16); pointer-events: none;
}
.pop.above { transform: translateY(-100%); }
.pop-title { margin: 0 0 8px; font-weight: 650; font-size: var(--step-0); }
.pop ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
.pop li { display: grid; gap: 1px; padding-top: 8px; border-top: 1px solid var(--line-soft); }
.pop li:first-child { padding-top: 0; border-top: 0; }
.url { color: var(--ink-2); overflow-wrap: anywhere; }
/* Classes propres à la fenêtre : « down » et « degraded » servent déjà au nombre (un 0 doit rester neutre). */
.t-down { color: var(--down); font-weight: 600; }
.t-degraded { color: var(--degraded); font-weight: 600; }
.muted { color: var(--ink-2); font-weight: 400; }
.more { margin: 8px 0 0; }
</style>
