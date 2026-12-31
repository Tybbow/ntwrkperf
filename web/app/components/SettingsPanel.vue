<script setup lang="ts">
// Une page de réglages : le titre et le formulaire au centre, l'aide de chaque option à droite (sous le formulaire sur
// petit écran). Les classes sp-* de ce fichier servent aux pages de réglages.
import type { HelpEntry } from '~/utils/adminSettings'

// wide : un tableau large, sans la colonne d'aide.
defineProps<{ title: string; intro?: string; help?: HelpEntry[]; wide?: boolean }>()
const S = settingsLabels
</script>

<template>
  <div class="sp" :class="{ wide }">
    <div class="sp-main">
      <header class="sp-head">
        <h1 class="sp-title">{{ title }}</h1>
        <p v-if="intro" class="sp-intro">{{ intro }}</p>
      </header>
      <slot />
    </div>
    <aside v-if="!wide" class="sp-help" :aria-label="S.help">
      <h2 class="sp-help-title">{{ S.help }}</h2>
      <dl class="sp-help-list">
        <div v-for="h in help ?? []" :key="h.term">
          <dt>{{ h.term }}</dt>
          <dd>{{ h.text }}</dd>
        </div>
      </dl>
    </aside>
  </div>
</template>

<style>
.sp { display: grid; grid-template-columns: minmax(0, 1fr) minmax(280px, 340px); gap: 40px; align-items: start; }
.sp.wide { grid-template-columns: minmax(0, 1fr); }
.sp-main { min-width: 0; display: grid; gap: 28px; }
.sp-main > * { min-width: 0; } /* un tableau large défile dans sa carte au lieu d'élargir la page (360 px) */
.sp-head { display: grid; gap: 8px; padding-bottom: 20px; border-bottom: 1px solid var(--line); }
.sp-title { margin: 0; font-family: var(--font-mono); font-size: var(--step-2); font-weight: 600; letter-spacing: -0.02em; line-height: 1.15; }
.sp-intro { margin: 0; max-width: 70ch; color: var(--ink-2); text-wrap: pretty; }

/* Aide : une colonne qui reste visible pendant qu'on règle. */
.sp-help { position: sticky; top: calc(var(--admin-bar) + 19px); padding: 16px 18px 6px; background: var(--surface); border: 1px solid var(--line); border-top: 2px solid var(--ink-3); border-radius: var(--radius); max-height: calc(100vh - var(--admin-bar) - 39px); overflow-y: auto; }
.sp-help-title { margin: 0 0 12px; font-size: var(--step--1); font-weight: 600; color: var(--ink-2); letter-spacing: 0.02em; }
.sp-help-list { margin: 0; display: grid; gap: 14px; font-size: var(--step--1); }
.sp-help-list > div { padding-bottom: 14px; border-bottom: 1px solid var(--line-soft); }
.sp-help-list > div:last-child { border-bottom: 0; }
.sp-help-list dt { font-weight: 600; color: var(--ink); }
.sp-help-list dd { margin: 3px 0 0; color: var(--ink-2); text-wrap: pretty; overflow-wrap: anywhere; }

/* Cadre d'un groupe de réglages : barre de titre, puis lignes « libellé — valeur ». */
.sp-card { background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.sp-card-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 11px 18px; border-bottom: 1px solid var(--line); background: var(--surface-2); border-radius: var(--radius) var(--radius) 0 0; font-weight: 600; }
.sp-card-body { padding: 6px 18px; }
.sp-card-body.pad { padding: 18px; }
.sp-row { display: grid; grid-template-columns: minmax(150px, 260px) minmax(0, 1fr); gap: 6px 24px; align-items: baseline; padding: 11px 0; border-bottom: 1px solid var(--line-soft); }
.sp-row:last-child { border-bottom: 0; }
.sp-row > .sp-label { color: var(--ink-2); font-size: var(--step--1); }
.sp-row > .sp-value { min-width: 0; overflow-wrap: anywhere; }
.sp-row .input { max-width: 340px; }
.sp-row .input.short { max-width: 140px; }
.sp-row .sp-note { display: block; margin-top: 3px; color: var(--ink-3); font-size: var(--step--1); }
.sp-row .sp-note.sp-warn { color: var(--degraded); }
.sp-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 14px 18px; border-top: 1px solid var(--line); }
.sp-msg { margin: 0; font-weight: 600; font-size: var(--step--1); }
.sp-ok { color: var(--up); }
.sp-warn { color: var(--degraded); }
.sp-bad { color: var(--down); }
.sp-tag { display: inline-block; padding: 1px 8px; border: 1px solid var(--line); border-radius: 999px; font-size: var(--step--1); color: var(--ink-2); white-space: nowrap; }
.sp-tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--line); margin-bottom: 0; }
.sp-tabs button { font: inherit; padding: 9px 16px; background: none; border: 0; border-bottom: 2px solid transparent; color: var(--ink-2); cursor: pointer; margin-bottom: -1px; }
.sp-tabs button:hover { color: var(--ink); }
.sp-tabs button[aria-selected='true'] { color: var(--ink); border-bottom-color: var(--ink); }
@media (max-width: 1100px) {
  .sp { grid-template-columns: minmax(0, 1fr); gap: 28px; }
  .sp-help { position: static; max-height: none; }
}
@media (max-width: 640px) {
  .sp-row { grid-template-columns: minmax(0, 1fr); }
}
</style>
