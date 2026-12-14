<script setup lang="ts">
useLiveClock() // l'actualisation automatique de toutes les pages du site (voir useLive)
</script>

<template>
  <div class="shell">
    <AppHeader />
    <div class="body">
      <AppSidebar />
      <main class="main">
        <div class="wrap page">
          <CheckerBanner />
          <slot />
        </div>
        <SiteFooter />
      </main>
    </div>
  </div>
</template>

<style scoped>
/* Bandeau en haut, état global à gauche, contenu à droite. Sur petit écran, la barre de gauche est masquée. */
.shell { min-height: 100vh; }
.body { display: grid; grid-template-columns: 220px minmax(0, 1fr); }
/* La colonne de contenu fait au moins la hauteur de l'écran : le pied de page reste en bas sur une page courte,
   sans faire défiler la page ni bouger la barre de gauche. */
.main { min-width: 0; display: flex; flex-direction: column; min-height: calc(100vh - 57px); padding-top: 32px; }
.page { flex: 1; width: 100%; padding-bottom: 80px; }
@media (max-width: 960px) {
  .body { grid-template-columns: minmax(0, 1fr); }
  .main { padding-top: 24px; }
}
</style>
