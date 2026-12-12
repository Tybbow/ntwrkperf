<script setup lang="ts">
// Les alertes de chaque groupe, en lecture : quand le groupe est en panne ou lent, ce que les URL alertent par elles-mêmes, et
// qui reçoit (connecteurs et abonnés). Le réglage se fait dans l'onglet Groupes ; « Modifier » en ouvre la fenêtre ici.
import type { Group, GroupAlertsOverview, GroupAlertView } from '~/utils/types'

const S = settingsLabels
const L = adminLabels.groupAlerts
useHead({ title: () => `${tr('menu.notifications.alertes-groupes.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })

const { data, error, refresh } = useAdminData<GroupAlertsOverview>('groups/alerts')
const { data: groups, refresh: refreshGroups } = useAdminData<Group[]>('groups')
const editing = ref<Group | null>(null)
function edit(g: GroupAlertView) { editing.value = (groups.value ?? []).find(x => x.id === g.id) ?? null }
async function saved(name: string) {
  await Promise.all([refresh(), refreshGroups()])
  toast({ kind: 'ok', title: adminLabels.groups.alertsSaved(name), ms: 5000 })
}
const { toast } = useToasts()

/** Les règles d'un type d'alerte, écrites en clair. */
function rule(on: boolean, domain: string, group: string, word: 'down' | 'slow') {
  if (!on) return L.off
  const w = L.words[word]
  return L.rule(w, domain === 'all' ? L.urlsAll : L.urlsAny, group === 'all' ? L.domainsAll : L.domainsAny)
}
const kindLabel = (k: string) => adminLabels.channels.kinds[k as keyof typeof adminLabels.channels.kinds] ?? k
const hasGroupDown = (g: GroupAlertView) => g.alerts.down && g.urls.alert_down > 0
const hasGroupSlow = (g: GroupAlertView) => g.alerts.slow && g.urls.alert_slow > 0
</script>

<template>
  <SettingsPanel :title="tr('menu.notifications.alertes-groupes.label')" :intro="L.intro" :help="settingsHelp.alertesGroupes">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!data" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ L.everyone }}</div>
        <div class="sp-card-body">
          <p class="muted help">{{ L.everyoneHelp }}</p>
          <div class="sp-row">
            <span class="sp-label">{{ L.channels }}</span>
            <span class="sp-value">
              <template v-if="data.everyone.channels.length">
                <span v-for="c in data.everyone.channels" :key="c.id" class="chip" :class="{ off: !c.enabled }">{{ c.name }} <span class="muted">· {{ kindLabel(c.kind) }}<template v-if="!c.enabled">, {{ L.paused }}</template></span></span>
              </template>
              <span v-else class="muted">{{ L.none }}</span>
            </span>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ L.subscribers }}</span>
            <span class="sp-value">{{ L.subscribersCount(data.everyone.subscribers, data.everyone.pending) }}</span>
          </div>
        </div>
      </div>

      <p v-if="!data.groups.length" class="muted">{{ L.noGroups }}</p>
      <div v-for="g in data.groups" :key="g.id" class="sp-card">
        <div class="sp-card-head head">
          <span>{{ g.name }} <span class="muted count">{{ L.domainsUrls(g.urls.domains, g.urls.urls) }}</span></span>
          <span class="tools">
            <span v-if="g.open_incident" :class="g.open_incident === 'down' ? 'sp-bad' : 'sp-warn'">{{ g.open_incident === 'down' ? L.incidentDown : L.incidentSlow }}</span>
            <button type="button" class="btn" @click="edit(g)">{{ L.edit }}</button>
          </span>
        </div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ L.down }}</span><span class="sp-value" :class="{ muted: !g.alerts.down }">{{ rule(g.alerts.down, g.alerts.down_domain, g.alerts.down_group, 'down') }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ L.slow }}</span><span class="sp-value" :class="{ muted: !g.alerts.slow }">{{ rule(g.alerts.slow, g.alerts.slow_domain, g.alerts.slow_group, 'slow') }}</span></div>
          <div class="sp-row">
            <span class="sp-label">{{ L.urls }}</span>
            <span class="sp-value">
              {{ L.urlsFlags(g.urls.urls, g.urls.alert_down, g.urls.alert_slow) }}
              <span v-if="hasGroupDown(g) || hasGroupSlow(g)" class="sp-warn note">{{ L.double }}</span>
            </span>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ L.channels }}</span>
            <span class="sp-value">
              <template v-if="g.channels.length">
                <span v-for="c in g.channels" :key="c.id" class="chip" :class="{ off: !c.enabled }">{{ c.name }} <span class="muted">· {{ kindLabel(c.kind) }}<template v-if="!c.enabled">, {{ L.paused }}</template></span></span>
              </template>
              <span v-else class="muted">{{ L.none }}</span>
            </span>
          </div>
          <div class="sp-row"><span class="sp-label">{{ L.subscribers }}</span><span class="sp-value">{{ L.subscribersCount(g.subscribers, g.pending) }}</span></div>
        </div>
      </div>

      <div v-if="data.groups.length" class="sp-card">
        <div class="sp-card-head">{{ L.ungrouped }} <span class="muted count">{{ L.domainsUrls(data.ungrouped.domains, data.ungrouped.urls) }}</span></div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ L.groupAlerts }}</span><span class="sp-value muted">{{ L.ungroupedNone }}</span></div>
          <div class="sp-row"><span class="sp-label">{{ L.urls }}</span><span class="sp-value">{{ L.urlsFlags(data.ungrouped.urls, data.ungrouped.alert_down, data.ungrouped.alert_slow) }}</span></div>
        </div>
      </div>

      <GroupAlertsDialog v-if="editing" :group="editing" @close="editing = null" @saved="saved" />
    </template>
  </SettingsPanel>
</template>

<style scoped>
.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; }
.count { font-weight: 400; font-size: var(--step--1); margin-left: 6px; }
.tools { display: inline-flex; align-items: center; gap: 12px; font-weight: 400; font-size: var(--step--1); }
.help { margin: 0 0 8px; }
.chip { display: inline-block; margin: 2px 8px 2px 0; padding: 2px 10px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); }
.chip.off { opacity: 0.6; }
.note { display: block; margin-top: 2px; font-size: var(--step--1); }
</style>
