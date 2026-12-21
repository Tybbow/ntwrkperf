<script setup lang="ts">
// Colonne de droite de la zone de travail : les maintenances détectées et les groupes à examiner.
//
// Maintenance détectée : le moteur a reconnu le contenu de maintenance à la dernière mesure, même avec un code HTTP 200. Ni le
// mot configuré ni le contenu de la réponse ne sont affichés. Une URL en pause, ou dont la dernière mesure est trop ancienne,
// n'est jamais présentée comme en maintenance. Il n'existe pas de fenêtres planifiées dans ntwrkperf : rien n'est affiché à ce sujet.
const { t } = useI18n()
const dash = inject(dashKey)!
const m = computed(() => dash.data.value?.maintenance)
const g = computed(() => dash.data.value?.groups)
const old = computed(() => !dash.fresh.value)
const FIRST = 5
const allMaint = ref(false)
const allGroups = ref(false)
const maintRows = computed(() => (m.value ? (allMaint.value ? m.value.items : m.value.items.slice(0, FIRST)) : []))
const groupRows = computed(() => (g.value ? (allGroups.value ? g.value.items : g.value.items.slice(0, FIRST)) : []))
const home = computed(() => useSite().home.value)
const sheet = (id: string) => ({ path: `${dash.root.value}/groupes`, query: { groupe: id } })
// La carte cherche par nom (groupes et domaines) : le groupe et ses ancêtres s'y situent, sans changer les choix de la personne.
const map = (name: string) => ({ path: home.value, query: { vue: 'carte', affichage: 'groupes', domaine: name } })
const ruleOf = (x: { status: string; alerts: { down_group: string; slow_group: string } }) =>
  t(x.status === 'down' ? `map.why.rule.downGroup.${x.alerts.down_group}` : `map.why.rule.slowGroup.${x.alerts.slow_group}`)
const hitOf = (x: { status: string; down_count: number; slow_count: number }) => (x.status === 'down' ? x.down_count : x.slow_count)
const when = (iso: string) => fmtTime(iso)
// Le lien déclaré : son chemin, son libellé s'il en a un, et la mise en garde quand il est facultatif.
const linkText = (x: { via: string[]; label?: string; required: boolean }) =>
  [t('adm.dash.linked.link', { path: x.via.join(' → ') }), x.label ? t('adm.dash.linked.label', { label: x.label }) : '', x.required ? '' : t('adm.dash.linked.optional')].filter(Boolean).join(' ')
</script>

