<script setup lang="ts">
// Espace d'administration : /<ADMIN_PATH>. Cette page garde toute l'administration : sans session ouverte, seul l'écran
// de connexion s'affiche, et les pages enfants ne sont même pas montées. Ce que le serveur renvoie est vide de toute
// donnée ; les chiffres arrivent ensuite par l'API d'administration, qui exige la session.
definePageMeta({ layout: 'admin', i18n: false }) // pas de préfixe de langue : l'adresse secrète reste telle quelle
const route = useRoute()

// Une autre adresse que ADMIN_PATH n'existe pas : 404, comme n'importe quelle page inconnue. (La valeur de ADMIN_PATH
// n'est lisible que sur le serveur : elle n'est jamais envoyée au navigateur.)
if (import.meta.server) {
  const cfg = useRuntimeConfig()
  if (!cfg.adminPath || cfg.adminPath !== route.params.espace) {
    throw createError({ statusCode: 404, statusMessage: 'Page introuvable', fatal: true })
  }
}

useHead({ title: 'Administration · ntwrkperf', meta: [{ name: 'robots', content: 'noindex, nofollow' }] })
const { state, check } = useAdmin()
onMounted(check)
</script>

<template>
  <div>
    <p v-if="state === 'unknown'" class="boot muted" role="status">{{ adminLabels.common.loading }}</p>
    <AdminLogin v-else-if="state === 'out'" />
    <template v-else>
      <AdminHeader />
      <main class="wrap page">
        <NuxtPage />
      </main>
    </template>
  </div>
</template>

<style scoped>
.boot { min-height: 100vh; display: grid; place-items: center; margin: 0; }
.page { padding-top: 40px; padding-bottom: 96px; }
</style>
