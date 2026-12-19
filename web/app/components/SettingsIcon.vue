<script setup lang="ts">
// Pictogrammes des thèmes de Paramètres : traits fins, couleur du texte. pulse (Exploitation) : un écran et un tracé de
// signal, pour le fonctionnement de ntwrkperf lui-même, distinct du bouclier d'Accès et sécurité.
defineProps<{ name: 'probe' | 'bell' | 'globe' | 'data' | 'shield' | 'pulse' }>()
</script>

<template>
  <svg viewBox="0 0 24 24" width="28" height="28" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <template v-if="name === 'probe'"><circle cx="12" cy="12" r="8" /><circle cx="12" cy="12" r="3" /><path d="M12 2v3M12 19v3M2 12h3M19 12h3" /></template>
    <template v-else-if="name === 'bell'"><path d="M6 16V11a6 6 0 1 1 12 0v5l1.5 2h-15z" /><path d="M10 21h4" /></template>
    <template v-else-if="name === 'globe'"><circle cx="12" cy="12" r="9" /><path d="M3 12h18M12 3c3 3.2 3 14.8 0 18M12 3c-3 3.2-3 14.8 0 18" /></template>
    <template v-else-if="name === 'data'"><ellipse cx="12" cy="6" rx="8" ry="3" /><path d="M4 6v6c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12v6c0 1.7 3.6 3 8 3s8-1.3 8-3v-6" /></template>
    <template v-else-if="name === 'pulse'"><rect x="3" y="4" width="18" height="14" rx="2" /><path d="M6 11h3l2-3 2.5 6 2-3H18" /><path d="M9 21h6" /></template>
    <template v-else><path d="M12 3l8 3v6c0 4.5-3.2 7.8-8 9-4.8-1.2-8-4.5-8-9V6z" /><path d="M9 12l2 2 4-4" /></template>
  </svg>
</template>
