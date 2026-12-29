<script setup lang="ts">
const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
definePageMeta({ middleware: 'account' })
useHead({ meta: [{ name: 'robots', content: 'noindex' }] })
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
</script>

<template>
  <MaintenanceView :monitor-id="id" :back="localePath('/mes-urls')" :back-label="t('acc.space.title')" account />
</template>
