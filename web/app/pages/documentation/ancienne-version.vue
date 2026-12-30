<script setup lang="ts">
// Provisoire : l'ancienne page française, à côté de la nouvelle documentation, le temps de vérifier que tout y est repris. Elle n'est
// liée nulle part et les moteurs de recherche ne la gardent pas. À retirer avec DocumentationFr.vue (docs/documentation/passation.md).
definePageMeta({ middleware: to => to.path.startsWith('/fr/') ? undefined : navigateTo(to.path.replace(/\/ancienne-version$/, '')) })
useHead({ title: 'Ancienne documentation · ntwrkperf', meta: [{ name: 'robots', content: 'noindex' }] })
</script>

<template>
  <DocumentationFr />
</template>
