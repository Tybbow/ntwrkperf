<script setup lang="ts">
// Retour à la page d'au-dessus.
defineProps<{ to: string; label: string }>()
</script>

<template>
  <nav class="back" :aria-label="tr('dp.crumbs')"><NuxtLink :to="to"><ArrowIcon dir="left" />{{ label }}</NuxtLink></nav>
</template>

<style scoped>
.back { margin-bottom: 8px; font-size: var(--step--1); color: var(--ink-2); }
.back a { display: inline-flex; align-items: center; gap: 6px; min-height: 24px; text-decoration: none; }
.back a:hover { color: var(--ink); text-decoration: underline; }
</style>
