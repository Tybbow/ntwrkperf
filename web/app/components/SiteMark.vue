<script setup lang="ts">
// Marque d'un lien qui quitte l'administration pour le site public.
const { t } = useI18n()
</script>

<template>
  <span class="mark"><ArrowIcon dir="out" /><span class="visually-hidden">({{ t('adm.leaves') }})</span></span>
</template>

<style scoped>
.mark { margin-left: 3px; color: var(--ink-3); }
</style>
