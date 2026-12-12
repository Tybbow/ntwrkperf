<script setup lang="ts">
const S = settingsLabels
useHead({ title: () => `${tr('menu.notifications.connecteurs.label')} · ${S.title} · ${tr('adx.admin')} · ntwrkperf` })
</script>

<template>
  <SettingsPanel :title="tr('adx.connectors.title')" :help="settingsHelp.connecteurs">
    <AdminChannels />
  </SettingsPanel>
</template>
