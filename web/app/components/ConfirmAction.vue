<script setup lang="ts">
// Action qui détruit ou réinitialise : le bouton laisse place à la question, avec la conséquence, puis « confirmer » et
// « annuler ». Le clavier arrive sur « Annuler » ; Échap annule et rend le focus au bouton. Aucune fenêtre du navigateur.
const props = defineProps<{ ask: string; confirm: string; disabled?: boolean; primary?: boolean }>()
const emit = defineEmits<{ confirm: [] }>()
const { t } = useI18n()
const open = ref(false)
const trigger = ref<HTMLButtonElement>()
const cancel = ref<HTMLButtonElement>()
async function start() {
  open.value = true
  await nextTick()
  cancel.value?.focus()
}
async function close() {
  open.value = false
  await nextTick()
  trigger.value?.focus()
}
function go() {
  open.value = false
  emit('confirm')
}
watch(() => props.ask, () => { open.value = false }) // la question change avec la saisie : on la repose
defineExpose({ start })
</script>

<template>
  <button v-if="!open" ref="trigger" type="button" class="btn" :class="{ primary }" :disabled="disabled" @click="start"><slot /></button>
  <span v-else class="confirm-box" role="alertdialog" :aria-label="ask" @keydown.esc.stop.prevent="close">
    <span class="q">{{ ask }}</span>
    <span class="confirm-btns">
      <button type="button" class="btn danger" :disabled="disabled" @click="go">{{ confirm }}</button>
      <button ref="cancel" type="button" class="btn" @click="close">{{ t('adm.groups.cancel') }}</button>
    </span>
  </span>
</template>

<style scoped>
.confirm-box {
  flex: 1 1 100%; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 20px; padding: 10px 14px;
  background: var(--down-soft); border: 1px solid color-mix(in srgb, var(--down) 55%, transparent); border-radius: var(--radius);
  font-size: var(--step--1); font-weight: 400; color: var(--ink); text-align: left; white-space: normal;
}
.q { flex: 1 1 240px; overflow-wrap: anywhere; }
.confirm-btns { display: inline-flex; flex-wrap: wrap; gap: 8px; }
</style>
