<script setup lang="ts">
import type { DocsHeading } from '#shared/docs/types'

defineProps<{ toc: DocsHeading[]; active: string }>()
</script>

<template>
  <ul>
    <li v-for="h in toc" :key="h.id" :class="{ sub: h.sub }"><a :href="`#${h.id}`" :aria-current="h.id === active ? 'location' : undefined">{{ h.title }}</a></li>
  </ul>
</template>
