<script setup lang="ts">
// Utilisation de la plateforme : ce que consomment le site et chaque espace personnel. Des nombres seulement : la page ne reçoit ni
// nom de domaine, ni adresse, ni mesure d'un espace. Une lecture à l'ouverture, sans actualisation automatique.
import type { Usage, UsageAccount, UsageCounts } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('menu.systeme.utilisation.label')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { data: usage, error, refresh } = useAdminData<Usage>('admin/usage')

// ---- suspension d'un espace ----
const { api } = useAdmin()
const { message, failed } = useFeedback()
const busy = ref(false)
async function setSuspended(a: UsageAccount, suspended: boolean) {
  busy.value = true
  message.value = ''
  failed.value = false
  try {
    const r = await api<{ notified: number; failed: number }>(`admin/spaces/${a.space!.id}/suspension`, { method: 'PUT', body: { suspended } })
    message.value = [
      t(suspended ? 'adx.usage.done.suspended' : 'adx.usage.done.resumed'),
      r.notified ? t('adx.usage.done.notified', { n: fmtInt(r.notified) }, r.notified) : t('adx.usage.done.noMail'),
      r.failed ? t('adx.usage.done.mailFailed', { n: fmtInt(r.failed) }, r.failed) : '',
    ].filter(Boolean).join(' ')
    await refresh()
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    busy.value = false
  }
}

const empty = (): UsageCounts => ({ domains: 0, urls: 0, active: 0, paused: 0, checks_24h: 0, fastest: null, every: [0, 0, 0, 0] })
const add = (a: UsageCounts, b: UsageCounts): UsageCounts => ({
  domains: a.domains + b.domains, urls: a.urls + b.urls, active: a.active + b.active, paused: a.paused + b.paused,
  checks_24h: a.checks_24h + b.checks_24h, fastest: a.fastest && b.fastest ? Math.min(a.fastest, b.fastest) : a.fastest ?? b.fastest,
  every: a.every.map((n, i) => n + b.every[i]!) as UsageCounts['every'],
})
const spaces = computed(() => usage.value?.accounts.filter(a => a.space) ?? [])
const columns = computed(() => {
  if (!usage.value) return []
  const inSpaces = spaces.value.reduce((t, a) => add(t, a.space!), empty())
  return [usage.value.site, inSpaces, add(usage.value.site, inSpaces)]
})
const EVERY = ['min1', 'min5', 'min15', 'slower'] as const
const summary = computed(() => [
  { label: t('adx.usage.domains'), of: (c: UsageCounts) => c.domains },
  { label: t('adx.usage.urls'), of: (c: UsageCounts) => c.urls },
  { label: t('adx.usage.active'), of: (c: UsageCounts) => c.active, sub: true },
  { label: t('adx.usage.paused'), of: (c: UsageCounts) => c.paused, sub: true },
  { label: t('adx.usage.checks'), of: (c: UsageCounts) => c.checks_24h, sum: true },
  ...EVERY.map((k, i) => ({ label: t(`adx.usage.every.${k}`), of: (c: UsageCounts) => c.every[i]!, sub: i > 0 })),
])

