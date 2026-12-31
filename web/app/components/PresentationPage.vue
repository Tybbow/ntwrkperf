<script setup lang="ts">
// Page de présentation du site (mode public) : ce que fait l'outil, montré avec ses propres composants.
// Rendue sur le serveur, avec ses balises SEO : titre, description, Open Graph, adresse canonique et données structurées.
const { t, locale, localeProperties } = useI18n()
const localePath = useLocalePath()
const { site, home } = useSite()

// ---- référencement ----
const TITLE = computed(() => t('pres.seoTitle'))
const DESCRIPTION = computed(() => t('pres.seoDescription'))

// Les textes de la page viennent des fichiers de langue : chaque liste est lue à l'affichage, dans la langue de la page.
const ADMIN = computed(() => ['mon', 'not', 'site', 'data', 'sec', 'ops'].map(k => ({ t: t(`pres.adm.${k}T`), d: t(`pres.adm.${k}D`) })))
const FAQ = computed(() => [1, 2, 3, 4, 5, 6, 7].map(n => ({ q: t(`pres.faq.${n}.q`), a: t(`pres.faq.${n}.a`) })))

// Adresse absolue pour les balises canonical et Open Graph : PUBLIC_URL, sauf adresse locale.
// La configuration est lue ici, au démarrage du composant : les balises <head> sont évaluées plus tard, hors du contexte de Nuxt.
const config = useRuntimeConfig()
const origin = computed(() => {
  const u = String(config.public.siteUrl ?? '').trim().replace(/\/+$/, '')
  return /^https?:\/\//.test(u) && !/localhost|127\.0\.0\.1/.test(u) ? u : ''
})
const abs = (path: string) => (origin.value ? `${origin.value}${path}` : undefined)
const selfUrl = () => abs(localePath('/'))
const colon = computed(() => (locale.value === 'fr' ? '\u00a0: ' : ': ')) // typographie : « Panne : » en français, « Outage: » ailleurs

useSeoMeta({
  title: () => TITLE.value,
  description: () => DESCRIPTION.value,
  ogTitle: () => TITLE.value,
  ogDescription: () => DESCRIPTION.value,
  ogType: 'website',
  ogSiteName: 'ntwrkperf',
  ogLocale: () => localeProperties.value.language?.replace('-', '_'),
  ogUrl: selfUrl,
  ogImage: () => abs('/og.png'),
  ogImageAlt: () => t('pres.imageAlt'),
  twitterCard: 'summary_large_image',
  twitterTitle: () => TITLE.value,
  twitterDescription: () => DESCRIPTION.value,
  twitterImage: () => abs('/og.png'),
})
useHead(() => ({
  link: origin.value ? [{ rel: 'canonical', href: selfUrl()! }] : [],
  script: [{
    type: 'application/ld+json',
    innerHTML: JSON.stringify({
      '@context': 'https://schema.org',
      '@graph': [
        { '@type': 'WebSite', name: 'ntwrkperf', inLanguage: locale.value, ...(origin.value ? { url: origin.value } : {}) },
        {
          '@type': 'SoftwareApplication', name: 'ntwrkperf', applicationCategory: 'DeveloperApplication',
          operatingSystem: 'Web, Docker', description: DESCRIPTION.value, license: 'https://www.gnu.org/licenses/agpl-3.0.html',
          ...(origin.value ? { url: origin.value } : {}),
        },
        {
          '@type': 'FAQPage',
          mainEntity: FAQ.value.map(f => ({ '@type': 'Question', name: f.q, acceptedAnswer: { '@type': 'Answer', text: f.a } })),
        },
      ],
    }),
  }],
}))

// ---- contenu ----
const PHASE_ROWS = computed(() => ([
  { n: 1, key: 'dns', name: 'DNS', what: t('pres.phaseDns'), slow: t('pres.phaseDnsSlow') },
  { n: 2, key: 'connect', name: t('phase.connect.label'), what: t('pres.phaseConnect'), slow: t('pres.phaseConnectSlow') },
  { n: 3, key: 'tls', name: 'TLS', what: t('pres.phaseTls'), slow: t('pres.phaseTlsSlow') },
  { n: 4, key: 'ttfb', name: 'TTFB', what: t('pres.phaseTtfb'), slow: t('pres.phaseTtfbSlow') },
  { n: 5, key: 'download', name: t('phase.download.label'), what: t('pres.phaseDownload'), slow: t('pres.phaseDownloadSlow') },
]))

