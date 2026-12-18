<script setup lang="ts">
// Version installée et état du vérificateur de mesures (le service « checker »).
import type { AdminStats, SystemInfo } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.version.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { data: sys, error } = useAdminData<SystemInfo>('admin/system')
const { data: st } = useAdminData<AdminStats>('admin/stats')
const { now } = useLiveState()

// Le checker écrit un battement toutes les 15 s : sans nouvelle depuis 3 minutes, il est arrêté. Les versions qui ne battent
// pas encore (premier démarrage après la mise à jour) se jugent à la dernière mesure : actif si elle date de moins de trois
// fois la fréquence de l'URL la plus rapide (60 s au moins).
const beat = computed(() => sys.value?.checker ?? null)
const checker = computed(() => {
  const b = beat.value
  if (b) {
    if (now.value - Date.parse(b.at) > 180_000) return // telemetry.BeatStopped côté Go : à changer avec lui { cls: 'sp-bad', text: t('adx.version.stopped') }
    if (b.network_down_since) return { cls: 'sp-warn', text: t('adx.version.networkDown') }
    return { cls: 'sp-ok', text: t('adx.version.active') }
  }
  const s = st.value
  if (!s) return null
  if (!s.monitors.active) return { cls: 'sp-warn', text: t('adx.version.noUrl') }
  if (!s.last_check_at) return { cls: 'sp-bad', text: t('adx.version.noMeasure') }
  const limit = Math.max(60, (s.fastest_interval_seconds ?? 60) * 3) * 1000
  return Date.parse(s.last_check_at) > now.value - limit
    ? { cls: 'sp-ok', text: t('adx.version.active') }
    : { cls: 'sp-bad', text: t('adx.version.noNews') }
})
</script>

<template>
  <SettingsPanel :title="t('adx.version.title')" :intro="t('adx.version.intro')" :help="settingsHelp.version">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!sys" />
    <template v-else>
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.version.install') }}</div>
        <div class="sp-card-body">
          <div class="sp-row"><span class="sp-label">{{ t('adx.version.version') }}</span><span class="sp-value">{{ sys.version }} <a href="https://github.com/Tybbow/ntwrkperf/releases" target="_blank" rel="noopener">{{ t('adx.version.releaseNotes') }}</a></span></div>
          <div class="sp-row"><span class="sp-label">{{ t('adx.version.engine') }}</span><span class="sp-value">{{ sys.go_version }}</span></div>
        </div>
      </div>
      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.version.checkerTitle') }}</div>
        <div class="sp-card-body">
          <LoadingSpinner v-if="!st" />
          <template v-else>
            <div class="sp-row"><span class="sp-label">{{ t('adx.version.state') }}</span><span v-if="checker" class="sp-value" :class="checker.cls">{{ checker.text }}</span></div>
            <div v-if="beat" class="sp-row"><span class="sp-label">{{ t('adx.version.lastBeat') }}</span><span class="sp-value"><ClientOnly>{{ fmtAgo(beat.at, now) }}</ClientOnly><span class="sp-note">{{ t('adx.version.started', { ago: fmtAgo(beat.started, now) }) }}</span></span></div>
            <div v-if="beat?.network_down_since" class="sp-row"><span class="sp-label">{{ t('adx.version.networkDownRow') }}</span><span class="sp-value sp-warn"><ClientOnly>{{ fmtAgo(beat.network_down_since, now) }}</ClientOnly></span></div>
            <div class="sp-row"><span class="sp-label">{{ t('adx.version.lastMeasure') }}</span><span class="sp-value"><ClientOnly>{{ st.last_check_at ? fmtAgo(st.last_check_at, now) : '—' }}</ClientOnly></span></div>
            <div v-if="st.fastest_interval_seconds" class="sp-row"><span class="sp-label">{{ t('adx.version.fastest') }}</span><span class="sp-value">{{ st.fastest_interval_seconds }} s</span></div>
          </template>
        </div>
      </div>
    </template>
  </SettingsPanel>
</template>
