<script setup lang="ts">
// Page d'erreur générale (adresse inconnue…) : un message simple, sans reprendre l'adresse ni de détail technique.
import type { NuxtError } from '#app'
const props = defineProps<{ error: NuxtError }>()
const { t, localeProperties } = useI18n()
const notFound = computed(() => props.error?.statusCode === 404)
const { home } = useSite()
useHead({ htmlAttrs: { lang: localeProperties.value.language }, title: computed(() => t(notFound.value ? 'error.notFoundTitle' : 'error.title')) })
</script>

<template>
  <div class="shell">
    <AppHeader />
    <main class="wrap main">
      <h1 class="headline">{{ t(notFound ? 'error.notFoundHeading' : 'error.heading') }}</h1>
      <p class="muted">{{ t(notFound ? 'error.notFoundText' : 'error.retry') }}</p>
      <p><button type="button" class="back" @click="clearError({ redirect: home })">{{ t('load.backToDomains') }}</button></p>
    </main>
  </div>
</template>

<style scoped>
.main { padding-top: 48px; padding-bottom: 80px; }
.back {
  font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line);
  border-radius: 8px; padding: 8px 14px; cursor: pointer;
}
.back:hover { border-color: var(--ink-2); }
</style>
