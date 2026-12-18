<script setup lang="ts">
// Santé de la plateforme : à côté de l'état d'un composant, trois informations indépendantes, chacune sur sa ligne et
// absente quand elle manque : le motif de l'état, l'âge des données sur lesquelles il repose, la recommandation.
// Des lignes séparées (et non des phrases juxtaposées) : rien ne se colle à l'écran, à la copie ou à la lecture vocale.
// Test : tests/platformWhy.test.ts (les huit combinaisons).
defineProps<{ reason?: string, age?: string, hint?: string }>()
</script>

<template>
  <span class="cwhy">
    <span v-if="reason" class="line">{{ reason }}</span>
    <span v-if="age" class="line note">{{ age }}</span>
    <span v-if="hint" class="line hint">{{ hint }}</span>
  </span>
</template>

<style scoped>
.cwhy { display: grid; gap: 4px; min-width: 0; overflow-wrap: anywhere; }
.line { display: block; }
.note { color: var(--ink-3); font-size: var(--step--1); }
.hint { color: var(--ink-2); }
</style>
