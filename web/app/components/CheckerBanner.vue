<script setup lang="ts">
// Bandeau quand le service qui fait les mesures ne tourne plus, ou que son réseau est interrompu : les chiffres affichés
// ne sont alors plus à jour (ou une partie des mesures manque). Il vient de /api/overview (champ checker), donc il est
// visible de tous les visiteurs et se met à jour avec le reste.
import type { Overview } from '~/utils/types'

defineProps<{ link?: string }>() // page qui détaille l'état du checker (administration)
const { t } = useI18n()
const { data: o } = useApi<Overview>('/api/overview')
const state = computed(() => o.value?.checker || '')
const text = computed(() => t(state.value === 'stopped' ? 'banner.stopped' : 'banner.network'))
</script>

<template>
  <p v-if="state" class="banner" :class="state" role="status">
    <span class="dot" aria-hidden="true" />
    <span>{{ text }} <NuxtLinkLocale v-if="link" :to="link">{{ t('banner.seeStatus') }}</NuxtLinkLocale></span>
  </p>
</template>

<style scoped>
.banner {
  display: flex; align-items: flex-start; gap: 10px; margin: 0 0 20px; padding: 10px 14px; border-radius: var(--radius);
  border: 1px solid var(--degraded); background: color-mix(in srgb, var(--degraded) 10%, transparent);
  color: var(--ink); font-size: var(--step--1); line-height: 1.5;
}
.banner.stopped { border-color: var(--down); background: color-mix(in srgb, var(--down) 10%, transparent); }
.dot { flex: none; width: 8px; height: 8px; margin-top: 7px; border-radius: 50%; background: var(--degraded); }
.stopped .dot { background: var(--down); }
</style>
