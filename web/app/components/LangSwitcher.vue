<script setup lang="ts">
import { LANG_COOKIE, type LocaleCode } from '#shared/locales'
// Choix de la langue, dans l'en-tête : la même page dans une autre langue (l'adresse change : /fr/…, /en/…). Le choix est
// mémorisé dans un cookie, pour les adresses sans langue. Une liste native : clavier, lecteurs d'écran et mobile gratuits.
const { locale, locales, setLocale, t } = useI18n()
const id = useId() // le bandeau et le menu des téléphones en ont chacun un
const options = computed(() => locales.value.map(l => (typeof l === 'string' ? { code: l, name: l } : { code: l.code, name: l.name ?? l.code })))
const current = computed({
  get: () => locale.value,
  set: (code: string) => {
    // Le choix est retenu un an : il décide où mène une adresse sans langue (« / », un ancien lien, un lien de mail).
    useCookie(LANG_COOKIE, { maxAge: 60 * 60 * 24 * 365, sameSite: 'lax', path: '/' }).value = code
    void setLocale(code as LocaleCode)
  },
})
</script>

<template>
  <div class="lang">
    <label class="visually-hidden" :for="id">{{ t('lang.label') }}</label>
    <select :id="id" v-model="current" class="lang-select" :aria-label="t('lang.label')">
      <option v-for="o in options" :key="o.code" :value="o.code" :lang="o.code">{{ o.name }}</option>
    </select>
    <svg class="chev" viewBox="0 0 12 12" width="10" height="10" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4.5 6 8l3.5-3.5" /></svg>
  </div>
</template>

<style scoped>
.lang { position: relative; display: flex; align-items: center; color: var(--ink-2); }
.lang-select {
  appearance: none; -webkit-appearance: none; cursor: pointer;
  border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); color: inherit;
  font: inherit; font-family: var(--font-mono); font-size: 0.75rem; padding: 6px 26px 6px 10px; min-height: 30px;
}
.lang-select:hover { color: var(--ink); }
.lang-select:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.chev { position: absolute; right: 9px; pointer-events: none; }
</style>
