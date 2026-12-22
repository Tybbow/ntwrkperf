<script setup lang="ts">
// Un volet du tableau de bord : fermé, sa ligne dit s'il y a quelque chose à voir (état en clair, avec sa couleur) ; ouvert,
// il montre le détail. L'erreur de lecture d'une section reste hors du volet, pour ne pas être cachée. Un lien « #id » de la
// synthèse (ou une adresse qui le porte) ouvre le volet visé.
const props = defineProps<{ id: string; title: string; status: string; tone?: 'down' | 'degraded' | 'info' | 'ok'; old?: boolean }>()
const { t } = useI18n()
const box = ref<HTMLDetailsElement>()
const reveal = () => { if (box.value) box.value.open = true }
const onClick = (e: MouseEvent) => { if ((e.target as Element).closest?.(`a[href="#${props.id}"]`)) reveal() }
onMounted(() => {
  if (location.hash === `#${props.id}`) reveal()
  document.addEventListener('click', onClick)
})
onBeforeUnmount(() => document.removeEventListener('click', onClick))
</script>

<template>
  <section :id="id" class="fold" :aria-labelledby="`${id}-h`">
    <slot name="error" />
    <details ref="box">
      <summary>
        <span class="chev" aria-hidden="true" />
        <h2 :id="`${id}-h`" class="h">{{ title }}</h2>
        <span class="status" :class="tone">{{ status }}</span>
        <span v-if="old" class="old">{{ t('adm.dash.oldTag') }}</span>
      </summary>
      <div class="body"><slot /></div>
    </details>
  </section>
</template>

<style scoped>
.fold { min-width: 0; scroll-margin-top: calc(var(--admin-bar) + 8px); }
details { border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
summary { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 12px; padding: 12px 16px; cursor: pointer; list-style: none; border-radius: var(--radius); }
summary::-webkit-details-marker { display: none; }
summary:hover { background: color-mix(in srgb, var(--ink) 4%, transparent); }
summary:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.chev { align-self: center; width: 7px; height: 7px; border: solid var(--ink-3); border-width: 0 2px 2px 0; transform: rotate(-45deg); transition: transform 0.15s ease-out; }
details[open] .chev { transform: rotate(45deg); }
@media (prefers-reduced-motion: reduce) { .chev { transition: none; } }
.h { margin: 0; font: 600 var(--step-0) var(--font-mono); letter-spacing: -0.01em; }
.status { margin-left: auto; font-size: var(--step--1); color: var(--ink-3); text-align: right; }
.status.down { color: var(--down); font-weight: 600; }
.status.degraded { color: var(--degraded); font-weight: 600; }
.status.info { color: var(--ink); font-weight: 600; }
.status.ok { color: var(--up); }
.old { font-size: 0.72rem; font-weight: 600; color: var(--degraded); border: 1px solid var(--degraded); border-radius: 999px; padding: 0 7px; }
.body { padding: 4px 16px 14px; border-top: 1px solid var(--line-soft); }
</style>
