<script setup lang="ts">
// Alertes d'un groupe, dans une fenêtre : quand un domaine est touché (une ou toutes ses URL) et quand le groupe l'est (un ou
// tous ses domaines), pour les pannes et pour les lenteurs. Enregistrer prévient la page par `saved`, qui relit les groupes.
import type { Group, GroupAlerts, GroupRule } from '~/utils/types'

const L = adminLabels.groups
const props = defineProps<{ group: Group }>()
const emit = defineEmits<{ close: []; saved: [name: string] }>()

const { api } = useAdmin()
const dialog = ref<HTMLDialogElement>()
const draft = reactive<GroupAlerts>({ ...props.group.alerts })
const dirty = computed(() => (Object.keys(draft) as (keyof GroupAlerts)[]).some(k => draft[k] !== props.group.alerts[k]))
const busy = ref(false)
const error = ref('')
const setRule = (key: 'down_domain' | 'down_group' | 'slow_domain' | 'slow_group', rule: GroupRule) => { draft[key] = rule }

onMounted(() => dialog.value?.showModal())
async function save() {
  busy.value = true
  error.value = ''
  try {
    await api<Group>(`groups/${props.group.id}/alerts`, { method: 'PUT', body: { ...draft } })
    emit('saved', props.group.name)
    dialog.value?.close()
  } catch (e) {
    error.value = apiError(e)
  } finally {
    busy.value = false
  }
}
// Fermer (bouton, Échap, clic à côté) avec des changements : on demande en ligne avant de les perdre.
const leaving = ref(false)
function tryClose() {
  if (!dirty.value) return dialog.value?.close()
  leaving.value = true
  nextTick(() => document.getElementById('gad-stay')?.focus())
}
function outside(e: MouseEvent) { if (e.target === dialog.value) tryClose() }
</script>

<template>
  <dialog ref="dialog" class="gad" aria-labelledby="gad-title" @close="emit('close')" @click="outside" @cancel.prevent="tryClose">
    <header class="top">
      <h2 id="gad-title" class="title">{{ L.alertsTitle(group.name) }}</h2>
      <button type="button" class="btn" @click="tryClose">{{ L.close }}</button>
    </header>
    <p class="muted help">{{ L.alertsIntro }}</p>
    <div class="rules">
      <div class="rule-block">
        <label class="check"><input v-model="draft.down" type="checkbox" :disabled="busy"> {{ L.alertDown }}</label>
        <fieldset class="rule">
          <legend>{{ L.ruleDomainDown }}</legend>
          <label><input type="radio" name="gad-dd" :checked="draft.down_domain === 'any'" :disabled="busy" @change="setRule('down_domain', 'any')"> {{ L.domainAny }}</label>
          <label><input type="radio" name="gad-dd" :checked="draft.down_domain === 'all'" :disabled="busy" @change="setRule('down_domain', 'all')"> {{ L.domainAll }}</label>
        </fieldset>
        <fieldset class="rule">
          <legend>{{ L.ruleGroupDown }}</legend>
          <label><input type="radio" name="gad-dg" :checked="draft.down_group === 'any'" :disabled="busy" @change="setRule('down_group', 'any')"> {{ L.groupAny }}</label>
          <label><input type="radio" name="gad-dg" :checked="draft.down_group === 'all'" :disabled="busy" @change="setRule('down_group', 'all')"> {{ L.groupAll }}</label>
        </fieldset>
      </div>
      <div class="rule-block">
        <label class="check"><input v-model="draft.slow" type="checkbox" :disabled="busy"> {{ L.alertSlow }}</label>
        <fieldset class="rule">
          <legend>{{ L.ruleDomainSlow }}</legend>
          <label><input type="radio" name="gad-sd" :checked="draft.slow_domain === 'any'" :disabled="busy" @change="setRule('slow_domain', 'any')"> {{ L.domainAny }}</label>
          <label><input type="radio" name="gad-sd" :checked="draft.slow_domain === 'all'" :disabled="busy" @change="setRule('slow_domain', 'all')"> {{ L.domainAll }}</label>
        </fieldset>
        <fieldset class="rule">
          <legend>{{ L.ruleGroupSlow }}</legend>
          <label><input type="radio" name="gad-sg" :checked="draft.slow_group === 'any'" :disabled="busy" @change="setRule('slow_group', 'any')"> {{ L.groupAny }}</label>
          <label><input type="radio" name="gad-sg" :checked="draft.slow_group === 'all'" :disabled="busy" @change="setRule('slow_group', 'all')"> {{ L.groupAll }}</label>
        </fieldset>
      </div>
    </div>
    <p class="muted help">{{ L.alertsHelp }}</p>
    <p v-if="error" class="err" role="alert">{{ error }}</p>
    <div v-if="leaving" class="leave" role="alert">
      <span>{{ L.alertsLeave }}</span>
      <button type="button" class="btn danger" @click="dialog?.close()">{{ tr('adm.groups.discard') }}</button>
      <button id="gad-stay" type="button" class="btn" @click="leaving = false">{{ L.cancel }}</button>
    </div>
    <div v-else class="save-row">
      <button type="button" class="btn primary" :disabled="busy || !dirty" @click="save">{{ busy ? L.saving : L.saveAlerts }}</button>
      <button type="button" class="btn" :disabled="busy" @click="tryClose">{{ L.cancel }}</button>
      <span v-if="dirty" class="unsaved-note">{{ L.alertsUnsaved }}</span>
    </div>
  </dialog>
</template>

<style scoped>
.gad {
  width: min(760px, 94vw); max-height: 90vh; overflow: auto; padding: 20px 24px; border: 1px solid var(--line);
  border-radius: var(--radius); background: var(--surface); color: var(--ink);
}
.gad[open] { display: grid; gap: 14px; }
.gad::backdrop { background: rgb(0 0 0 / 0.65); }
.top { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.title { margin: 0; font-size: var(--step-1); font-weight: 600; overflow-wrap: anywhere; }
.help { margin: 0; }
.rules { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 16px; }
.rule-block { display: grid; gap: 10px; align-content: start; padding: 14px 16px; border: 1px solid var(--line-soft); border-radius: var(--radius); background: var(--paper); }
.check { display: flex; align-items: center; gap: 8px; font-weight: 600; cursor: pointer; }
.rule { display: grid; gap: 4px; margin: 0; padding: 0; border: 0; }
.rule legend { padding: 0; margin-bottom: 4px; font-size: var(--step--1); color: var(--ink-2); }
.rule label { display: flex; align-items: center; gap: 8px; cursor: pointer; }
.rule input, .check input { accent-color: var(--ink); }
.save-row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 12px; }
.leave { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 12px; padding: 10px 14px; background: var(--down-soft); border: 1px solid color-mix(in srgb, var(--down) 55%, transparent); border-radius: var(--radius); }
.leave span { flex: 1 1 240px; }
.unsaved-note { font-size: var(--step--1); color: var(--degraded); }
.err { margin: 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
</style>
