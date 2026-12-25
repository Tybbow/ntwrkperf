<script setup lang="ts">
// Le menu des téléphones, pour le site public et pour l'administration : un bouton « Menu » et un panneau ouvert par-dessus la
// page. C'est une fenêtre native (dialog.showModal) : elle passe devant tout, Échap la ferme, le fond ne se touche plus et le
// focus revient au bouton. Elle se ferme aussi sur un lien, sur le fond, au changement de page, et quand l'écran s'élargit
// au point de cacher le bouton. Le contenu n'existe que panneau ouvert. Dessins : Menu et X de Lucide (lucide.dev, licence ISC).
defineProps<{ label: string; closeLabel: string }>()
const route = useRoute()
const button = ref<HTMLButtonElement>()
const dialog = ref<HTMLDialogElement>()
const open = ref(false)

function show() {
  open.value = true
  dialog.value?.showModal()
}
function close() {
  dialog.value?.close()
}
// Sur le fond (la fenêtre elle-même, sous la feuille) ou sur un lien, y compris celui de la page où l'on est déjà.
function onClick(e: MouseEvent) {
  if (e.target === dialog.value || (e.target as HTMLElement).closest('a')) close()
}
function onResize() {
  if (open.value && !button.value?.offsetParent) close()
}
onMounted(() => window.addEventListener('resize', onResize))
onBeforeUnmount(() => window.removeEventListener('resize', onResize))
watch(() => route.fullPath, close)
</script>

<template>
  <div class="mobile-menu">
    <button ref="button" type="button" class="menu-btn" aria-haspopup="dialog" :aria-expanded="open" @click="show">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16" /></svg>
      {{ label }}
    </button>
    <dialog ref="dialog" class="drawer" :aria-label="label" @close="open = false" @click="onClick">
      <div class="sheet">
        <div class="sheet-head">
          <strong>{{ label }}</strong>
          <button type="button" class="x" :aria-label="closeLabel" @click="close">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12" /></svg>
          </button>
        </div>
        <slot v-if="open" />
      </div>
    </dialog>
  </div>
</template>

<!-- Non limité au composant : les liens du panneau sont écrits par les deux en-têtes. -->
<style>
.menu-btn {
  display: flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 12px; cursor: pointer; font: inherit;
  font-size: var(--step--1); color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
}
.mobile-menu svg { width: 18px; height: 18px; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; flex: none; }
.drawer {
  position: fixed; inset: 0 0 0 auto; width: min(320px, calc(100vw - 40px)); height: 100%; max-height: 100%; margin: 0; padding: 0;
  overflow-y: auto; overscroll-behavior: contain; color: var(--ink); background: var(--surface); border: 0; border-left: 1px solid var(--line-strong);
}
.drawer::backdrop { background: rgb(0 0 0 / 0.65); }
/* Tant que le panneau est ouvert, la page derrière ne défile pas. */
html:has(.drawer[open]) { overflow: hidden; }
.sheet { min-height: 100%; display: flex; flex-direction: column; gap: 2px; padding: 0 12px 24px; }
.sheet-head { position: sticky; top: 0; z-index: 1; display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0 8px 12px; margin-bottom: 4px; background: var(--surface); border-bottom: 1px solid var(--line); }
.drawer .x { display: grid; place-items: center; width: 44px; height: 44px; padding: 0; color: var(--ink-2); background: none; border: 0; border-radius: var(--radius); cursor: pointer; }
.mm-link {
  display: flex; align-items: center; justify-content: space-between; gap: 12px; flex: none; width: 100%; min-height: 44px; padding: 8px 12px; cursor: pointer;
  font: inherit; text-align: left; color: var(--ink-2); background: none; border: 0; border-radius: var(--radius); text-decoration: none; overflow-wrap: anywhere;
}
.mm-link[aria-current], .mm-link.on { color: var(--ink); background: var(--surface-2); box-shadow: inset 3px 0 0 var(--ink); }
.mm-sep { border-top: 1px solid var(--line); margin: 8px 0; }
.mm-note { margin: 0; padding: 0 12px 4px; font-size: var(--step--1); color: var(--ink-3); overflow-wrap: anywhere; }
.drawer .lang { flex: none; padding: 0 12px; }
.drawer .lang .lang-select { width: 100%; min-height: 44px; font-size: var(--step--1); }
.drawer .lang .chev { right: 22px; }
</style>
