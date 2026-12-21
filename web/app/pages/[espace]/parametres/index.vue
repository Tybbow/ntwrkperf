<script setup lang="ts">
// Sommaire des paramètres : un bloc par thème, chaque réglage à un clic.
const route = useRoute()
const S = settingsLabels
const root = computed(() => `/${String(route.params.espace)}`)
useHead({ title: `${S.title} · Administration · ntwrkperf` })
</script>

<template>
  <div>
    <header class="head">
      <h1 class="headline">{{ S.title }}</h1>
      <p class="muted intro">{{ S.intro }}</p>
    </header>
    <div class="groups">
      <section v-for="g in settingsMenu" :key="g.id" class="group">
        <div class="top">
          <SettingsIcon :name="g.icon" class="ic" />
          <h2>{{ g.title }}</h2>
        </div>
        <ul>
          <li v-for="i in g.items" :key="i.slug">
            <NuxtLink :to="settingsPath(root, g, i)">
              <span class="lbl">{{ i.label }}</span>
              <span class="sum">{{ i.summary }}</span>
            </NuxtLink>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>

<style scoped>
.head { margin: 0 0 32px; }
.intro { margin: 10px 0 0; max-width: 70ch; text-wrap: pretty; }
/* Trois colonnes au plus (deux rangées de trois cartes), deux quand la largeur le permet, une sur petit écran. L'ordre du
   code est l'ordre de lecture, ligne par ligne, au clavier comme à l'écran. Les cartes gardent leur hauteur naturelle. */
.groups { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, max(300px, calc((100% - 40px) / 3))), 1fr)); gap: 20px; align-items: start; }
.group { background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); padding: 20px 22px 12px; }
.top { display: flex; align-items: center; gap: 14px; padding-bottom: 14px; border-bottom: 1px solid var(--line); }
.ic { color: var(--ink-2); flex: none; }
.top h2 { margin: 0; font-size: var(--step-1); font-weight: 600; }
.group ul { list-style: none; margin: 0; padding: 0; }
.group li + li { border-top: 1px solid var(--line-soft); }
.group a { display: grid; gap: 1px; padding: 11px 24px 11px 0; text-decoration: none; position: relative; }
.group a::after { content: ''; position: absolute; right: 6px; top: 50%; width: 6px; height: 6px; border-top: 1.5px solid var(--ink-3); border-right: 1.5px solid var(--ink-3); transform: translateY(-50%) rotate(45deg); transition: transform 150ms, border-color 150ms; }
.group a:hover .lbl { text-decoration: underline; text-underline-offset: 3px; }
.group a:hover::after { border-color: var(--ink); transform: translate(3px, -50%) rotate(45deg); }
.lbl { color: var(--ink); font-weight: 500; }
.sum { color: var(--ink-3); font-size: var(--step--1); }
</style>
