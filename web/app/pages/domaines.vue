<script setup lang="ts">
// La liste des domaines en mode public, où « / » est la page de présentation. En mode interne, elle est à l'accueil :
// cette adresse y renvoie, pour qu'une page n'ait qu'une adresse.
const { isPublic } = useSite()
const route = useRoute()
if (!isPublic.value) await navigateTo(useLocalePath()({ path: '/', query: route.query }), { replace: true })
</script>

<template>
  <DomainsPage />
</template>
