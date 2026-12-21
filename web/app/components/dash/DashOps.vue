<script setup lang="ts">
// Bandeau d'exploitation : la collecte, les notifications, le stockage et les liens de diagnostic. Un canal configuré ne prouve
// pas que le dernier envoi a réussi : l'état des envois vient de la santé de la plateforme, et les connecteurs dont le dernier
// envoi a échoué sont comptés à part.
const { t } = useI18n()
const dash = inject(dashKey)!
const o = computed(() => dash.data.value?.ops)
const c = computed(() => dash.data.value?.collection)
const pct = (v: number) => `${new Intl.NumberFormat(langTag(), { maximumFractionDigits: 1 }).format(v * 100)}${' '}%`
const LINKS = ['sante', 'journaux', 'base'] as const
</script>

<template>
  <section class="ops" aria-labelledby="ops-h">
    <h2 id="ops-h" class="h">{{ t('adm.dash.ops.title') }}</h2>
    <DashRetry section="ops" :kept="!!o" />
    <div v-if="o" class="grid">
      <div>
        <h3 class="s">{{ t('adm.dash.ops.collect') }}</h3>
        <p><b class="num">{{ t('adm.dash.ops.checks24h', { n: fmtInt(o.checks_24h) }) }}</b></p>
        <p class="muted">{{ c?.coverage != null ? t('adm.dash.ops.coverage', { pct: pct(c.coverage) }) : t('adm.dash.ops.coverageNone') }}</p>
      </div>
      <div>
        <h3 class="s">{{ t('adm.dash.ops.notif') }}</h3>
        <p :class="o.mail_configured ? 'ok' : 'warn'">{{ t(o.mail_configured ? 'adm.dash.ops.mailOn' : 'adm.dash.ops.mailOff') }}</p>
        <p>{{ o.channels.enabled ? t('adm.dash.ops.channels', { n: o.channels.enabled }, o.channels.enabled) : t('adm.dash.ops.channelsNone') }}<template v-if="o.channels.failing">, <span class="warn">{{ t('adm.dash.ops.channelsFailing', { n: o.channels.failing }) }}</span></template></p>
        <p>{{ t('adm.dash.ops.subs', { confirmed: o.subscribers.confirmed, pending: o.subscribers.pending }) }}</p>
        <p class="muted">{{ t('adm.dash.ops.sending', { state: t(`adx.sante.state.${o.notifications}`) }) }}. {{ t('adm.dash.ops.configNote') }}</p>
      </div>
      <div>
        <h3 class="s">{{ t('adm.dash.ops.storage') }}</h3>
        <p><b class="num">{{ t('adm.dash.ops.db', { size: fmtBytes(o.database_bytes) }) }}</b></p>
        <p class="muted">{{ t('adm.dash.ops.stored', { n: fmtInt(o.checks_total) }) }}</p>
      </div>
      <div>
        <h3 class="s">{{ t('adm.dash.ops.diag') }}</h3>
        <ul>
          <li v-for="slug in LINKS" :key="slug"><NuxtLink prefetch-on="interaction" :to="settingsLink(dash.root.value, slug)">{{ settingsLabel(slug) }}</NuxtLink></li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped>
.ops { border-top: 1px solid var(--line); padding-top: 16px; }
.h { margin: 0 0 10px; font: 600 var(--step-1) var(--font-mono); letter-spacing: -0.01em; }
.grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px 28px; }
.s { margin: 0 0 4px; font: 600 var(--step--1) var(--font); color: var(--ink-2); }
p { margin: 2px 0; font-size: var(--step--1); color: var(--ink-2); text-wrap: pretty; }
p b { color: var(--ink); font-weight: 600; font-size: var(--step-0); }
.ok { color: var(--up); }
.warn { color: var(--degraded); }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 4px; font-size: var(--step--1); }
@media (max-width: 1100px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 640px) { .grid { grid-template-columns: minmax(0, 1fr); } }
</style>
