<script setup lang="ts">
// Les vues de l'application, en captures réelles : un onglet par vue, navigable au clavier (flèches gauche et droite).
const { t, locale } = useI18n()
// Les textes viennent des fichiers de langue (pres.view.<id>.alt et .text). Les captures sont celles de l'interface dans la langue
// de la page : web/public/captures/<langue>/<vue>.webp (scripts/captures/captures.sh).
const VIEWS = [
  { id: 'liste', label: 'footer.viewList' },
  { id: 'ruche', label: 'footer.viewHoneycomb' },
  { id: 'favicons', label: 'footer.viewFavicons' },
] as const

const current = ref<(typeof VIEWS)[number]['id']>('liste')
const tabs = ref<HTMLElement[]>([])

function onKey(e: KeyboardEvent, i: number) {
  const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0
  if (!step) return
  e.preventDefault()
  const next = (i + step + VIEWS.length) % VIEWS.length
  current.value = VIEWS[next]!.id
  tabs.value[next]?.focus()
}
</script>

<template>
  <div class="views">
    <div class="tablist" role="tablist" :aria-label="t('pres.viewsLabel')">
      <button
        v-for="(v, i) in VIEWS" :id="`tab-${v.id}`" :key="v.id" :ref="(el) => { if (el) tabs[i] = el as HTMLElement }"
        type="button" role="tab" :aria-selected="current === v.id" :aria-controls="`panel-${v.id}`" :tabindex="current === v.id ? 0 : -1"
        @click="current = v.id" @keydown="onKey($event, i)"
      >{{ t(v.label) }}</button>
    </div>
    <div
      v-for="v in VIEWS" v-show="current === v.id" :id="`panel-${v.id}`" :key="v.id" class="panel"
      role="tabpanel" :aria-labelledby="`tab-${v.id}`"
    >
      <p class="what">{{ fr(t(`pres.view.${v.id}.text`)) }}</p>
      <div class="shot">
        <img :src="`/captures/${locale}/${v.id}.webp`" :alt="fr(t(`pres.view.${v.id}.alt`))" width="1440" height="900" loading="lazy" decoding="async">
      </div>
    </div>
  </div>
</template>

<style scoped>
.tablist { display: inline-flex; gap: 2px; padding: 2px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.tablist button {
  border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1);
  padding: 7px 18px; border-radius: 4px; cursor: pointer; transition: color 150ms, background-color 150ms;
}
.tablist button:hover:not([aria-selected='true']) { color: var(--ink); }
.tablist button[aria-selected='true'] { background: var(--ink); color: var(--paper); font-weight: 600; }
.tablist button:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.panel { margin-top: 20px; }
.what { margin: 0 0 20px; max-width: 66ch; color: var(--ink-2); text-wrap: pretty; }
/* Sur téléphone, la capture garde une largeur lisible et se fait défiler de côté au lieu d'être réduite à 3 px de texte. */
.shot { overflow-x: auto; border-radius: 10px; }
img {
  display: block; width: 100%; min-width: 860px; height: auto; border: 1px solid var(--line); border-radius: 10px; background: var(--surface);
}
</style>