<template>
  <div class="side">
    <section id="maintenances" class="blk" aria-labelledby="m-h">
      <h2 id="m-h" class="h">{{ t('adm.dash.maintList.title') }} <span v-if="m" class="num c">{{ m.detected }}</span></h2>
      <DashRetry section="maintenance" :kept="!!m" />
      <template v-if="m">
        <p v-if="!m.items.length" class="muted small">{{ t(old ? 'adm.dash.oldNone' : 'adm.dash.maint.none') }}</p>
        <ul v-else :class="{ dim: old }">
          <li v-for="u in maintRows" :key="u.monitor_id">
            <NuxtLink prefetch-on="interaction" :to="`${dash.root.value}/urls/${u.monitor_id}`" class="n">{{ u.domain }}</NuxtLink>
            <span class="muted small">{{ u.name }}</span>
            <span class="small">{{ t('adm.dash.maintList.last', { time: when(u.last_seen_at) }) }}<template v-if="u.since"> · {{ t('adm.dash.maintList.since', { time: when(u.since) }) }}</template><template v-else-if="u.since_before_window"> · {{ t('adm.dash.maintList.long') }}</template></span>
          </li>
        </ul>
        <p v-if="m.items.length > FIRST" class="more"><button type="button" class="linkish" :aria-expanded="allMaint" @click="allMaint = !allMaint">{{ allMaint ? t('adm.dash.maintList.less') : t('adm.dash.maintList.more', { n: m.items.length - FIRST }) }}</button></p>
      </template>
    </section>

    <section id="groupes-a-examiner" class="blk" aria-labelledby="g-h">
      <h2 id="g-h" class="h">{{ t('adm.dash.groupList.title') }} <span v-if="g" class="num c">{{ g.items.length }}</span></h2>
      <DashRetry section="groups" :kept="!!g" />
      <template v-if="g">
        <p v-if="!g.items.length" class="muted small">{{ !g.evaluated ? t('adm.dash.groups.empty') : t(old ? 'adm.dash.oldNone' : 'adm.dash.groupList.none') }}</p>
        <ul v-else :class="{ dim: old }">
          <li v-for="x in groupRows" :key="x.id">
            <span class="top">
              <strong class="n">{{ x.path.join(' › ') }}</strong>
              <span class="st" :class="x.status"><span class="dot" aria-hidden="true" />{{ statusLabel[x.status] }}</span>
            </span>
            <span class="small">{{ t('adm.dash.groupList.members', { hit: hitOf(x), counted: x.counted }) }}</span>
            <span class="muted small">{{ ruleOf(x) }}</span>
            <span v-if="x.url_incidents" class="muted small">{{ t('adm.dash.work.related', { n: x.url_incidents }, x.url_incidents) }}</span>
            <span class="acts small">
              <NuxtLink prefetch-on="interaction" :to="sheet(x.id)" :aria-label="t('adm.dash.groupList.sheetLabel', { name: x.name })">{{ t('adm.dash.groupList.sheet') }}</NuxtLink>
              <NuxtLinkLocale prefetch-on="interaction" :to="map(x.name)" :aria-label="t('adm.dash.groupList.mapLabel', { name: x.name })">{{ t('adm.dash.groupList.map') }}<SiteMark /></NuxtLinkLocale>
            </span>
          </li>
        </ul>
        <p v-if="g.items.length > FIRST" class="more"><button type="button" class="linkish" :aria-expanded="allGroups" @click="allGroups = !allGroups">{{ allGroups ? t('adm.dash.work.less') : t('adm.dash.groupList.more', { n: g.items.length - FIRST }) }}</button></p>
        <section v-if="g.linked.length" class="linked" aria-labelledby="l-h">
          <h3 id="l-h" class="lh">{{ t('adm.dash.linked.title') }} <span class="num c">{{ g.linked_total }}</span></h3>
          <p class="muted small">{{ t('adm.dash.linked.note') }}</p>
          <ul :class="{ dim: old }">
            <li v-for="x in g.linked" :key="x.id">
              <strong class="n">{{ x.group_path.join(' › ') }}</strong>
              <span class="small">{{ t(x.direct ? 'adm.dash.linked.direct' : 'adm.dash.linked.indirect', { target: x.target_name, state: statusLabel[x.target_status].toLowerCase() }) }}</span>
              <span class="muted small">{{ linkText(x) }}</span>
            </li>
          </ul>
        </section>
      </template>
    </section>
  </div>
</template>

<style scoped>
.side { display: grid; gap: 28px; min-width: 0; }
.blk { min-width: 0; scroll-margin-top: calc(var(--admin-bar) + 8px); }
.h { margin: 0 0 8px; font: 600 var(--step-1) var(--font-mono); letter-spacing: -0.01em; display: flex; gap: 10px; align-items: baseline; }
.c { font-size: var(--step-1); color: var(--ink-3); }
.small { font-size: var(--step--1); }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: 0; }
ul.dim { opacity: .7; }
li { display: grid; gap: 1px; padding: 9px 0; border-top: 1px solid var(--line-soft); }
li:first-child { border-top: 1px solid var(--line); }
.n { font-weight: 600; overflow-wrap: anywhere; }
.top { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; gap: 2px 10px; }
.st { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; font-size: var(--step--1); font-weight: 500; }
.st .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--c); }
.st.down { --c: var(--down); color: var(--down); }
.st.degraded { --c: var(--degraded); color: var(--degraded); }
.acts { display: flex; gap: 14px; margin-top: 2px; }
.linked { margin-top: 18px; }
.lh { margin: 0; font: 600 var(--step-0) var(--font); display: flex; gap: 8px; align-items: baseline; }
.linked ul { margin-top: 6px; }
.linked li strong { color: var(--impact); }
.more { margin: 8px 0 0; }
.linkish { padding: 0; border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); text-decoration: underline; text-underline-offset: 3px; cursor: pointer; }
.linkish:hover { color: var(--ink); }
</style>
