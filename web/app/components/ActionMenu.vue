<script setup lang="ts">
// Les actions secondaires d'une ligne, derrière « ⋯ ». Un clic ailleurs, Échap ou le choix d'une action referme le menu.
defineProps<{ label: string; disabled?: boolean }>()
const open = ref(false)
const root = ref<HTMLElement>()
const button = ref<HTMLButtonElement>()
const outside = (e: Event) => { if (!root.value?.contains(e.target as Node)) open.value = false }
function escape() {
  open.value = false
  button.value?.focus()
}
onMounted(() => {
  document.addEventListener('pointerdown', outside)
  document.addEventListener('focusin', outside)
})
onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', outside)
  document.removeEventListener('focusin', outside)
})
</script>

<template>
  <span ref="root" class="am" @keydown.esc="escape">
    <button ref="button" type="button" class="btn dots" :aria-expanded="open" :aria-label="label" :title="label" :disabled="disabled" @click="open = !open">
      <svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="2" /><circle cx="12" cy="12" r="2" /><circle cx="19" cy="12" r="2" /></svg>
    </button>
    <span v-if="open" class="pop" @click="open = false"><slot /></span>
  </span>
</template>

<style scoped>
.am { position: relative; display: inline-flex; }
.dots { display: inline-grid; place-items: center; min-width: 40px; height: 100%; min-height: 38px; padding: 0 10px; }
.pop {
  position: absolute; z-index: 5; top: calc(100% + 4px); right: 0; min-width: 190px; display: grid; padding: 4px;
  background: var(--surface-2); border: 1px solid var(--line-strong); border-radius: var(--radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.6);
}
.pop :deep(button) { font: inherit; font-size: var(--step--1); text-align: left; color: var(--ink); background: none; border: 0; border-radius: 4px; padding: 9px 12px; cursor: pointer; white-space: nowrap; }
.pop :deep(button:hover:not(:disabled)) { background: var(--surface); }
.pop :deep(button.danger) { color: var(--down); }
</style>