const DOWNTIME = computed(() => ['uptime', 'out', 'cause', 'slow', 'hist', 'alerts'].map(k => ({ t: t(`pres.dt.${k}T`), d: t(`pres.dt.${k}D`) })))

// Barres d'historique d'exemple (72 tranches, synthétiques) : une panne en cours (les 8 dernières tranches, soit 64 / 72
// = 88,9 % de disponibilité) et une série de lenteurs.
const STRIP_DOWN = Array.from({ length: 72 }, (_, i) => (i >= 64 ? 'down' : i === 31 || i === 32 ? 'degraded' : 'up'))
const STRIP_SLOW = Array.from({ length: 72 }, (_, i) => (i >= 61 ? 'degraded' : 'up'))

const BENEFITS = computed(() => ['one', 'data', 'names', 'admin', 'noPres', 'mail'].map(k => ({ t: t(`pres.b.${k}T`), d: t(`pres.b.${k}D`) })))
</script>

<template>
  <article class="pres">
    <!-- ---------------------------------------------------------------- -->
    <section class="opener">
      <div class="wrap open-grid">
        <div class="open-text">
          <h1>{{ fr(t('pres.h1')) }}</h1>
          <p class="lead">{{ fr(t('pres.lead')) }}</p>
          <div class="cta">
            <NuxtLinkLocale :to="home" class="btn primary big">{{ t('pres.viewDashboard') }}</NuxtLinkLocale>
            <a href="#interne" class="btn big">{{ fr(t('pres.internalCta')) }}</a>
          </div>
          <p v-if="site && site.monitors > 0" class="live">
            {{ t('pres.live', { urls: t('dom.nUrls', { n: site.monitors }, site.monitors), domains: t('dom.nDomains', { n: site.domains }, site.domains), checks: fmtInt(site.checks) }) }}
          </p>
        </div>
        <LandingTrace class="demo" />
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="mesure" class="sec">
      <div class="wrap split">
        <div class="intro">
          <h2>{{ t('pres.phasesTitle') }}</h2>
          <p>{{ t('pres.phasesP1') }}</p>
          <p>{{ t('pres.phasesP2') }}</p>
        </div>
        <ol class="phases">
          <li v-for="p in PHASE_ROWS" :key="p.key">
            <span class="name"><span class="n num">{{ p.n }}</span><span class="sw" :style="{ background: `var(--phase-${p.key})` }" aria-hidden="true" />{{ p.name }}</span>
            <span class="what">{{ fr(p.what) }}</span>
            <span class="slow"><span class="lbl">{{ fr(t('pres.whenLong')) }} </span>{{ fr(p.slow) }}</span>
          </li>
        </ol>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="pannes" class="sec">
      <div class="wrap">
        <div class="split">
          <div class="intro">
            <h2>{{ t('pres.outTitle') }}</h2>
            <p>{{ t('pres.outIntro') }}</p>
          </div>
          <div class="cards">
            <figure class="incident">
              <div class="inc-head">
                <p class="dom">{{ t('pres.exampleDomain') }}</p>
                <StatusDot status="down" label />
              </div>
              <div class="strip" role="img" :aria-label="t('pres.stripDown')">
                <span v-for="(s, i) in STRIP_DOWN" :key="i" :class="s" />
              </div>
              <div class="inc-foot"><span>{{ t('pres.ago24') }}</span><span>{{ t('pres.nowShort') }}</span></div>
              <p class="cause"><strong class="down-t">{{ t('pres.outageWord') }}</strong>{{ colon }}{{ t('pres.causeDown') }}</p>
              <p class="meta muted">{{ t('pres.metaDown') }}</p>
              <figcaption class="tag">{{ t('pres.tagDown') }}</figcaption>
            </figure>
            <figure class="incident">
              <div class="inc-head">
                <p class="dom">{{ t('pres.exampleApi') }}</p>
                <StatusDot status="degraded" label />
              </div>
              <div class="strip" role="img" :aria-label="t('pres.stripSlow')">
                <span v-for="(s, i) in STRIP_SLOW" :key="i" :class="s" />
              </div>
              <div class="inc-foot"><span>{{ t('pres.ago24') }}</span><span>{{ t('pres.nowShort') }}</span></div>
              <p class="cause"><strong class="slow-t">{{ t('pres.slownessWord') }}</strong>{{ colon }}{{ t('pres.causeSlow') }}</p>
              <p class="meta muted">{{ t('pres.metaSlow') }}</p>
              <figcaption class="tag">{{ t('pres.tagSlow') }}</figcaption>
            </figure>
          </div>
        </div>
        <dl class="ruled">
          <div v-for="d in DOWNTIME" :key="d.t">
            <dt>{{ d.t }}</dt>
            <dd>{{ fr(d.d) }}</dd>
          </div>
        </dl>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="vues" class="sec">
      <div class="wrap">
        <h2 class="solo">{{ t('pres.viewsTitle') }}</h2>
        <p class="solo-p">{{ t('pres.viewsIntro') }}</p>
        <LandingViews />
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="alertes" class="sec">
      <div class="wrap split flip">
        <div class="intro">
          <h2>{{ t('pres.alertsTitle') }}</h2>
          <p>{{ t('pres.alertsP') }}</p>
          <ul class="plain">
            <li>{{ t('pres.alertsL1') }}</li>
            <li>{{ t('pres.alertsL2') }}</li>
            <li>{{ t('pres.alertsL3') }}</li>
          </ul>
        </div>
        <div class="mails">
          <figure>
            <figcaption>{{ t('pres.mailDownCap') }}</figcaption>
            <pre tabindex="0"><code>{{ t('pres.mailDown') }}</code></pre>
          </figure>
          <figure>
            <figcaption>{{ t('pres.mailUpCap') }}</figcaption>
            <pre tabindex="0"><code>{{ t('pres.mailUp') }}</code></pre>
          </figure>
          <p class="tag">{{ t('pres.mailTag') }}</p>
        </div>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="admin" class="sec">
      <div class="wrap">
        <h2 class="solo">{{ t('pres.adminTitle') }}</h2>
        <p class="solo-p">{{ t('pres.adminIntro') }}</p>
        <figure class="admin-shot" tabindex="0">
          <img :src="`/captures/${locale}/parametres.webp`" width="1440" height="1194" loading="lazy" decoding="async"
               :alt="fr(t('pres.adminShotAlt'))">
        </figure>
        <dl class="ruled">
          <div v-for="a in ADMIN" :key="a.t">
            <dt>{{ a.t }}</dt>
            <dd>{{ fr(a.d) }}</dd>
          </div>
        </dl>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="interne" class="sec">
      <div class="wrap">
        <h2 class="solo">{{ t('pres.inTitle') }}</h2>
        <p class="solo-p">{{ t('pres.inIntro') }}</p>
        <dl class="ruled first">
          <div v-for="b in BENEFITS" :key="b.t">
            <dt>{{ b.t }}</dt>
            <dd>{{ fr(b.d) }}</dd>
          </div>
        </dl>
        <pre class="install" tabindex="0" :aria-label="t('pres.installLabel')"><code>git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
