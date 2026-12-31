<script setup lang="ts">
// « Périmètre de la mesure », sous la case des redirections : ce que couvrent les durées quand l'URL en suit. Commun au formulaire
// d'une URL et aux valeurs par défaut.
const scope = defineModel<'path' | 'final'>({ required: true })
defineProps<{ name: string }>() // du groupe de boutons : unique dans la page
const { t } = useI18n()
const CHOICES = ['path', 'final'] as const
</script>

<template>
  <fieldset class="scope" :aria-describedby="`${name}-help`">
    <legend>{{ t('scope.title') }}</legend>
    <label v-for="c in CHOICES" :key="c"><input v-model="scope" type="radio" :name="name" :value="c"> <span>{{ t(`scope.${c}`) }}</span></label>
    <p :id="`${name}-help`">{{ t('scope.help') }}</p>
  </fieldset>
</template>

<style scoped>
.scope { display: grid; gap: 8px; margin: 0; padding: 0; border: 0; font-size: var(--step--1); color: var(--ink-2); }
legend { padding: 0; margin-bottom: 6px; font-weight: 600; color: var(--ink); }
label { display: flex; align-items: flex-start; gap: 8px; color: var(--ink); cursor: pointer; }
input { flex: none; margin: 4px 0 0; }
p { margin: 0; max-width: 70ch; }
</style>
