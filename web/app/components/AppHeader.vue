<script setup lang="ts">
// Bandeau du haut : marque, onglets, période. La dernière mise à jour est dans la barre de gauche
// (ici seulement sur petit écran, où la barre de gauche est masquée).
import type { Group, Overview } from '~/utils/types'

const { t } = useI18n()
const { carry } = useRange()
const { home, isPrivate, site } = useSite()
const { user, unavailable, loadUser } = useUser()
onMounted(() => { if (site.value?.accounts) loadUser() }) // sans compte activé, personne n'a de session : rien à demander
const { data: o } = useApi<Overview>('/api/overview') // même donnée que la barre de gauche (relue par elle)

// Domaines, groupes ou mes sites : le sélecteur est sur la liste, à côté de la période, et seulement quand des groupes existent
// ou qu'un compte est connecté.
const { mode, setMode } = useDisplayMode()
// Lus pendant le rendu serveur, comme le compte : le bouton Groupes arrive en même temps que « Mes sites », sans saut.
const { data: groups } = useApi<Group[]>('/api/groups', { server: true })
const bare = useBarePath()
const onList = computed(() => bare.value === '/' || bare.value === '/domaines')
useMySpaces() // lit les espaces du compte : « Mes sites » filtre la liste sur eux
// Le choix déjà fait (adresse ou cookie) garde son bouton pendant que les groupes et le compte se chargent : pas de saut.
const showDisplay = computed(() => onList.value && ((groups.value?.length ?? 0) > 0 || !!user.value || mode.value !== 'domaines'))

// Pages du compte et de la connexion : aucun onglet n'est actif (« Domaines » ne l'est pas parce qu'on n'est pas sur la liste).
const ACCOUNT_PAGES = ['/mes-urls', '/mes-abonnements', '/compte', '/connexion', '/inscription', '/invitation', '/notifications']
const section = computed(() =>
  ACCOUNT_PAGES.some(p => bare.value.startsWith(p)) ? 'compte' : bare.value.startsWith('/incidents') ? 'incidents' : bare.value.startsWith('/documentation') ? 'doc'
    : bare.value.startsWith('/rapport') ? 'rapport' : bare.value.startsWith('/abonnement') ? 'abonnement' : 'domaines')
</script>

<template>
  <header class="bar">
    <div class="inner">
      <div class="lead">
        <NuxtLinkLocale to="/" class="brand" :aria-label="t('nav.homeLabel')">
          <PhaseMark />
          <span>ntwrkperf</span>
        </NuxtLinkLocale>
        <nav class="nav" :aria-label="t('nav.sections')">
          <NuxtLinkLocale :to="{ path: home, query: carry }" :class="{ on: section === 'domaines' }">{{ t('nav.domains') }}</NuxtLinkLocale>
          <NuxtLinkLocale :to="{ path: '/incidents', query: carry }" :class="{ on: section === 'incidents' }">
            {{ t('nav.incidents') }}
            <span v-if="o?.open_incidents" class="badge">{{ o.open_incidents }}<span class="visually-hidden">{{ t('nav.openBadge') }}</span></span>
          </NuxtLinkLocale>
          <NuxtLinkLocale to="/rapport" :class="{ on: section === 'rapport' }">{{ t('nav.report') }}</NuxtLinkLocale>
          <NuxtLinkLocale to="/documentation" :class="{ on: section === 'doc' }">{{ t('nav.documentation') }}</NuxtLinkLocale>
        </nav>
      </div>
      <!-- La période au milieu du bandeau : entre les onglets et les outils, qui se partagent également le reste. -->
      <RangeSelect v-if="section !== 'doc' && section !== 'rapport' && section !== 'abonnement' && section !== 'compte'" />
      <div class="tools">
        <div v-if="showDisplay" class="range" role="group" :aria-label="t('header.displayBy')">
          <button type="button" :aria-pressed="mode === 'domaines'" @click="setMode('domaines')">{{ t('nav.domains') }}</button>
          <button v-if="groups?.length || mode === 'groupes'" type="button" :aria-pressed="mode === 'groupes'" @click="setMode('groupes')">{{ t('header.groups') }}</button>
          <button v-if="user || mode === 'perso'" type="button" :aria-pressed="mode === 'perso'" @click="setMode('perso')">{{ t('header.mine') }}</button>
        </div>
        <LiveStatus class="live-small" />
        <LangSwitcher />
        <NotificationBell />
        <template v-if="site?.accounts">
          <UserMenu v-if="user" />
          <!-- API muette (unavailable) : on ne sait pas si quelqu'un est connecté. L'inscription se propose sur la page de connexion. -->
          <NuxtLinkLocale v-else-if="!unavailable && !isPrivate" to="/connexion" class="account">{{ t('acc.header.login') }}</NuxtLinkLocale>
        </template>
      </div>
    </div>
  </header>