./install.sh             <span class="c">{{ t('pres.installComment') }}</span></code></pre>
        <div class="cta">
          <NuxtLinkLocale to="/documentation" class="btn primary big">{{ t('pres.readDocs') }}</NuxtLinkLocale>
          <a href="https://github.com/Tybbow/ntwrkperf" target="_blank" rel="noopener" class="btn big">{{ t('pres.sourceGithub') }}</a>
        </div>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section id="faq" class="sec">
      <div class="wrap narrow">
        <h2 class="solo">{{ t('pres.faqTitle') }}</h2>
        <div class="faq">
          <details v-for="f in FAQ" :key="f.q">
            <summary>{{ fr(f.q) }}</summary>
            <p>{{ fr(f.a) }}</p>
          </details>
        </div>
      </div>
    </section>

    <!-- ---------------------------------------------------------------- -->
    <section class="close">
      <div class="wrap">
        <h2>{{ t('pres.closeTitle') }}</h2>
        <p>{{ t('pres.closeText') }}</p>
        <div class="cta">
          <NuxtLinkLocale :to="home" class="btn primary big">{{ t('pres.viewDashboard') }}</NuxtLinkLocale>
          <NuxtLinkLocale to="/documentation" class="btn big">{{ t('pres.readDocs') }}</NuxtLinkLocale>
        </div>
      </div>
    </section>
  </article>
