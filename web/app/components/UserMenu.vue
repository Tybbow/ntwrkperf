<script setup lang="ts">
// Le compte connecté : un rond avec la première lettre du pseudo (ou de l'adresse), et un menu déroulant : Mes URL, Mon compte,
// Se déconnecter. Échap le ferme et rend le focus au bouton, les flèches parcourent les entrées, un clic ailleurs le ferme.
const { t } = useI18n()
const localePath = useLocalePath()
const { user, logout } = useUser()

const open = ref(false)
const root = ref<HTMLElement>()
const button = ref<HTMLButtonElement>()
const menu = ref<HTMLElement>()

const name = computed(() => user.value?.display_name || '')
const initial = computed(() => Array.from(name.value || user.value?.email || '?')[0]?.toUpperCase() ?? '?')

const items = () => [...(menu.value?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])]
async function show() {
  open.value = true
  await nextTick()
  items()[0]?.focus()
}
function hide(refocus = false) {
  open.value = false
  if (refocus) button.value?.focus()
}
function onButtonKey(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') { e.preventDefault(); show() }
}
function onMenuKey(e: KeyboardEvent) {
  const list = items()
  const i = list.indexOf(document.activeElement as HTMLElement)
  if (e.key === 'Escape') { e.preventDefault(); hide(true) }
  else if (e.key === 'ArrowDown') { e.preventDefault(); list[(i + 1) % list.length]?.focus() }
  else if (e.key === 'ArrowUp') { e.preventDefault(); list[(i - 1 + list.length) % list.length]?.focus() }
  else if (e.key === 'Home') { e.preventDefault(); list[0]?.focus() }
  else if (e.key === 'End') { e.preventDefault(); list[list.length - 1]?.focus() }
  else if (e.key === 'Tab') hide()
}
function outside(e: Event) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) hide()
}
onMounted(() => document.addEventListener('pointerdown', outside))
onBeforeUnmount(() => document.removeEventListener('pointerdown', outside))
watch(() => useRoute().fullPath, () => hide())

async function signOut() {
  hide()
  if (await logout()) await navigateTo(localePath('/connexion'))
}
</script>

<template>
  <div v-if="user" ref="root" class="user">
    <button
      ref="button" type="button" class="who" aria-haspopup="menu" :aria-expanded="open"
      :aria-label="t('acc.menu.label', { name: name || user.email })" :title="user.email"
      @click="open ? hide() : show()" @keydown="onButtonKey"
    >
      <span class="avatar" aria-hidden="true">{{ initial }}</span>
      <span v-if="name" class="pseudo">{{ name }}</span>
    </button>
    <div v-if="open" ref="menu" class="menu" role="menu" @keydown="onMenuKey">
      <p class="mail" role="none">{{ user.email }}</p>
      <NuxtLinkLocale to="/mes-urls" role="menuitem" tabindex="-1">{{ t('acc.header.mine') }}</NuxtLinkLocale>
      <NuxtLinkLocale to="/mes-abonnements" role="menuitem" tabindex="-1">{{ t('subs.title') }}</NuxtLinkLocale>
      <NuxtLinkLocale to="/compte" role="menuitem" tabindex="-1">{{ t('acc.header.account') }}</NuxtLinkLocale>
      <button type="button" role="menuitem" tabindex="-1" @click="signOut">{{ t('acc.login.logout') }}</button>
    </div>
  </div>
</template>

<style scoped>
.user { position: relative; }
.who {
  display: flex; align-items: center; gap: 8px; cursor: pointer; font: inherit; color: var(--ink-2);
  background: none; border: 1px solid transparent; border-radius: 999px; padding: 2px 10px 2px 2px;
}
.who:hover, .who[aria-expanded='true'] { color: var(--ink); background: var(--surface); border-color: var(--line); }
.who:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.avatar {
  display: grid; place-items: center; width: 28px; height: 28px; border-radius: 50%;
  background: var(--surface-2); color: var(--ink); font-family: var(--font-mono); font-weight: 600; font-size: var(--step--1);
  border: 1px solid var(--line);
}
.pseudo { font-family: var(--font-mono); font-size: 0.75rem; letter-spacing: 0.06em; text-transform: uppercase; max-width: 14ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.who:not(:has(.pseudo)) { padding-right: 2px; }
.menu {
  position: absolute; right: 0; top: calc(100% + 6px); z-index: 30; min-width: 200px; display: grid; padding: 6px;
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: 0 8px 24px rgb(0 0 0 / 0.35);
}
.mail { margin: 0; padding: 6px 10px 8px; font-size: 0.75rem; color: var(--ink-3, var(--ink-2)); border-bottom: 1px solid var(--line-soft); margin-bottom: 4px; overflow-wrap: anywhere; }
.menu a, .menu button {
  display: block; width: 100%; text-align: left; font: inherit; font-size: var(--step--1); color: var(--ink-2); text-decoration: none;
  background: none; border: 0; border-radius: 4px; padding: 8px 10px; cursor: pointer;
}
.menu a:hover, .menu button:hover, .menu a:focus-visible, .menu button:focus-visible { color: var(--ink); background: var(--surface-2); outline: none; }
.menu a:focus-visible, .menu button:focus-visible { box-shadow: inset 0 0 0 2px var(--focus); }
@media (max-width: 520px) { .pseudo { display: none; } .who { padding-right: 2px; } }
</style>
