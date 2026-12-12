<script setup lang="ts">
// Mise en page commune des pages légales : titre, introduction, date de révision, sections lisibles.
defineProps<{ title: string; intro: string }>()
const { t, locale } = useI18n()
// La date de révision s'écrit comme la langue le veut. Le texte existe en français (qui fait foi) et en anglais, que l'allemand, l'espagnol
// et le portugais affichent aussi, avec la phrase qui le dit.
const updated = computed(() => new Date(`${LEGAL.updated}T12:00:00`).toLocaleDateString(langTag(), { year: 'numeric', month: 'long', day: 'numeric' }))
</script>

<template>
  <article class="legal" :lang="locale === 'fr' ? 'fr' : 'en'">
    <h1 class="headline">{{ title }}</h1>
    <p class="lead muted">{{ intro }}</p>
    <p v-if="locale !== 'fr'" class="updated muted" :lang="locale" role="note">{{ t('legal.frenchOnly') }}</p>
    <p class="updated muted">{{ t('legal.updated', { date: updated }) }}</p>
    <slot />
  </article>
</template>

<style>
/* Non limité au composant : les sections sont écrites dans le contenu des pages (slot). */
.legal { max-width: 75ch; }
.legal .lead { margin: 16px 0 0; font-size: var(--step-1); text-wrap: pretty; }
.legal .updated { margin: 12px 0 0; font-size: var(--step--1); }
.legal section { margin-top: 40px; }
.legal section p, .legal section li { color: var(--ink-2); text-wrap: pretty; }
.legal section p { margin: 12px 0 0; }
.legal section ul { margin: 12px 0 0; padding-left: 1.2em; display: grid; gap: 6px; }
.legal dl { display: grid; grid-template-columns: max-content 1fr; gap: 8px 24px; margin: 16px 0 0; }
.legal dt { color: var(--ink-3); }
.legal dd { margin: 0; color: var(--ink); overflow-wrap: anywhere; }
@media (max-width: 560px) { .legal dl { grid-template-columns: 1fr; gap: 2px; } .legal dd { margin-bottom: 10px; } }
</style>