// ---- la liste des comptes ----
type Filter = 'all' | 'near' | 'idle' | 'pending'
type Sort = 'checks' | 'quota' | 'last' | 'mail'
const search = ref('')
const filter = ref<Filter>('all')
const sort = ref<Sort>('checks')
const open = ref<string | null>(null)
const max = computed(() => usage.value?.max_urls ?? 0)
const near = (a: UsageAccount) => !!a.space && max.value > 0 && a.space.urls >= max.value * 0.8
const IDLE = 90 * 86_400_000
const idle = (a: UsageAccount) => !a.pending && Date.parse(usage.value!.until) - Date.parse(a.last_login_at ?? a.created_at) >= IDLE
const keep: Record<Filter, (a: UsageAccount) => boolean> = { all: () => true, near, idle, pending: a => a.pending }
const since = (a: UsageAccount) => (a.last_login_at ? Date.parse(a.last_login_at) : 0)
const order: Record<Sort, (a: UsageAccount, b: UsageAccount) => number> = {
  checks: (a, b) => (b.space?.checks_24h ?? 0) - (a.space?.checks_24h ?? 0),
  quota: (a, b) => (b.space?.urls ?? 0) - (a.space?.urls ?? 0),
  last: (a, b) => since(a) - since(b),
  mail: (a, b) => a.email.localeCompare(b.email),
}
const shown = computed(() => {
  const q = search.value.trim().toLowerCase()
  return (usage.value?.accounts ?? []).filter(a => a.email.includes(q) && keep[filter.value](a)).sort((a, b) => order[sort.value](a, b) || a.email.localeCompare(b.email))
})
const subs = (a: UsageAccount) => {
  const s = a.subscriptions
  if (!s) return fmtInt(0)
  return s.all ? t('adx.usage.all') : fmtInt(s.domains + s.groups + s.space_domains)
}
const subsDetail = (a: UsageAccount) => {
  const s = a.subscriptions
  if (!s) return t('adx.usage.none')
  const parts = s.all ? [t('adx.usage.allSite')] : [
    s.domains ? t('adx.usage.siteDomains', { n: fmtInt(s.domains) }, s.domains) : '',
    s.groups ? t('adx.usage.siteGroups', { n: fmtInt(s.groups) }, s.groups) : '',
  ]
  if (s.space_domains) parts.push(t('adx.usage.spaceDomains', { n: fmtInt(s.space_domains) }, s.space_domains))
  return parts.filter(Boolean).join(', ') || t('adx.usage.none')
}
const everyDetail = (a: UsageAccount) => (a.space?.active
  ? EVERY.map((k, i) => (a.space!.every[i] ? t(`adx.usage.at.${k}`, { n: fmtInt(a.space!.every[i]!) }) : '')).filter(Boolean).join(', ')
  : '—')
const ago = (iso: string | null) => (iso ? fmtAgo(iso, Date.parse(usage.value!.until)) : t('adx.usage.never'))
</script>

