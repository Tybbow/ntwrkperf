<script setup lang="ts">
// Rond de chargement, affiché seulement si la réponse tarde plus de `delay` ms :
// une réponse rapide ne fait pas clignoter l'écran.
const props = withDefaults(defineProps<{ delay?: number }>(), { delay: 300 })
const { t } = useI18n()
const visible = ref(false)
let timer: ReturnType<typeof setTimeout> | undefined
onMounted(() => { timer = setTimeout(() => { visible.value = true }, props.delay) })
onBeforeUnmount(() => clearTimeout(timer))
</script>

<template>
  <div class="loading" role="status" aria-live="polite">
    <template v-if="visible">
      <span class="ring" aria-hidden="true" />
      <span class="visually-hidden">{{ t('load.loading') }}</span>
    </template>
  </div>
</template>

<style scoped>
.loading { display: flex; justify-content: center; padding: 64px 0; min-height: 140px; }
.ring {
  width: 34px; height: 34px; border-radius: 50%;
  border: 3px solid var(--line); border-top-color: var(--ink-2);
  animation: spin 0.8s linear infinite;
}
@keyframes spin { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) { .ring { animation: none; border-top-color: var(--ink-2); border-right-color: var(--ink-2); } }
</style>
