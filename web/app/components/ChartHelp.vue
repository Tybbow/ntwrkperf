<script setup lang="ts">
// Le petit « ? » à côté de la légende du graphique de latence : une fenêtre qui explique ce que montrent la courbe, les
// boutons et la barre d'historique. Un clic à côté de la fenêtre, Échap ou « Fermer » la referme.
const dialog = ref<HTMLDialogElement>()
const open = () => dialog.value?.showModal()
const outside = (e: MouseEvent) => { if (e.target === dialog.value) dialog.value?.close() }

const { t } = useI18n()
const items = [1, 2, 3, 4, 5, 6, 7, 10, 11, 12, 8, 9].map(n => ({ term: `help.i${n}.term`, text: `help.i${n}.text` }))
</script>

<template>
  <button type="button" class="help" :aria-label="t('help.open')" :title="t('help.open')" @click="open">?</button>
  <dialog ref="dialog" class="dlg" aria-labelledby="help-title" @click="outside">
    <header class="top">
      <h2 id="help-title" class="title">{{ t('help.open') }}</h2>
      <button type="button" class="close" @click="dialog?.close()">{{ t('help.close') }}</button>
    </header>
    <section class="phases" aria-labelledby="phases-title">
      <h3 id="phases-title">{{ t('help.phasesTitle') }}</h3>
      <p class="lead">{{ t('help.phasesLead') }}</p>
      <ol>
        <li v-for="(p, n) in PHASES" :key="p.key">
          <span class="num" aria-hidden="true">{{ n + 1 }}</span>
          <div>
            <p class="name"><span class="sw" :style="{ background: p.color }" aria-hidden="true" />{{ p.label }}</p>
            <p class="what">{{ t(`help.${p.key}.what`) }}</p>
            <p class="slow"><span>{{ t('help.ifSlow') }}</span> {{ t(`help.${p.key}.slow`) }}</p>
          </div>
        </li>
      </ol>
      <p class="after">{{ t('help.after') }}</p>
    </section>
    <dl class="items">
      <template v-for="i in items" :key="i.term">
        <dt>{{ t(i.term) }}</dt>
        <dd>{{ t(i.text) }}</dd>
      </template>
    </dl>
  </dialog>
</template>

<style scoped>
.help {
  display: inline-grid; place-items: center; flex: none; width: 22px; height: 22px; padding: 0; border: 1px solid var(--line);
  border-radius: 50%; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); font-weight: 600; cursor: pointer;
}
.help:hover, .help:focus-visible { color: var(--ink); border-color: var(--ink-2); }
.dlg {
  width: min(640px, 94vw); max-height: min(82vh, 760px); max-width: none; padding: 20px 24px; border: 1px solid var(--line);
  border-radius: var(--radius); background: var(--surface); color: var(--ink); overflow: auto;
}
.dlg::backdrop { background: rgb(0 0 0 / 0.65); }
.top { display: flex; justify-content: space-between; align-items: center; gap: 16px; margin-bottom: 8px; }
.title { margin: 0; font-size: var(--step-1); font-weight: 600; }
.close { font: inherit; font-size: var(--step--1); cursor: pointer; background: none; border: 1px solid var(--line); color: var(--ink); border-radius: 8px; padding: 6px 12px; }
.close:hover { border-color: var(--ink-2); }
.phases { margin: 4px 0 8px; padding: 14px 16px 12px; border: 1px solid var(--line); border-radius: 10px; background: var(--paper); }
.phases h3 { margin: 0; font-size: var(--step-0); font-weight: 650; }
.phases .lead { margin: 6px 0 10px; color: var(--ink-2); font-size: var(--step--1); line-height: 1.5; }
.phases ol { list-style: none; margin: 0; padding: 0; display: grid; gap: 10px; }
.phases li { display: grid; grid-template-columns: 22px minmax(0, 1fr); gap: 10px; align-items: start; }
.phases .num { display: grid; place-items: center; width: 22px; height: 22px; border-radius: 50%; border: 1px solid var(--line); color: var(--ink-2); font-size: var(--step--1); font-variant-numeric: tabular-nums; }
.phases p { margin: 0; }
.phases .name { display: flex; align-items: center; gap: 8px; font-weight: 650; }
.phases .sw { width: 14px; height: 8px; border-radius: 1px; flex: none; }
.phases .what { margin-top: 2px; font-size: var(--step--1); line-height: 1.5; }
.phases .slow { margin-top: 2px; color: var(--ink-2); font-size: var(--step--1); line-height: 1.5; }
.phases .slow span { color: var(--ink-3); }
.phases .after { margin-top: 12px; color: var(--ink-2); font-size: var(--step--1); line-height: 1.5; }
.items { margin: 0; }
.items dt { margin-top: 14px; font-weight: 600; }
.items dd { margin: 4px 0 0; color: var(--ink-2); font-size: var(--step--1); line-height: 1.55; }
</style>
