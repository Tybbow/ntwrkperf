<script setup lang="ts">
// Mise en page de la présentation : un bandeau avec les ancres de la page, le contenu, un pied de page.
// Pas de barre d'état ni de période : ce sont des outils du tableau de bord, pas de la présentation.
const { t } = useI18n()
const { home } = useSite()
const LINKS = [
  { href: '#mesure', label: 'landing.nav.phases' },
  { href: '#pannes', label: 'landing.nav.outages' },
  { href: '#vues', label: 'landing.nav.views' },
  { href: '#alertes', label: 'landing.nav.alerts' },
  { href: '#admin', label: 'landing.nav.admin' },
  { href: '#interne', label: 'landing.nav.internal' },
  { href: '#faq', label: 'landing.nav.faq' },
]
</script>

<template>
  <div class="landing">
    <a href="#contenu" class="skip">{{ t('landing.skip') }}</a>
    <header class="bar">
      <div class="inner">
        <NuxtLinkLocale to="/" class="brand" :aria-label="t('nav.homeLabel')">
          <PhaseMark />
          <span>ntwrkperf</span>
        </NuxtLinkLocale>
        <nav class="nav" :aria-label="t('landing.sectionsLabel')">
          <a v-for="l in LINKS" :key="l.href" :href="l.href">{{ t(l.label) }}</a>
        </nav>
        <div class="tools">
          <LangSwitcher />
          <NuxtLinkLocale to="/documentation" class="doc">{{ t('nav.documentation') }}</NuxtLinkLocale>
          <NuxtLinkLocale :to="home" class="btn primary">{{ t('landing.viewDashboard') }}</NuxtLinkLocale>
        </div>
      </div>
    </header>

    <main id="contenu"><slot /></main>

    <SiteFooter />
  </div>
</template>

<style scoped>
.landing { min-height: 100vh; }
/* Lien d'évitement : visible seulement au clavier. */
.skip { position: absolute; left: 12px; top: -48px; z-index: 20; padding: 8px 14px; background: var(--ink); color: var(--paper); border-radius: var(--radius); text-decoration: none; }
.skip:focus { top: 8px; }
.bar { position: sticky; top: 0; z-index: 10; background: color-mix(in srgb, var(--paper) 94%, transparent); border-bottom: 1px solid var(--line); }
.inner { max-width: var(--measure); margin: 0 auto; display: flex; align-items: center; gap: 28px; min-height: 60px; padding: 8px var(--gutter); }
.brand { display: flex; align-items: center; gap: 10px; text-decoration: none; font-family: var(--font-mono); font-weight: 600; letter-spacing: -0.02em; }
.nav { display: flex; gap: 2px; }
.nav a { padding: 6px 12px; border-radius: var(--radius); text-decoration: none; color: var(--ink-2); font-size: var(--step--1); transition: color 150ms, background-color 150ms; }
.nav a:hover { color: var(--ink); background: var(--surface); }
.tools { margin-left: auto; display: flex; align-items: center; gap: 18px; }
.doc { color: var(--ink-2); text-decoration: none; font-size: var(--step--1); }
.doc:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
@media (max-width: 1100px) { .nav { display: none; } }
@media (max-width: 560px) { .doc, .tools .btn { display: none; } .inner { gap: 12px; } }

</style>
