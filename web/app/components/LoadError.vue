<script setup lang="ts">
// Erreur de chargement : un message simple, sans détail sur le fonctionnement interne.
const props = defineProps<{ error: any }>()
const { t } = useI18n()
const status = computed(() => props.error?.statusCode)
const { home } = useSite()
// Rendu serveur : renvoyer le vrai code HTTP (404, 503…) plutôt que 200.
if (import.meta.server && status.value) {
  const event = useRequestEvent()
  if (event) setResponseStatus(event, status.value)
}
// Dans le navigateur : pas d'adresse canonique tant que l'erreur est affichée (voir usePageFailed).
if (import.meta.client) {
  const failed = useState('page-failed', () => false)
  failed.value = true
  onScopeDispose(() => { failed.value = false })
}
</script>

<template>
  <div class="err" role="alert">
    <template v-if="status === 404 || status === 400">
      <strong>{{ t('load.notFound') }}</strong>
      <p>{{ t('load.notFoundText') }} <NuxtLinkLocale :to="home">{{ t('load.backToDomains') }}</NuxtLinkLocale></p>
    </template>
    <template v-else>
      <strong>{{ t('load.failed') }}</strong>
      <p>{{ t('load.unavailable') }}</p>
    </template>
  </div>
</template>

<style scoped>
.err { border-left: 3px solid var(--down); padding: 4px 0 4px 16px; margin: 24px 0; max-width: 70ch; }
.err strong { font-size: var(--step-1); }
.err p { margin: 4px 0 0; color: var(--ink-2); }
</style>
