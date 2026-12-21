<script setup lang="ts">
// La flèche de l'administration : un seul dessin, quatre sens. Décorative : le texte voisin ou le nom du bouton la remplace.
defineProps<{ dir?: 'right' | 'left' | 'out' }>()
const PATHS = { right: 'M4 12h16M14 6l6 6-6 6', left: 'M20 12H4M10 6l-6 6 6 6', out: 'M7 17 17 7M9 7h8v8' }
</script>

<template>
  <svg class="arrow-icon" viewBox="0 0 24 24" width="1em" height="1em" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="PATHS[dir ?? 'right']" /></svg>
</template>

<style scoped>
.arrow-icon { flex: none; vertical-align: -0.125em; }
</style>
