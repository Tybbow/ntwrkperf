<script setup lang="ts">
// À propos : ce qu'est le site, comment les mesures sont faites, ce qu'il advient des données, et comment joindre l'auteur.
const { t } = useI18n()
useSeoPage({
  title: () => t('about.seoTitle'),
  description: () => t('about.seoDescription'),
  path: '/a-propos',
})
const REPO = 'https://github.com/Tybbow/ntwrkperf'
</script>

<template>
  <article class="about">
    <h1 class="headline">{{ t('about.title') }}</h1>
    <p class="lead muted">{{ t('about.lead') }}</p>

    <section>
      <h2 class="section-title">{{ t('about.howTitle') }}</h2>
      <p>{{ t('about.howP1') }}</p>
      <i18n-t keypath="about.howP2" tag="p">
        <template #link><NuxtLinkLocale to="/documentation">{{ t('dom.howto.docsLink') }}</NuxtLinkLocale></template>
      </i18n-t>
    </section>

    <section>
      <h2 class="section-title">{{ t('about.dataTitle') }}</h2>
      <p>{{ t('about.dataP') }}</p>
    </section>

    <section>
      <h2 class="section-title">{{ t('about.whoTitle') }}</h2>
      <i18n-t keypath="about.whoP" tag="p">
        <template #author><a href="https://github.com/Tybbow" target="_blank" rel="noopener">Tybbow</a></template>
      </i18n-t>
    </section>

    <section>
      <h2 class="section-title">{{ t('about.contactTitle') }}</h2>
      <i18n-t keypath="about.contactP" tag="p">
        <template #repo><a :href="`${REPO}/issues`" target="_blank" rel="noopener">{{ t('about.repoLink') }}</a></template>
      </i18n-t>
    </section>
  </article>
</template>

<style scoped>
.about { max-width: 75ch; }
.lead { margin: 16px 0 0; font-size: var(--step-1); text-wrap: pretty; }
section { margin-top: 40px; }
section p { margin: 12px 0 0; color: var(--ink-2); text-wrap: pretty; }
</style>
