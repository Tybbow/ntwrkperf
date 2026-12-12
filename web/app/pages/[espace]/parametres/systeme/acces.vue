<script setup lang="ts">
// Accès à l'administration : ce qui la protège (lecture seule : ADMIN_PATH et ADMIN_PASSWORD viennent du .env).
const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.acces.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { logout } = useAdmin()
</script>

<template>
  <SettingsPanel :title="t('adx.acces.title')" :intro="t('adx.acces.intro')" :help="settingsHelp.acces">
    <div class="sp-card">
      <div class="sp-card-head">{{ t('adx.acces.protection') }} <span class="sp-tag">{{ S.fromEnv }}</span></div>
      <div class="sp-card-body">
        <div class="sp-row"><span class="sp-label">{{ t('adx.acces.secretAddress') }}</span><span class="sp-value">ADMIN_PATH <span class="muted">{{ t('adx.acces.secretAddressVal') }}</span></span></div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.acces.password') }}</span><span class="sp-value">ADMIN_PASSWORD <span class="muted">{{ t('adx.acces.passwordVal') }}</span></span></div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.acces.sessionLength') }}</span><span class="sp-value">{{ t('adx.acces.sessionLengthVal') }}</span></div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.acces.wrong') }}</span><span class="sp-value">{{ t('adx.acces.wrongVal') }}</span></div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.acces.cookie') }}</span><span class="sp-value">{{ t('adx.acces.cookieVal') }}</span></div>
      </div>
    </div>
    <div class="sp-card">
      <div class="sp-card-head">{{ t('adx.acces.session') }}</div>
      <div class="sp-actions flat">
        <button type="button" class="btn" @click="logout">{{ t('adx.acces.logout') }}</button>
        <span class="muted">{{ t('adx.acces.logoutNote') }}</span>
      </div>
    </div>
  </SettingsPanel>
</template>

<style scoped>
.flat { border-top: 0; }
</style>
