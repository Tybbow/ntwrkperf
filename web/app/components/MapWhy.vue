<script setup lang="ts">
// « Pourquoi cet état ? » : le contenu de la fenêtre de la carte qui explique l'état de la racine ou d'un groupe. Tout ce qu'il dit vient de
// ce que l'API a rendu au lecteur (voir mapTree : explainRoot, explainGroup). Il ne recalcule aucune règle et n'invente
// aucune cause : faute d'explication, il le dit. Les éléments masqués par l'affichage peuvent être révélés un à un, sans
// toucher aux choix de la personne (« Restaurer ma vue » les masque de nouveau).
import type { Contributor, GroupWhyView, HiddenBy, RootWhy } from '~/utils/mapTree'
import type { Status } from '~/utils/types'

const props = defineProps<{
  name: string
  status: Status
  root?: RootWhy
  group?: GroupWhyView
  ungrouped?: boolean
  summary: string // la répartition de la branche (voir ImpactMap : sumText)
  computedAt: number | null
  revealing: boolean // des éléments sont révélés : « Restaurer ma vue »
  placeOf: (c: Contributor) => Array<{ key: string; label: string }> // les groupes où se trouve un élément
  // Couche des dépendances affichée : ce dont le groupe dépend, les groupes touchés qu'il atteint, et ceux qu'il peut toucher.
  deps?: {
    dependsOn: Array<{ name: string; required: boolean; label: string }>
    impacts: Array<{ name: string; status: Status; path: string[]; direct: boolean; required: boolean }>
    impactedBy: Array<{ name: string; direct: boolean }>
  }
}>()
const emit = defineEmits<{ close: []; reveal: [keys: string[]]; restore: []; explain: [key: string] }>()
const { t } = useI18n()

const time = computed(() => (props.computedAt ? new Date(props.computedAt).toLocaleTimeString(langTag()) : '—'))
const hiddenText = (h: HiddenBy) => t(`map.why.hidden.${h}`)
const g = computed(() => props.group)
const lists = computed(() => {
  if (props.root) {
    return props.root.contributors.length ? [{ title: t(`map.why.list.${props.root.status}`), items: props.root.contributors }] : []
  }
  const v = g.value
  if (!v) return []
  return [
    { title: t('map.why.list.downMembers'), items: v.down },
    { title: t('map.why.list.slowMembers'), items: v.slow },
  ].filter(l => l.items.length)
})
const hidden = computed(() => lists.value.flatMap(l => l.items).filter(c => c.hidden))
// Une longue liste est coupée : les premiers éléments, puis « Voir la liste complète ».
const CUT = 8
const full = ref(new Set<string>())
const itemsOf = (l: { title: string; items: Contributor[] }) => (full.value.has(l.title) ? l.items : l.items.slice(0, CUT))
const showFull = (title: string) => { full.value = new Set([...full.value, title]) }
const verdict = computed(() => {
  const v = g.value
  if (!v) return []
  const n = v.counted
  const down = v.down.length
  switch (v.code) {
    case 'down-reached': return [t('map.why.v.downReached', { n: down, counted: n }, down)]
    case 'slow-reached': return [
      t('map.why.v.slowReached', { n: v.slowHits, counted: n }, v.slowHits),
      ...(down ? [t('map.why.v.downNot', { n: down, counted: n }, down)] : []),
    ]
    case 'below-threshold': return [
      ...(down ? [t('map.why.v.downNot', { n: down, counted: n }, down)] : []),
      ...(v.slowHits ? [t('map.why.v.slowNot', { n: v.slowHits, counted: n }, v.slowHits)] : []),
    ]
    case 'all-good': return [t('map.why.v.allGood')]
    case 'no-member': return [t('map.why.v.noMember')]
    case 'none-known': return [t('map.why.v.noneKnown')]
    case 'paused': return [t('map.why.v.paused')]
    case 'maintenance': return [t('map.why.v.maintenance')]
    default: return []
  }
})
const undetermined = computed(() => (props.root ? props.root.undetermined : g.value?.code === 'undetermined'))
const rootLine = computed(() => {
  const r = props.root
  if (!r) return ''
  if (!r.domains) return t('map.why.rootEmpty')
  if (r.status === 'up') return t('map.why.rootUp')
  if (r.status === 'paused') return t('map.why.rootPaused')
  if (r.status === 'maintenance') return t('map.why.rootMaint')
  return ''
})
// Dépendances : ce qui est observé sur le groupe, puis ce que signalent ses dépendances. Jamais « causé par » : un lien déclaré
// oriente l'investigation, il ne prouve pas la cause.
const depLines = computed(() => {
  const d = props.deps
  if (!d) return null
  const q = (s: string) => t('map.dep.quoted', { s })
  const dependsOn = d.dependsOn.map(x => `${x.name} (${[t(x.required ? 'map.dep.required' : 'map.dep.optionalWord'), ...(x.label ? [q(x.label)] : [])].join(', ')})`).join(', ')
  const impacts = [...d.impacts].sort((a, b) => a.path.length - b.path.length).map(i => [
    t(`map.dep.imp.${i.direct ? 'direct' : 'indirect'}.${i.status}`, { name: i.name }),
    i.direct ? '' : t('map.dep.path', { path: i.path.join(' → ') }),
    i.required ? '' : t('map.dep.optionalNote'),
  ].filter(Boolean).join(' '))
  return {
    dependsOn,
    observed: impacts.length ? t(`map.dep.obs.${props.status}`) : '',
    impacts,
    impactedBy: d.impactedBy.map(x => `${x.name} (${t(x.direct ? 'map.dep.directWord' : 'map.dep.indirectWord')})`).join(', '),
    none: !d.dependsOn.length && !d.impacts.length && !d.impactedBy.length,
  }
})
const heading = useId()
const panel = ref<HTMLElement>()
defineExpose({ focus: () => panel.value?.focus() })
</script>

