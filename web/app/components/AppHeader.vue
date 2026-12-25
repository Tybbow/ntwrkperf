<script setup lang="ts">
// Bandeau du haut : marque, onglets, période. La dernière mise à jour est dans la barre de gauche, et sur petit écran en tête de
// la page (voir layouts/default.vue). Sur téléphone : une ligne avec la marque, la cloche et « Menu » (onglets, langue, compte),
// puis une ligne avec l'affichage par domaine ou groupe et la période.
import type { Group, Overview } from '~/utils/types'

const { t } = useI18n()
const { carry } = useRange()
const { home, isPrivate, site } = useSite()
const { user, loaded, unavailable, loadUser, logout } = useUser()
const localePath = useLocalePath()
async function signOut() {
  if (await logout()) await navigateTo(localePath('/connexion'))
}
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
// Les onglets : les mêmes dans le bandeau et dans le menu des téléphones.
const links = computed(() => [
  { id: 'domaines', to: { path: home.value, query: carry.value }, label: t('nav.domains'), badge: 0 },
  { id: 'incidents', to: { path: '/incidents', query: carry.value }, label: t('nav.incidents'), badge: o.value?.open_incidents ?? 0 },
  { id: 'rapport', to: { path: '/rapport' }, label: t('nav.report'), badge: 0 },
  { id: 'doc', to: { path: '/documentation' }, label: t('nav.documentation'), badge: 0 },
])
</script>

<template>
  <header class="bar">
    <div class="inner">
      <NuxtLinkLocale to="/" class="brand" :aria-label="t('nav.homeLabel')">
        <PhaseMark />
        <span>ntwrkperf</span>
      </NuxtLinkLocale>
      <nav class="nav" :aria-label="t('nav.sections')">
        <NuxtLinkLocale v-for="l in links" :key="l.id" :to="l.to" :class="{ on: section === l.id }">
          {{ l.label }}
          <span v-if="l.badge" class="badge">{{ l.badge }}<span class="visually-hidden">{{ t('nav.openBadge') }}</span></span>
        </NuxtLinkLocale>
      </nav>
      <div class="tools">
        <div v-if="showDisplay" class="range" role="group" :aria-label="t('header.displayBy')">
          <button type="button" :aria-pressed="mode === 'domaines'" @click="setMode('domaines')">{{ t('nav.domains') }}</button>
          <button v-if="groups?.length || mode === 'groupes'" type="button" :aria-pressed="mode === 'groupes'" @click="setMode('groupes')">{{ t('header.groups') }}</button>
          <button v-if="user || mode === 'perso'" type="button" :aria-pressed="mode === 'perso'" @click="setMode('perso')">{{ t('header.mine') }}</button>
        </div>
        <RangeSelect v-if="section !== 'doc' && section !== 'rapport' && section !== 'abonnement' && section !== 'compte'" class="period" />
        <LangSwitcher class="wide-only" />
        <NotificationBell />
        <template v-if="site?.accounts">
          <UserMenu v-if="user" class="wide-only" />
          <!-- API muette (unavailable) : on ne sait pas si quelqu'un est connecté. L'inscription se propose sur la page de connexion.
               Tant que le compte n'est pas lu, le lien garde sa place sans s'afficher : on n'annonce pas « déconnecté » trop tôt. -->
          <NuxtLinkLocale v-else-if="!unavailable && !isPrivate" to="/connexion" class="account wide-only" :class="{ waiting: !loaded }">{{ t('acc.header.login') }}</NuxtLinkLocale>
        </template>
        <MobileMenu class="narrow-only" :label="t('nav.menu')" :close-label="t('nav.closeMenu')">
          <nav :aria-label="t('nav.sections')">
            <NuxtLinkLocale v-for="l in links" :key="l.id" :to="l.to" class="mm-link" :class="{ on: section === l.id }" :aria-current="section === l.id ? 'page' : undefined">
              {{ l.label }}
              <span v-if="l.badge" class="badge">{{ l.badge }}<span class="visually-hidden">{{ t('nav.openBadge') }}</span></span>
            </NuxtLinkLocale>
          </nav>
          <div class="mm-sep" />
          <LangSwitcher />
          <template v-if="site?.accounts">
            <div class="mm-sep" />
            <template v-if="user">
              <p class="mm-note">{{ user.email }}</p>
              <NuxtLinkLocale to="/mes-urls" class="mm-link">{{ t('acc.header.mine') }}</NuxtLinkLocale>
              <NuxtLinkLocale to="/mes-abonnements" class="mm-link">{{ t('subs.title') }}</NuxtLinkLocale>
              <NuxtLinkLocale to="/compte" class="mm-link">{{ t('acc.header.account') }}</NuxtLinkLocale>
              <button type="button" class="mm-link" @click="signOut">{{ t('acc.login.logout') }}</button>
            </template>
            <NuxtLinkLocale v-else-if="loaded && !unavailable && !isPrivate" to="/connexion" class="mm-link">{{ t('acc.header.login') }}</NuxtLinkLocale>
          </template>
        </MobileMenu>
      </div>
    </div>
  </header>
</template>

<style scoped>
.bar { position: sticky; top: 0; z-index: 10; background: var(--paper); border-bottom: 1px solid var(--line); }
.inner { display: flex; align-items: center; gap: 28px; min-height: 56px; flex-wrap: wrap; padding: 8px 18px; }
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
.tools { margin-left: auto; display: flex; align-items: center; gap: 16px; flex-wrap: wrap; }
.range { display: flex; border: 1px solid var(--line); border-radius: var(--radius); padding: 2px; background: var(--surface); }
.range button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-family: var(--font-mono);
  font-size: 0.75rem; padding: 4px 10px; border-radius: 4px; cursor: pointer; white-space: nowrap;
}
.range button:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.range button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.range button:hover:not([aria-pressed='true']) { color: var(--ink); }
.narrow-only { display: none; }
@media (max-width: 960px) {
  .inner { gap: 10px 18px; padding: 10px var(--gutter); }
  .brand { width: auto; }
  .tools { margin-left: 0; width: 100%; justify-content: space-between; }
}
.account { text-decoration: none; font: inherit; font-size: var(--step--1); cursor: pointer; color: var(--ink-2); background: none; border: 1px solid var(--line); border-radius: 6px; padding: 5px 10px; }
.account:hover { color: var(--ink); }
.account.waiting { visibility: hidden; }
/* Téléphone (et téléphone tourné) : marque, cloche et « Menu » sur une ligne. L'affichage et la période sur la suivante : côte à
   côte s'ils tiennent, sinon chacun sur toute la largeur. Aucun bouton ne reste seul au milieu d'une ligne. */
@media (max-width: 860px), (max-width: 960px) and (max-height: 500px) {
  .inner { position: relative; gap: 8px; padding: 6px var(--gutter) 8px; }
  .brand { margin-right: auto; min-height: 44px; }
  .nav, .tools .wide-only { display: none; }
  .tools { display: contents; }
  .narrow-only { display: block; }
  .tools > .bell, .tools > .mobile-menu { order: 1; }
  .inner::after { content: ''; order: 2; flex-basis: 100%; margin-top: -8px; }
  .range { order: 3; flex: 1000 1 auto; }
  .range button { flex: 1 1 auto; min-height: 38px; font-size: var(--step--1); }
  .tools > .period { order: 3; flex: 1 1 auto; }
  .period :deep(.trigger) { width: 100%; min-height: 44px; justify-content: center; }
}
/* Téléphone tourné : le bandeau défile avec la page, il mangerait le quart de l'écran. */
@media (max-height: 500px) and (max-width: 960px) { .bar { position: relative; } }
</style>
