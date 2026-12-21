<script setup lang="ts">
// Paramètres : le menu de tous les thèmes à gauche, la page de réglages choisie au centre. Sur la page d'accueil des
// paramètres (le sommaire), le menu de gauche n'est pas affiché : le sommaire le remplace.
const route = useRoute()
const S = settingsLabels
const root = computed(() => `/${String(route.params.espace)}`)
// Petit écran : le menu est replié (un en-tête indique la page ouverte) et se referme après chaque choix.
const menuOpen = ref(true)
const small = ref(false)
onMounted(() => {
  const mq = window.matchMedia('(max-width: 900px)')
  const apply = () => { small.value = mq.matches; menuOpen.value = !mq.matches }
  apply()
  mq.addEventListener('change', apply)
  onBeforeUnmount(() => mq.removeEventListener('change', apply))
})
watch(() => route.path, () => { if (small.value) menuOpen.value = false })
const current = computed(() => {
  for (const g of settingsMenu) for (const i of g.items) if (route.path === settingsPath(root.value, g, i)) return i.label
  return S.title
})
const onIndex = computed(() => route.path.replace(/\/$/, '') === `${root.value}/parametres`)
// Le menu défile dans sa propre zone (hauteur de l'écran) : l'entrée de la page ouverte y est ramenée en vue, sans faire
// défiler la page (les cartes Accès et sécurité et Exploitation sont en bas d'un menu de 23 entrées).
const side = ref<HTMLElement>()
function revealActive() {
  const box = side.value
  const el = box?.querySelector<HTMLElement>('a.on')
  if (!box || !el || box.scrollHeight <= box.clientHeight) return
  const top = el.offsetTop
  if (top < box.scrollTop || top + el.offsetHeight > box.scrollTop + box.clientHeight) box.scrollTop = Math.max(0, top - box.clientHeight / 3)
}
onMounted(() => nextTick(revealActive))
watch(() => route.path, () => nextTick(revealActive))
</script>

<template>
  <div class="set" :class="{ full: onIndex }">
    <BackLink v-if="!onIndex && small" :to="`${root}/parametres`" :label="S.all" />
    <details v-if="!onIndex" class="menu" :open="menuOpen" @toggle="menuOpen = ($event.target as HTMLDetailsElement).open">
    <summary><span>{{ S.menu }} <span class="muted">· {{ current }}</span></span></summary>
    <nav ref="side" class="side" :aria-label="S.menu">
      <NuxtLink :to="`${root}/parametres`" class="all" exact-active-class="">{{ S.all }}</NuxtLink>
      <section v-for="g in settingsMenu" :key="g.id" class="grp">
        <h2><SettingsIcon :name="g.icon" class="ic" />{{ g.title }}</h2>
        <ul>
          <li v-for="i in g.items" :key="i.slug">
            <NuxtLink :to="settingsPath(root, g, i)" active-class="on">{{ i.label }}</NuxtLink>
          </li>
        </ul>
      </section>
    </nav>
    </details>
    <div class="content"><NuxtPage /></div>
  </div>
</template>

<style scoped>
.set { display: grid; grid-template-columns: 230px minmax(0, 1fr); gap: 44px; align-items: start; }
.set.full { grid-template-columns: minmax(0, 1fr); }
.content { min-width: 0; }
.menu > summary { display: none; }
.side { position: sticky; /* repère des offsetTop de revealActive */ top: calc(var(--admin-bar) + 19px); display: grid; gap: 22px; max-height: calc(100vh - var(--admin-bar) - 39px); overflow-y: auto; padding-right: 4px; }
.all { font-size: var(--step--1); color: var(--ink-2); text-decoration: none; }
.all:hover { color: var(--ink); text-decoration: underline; text-underline-offset: 3px; }
.grp h2 { display: flex; align-items: center; gap: 8px; margin: 0 0 6px; font-size: var(--step--1); font-weight: 600; color: var(--ink-2); letter-spacing: 0.02em; }
.ic { width: 18px; height: 18px; flex: none; }
.grp ul { list-style: none; margin: 0; padding: 0; display: grid; }
.grp a {
  display: block; padding: 7px 12px; border-left: 2px solid var(--line); color: var(--ink-2); text-decoration: none;
  transition: background-color 150ms, color 150ms, border-color 150ms;
}
.grp a:hover { color: var(--ink); background: var(--surface); }
.grp a.on { color: var(--ink); background: var(--surface-2); border-left-color: var(--ink); font-weight: 600; }
@media (max-width: 900px) {
  .set { grid-template-columns: minmax(0, 1fr); gap: 24px; }
  .menu { border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
  .set > :deep(.back) { margin: 0 0 -16px; }
  .menu > summary { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 16px; cursor: pointer; font-weight: 600; list-style: none; }
  .menu > summary::-webkit-details-marker { display: none; }
  .menu > summary::after { content: ''; flex: none; width: 7px; height: 7px; border-right: 1.5px solid var(--ink-2); border-bottom: 1.5px solid var(--ink-2); transform: translateY(-2px) rotate(45deg); }
  .menu[open] > summary::after { transform: translateY(2px) rotate(-135deg); }
  .menu[open] > summary { border-bottom: 1px solid var(--line); }
  .side { position: static; max-height: none; padding: 16px; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); }
  .all { grid-column: 1 / -1; }
}
</style>
