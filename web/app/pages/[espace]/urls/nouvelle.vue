<script setup lang="ts">
import type { Monitor } from '~/utils/types'

const L = adminLabels.form
const route = useRoute()
const root = computed(() => `/${String(route.params.espace)}`)
useHead({ title: `${L.newTitle} · Administration · ntwrkperf` })

// Une fois ajoutée, on revient à la liste, qui confirme l'ajout et mène à la page de l'URL.
const saved = (m: Monitor) => navigateTo({ path: `${root.value}/urls`, query: { ajoutee: m.id } })
</script>

<template>
  <div>
    <nav class="crumbs" :aria-label="tr('dp.crumbs')"><NuxtLink :to="`${root}/urls`">{{ L.back }}</NuxtLink></nav>
    <h1 class="headline">{{ L.newTitle }}</h1>
    <p class="muted intro">{{ L.newIntro }}</p>
    <AdminMonitorForm @saved="saved" />
  </div>
</template>

<style scoped>
.crumbs { font-size: var(--step--1); color: var(--ink-2); margin-bottom: 8px; }
.intro { margin: 12px 0 32px; max-width: 60ch; }
</style>
