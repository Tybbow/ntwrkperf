<script setup lang="ts">
// Mise en page de l'espace d'administration : aucun élément du site public (ni bandeau, ni barre d'état, ni lien
// vers lui). La navigation propre à l'administration est dans la page parente [espace].vue.
useLiveClock() // l'actualisation automatique des pages de l'administration (voir useLive)
</script>

<template>
  <div class="admin-shell">
    <slot />
  </div>
</template>

<style scoped>
.admin-shell { min-height: 100vh; background: var(--paper); }
</style>
