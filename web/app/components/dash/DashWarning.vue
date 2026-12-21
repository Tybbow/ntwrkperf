<script setup lang="ts">
// Avertissement de collecte pleine largeur : collecte interrompue, signal en retard, mesures en retard, réponse partielle,
// ou démarrage. Il donne l'heure du dernier résultat fiable et mène à la santé de la plateforme. Pas de bilan rassurant
// quand les valeurs sont périmées : les blocs voisins portent la mention « Données anciennes ».
const { t } = useI18n()
const dash = inject(dashKey)!
const c = computed(() => dash.data.value?.collection)
const view = computed(() => collectionView(c.value))
const text = computed(() => {
  const s = c.value?.state
  if (!s) return ''
  if (s === 'degraded') return t(c.value?.reason === 'network_down' ? 'adm.dash.warn.network' : 'adm.dash.warn.degraded')
  return t(`adm.dash.warn.${s}`)
})
const last = computed(() => {
  const at = c.value?.last_check_at
  if (!at) return t('adm.dash.warn.noLast')
  return t('adm.dash.warn.last', { time: fmtDateTime(at), ago: fmtAgo(at, dash.now.value) })
})
// La suite de la phrase : l'heure du dernier résultat fiable (sauf au démarrage), puis la mise en garde sur les chiffres.
const rest = computed(() => [c.value?.state === 'waiting' ? '' : last.value, view.value.fresh ? '' : t('adm.dash.warn.oldFigures')].filter(Boolean).join(' '))
</script>

<template>
  <div v-if="c && view.warning" class="wbar" :class="view.tone" :role="view.tone === 'bad' ? 'alert' : 'status'">
    <span class="dot" aria-hidden="true" />
    <p><strong>{{ text }}</strong> {{ rest }}</p>
    <NuxtLink prefetch-on="interaction" v-if="view.health" :to="settingsLink(dash.root.value, 'sante')" class="btn small">{{ t('adm.dash.warn.health') }}</NuxtLink>
  </div>
</template>

<style scoped>
.wbar { display: flex; align-items: flex-start; gap: 12px; padding: 10px 14px; border: 1px solid var(--c); border-radius: var(--radius); background: color-mix(in srgb, var(--c) 9%, transparent); }
.wbar p { margin: 0; flex: 1; color: var(--ink); font-size: var(--step--1); line-height: 1.5; }
.wbar strong { font-weight: 600; }
.dot { flex: none; width: 8px; height: 8px; margin-top: 7px; border-radius: 50%; background: var(--c); }
.info { --c: var(--ink-3); }
.warn { --c: var(--degraded); }
.bad { --c: var(--down); }
.btn.small { padding: 4px 12px; font-size: var(--step--1); white-space: nowrap; flex: none; }
@media (max-width: 640px) { .wbar { flex-wrap: wrap; } }
</style>
