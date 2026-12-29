<script setup lang="ts">
// Pied de page. Mode interne : une ligne, discrète. Mode public : le pied de page complet, avec la présentation du
// site, les vues du tableau de bord, les ressources et les pages légales que la loi demande à un site public.
const { t } = useI18n()
const { isPublic, home } = useSite()
const year = new Date().getFullYear()
const VUES = [
  { vue: 'liste', label: 'footer.viewList' }, { vue: 'grille', label: 'footer.viewGrid' },
  { vue: 'ruche', label: 'footer.viewHoneycomb' }, { vue: 'favicons', label: 'footer.viewFavicons' },
  { vue: 'carte', label: 'footer.viewMap' },
]
</script>

<template>
  <footer v-if="isPublic" class="full" :aria-label="t('footer.label')">
    <div class="wrap">
      <div class="cols">
        <div class="about">
          <NuxtLinkLocale to="/" class="brand" :aria-label="t('nav.homeLabel')">
            <PhaseMark />
            <span>ntwrkperf</span>
          </NuxtLinkLocale>
          <p class="desc">{{ t('footer.desc') }}</p>
          <a :href="`mailto:${LEGAL.email}`" class="mail">{{ LEGAL.email }}</a>
        </div>

        <nav aria-labelledby="foot-explorer">
          <h2 id="foot-explorer" class="col-title">{{ t('footer.explore') }}</h2>
          <ul>
            <li v-for="v in VUES" :key="v.vue"><NuxtLinkLocale :to="{ path: home, query: { vue: v.vue } }">{{ t(v.label) }}</NuxtLinkLocale></li>
          </ul>
        </nav>

        <nav aria-labelledby="foot-ressources">
          <h2 id="foot-ressources" class="col-title">{{ t('footer.resources') }}</h2>
          <ul>
            <li><NuxtLinkLocale to="/incidents">{{ t('nav.incidents') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/rapport">{{ t('nav.report') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/documentation">{{ t('nav.documentation') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/abonnement">{{ t('footer.emailAlerts') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/a-propos">{{ t('footer.about') }}</NuxtLinkLocale></li>
            <li><a :href="LEGAL.repo" target="_blank" rel="noopener">{{ t('footer.source') }}</a></li>
          </ul>
        </nav>

        <nav aria-labelledby="foot-legal">
          <h2 id="foot-legal" class="col-title">{{ t('footer.legal') }}</h2>
          <ul>
            <li><NuxtLinkLocale to="/mentions-legales">{{ t('footer.legalNotice') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/confidentialite">{{ t('footer.privacy') }}</NuxtLinkLocale></li>
            <li><NuxtLinkLocale to="/cgu">{{ t('footer.terms') }}</NuxtLinkLocale></li>
            <li><a :href="`mailto:${LEGAL.email}`">{{ t('footer.contact') }}</a></li>
          </ul>
        </nav>
      </div>

      <div class="bottom">
        <p>{{ t('footer.copyright', { year }) }}</p>
        <p>{{ t('footer.madeWith') }} <span class="heart">♥</span> {{ t('footer.by') }} <a href="https://www.tybbow.com" target="_blank" rel="noopener">Tybbow</a></p>
      </div>
    </div>
  </footer>

  <footer v-else class="simple">
    {{ t('footer.madeWith') }} <span class="heart">♥</span> {{ t('footer.by') }}
    <a href="https://www.tybbow.com" target="_blank" rel="noopener">Tybbow</a>
    · <NuxtLinkLocale to="/a-propos">{{ t('footer.about') }}</NuxtLinkLocale>
  </footer>
</template>

<style scoped>
.simple {
  padding: 20px var(--gutter); border-top: 1px solid var(--line); text-align: center;
  color: var(--ink-3); font-size: var(--step--1);
}
.simple a { color: var(--ink-2); }
.simple a:hover { color: var(--ink); }
.heart { color: var(--down); }

.full { border-top: 1px solid var(--line); padding: 48px 0 28px; color: var(--ink-3); font-size: var(--step--1); }
.cols { display: grid; grid-template-columns: minmax(240px, 1.6fr) repeat(3, minmax(120px, 1fr)); gap: 36px 40px; }
.brand { display: inline-flex; align-items: center; gap: 10px; text-decoration: none; color: var(--ink); font-family: var(--font-mono); font-weight: 600; font-size: var(--step-0); letter-spacing: -0.02em; }
.desc { margin: 14px 0 12px; max-width: 42ch; color: var(--ink-2); line-height: 1.6; text-wrap: pretty; }
.mail { color: var(--ink-2); }
.col-title { margin: 0 0 14px; font-family: var(--font-mono); font-size: var(--step--1); font-weight: 600; color: var(--ink); }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
.full a { color: var(--ink-2); text-decoration: none; }
.full a:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
.bottom {
  margin-top: 40px; padding-top: 20px; border-top: 1px solid var(--line-soft);
  display: flex; flex-wrap: wrap; justify-content: space-between; gap: 8px 24px;
}
.bottom p { margin: 0; }
.bottom a { text-decoration: underline; text-decoration-color: var(--line); } /* lien dans une phrase : souligné, pas seulement coloré */
.bottom a:hover { text-decoration-color: currentColor; }
@media (max-width: 900px) {
  .cols { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .about { grid-column: 1 / -1; }
}
@media (max-width: 520px) { .cols { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
