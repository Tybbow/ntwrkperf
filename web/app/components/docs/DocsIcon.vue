<script setup lang="ts">
defineProps<{ name: 'search' | 'chevron' | 'list' }>()
const PATHS = { search: 'M11.5 7a4.500 4.500 0 1 1-9 0 4.500 4.500 0 0 1 9 0ZM10.500 10.500 14 14', chevron: 'm6 3 5 5-5 5', list: 'M2 4h12M2 8h12M2 12h8' }
</script>

<template>
  <svg class="docs-icon" viewBox="0 0 16 16" aria-hidden="true"><path :d="PATHS[name]" /></svg>
</template>