</template>

<style scoped>
.bar { position: sticky; top: 0; z-index: 10; background: var(--paper); border-bottom: 1px solid var(--line); }
.inner { display: flex; align-items: center; gap: 16px; min-height: 56px; flex-wrap: wrap; padding: 8px 18px; }
/* Les deux côtés ont la même largeur tant que leur contenu y tient : la période est alors exactement au milieu. */
.lead { display: flex; align-items: center; gap: 28px; flex: 1 1 0; min-width: max-content; }
.brand {
  display: flex; align-items: center; gap: 10px; text-decoration: none; width: 184px;
  font-family: var(--font-mono); font-weight: 600; font-size: var(--step-0); letter-spacing: -0.02em;
}
.nav { display: flex; flex-wrap: wrap; gap: 4px; }
.nav a {
  display: flex; align-items: center; gap: 8px; padding: 6px 12px; border-radius: var(--radius);
  text-decoration: none; color: var(--ink-2); transition: background-color 150ms, color 150ms;
}
.nav a:hover { color: var(--ink); background: var(--surface); }
.nav a.on { color: var(--ink); background: var(--surface-2); box-shadow: inset 0 -2px 0 var(--ink); }
.badge { font-family: var(--font-mono); font-size: var(--step--1); font-weight: 600; color: var(--down); text-shadow: var(--glow-down); }
.tools { flex: 1 1 0; min-width: max-content; display: flex; align-items: center; justify-content: flex-end; gap: 16px; flex-wrap: wrap; }
.range { display: flex; border: 1px solid var(--line); border-radius: var(--radius); padding: 2px; background: var(--surface); }
.range button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-family: var(--font-mono);
  font-size: 0.75rem; padding: 4px 10px; border-radius: 4px; cursor: pointer; white-space: nowrap;
}
.range button:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.range button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.range button:hover:not([aria-pressed='true']) { color: var(--ink); }
.live-small { display: none; }
@media (max-width: 960px) {
  /* Sur un téléphone, rien n'est centré : la marque et les onglets, puis la période et les outils à la suite. */
  .inner { gap: 10px 16px; padding: 10px var(--gutter); justify-content: space-between; }
  .lead { flex: 0 0 100%; min-width: 0; flex-wrap: wrap; gap: 10px 18px; }
  .brand { width: auto; }
  .tools { display: contents; }
  .live-small { display: flex; } /* la barre de gauche est masquée : la mise à jour passe ici */
}
/* Écran moyen : la marque se resserre pour que tout tienne sur une ligne. */
@media (min-width: 961px) and (max-width: 1365px) {
  .lead { gap: 16px; }
  .brand { width: auto; }
}
/* Quand une ligne ne suffit plus : les onglets, puis la période au milieu de la seconde, à gauche des outils. */
@media (min-width: 961px) and (max-width: 1259px) {
  .inner:has(> .range-pick) .lead { order: -1; flex-basis: 100%; }
  .inner:has(> .range-pick)::before { content: ''; flex: 1 1 0; }
}
/* Quatre onglets sur un téléphone : on serre un peu les marges pour qu'ils tiennent sur une ligne. */
@media (max-width: 520px) {
  .nav { gap: 0; }
  .nav a { padding: 6px 8px; }
}
.account { text-decoration: none; font: inherit; font-size: var(--step--1); cursor: pointer; color: var(--ink-2); background: none; border: 1px solid var(--line); border-radius: 6px; padding: 5px 10px; }
.account:hover { color: var(--ink); }
</style>
