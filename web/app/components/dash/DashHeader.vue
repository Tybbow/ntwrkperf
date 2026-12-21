<script setup lang="ts">
// En-tête du tableau de bord : titre court, état de la collecte en une ligne, mode du site et actions. Trois instants distincts :
// la dernière mesure reçue, le dernier signal du service de collecte, et la dernière actualisation de l'écran. Une nouvelle
// réponse de l'API ne prouve pas qu'une nouvelle mesure est arrivée : l'état de la collecte vient du serveur.
const props = defineProps<{ loadedAt: number | null }>()
const { t } = useI18n()
const dash = inject(dashKey)!
const c = computed(() => dash.data.value?.collection)
const view = computed(() => collectionView(c.value))
const ago = (iso: string | null | undefined) => (iso ? fmtAgo(iso, dash.now.value) : '')
const siteLabel = computed(() => {
  const s = dash.data.value?.site
  return s ? t(s.private ? 'adm.dash.site.private' : s.presentation ? 'adm.dash.site.public' : 'adm.dash.site.internal') : ''
})
const screen = computed(() => (props.loadedAt ? fmtAgo(new Date(props.loadedAt).toISOString(), dash.now.value) : ''))
</script>

<template>
  <header class="head">
    <div class="line">
      <h1 class="title">{{ t('adm.dash.title') }}</h1>
      <NuxtLink prefetch-on="interaction" v-if="siteLabel" :to="settingsLink(dash.root.value, 'mode')" class="site" :title="t('adm.dash.site.change')" :aria-label="`${siteLabel}. ${t('adm.dash.site.change')}`">{{ siteLabel }}</NuxtLink>
    </div>
    <p class="state" :class="[view.tone, { loading: !c }]">
      <span class="dot" aria-hidden="true" />
      <strong>{{ t(c ? `adm.dash.coll.${view.headline}` : dash.failed.value.includes('collection') ? 'adm.dash.coll.unavailable' : 'adm.dash.coll.loading') }}</strong>
      <template v-if="c">
        <span class="sep" aria-hidden="true">·</span>
        <span>{{ c.last_check_at ? t('adm.dash.lastCheck', { ago: ago(c.last_check_at) }) : t('adm.dash.noCheck') }}</span>
        <span class="sep" aria-hidden="true">·</span>
        <span class="muted">{{ c.beat_at ? t('adm.dash.beat', { ago: ago(c.beat_at) }) : t('adm.dash.noBeat') }}</span>
      </template>
      <template v-if="screen">
        <span class="sep" aria-hidden="true">·</span>
        <span class="muted">{{ t('adm.dash.screen', { ago: screen }) }}</span>
      </template>
    </p>
    <div class="actions">
      <NuxtLink prefetch-on="interaction" :to="`${dash.root.value}/urls/nouvelle`" class="btn primary">{{ t('adm.dash.addUrl') }}</NuxtLink>
      <NuxtLink prefetch-on="interaction" :to="`${dash.root.value}/urls`" class="btn">{{ t('adm.dash.manageUrls') }}</NuxtLink>
      <NuxtLink prefetch-on="interaction" :to="`${dash.root.value}/groupes`" class="btn">{{ t('adm.dash.manageGroups') }}</NuxtLink>
    </div>
  </header>
</template>

<style scoped>
.head { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 24px; align-items: center; }
.line { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 14px; }
.title { margin: 0; font: 600 var(--step-3) var(--font-mono); letter-spacing: -0.02em; line-height: 1.15; }
.site { font-size: var(--step--1); color: var(--ink-2); padding: 1px 9px; border: 1px solid var(--line); border-radius: 999px; text-decoration: none; }
.site:hover { color: var(--ink); border-color: var(--ink-3); }
.state { grid-column: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 2px 8px; margin: 0; font-size: var(--step--1); color: var(--ink-2); }
.state strong { color: var(--ink); font-weight: 600; font-size: var(--step-0); }
.state .sep { color: var(--ink-3); }
.dot { width: 10px; height: 10px; border-radius: 50%; flex: none; background: var(--c, var(--ink-3)); }
.ok { --c: var(--up); }
.info { --c: var(--ink-3); }
.warn { --c: var(--degraded); }
.bad { --c: var(--down); }
.bad .dot { box-shadow: var(--glow-down); }
.warn .dot { box-shadow: var(--glow-degraded); }
.loading .dot { background: none; border: 2px dashed var(--ink-3); }
.actions { grid-column: 2; grid-row: 1 / span 2; display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
@media (max-width: 900px) { .head { grid-template-columns: minmax(0, 1fr); } .actions { grid-column: 1; grid-row: auto; justify-content: flex-start; } }
/* Téléphone : « Ajouter » sur toute la largeur, les deux autres à parts égales dessous. */
@media (max-width: 640px) { .actions { display: grid; grid-template-columns: 1fr 1fr; } .actions .btn { text-align: center; } .actions .primary { grid-column: 1 / -1; } }
</style>
