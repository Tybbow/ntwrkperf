<script setup lang="ts">
// Bandeau de l'espace d'administration : marque, menu, retour au site et déconnexion.
const L = adminLabels.nav
const route = useRoute()
const { logout } = useAdmin()

const root = computed(() => `/${String(route.params.espace)}`)
const items = computed(() => [
  { to: root.value, label: L.dashboard, exact: true },
  { to: `${root.value}/urls`, label: L.urls },
  { to: `${root.value}/groupes`, label: L.groups },
  { to: `${root.value}/parametres`, label: L.settings },
])
const isOn = (i: { to: string; exact?: boolean }) => (i.exact ? route.path === i.to : route.path === i.to || route.path.startsWith(`${i.to}/`))
</script>

<template>
  <header class="bar">
    <div class="inner">
      <NuxtLink :to="root" class="brand" :aria-label="`ntwrkperf, ${adminLabels.brand}`">
        <PhaseMark />
        <span>ntwrkperf</span>
        <span class="tag">{{ adminLabels.brand }}</span>
      </NuxtLink>
      <nav class="nav" :aria-label="L.menu">
        <NuxtLink v-for="i in items" :key="i.to" :to="i.to" :class="{ on: isOn(i) }" :aria-current="isOn(i) ? 'page' : undefined">{{ i.label }}</NuxtLink>
      </nav>
      <div class="tools">
        <LangSwitcher />
        <NuxtLinkLocale to="/" class="tool">{{ L.site }}</NuxtLinkLocale>
        <button type="button" class="tool" @click="logout">{{ L.logout }}</button>
      </div>
    </div>
  </header>
</template>

<style scoped>
.bar { position: sticky; top: 0; z-index: 10; background: var(--paper); border-bottom: 1px solid var(--line); }
.inner { display: flex; align-items: center; gap: 28px; min-height: 56px; flex-wrap: wrap; padding: 8px 18px; }
.brand {
  display: flex; align-items: center; gap: 10px; text-decoration: none;
  font-family: var(--font-mono); font-weight: 600; font-size: var(--step-0); letter-spacing: -0.02em;
}
.tag {
  padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px;
  font-family: var(--font); font-weight: 500; font-size: var(--step--1); letter-spacing: 0; color: var(--ink-2);
}
.nav { display: flex; gap: 4px; flex-wrap: wrap; }
.nav a {
  display: flex; align-items: center; padding: 6px 12px; border-radius: var(--radius);
  text-decoration: none; color: var(--ink-2); transition: background-color 150ms, color 150ms;
}
.nav a:hover { color: var(--ink); background: var(--surface); }
.nav a.on { color: var(--ink); background: var(--surface-2); box-shadow: inset 0 -2px 0 var(--ink); }
.tools { margin-left: auto; display: flex; align-items: center; gap: 4px; }
.tool {
  font: inherit; font-size: var(--step--1); color: var(--ink-2); background: none; border: 0; cursor: pointer;
  padding: 6px 12px; border-radius: var(--radius); text-decoration: none; transition: background-color 150ms, color 150ms;
}
.tool:hover { color: var(--ink); background: var(--surface); }
/* Sous 1100 px : marque et outils sur la première rangée, menu sur la seconde (il défile plutôt que de passer à la ligne). */
@media (max-width: 1100px) {
  .inner { gap: 6px 12px; padding: 8px var(--gutter); }
  .nav { order: 3; width: 100%; flex-wrap: nowrap; overflow-x: auto; scrollbar-width: none; }
  .nav a { white-space: nowrap; padding: 6px 10px; }
  .tool { padding: 6px 8px; white-space: nowrap; }
}
/* Téléphone : l'en-tête défile avec la page (il ne mange plus l'écran) et le menu passe à la ligne, rien n'est coupé. */
@media (max-width: 560px) {
  .bar { position: static; }
  .inner { column-gap: 4px; }
  .brand > span { display: none; }
  .nav { flex-wrap: wrap; gap: 2px; overflow: visible; }
  .nav a { padding: 6px 8px; font-size: var(--step--1); }
  .tool { padding: 6px 4px; }
}
</style>
