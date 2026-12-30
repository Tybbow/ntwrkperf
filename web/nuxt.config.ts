import { DEFAULT_LOCALE, LOCALES } from './shared/locales'

// https://nuxt.com/docs/api/configuration/nuxt-config
export default defineNuxtConfig({
  compatibilityDate: '2026-11-01',
  modules: ['@nuxtjs/i18n'],
  i18n: {
    // Langue dans l'adresse (/fr/, /en/…) pour le site public. L'administration (adresse secrète) et l'API n'ont pas de
    // préfixe. Les adresses sans langue sont redirigées par server/middleware/lang.ts, qui connaît la langue par défaut
    // réglée dans l'administration.
    strategy: 'prefix',
    defaultLocale: DEFAULT_LOCALE,
    locales: LOCALES.map(l => ({ ...l, file: `${l.code}.json` })),
    // Le module ne devine rien et n'écrit pas le cookie : les adresses sans langue sont redirigées par le serveur, et le
    // cookie est écrit seulement quand le visiteur choisit une langue (LangSwitcher), jamais en passant sur une page.
    detectBrowserLanguage: false,
  },
  devtools: { enabled: false },
  // Le serveur est lancé sans --enable-source-maps : ces fichiers ne lui servent pas, et la documentation les rendait coûteux en
  // mémoire pendant la construction (docs/documentation/passation.md).
  $production: { sourcemap: { server: false } },
  css: ['~/assets/css/main.css'],
  vite: {
    optimizeDeps: {
      include: ['echarts/charts', 'echarts/components', 'echarts/core', 'echarts/renderers', 'vue-echarts'],
    },
  },
  runtimeConfig: {
    // Côté serveur uniquement : jamais envoyé au navigateur.
    // Surchargés par NUXT_API_BASE, NUXT_API_KEY, NUXT_ADMIN_PATH et NUXT_ADMIN_PASSWORD.
    apiBase: 'http://localhost:8080',
    apiKey: '',
    adminPath: '', // adresse secrète de l'espace d'administration (ADMIN_PATH) : jamais dans une page publique
    adminPassword: '', // mot de passe de l'espace d'administration (ADMIN_PASSWORD)
    public: {
      siteUrl: '', // adresse publique du site (PUBLIC_URL) : balises SEO, robots.txt, sitemap.xml
    },
  },
  app: {
    head: {
      title: 'ntwrkperf',
      link: [
        { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
        // Police principale préchargée (latin) ; les fichiers sont dans public/fonts.
        { rel: 'preload', href: '/fonts/ibm-plex-sans-latin.woff2', as: 'font', type: 'font/woff2', crossorigin: '' },
      ],
    },
  },
})
