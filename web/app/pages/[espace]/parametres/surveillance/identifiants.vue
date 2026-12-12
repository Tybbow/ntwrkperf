<script setup lang="ts">
const S = settingsLabels
useHead({ title: () => `${tr('menu.surveillance.identifiants.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })
</script>

<template>
  <SettingsPanel :title="tr('menu.surveillance.identifiants.label')" :help="settingsHelp.identifiants">
    <AdminCredentials />
  </SettingsPanel>
</template>
