<script setup lang="ts">
const route = useRoute()
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
const { back } = useUrlsList()
</script>

<template>
  <MaintenanceView :monitor-id="id" :back="back" :back-label="adminLabels.form.back" />
</template>