</template>

<style scoped>
.pres { --space: clamp(56px, 6vw, 96px); }
h1, h2 { font-family: var(--font-mono); font-weight: 600; letter-spacing: -0.03em; text-wrap: balance; }
.btn.big { padding: 12px 22px; font-size: var(--step-0); }
.cta { display: flex; flex-wrap: wrap; gap: 12px; }
.tag { margin: 0; font-size: var(--step--1); color: var(--ink-3); }

/* ---- premier écran ---- */
.opener { padding: clamp(40px, 5vw, 72px) 0 var(--space); }
/* Le texte et la démonstration se lisent ensemble dans le premier écran. Sous 1100 px, l'un sous l'autre. */
.open-grid { display: grid; grid-template-columns: minmax(0, 1fr); gap: clamp(36px, 5vw, 56px); align-items: center; }
@media (min-width: 1100px) { .open-grid { grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); gap: clamp(40px, 4vw, 64px); } }
/* Sur un grand écran, le premier écran remplit la hauteur : le texte et la démonstration se centrent dedans. */
@media (min-width: 1100px) and (min-height: 760px) {
  .opener { min-height: calc(100svh - 60px); display: flex; align-items: center; }
  .opener .wrap { width: 100%; }
}
.opener h1 { margin: 0; max-width: 20ch; font-size: clamp(1.9rem, 3.3vw, 2.85rem); line-height: 1.08; }
.lead { margin: 24px 0 0; max-width: 56ch; font-size: var(--step-1); color: var(--ink-2); line-height: 1.55; text-wrap: pretty; }
.opener .cta { margin-top: 32px; }
.live { margin: 20px 0 0; font-size: var(--step--1); color: var(--ink-3); }
/* Téléphone : la démonstration doit se voir dès le premier écran, donc le haut de page se resserre. */
@media (max-width: 640px) {
  .opener { padding-top: 24px; }
  .open-grid { gap: 28px; }
  .lead { margin-top: 16px; font-size: var(--step-0); }
  .opener .cta { margin-top: 22px; }
  .btn.big { padding: 10px 18px; }
  .live { display: none; }
}

/* ---- sections ---- */
.sec { padding: var(--space) 0; border-top: 1px solid var(--line); scroll-margin-top: 60px; }
.split { display: grid; grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); gap: 48px clamp(40px, 6vw, 96px); align-items: start; }
.intro h2, .solo { margin: 0; font-size: clamp(1.5rem, 2.6vw, 2.125rem); line-height: 1.15; }
.intro p { margin: 18px 0 0; max-width: 56ch; color: var(--ink-2); text-wrap: pretty; }
.solo-p { margin: 18px 0 40px; max-width: 66ch; color: var(--ink-2); text-wrap: pretty; }
/* Les sections alternent : l'objet à droite, puis à gauche. */
.flip { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); }
.flip .intro { order: 2; }
.flip .mails { order: 1; }
@media (max-width: 960px) {
  .split, .flip { grid-template-columns: minmax(0, 1fr); }
  .flip .intro, .flip .mails { order: 0; }
}

/* Les cinq phases : une séquence, donc numérotée. */
.phases { list-style: none; margin: 0; padding: 0; display: grid; }
.phases li {
  display: grid; grid-template-columns: 11rem minmax(0, 1fr) minmax(0, 1.1fr); gap: 4px 24px; padding: 18px 0;
  border-top: 1px solid var(--line-soft);
}
.phases li:last-child { border-bottom: 1px solid var(--line-soft); }
.name { display: flex; align-items: center; gap: 10px; font-family: var(--font-mono); font-weight: 600; }
.n { color: var(--ink-3); font-weight: 500; width: 1ch; }
.sw { width: 22px; height: 10px; border-radius: 2px; flex: none; }
.what { color: var(--ink); }
.slow { color: var(--ink-2); }
.lbl { display: none; color: var(--ink-3); }
@media (max-width: 760px) {
  .phases li { grid-template-columns: minmax(0, 1fr); }
  .lbl { display: inline; }
}

