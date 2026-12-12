<script setup lang="ts">
// La pile de notifications, en haut à droite sous le bandeau : une carte par notification, avec un titre, un texte, une
// croix et une barre de temps qui se vide et s'arrête quand la souris est dessus. Rouge pour une panne ou une erreur,
// jaune pour une lenteur, vert pour une confirmation. Montée une seule fois, dans app.vue.
const { t: tt } = useI18n()
const { toasts, dismiss } = useToasts()
const reduceMotion = ref(false)
const timers = new Map<string, ReturnType<typeof setTimeout>>()

onMounted(() => { reduceMotion.value = window.matchMedia('(prefers-reduced-motion: reduce)').matches })
onBeforeUnmount(() => timers.forEach(clearTimeout))

// Avec « réduire les animations », la barre de progression ne bouge pas : un minuteur ferme la fenêtre.
watch(toasts, (list) => {
  for (const t of list) {
    if (reduceMotion.value && !timers.has(t.id)) timers.set(t.id, setTimeout(() => { timers.delete(t.id); dismiss(t.id) }, t.ms ?? TOAST_MS))
  }
  for (const id of [...timers.keys()]) if (!list.some(t => t.id === id)) { clearTimeout(timers.get(id)); timers.delete(id) }
}, { deep: true })

function follow(t: { id: string; onOpen?: () => void }) { t.onOpen?.(); dismiss(t.id) }
</script>

<template>
  <ClientOnly>
    <Teleport to="body">
      <div class="toasts" aria-live="polite">
        <div v-for="t in toasts" :key="t.id" class="toast" :class="t.kind" :role="t.kind === 'error' ? 'alert' : 'status'">
          <NuxtLinkLocale v-if="t.to" :to="t.to" class="toast-body" @click="follow(t)">
            <strong>{{ t.title }}</strong>
            <span v-if="t.text">{{ t.text }}</span>
          </NuxtLinkLocale>
          <div v-else class="toast-body">
            <strong>{{ t.title }}</strong>
            <span v-if="t.text">{{ t.text }}</span>
          </div>
          <button type="button" class="toast-close" :aria-label="tt('toast.close')" @click="dismiss(t.id)">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M6 6l12 12M18 6 6 18" /></svg>
          </button>
          <span class="progress" aria-hidden="true">
            <span class="bar" :style="{ animationDuration: `${t.ms ?? TOAST_MS}ms` }" @animationend="dismiss(t.id)" />
          </span>
        </div>
      </div>
    </Teleport>
  </ClientOnly>
</template>

<style scoped>
.toasts { position: fixed; top: 68px; right: 16px; z-index: 50; display: grid; gap: 10px; width: min(380px, calc(100vw - 32px)); pointer-events: none; }
.toast {
  position: relative; pointer-events: auto; overflow: hidden; padding: 14px 44px 18px 16px;
  background: var(--surface); border: 1px solid var(--line); border-radius: 10px;
  box-shadow: 0 12px 32px rgb(0 0 0 / 0.6); animation: slide-in 220ms ease-out;
}
.toast.down, .toast.error { --accent: var(--down); border-color: color-mix(in srgb, var(--down) 55%, var(--line)); }
.toast.slow { --accent: var(--degraded); border-color: color-mix(in srgb, var(--degraded) 55%, var(--line)); }
.toast.ok { --accent: var(--up); border-color: color-mix(in srgb, var(--up) 55%, var(--line)); }
.toast-body { display: grid; gap: 2px; color: var(--ink-2); text-decoration: none; }
.toast-body strong { color: var(--ink); font-weight: 600; overflow-wrap: anywhere; }
.toast-body span { font-size: var(--step--1); overflow-wrap: anywhere; }
a.toast-body:hover strong { text-decoration: underline; }
.toast-close {
  position: absolute; top: 10px; right: 10px; width: 28px; height: 28px; display: grid; place-items: center; cursor: pointer;
  color: var(--ink-3); background: none; border: 0; border-radius: var(--radius);
}
.toast-close:hover { color: var(--ink); background: var(--surface-2); }
/* Barre de temps restant : elle se vide pendant l'affichage et s'arrête quand la souris est dessus. */
.progress { position: absolute; left: 0; right: 0; bottom: 0; height: 4px; background: var(--line-soft); }
.bar { display: block; height: 100%; background: var(--accent); transform-origin: left; animation: drain linear forwards; }
.toast:hover .bar, .toast:focus-within .bar { animation-play-state: paused; }
@keyframes drain { from { transform: scaleX(1); } to { transform: scaleX(0); } }
@keyframes slide-in { from { opacity: 0; transform: translateX(16px); } to { opacity: 1; transform: none; } }
</style>