<template>
  <section ref="panel" class="why" role="region" :aria-labelledby="heading" tabindex="-1">
    <header class="why-head">
      <h3 :id="heading" class="why-title">
        <StatusDot :status="status" />
        <span>{{ t('map.why.title', { name, state: statusLabel[status] }) }}</span>
      </h3>
      <button type="button" class="btn small" @click="emit('close')">{{ t('map.why.close') }}</button>
    </header>
    <p class="muted small">{{ t('map.why.computed', { time }) }}</p>
    <template v-if="root">
      <p>{{ t('map.why.rootScope', { domains: t('map.why.nDomainsScope', { n: root.domains }, root.domains), shown: t('map.why.nShown', { n: root.shown }, root.shown) }) }}</p>
      <p>{{ t('map.why.rootRule') }}</p>
      <p v-if="rootLine">{{ rootLine }}</p>
    </template>
    <template v-else-if="group">
      <p v-if="ungrouped">{{ t('map.why.ungrouped') }}</p>
      <p>{{ t('map.why.rule.down', { domain: t(`map.why.rule.downDomain.${group.rules.downDomain}`), group: t(`map.why.rule.downGroup.${group.rules.downGroup}`) }) }}</p>
      <p>{{ t('map.why.rule.slow', { domain: t(`map.why.rule.slowDomain.${group.rules.slowDomain}`), group: t(`map.why.rule.slowGroup.${group.rules.slowGroup}`) }) }}</p>
      <p v-if="group.members">{{ t('map.why.members', { counted: group.counted, members: group.members }) }}</p>
      <p v-for="(line, i) in verdict" :key="i" class="verdict">{{ line }}</p>
      <p v-if="group.alertsOff" class="muted">{{ t('map.why.alertsOff') }}</p>
    </template>
    <div v-if="depLines" class="list deps">
      <p class="list-title">{{ t('map.dep.whyTitle') }}</p>
      <p v-if="depLines.none">{{ t('map.dep.noRelation') }}</p>
      <p v-if="depLines.dependsOn">{{ t('map.dep.dependsOn', { list: depLines.dependsOn }) }}</p>
      <p v-if="depLines.observed" class="verdict">{{ depLines.observed }}</p>
      <p v-for="(line, k) in depLines.impacts" :key="k" class="impact">{{ line }}</p>
      <p v-if="depLines.impacts.length" class="muted small">{{ t('map.dep.caveat') }}</p>
      <p v-if="depLines.impactedBy">{{ t('map.dep.impactedBy', { list: depLines.impactedBy }) }}</p>
    </div>
    <p v-if="undetermined" class="verdict">{{ t('map.why.undetermined', { time }) }}</p>
    <div v-for="l in lists" :key="l.title" class="list">
      <p class="list-title">{{ l.title }}</p>
      <ul>
        <li v-for="c in itemsOf(l)" :key="`${c.group}-${c.id}`">
          <StatusDot :status="c.tone" />
          <strong>{{ c.label || t('map.why.unnamed') }}</strong>
          <template v-for="p in placeOf(c)" :key="p.key">
            <span class="muted">·</span>
            <button type="button" class="linkish" :aria-label="t('map.why.explainOf', { name: p.label })" @click="emit('explain', p.key)">{{ p.label }}</button>
          </template>
          <span v-if="c.hidden" class="hid">{{ hiddenText(c.hidden) }}</span>
          <button v-if="c.hidden" type="button" class="btn small" @click="emit('reveal', c.keys)">{{ t('map.why.show') }}</button>
        </li>
      </ul>
      <button v-if="itemsOf(l).length < l.items.length" type="button" class="linkish more" @click="showFull(l.title)">
        {{ t('map.why.more', { n: l.items.length - CUT }) }}
      </button>
    </div>
    <p v-if="summary" class="muted small">{{ t(root ? 'map.why.breakdownRoot' : 'map.why.breakdown', { sum: summary }) }}</p>
    <div v-if="hidden.length > 1 || revealing" class="why-actions">
      <button v-if="hidden.length > 1" type="button" class="btn small" @click="emit('reveal', hidden.flatMap(c => c.keys))">{{ t('map.why.showAll') }}</button>
      <button v-if="revealing" type="button" class="btn small" @click="emit('restore')">{{ t('map.why.restore') }}</button>
    </div>
  </section>
</template>

<style scoped>
.why { display: grid; gap: 6px; padding: 14px 16px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); max-width: 75ch; }
.why:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.why p { margin: 0; color: var(--ink-2); text-wrap: pretty; }
.why .verdict { color: var(--ink); }
.why-head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; }
.why-title { display: inline-flex; align-items: center; gap: 10px; margin: 0; font: 600 var(--step-0) var(--font-mono); color: var(--ink); }
.small { font-size: var(--step--1); }
.btn.small { padding: 3px 10px; font-size: var(--step--1); }
.list { display: grid; gap: 4px; margin-top: 4px; }
.list-title { color: var(--ink) !important; font-weight: 600; }
.list ul { display: grid; gap: 6px; margin: 0; padding: 0; list-style: none; }
.list li { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; }
.list strong { font-weight: 500; color: var(--ink); overflow-wrap: anywhere; }
.hid { color: var(--ink-3); font-size: var(--step--1); }
.linkish { padding: 0; border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); text-decoration: underline; cursor: pointer; }
.linkish:hover { color: var(--ink); }
.linkish:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; border-radius: 2px; }
.more { justify-self: start; }
.deps { border-left: 2px solid var(--impact); padding-left: 10px; }
.why .impact { color: var(--impact); }
.why-actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 4px; }
</style>
