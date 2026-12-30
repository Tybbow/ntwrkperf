<script setup lang="ts">
// Mise en page de la documentation et du Rapport : le bandeau du site, le sommaire à gauche, la page à droite. Sur téléphone, une
// barre « Sommaire » et « Rechercher » reste en haut, et le sommaire s'ouvre dans un tiroir.
// Pas de barre d'état du tableau de bord : la documentation ne lit aucune mesure.
import { menus } from '#build/documentation/index.mjs'
import '~/assets/css/documentation.css'

useLiveClock() // la cloche du bandeau (voir useLive)
const { locale, t } = useI18n()
const sections = shallowRef(await menus[locale.value]?.() ?? [])
watch(locale, async (l) => { sections.value = await menus[l]?.() ?? [] })

const search = useDocsSearch()
const drawer = ref<HTMLDialogElement>(), drawerOpen = ref(false)
function openDrawer() { drawerOpen.value = true; drawer.value?.showModal() }
useDocsLeave(() => drawer.value?.close())
const onDrawerClick = (e: MouseEvent) => { if (e.target === drawer.value || (e.target as Element).closest('a, .docs-close')) drawer.value?.close() }
</script>

<template>
  <div class="docs">
    <a href="#contenu" class="docs-skip">{{ t('landing.skip') }}</a>
    <AppHeader />
    <div class="docs-bar">
      <button type="button" class="btn" aria-haspopup="dialog" @click="openDrawer"><DocsIcon name="list" />{{ t('docs.contents') }}</button>
      <button type="button" class="btn wide" aria-haspopup="dialog" @click="search = true"><DocsIcon name="search" />{{ t('docs.searchShort') }}</button>
    </div>
    <div class="docs-frame">
      <aside class="docs-side">
        <button type="button" class="docs-search-btn" aria-haspopup="dialog" :aria-label="t('docs.search')" @click="search = true"><DocsIcon name="search" /><span>{{ t('docs.searchShort') }}</span><kbd>/</kbd></button>
        <div class="docs-side-scroll" data-scroll><DocsMenu :sections="sections" /></div>
      </aside>
      <slot />
    </div>
    <SiteFooter />
    <dialog ref="drawer" class="docs-drawer" :aria-label="t('docs.contents')" @close="drawerOpen = drawer?.open ?? false" @click="onDrawerClick">
      <div class="docs-drawer-head"><h2>{{ t('docs.contents') }}</h2><button type="button" class="btn docs-close">{{ t('docs.close') }}</button></div>
      <div class="docs-drawer-body" data-scroll><DocsMenu v-if="drawerOpen" :sections="sections" /></div>
    </dialog>
    <DocsSearch />
  </div>
</template>
