<script setup lang="ts">
// Les accès d'un groupe d'utilisateurs : pour chaque groupe de domaines, aucun accès, lecture ou gestion.
import type { Group } from '~/utils/types'

const model = defineModel<Record<string, string>>({ required: true })
defineProps<{ groups: Group[] }>()
const { t } = useI18n()
</script>

<template>
  <div class="access">
    <p v-if="!groups.length" class="muted note">{{ t('adx.userGroups.noDomainGroups') }}</p>
    <label v-for="g in groups" :key="g.id" class="line">
      <span class="name">{{ g.name }}</span>
      <select :value="model[g.id] ?? ''" class="input" @change="model[g.id] = ($event.target as HTMLSelectElement).value">
        <option value="">{{ t('adx.userGroups.levelNone') }}</option>
        <option value="read">{{ t('adx.userGroups.levelRead') }}</option>
        <option value="manage">{{ t('adx.userGroups.levelManage') }}</option>
      </select>
    </label>
  </div>
</template>

<style scoped>
.access { display: grid; gap: 8px; }
.line { display: flex; align-items: center; justify-content: space-between; gap: 12px; font-size: var(--step--1); }
.name { min-width: 0; overflow-wrap: anywhere; }
.line select { width: auto; max-width: 180px; }
.note { margin: 0; font-size: var(--step--1); }
</style>