<template>
  <SettingsPanel wide :title="t('menu.systeme.utilisation.label')" :intro="t('adx.usage.intro')">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!usage" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.usage.summary') }}
          <span class="muted count">{{ t('adx.usage.accounts', { n: fmtInt(usage.accounts.length) }, usage.accounts.length) }} · {{ t('adx.usage.spaces', { n: fmtInt(spaces.length) }, spaces.length) }} · {{ t('adx.usage.cap', { n: fmtInt(usage.max_urls) }) }}</span>
        </div>
        <div class="sp-card-body">
          <table class="grid-table sum">
            <thead><tr><th><span class="visually-hidden">{{ t('adx.usage.counter') }}</span></th><th class="r">{{ t('adx.usage.site') }}</th><th class="r">{{ t('adx.usage.spacesColumn') }}</th><th class="r">{{ t('adx.usage.total') }}</th></tr></thead>
            <tbody>
              <tr v-for="line in summary" :key="line.label" :class="{ sub: line.sub, strong: line.sum }">
                <th scope="row">{{ line.label }}</th>
                <td v-for="(c, i) in columns" :key="i" class="r num">{{ fmtInt(line.of(c)) }}</td>
              </tr>
            </tbody>
          </table>
          <p class="muted note">{{ t('adx.usage.once') }} {{ t('adx.usage.window', { from: fmtDateTime(usage.since), to: fmtDateTime(usage.until) }) }}</p>
        </div>
      </div>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.usage.list') }} <span class="muted count" role="status">{{ t('adx.usage.shown', { n: fmtInt(shown.length), total: fmtInt(usage.accounts.length) }) }}</span></div>
        <div class="sp-card-body pad">
          <div class="tools">
            <label class="grow"><span>{{ t('adx.usage.search') }}</span><input v-model="search" type="search" class="input" :placeholder="t('adx.users.email')"></label>
            <label><span>{{ t('adx.usage.sortBy') }}</span>
              <select v-model="sort" class="input">
                <option v-for="k in (['checks', 'quota', 'last', 'mail'] as const)" :key="k" :value="k">{{ t(`adx.usage.sort.${k}`) }}</option>
              </select>
            </label>
            <div class="filters" role="group" :aria-label="t('adx.usage.filter')">
              <button v-for="k in (['all', 'near', 'idle', 'pending'] as const)" :key="k" type="button" class="btn" :class="{ on: filter === k }" :aria-pressed="filter === k" @click="filter = k">{{ t(`adx.usage.filters.${k}`) }}</button>
            </div>
          </div>
          <p v-if="!shown.length" class="muted">{{ t('adx.usage.noMatch') }}</p>
          <div v-else class="scroll">
            <table class="grid-table stack nohead list">
              <thead>
                <tr>
                  <th>{{ t('adx.usage.account') }}</th><th class="r">{{ t('adx.usage.domains') }}</th><th>{{ t('adx.usage.spaceUrls') }}</th><th class="r">{{ t('adx.usage.active') }}</th><th class="r">{{ t('adx.usage.paused') }}</th>
                  <th class="r">{{ t('adx.usage.checksShort') }}</th><th class="r">{{ t('adx.usage.frequency') }}</th><th class="r">{{ t('adx.usage.subscriptions') }}</th><th>{{ t('adx.usage.lastLogin') }}</th>
                </tr>
              </thead>
              <tbody>
                <template v-for="a in shown" :key="a.id">
                  <tr>
                    <td class="wide who">
                      <span class="mail">{{ a.email }}</span>
                      <span class="tags">
                        <span v-if="a.admin" class="tag">{{ t('adx.usage.admin') }}</span>
                        <span v-if="a.pending" class="tag warn">{{ t('adx.users.pending') }}</span>
                        <span v-if="a.space?.suspended_at" class="tag warn">{{ t('adx.usage.suspended') }}</span>
                        <span v-if="!a.space" class="tag">{{ t('adx.usage.noSpace') }}</span>
                        <span v-else class="tag">{{ a.space.invited ? t('adx.usage.ownerOf', { n: fmtInt(a.space.invited) }, a.space.invited) : t('adx.usage.owner') }}</span>
                      </span>
                      <!-- Sous l’adresse : il reste visible quand le tableau défile dans sa carte. -->
                      <button type="button" class="btn sm more-btn" :aria-expanded="open === a.id" :aria-label="t('adx.usage.detailOf', { email: a.email })" @click="open = open === a.id ? null : a.id">{{ t(open === a.id ? 'adx.usage.close' : 'adx.usage.detail') }}</button>
                    </td>
                    <td class="r num" :data-label="t('adx.usage.domains')">{{ a.space ? fmtInt(a.space.domains) : '—' }}</td>
                    <td class="num" :data-label="t('adx.usage.spaceUrls')">
                      <template v-if="a.space">
                        {{ t('adx.usage.ofMax', { n: fmtInt(a.space.urls), max: fmtInt(usage.max_urls) }) }}
                        <span class="meter" :class="{ high: near(a) }" aria-hidden="true"><i :style="{ width: `${Math.min(100, usage.max_urls ? (a.space.urls / usage.max_urls) * 100 : 0)}%` }" /></span>
                      </template>
                      <template v-else>—</template>
                    </td>
                    <td class="r num" :data-label="t('adx.usage.active')">{{ a.space ? fmtInt(a.space.active) : '—' }}</td>
                    <td class="r num" :data-label="t('adx.usage.paused')">{{ a.space ? fmtInt(a.space.paused) : '—' }}</td>
                    <td class="r num" :data-label="t('adx.usage.checksShort')">{{ a.space ? fmtInt(a.space.checks_24h) : '—' }}</td>
                    <td class="r num" :data-label="t('adx.usage.frequency')">{{ a.space?.fastest ? adminLabels.urls.every(a.space.fastest) : '—' }}</td>
                    <td class="r num" :data-label="t('adx.usage.subscriptions')">{{ subs(a) }}</td>
                    <td :data-label="t('adx.usage.lastLogin')">{{ ago(a.last_login_at) }}</td>
                  </tr>
                  <tr v-if="open === a.id" class="more">
                    <td colspan="9" class="wide">
                      <dl class="dl">
                        <div><dt>{{ t('adx.usage.created') }}</dt><dd>{{ fmtDateTime(a.created_at) }}</dd></div>
                        <div><dt>{{ t('adx.usage.groups') }}</dt><dd>{{ a.groups.join(', ') || t('adx.usage.none') }}</dd></div>
                        <div><dt>{{ t('adx.usage.invited') }}</dt><dd>{{ a.space ? fmtInt(a.space.invited) : '—' }}</dd></div>
                        <div><dt>{{ t('adx.usage.memberOf') }}</dt><dd>{{ a.member_of ? t('adx.usage.countedElsewhere', { n: fmtInt(a.member_of) }, a.member_of) : t('adx.usage.none') }}</dd></div>
                        <div><dt>{{ t('adx.usage.frequencies') }}</dt><dd>{{ everyDetail(a) }}</dd></div>
                        <div><dt>{{ t('adx.usage.alertSubs') }}</dt><dd>{{ subsDetail(a) }}</dd></div>
                        <div><dt>{{ t('adx.usage.keyUse') }}</dt><dd>{{ a.last_key_used_at ? ago(a.last_key_used_at) : t('adx.usage.noKeyUse') }}</dd></div>
                        <div v-if="a.space">
                          <dt>{{ t('adx.usage.state') }}</dt>
                          <dd>
                            <template v-if="a.space.suspended_at">{{ a.space.suspended_by ? t('adx.usage.suspendedBy', { date: fmtDateTime(a.space.suspended_at), email: a.space.suspended_by }) : t('adx.usage.suspendedSince', { date: fmtDateTime(a.space.suspended_at) }) }}</template>
                            <template v-else>{{ t('adx.usage.activeSpace') }}</template>
                          </dd>
                        </div>
                      </dl>
                      <p v-if="a.space" class="suspend">
                        <button v-if="a.space.suspended_at" type="button" class="btn" :disabled="busy" @click="setSuspended(a, false)">{{ t('adx.usage.resume') }}</button>
                        <ConfirmAction v-else :ask="t('adx.usage.suspendAsk', { email: a.email })" :confirm="t('adx.usage.suspendConfirm')" :disabled="busy" @confirm="setSuspended(a, true)">{{ t('adx.usage.suspend') }}</ConfirmAction>
                      </p>
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.count { font-weight: 400; font-size: var(--step--1); text-align: right; }
.note { margin: 10px 0 12px; font-size: var(--step--1); text-wrap: pretty; }
.sum th[scope="row"] { text-align: left; font-weight: 400; color: var(--ink); border-bottom: 1px solid var(--line-soft); padding: 8px 12px 8px 0; white-space: normal; }
.sum td { padding-top: 8px; padding-bottom: 8px; }
.sum .sub th[scope="row"] { padding-left: 16px; color: var(--ink-2); }
.sum .strong th[scope="row"], .sum .strong td { font-weight: 600; }
.tools { display: flex; flex-wrap: wrap; align-items: end; gap: 10px 14px; margin-bottom: 14px; }
.tools label { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.tools .grow { flex: 1 1 220px; }
.filters { display: flex; flex-wrap: wrap; gap: 6px; }
.filters .btn.on { border-color: var(--ink-2); background: var(--surface-2); }
/* relative : le libellé masqué d'une colonne reste dans la zone qui défile au lieu d'élargir la page. */
.scroll { position: relative; overflow-x: auto; }
.list th { white-space: normal; vertical-align: bottom; }
.list td { vertical-align: top; }
.mail { display: block; font-weight: 600; overflow-wrap: break-word; }
.tags { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 4px; }
.tag { padding: 0 6px; border: 1px solid var(--line); border-radius: var(--radius); font-size: var(--step--1); color: var(--ink-2); white-space: nowrap; }
.tag.warn { border-color: var(--degraded); color: var(--degraded); }
.more-btn { margin-top: 6px; }
.suspend { margin: 4px 0 8px; }
.meter { display: block; width: 72px; height: 4px; margin-top: 5px; background: var(--line); border-radius: 2px; overflow: hidden; }
.meter i { display: block; height: 100%; background: var(--ink-2); }
.meter.high i { background: var(--degraded); }
.dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 10px 20px; margin: 0; padding: 4px 0 8px; font-size: var(--step--1); }
.dl dt { color: var(--ink-3); }
.dl dd { margin: 2px 0 0; overflow-wrap: anywhere; }
</style>
