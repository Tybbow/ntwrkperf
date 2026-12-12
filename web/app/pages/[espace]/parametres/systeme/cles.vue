<script setup lang="ts">
// Clés : l'API et le chiffrement des identifiants. Jamais de valeur affichée, seulement leur présence.
import type { SystemInfo } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.cles.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { data: sys, error } = useAdminData<SystemInfo>('admin/system')
</script>

<template>
  <SettingsPanel :title="t('adx.cles.title')" :intro="t('adx.cles.intro')" :help="settingsHelp.cles">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!sys" />
    <div v-else class="sp-card">
      <div class="sp-card-head">{{ t('adx.cles.state') }} <span class="sp-tag">{{ S.fromEnv }}</span></div>
      <div class="sp-card-body">
        <div class="sp-row"><span class="sp-label">{{ t('adx.cles.apiKey') }}</span><span class="sp-value sp-ok">{{ t('adx.cles.apiKeySet') }}<span class="sp-note">{{ t('adx.cles.apiKeyNote') }}</span></span></div>
        <div class="sp-row">
          <span class="sp-label">{{ t('adx.cles.encryption') }}</span>
          <span class="sp-value" :class="sys.secrets_key ? 'sp-ok' : 'sp-warn'">
            {{ t(sys.secrets_key ? 'adx.cles.secretsValid' : 'adx.cles.secretsMissing') }}
            <span v-if="!sys.secrets_key" class="sp-note">{{ t('adx.cles.secretsNote') }}</span>
          </span>
        </div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.cles.mail') }}</span><span class="sp-value" :class="sys.mail_configured ? 'sp-ok' : 'sp-warn'">{{ t(sys.mail_configured ? 'adx.cles.smtpOn' : 'adx.cles.smtpOff') }}</span></div>
      </div>
    </div>
  </SettingsPanel>
</template>