/* Uptime et downtime. */
.cards { display: grid; gap: 20px; }
.incident {
  margin: 0; padding: 22px 26px; display: grid; gap: 14px; background: var(--surface);
  border: 1px solid var(--line); border-radius: 10px;
}
.inc-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.dom { margin: 0; font-family: var(--font-mono); font-weight: 600; font-size: var(--step-1); }
.strip { display: flex; gap: 2px; height: 30px; }
.strip span { flex: 1 1 0; min-width: 0; border-radius: 1px; background: var(--up-bar); }
.strip .degraded { background: var(--degraded); }
.strip .down { background: var(--down); box-shadow: 0 0 6px rgb(255 93 93 / 0.45); }
.inc-foot { display: flex; justify-content: space-between; margin-top: -6px; font-size: var(--step--1); color: var(--ink-3); }
.cause { margin: 0; color: var(--ink); }
.down-t { color: var(--down); }
.slow-t { color: var(--degraded); }
.meta { margin: -6px 0 0; font-size: var(--step--1); }

/* Listes à filets : les points de la page « Pannes » et les atouts de « En interne ». */
.ruled { margin: clamp(40px, 5vw, 64px) 0 0; display: grid; grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); gap: 0 clamp(40px, 6vw, 96px); }
.ruled div { padding: 18px 0; border-top: 1px solid var(--line-soft); }
.ruled dt { font-weight: 600; }
.ruled dd { margin: 4px 0 0; color: var(--ink-2); text-wrap: pretty; }
@media (max-width: 960px) { .ruled { grid-template-columns: minmax(0, 1fr); } }

/* Administration. */
.admin-shot { margin: 0; overflow-x: auto; border-radius: 10px; } /* sur téléphone : largeur lisible, défilement de côté */
.admin-shot img { display: block; width: 100%; min-width: 860px; height: auto; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); }
#admin .ruled { margin-top: 32px; }

/* Alertes. */
.plain { margin: 20px 0 0; padding-left: 1.1em; color: var(--ink-2); display: grid; gap: 6px; max-width: 56ch; }
.mails { display: grid; gap: 22px; }
.mails figure { margin: 0; display: grid; gap: 8px; }
.mails figcaption { font-size: var(--step--1); color: var(--ink-2); }
.mails pre {
  margin: 0; padding: 18px 20px; overflow-x: auto; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  font-family: var(--font-mono); font-size: var(--step--1); line-height: 1.7; color: var(--ink);
}

@media (max-width: 640px) {
  .mails pre, .install { white-space: pre-wrap; overflow-wrap: anywhere; }
}

/* En interne. */
.ruled.first { margin-top: 0; margin-bottom: 40px; }
.install { margin: 0 0 40px; padding: 18px 22px; max-width: 760px; overflow-x: auto; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); font-family: var(--font-mono); font-size: var(--step--1); line-height: 1.8; color: var(--ink); }
.install .c { color: var(--ink-3); }

/* Questions fréquentes. */
.narrow { max-width: 820px; }
.faq { margin-top: 32px; border-bottom: 1px solid var(--line-soft); }
.faq details { border-top: 1px solid var(--line-soft); }
.faq summary { position: relative; padding: 18px 40px 18px 0; cursor: pointer; list-style: none; font-weight: 600; }
.faq summary::-webkit-details-marker { display: none; }
.faq summary::after {
  content: ''; position: absolute; right: 6px; top: 24px; width: 8px; height: 8px;
  border-right: 2px solid var(--ink-2); border-bottom: 2px solid var(--ink-2); transform: rotate(45deg); transition: transform 150ms;
}
.faq details[open] summary::after { transform: rotate(-135deg); top: 28px; }
.faq summary:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
.faq p { margin: 0 0 20px; max-width: 64ch; color: var(--ink-2); text-wrap: pretty; }

/* Pour finir. */
.close { padding: var(--space) 0; border-top: 1px solid var(--line); }
.close h2 { margin: 0; font-size: clamp(1.75rem, 3.4vw, 2.75rem); line-height: 1.1; max-width: 22ch; }
.close p { margin: 16px 0 28px; max-width: 56ch; color: var(--ink-2); }
</style>
