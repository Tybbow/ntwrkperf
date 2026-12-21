<script setup lang="ts">
// Activité sur 24 heures : les incidents (URL et groupes) ouverts pendant chaque heure, résolus ou non. Une heure sans aucune
// mesure est inconnue : elle reste hachurée et vide, ce n'est pas « zéro incident ». La dernière heure est partielle.
// Barres en CSS (aucune bibliothèque de graphiques) ; le même contenu existe en tableau pour les lecteurs d'écran.
import type { Bar } from '~/utils/dashboard'

const { t } = useI18n()
const dash = inject(dashKey)!
const a = computed(() => dash.data.value?.activity)
const view = computed(() => (a.value ? activityBars(a.value) : null))
const old = computed(() => !dash.fresh.value)
const tz = computed(() => Intl.DateTimeFormat().resolvedOptions().timeZone)
const hourText = (iso: string) => new Date(iso).toLocaleTimeString(langTag(), { hour: '2-digit', minute: '2-digit' })
const range = computed(() => {
  const h = a.value?.hours
  if (!h?.length) return ''
  return t('adm.dash.act.range', { from: hourText(h[0]!.at), to: new Date(dash.now.value).toLocaleTimeString(langTag(), { hour: '2-digit', minute: '2-digit' }), tz: tz.value })
})
const barTitle = (b: Bar) => (b.known ? t('adm.dash.act.bar', { time: hourText(b.at), url: b.url, group: b.group }, b.url) : t('adm.dash.act.barUnknown', { time: hourText(b.at) }))
const ticks = computed(() => (a.value?.hours.length ? [0, 6, 12, 18, 23].map(i => hourText(a.value!.hours[i]!.at)) : []))
</script>

<template>
  <section class="act" aria-labelledby="act-h">
    <header class="top">
      <h2 id="act-h" class="h">{{ t('adm.dash.act.title') }}</h2>
      <span v-if="view" class="muted small">{{ t('adm.dash.act.total', { n: view.total }, view.total) }}</span>
      <span v-if="old && a" class="old">{{ t('adm.dash.oldTag') }}</span>
    </header>
    <p class="muted small">{{ t('adm.dash.act.help') }}</p>
    <DashRetry section="activity" :kept="!!a" />
    <template v-if="a && view">
      <div class="bars" :class="{ dim: old }" role="img" :aria-label="`${t('adm.dash.act.caption')}. ${t('adm.dash.act.total', { n: view.total }, view.total)}`">
        <span v-for="b in view.bars" :key="b.at" class="col" :class="{ unknown: !b.known, partial: b.partial }" :title="barTitle(b)">
          <span v-if="b.known" class="stack" :style="{ height: `${Math.max(b.total ? 8 : 0, b.ratio * 100)}%` }">
            <span v-if="b.group" class="g" :style="{ flexGrow: b.group }" />
            <span v-if="b.url" class="u" :style="{ flexGrow: b.url }" />
          </span>
          <span v-if="b.known && !b.total" class="zero" />
        </span>
      </div>
      <p class="axis small muted" aria-hidden="true"><span v-for="(x, i) in ticks" :key="i">{{ x }}</span></p>
      <p class="small muted">{{ range }}</p>
      <ul class="key small" aria-hidden="true">
        <li><span class="sw u" /> {{ t('adm.dash.act.colUrl') }}</li>
        <li><span class="sw g" /> {{ t('adm.dash.act.colGroup') }}</li>
        <li><span class="sw unk" /> {{ t('adm.dash.act.unknown') }}</li>
      </ul>
      <div class="visually-hidden"><!-- un div : le débordement d'un tableau masqué n'est pas rogné -->
      <table>
        <caption>{{ t('adm.dash.act.caption') }}</caption>
        <thead><tr><th scope="col">{{ t('adm.dash.act.colHour') }}</th><th scope="col">{{ t('adm.dash.act.colUrl') }}</th><th scope="col">{{ t('adm.dash.act.colGroup') }}</th></tr></thead>
        <tbody>
          <tr v-for="h in a.hours" :key="h.at">
            <th scope="row">{{ hourText(h.at) }}</th>
            <td>{{ h.known ? h.url : t('adm.dash.act.unknownCell') }}</td>
            <td>{{ h.known ? h.group : t('adm.dash.act.unknownCell') }}</td>
          </tr>
        </tbody>
      </table>
      </div>
    </template>
  </section>
</template>

<style scoped>
.act { min-width: 0; }
.top { display: flex; flex-wrap: wrap; align-items: baseline; gap: 4px 14px; margin-bottom: 2px; }
.h { margin: 0; font: 600 var(--step-1) var(--font-mono); letter-spacing: -0.01em; }
.small { font-size: var(--step--1); }
.old { font-size: 0.72rem; font-weight: 600; color: var(--degraded); border: 1px solid var(--degraded); border-radius: 999px; padding: 0 7px; }
p { margin: 2px 0; }
.bars { display: grid; grid-template-columns: repeat(24, minmax(0, 1fr)); gap: 3px; height: 72px; margin: 12px 0 4px; align-items: end; }
.bars.dim { opacity: .6; }
.col { position: relative; display: flex; flex-direction: column; justify-content: flex-end; height: 100%; }
.stack { display: flex; flex-direction: column; border-radius: 2px 2px 0 0; overflow: hidden; min-height: 3px; }
.stack .u { background: var(--phase-connect); }
.stack .g { background: var(--phase-download); }
.zero { height: 2px; background: var(--line); }
.col.unknown { background: repeating-linear-gradient(135deg, var(--line-soft) 0 3px, transparent 3px 6px); border: 1px dashed var(--line); border-radius: 2px; }
.col.partial { outline: 1px dotted var(--ink-3); outline-offset: 2px; }
.axis { display: flex; justify-content: space-between; margin: 0; font-family: var(--font-mono); }
.key { list-style: none; display: flex; flex-wrap: wrap; gap: 4px 18px; margin: 8px 0 0; padding: 0; color: var(--ink-2); }
.key li { display: inline-flex; align-items: center; gap: 6px; }
.sw { width: 10px; height: 10px; border-radius: 2px; flex: none; }
.sw.u { background: var(--phase-connect); }
.sw.g { background: var(--phase-download); }
.sw.unk { border: 1px dashed var(--ink-3); background: repeating-linear-gradient(135deg, var(--line) 0 2px, transparent 2px 4px); }
</style>
