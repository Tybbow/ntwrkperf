<script setup lang="ts">
// Gestion des groupes : la liste de tous les groupes (choisir, renommer, supprimer, créer), puis deux rectangles, « Domaines »
// et le groupe choisi, avec une flèche pour ajouter les domaines sélectionnés au groupe et une pour les en retirer. Les
// flèches préparent le groupe : « Enregistrer les domaines » l'enregistre, et une notification le confirme.
import type { DomainSummary, Group } from '~/utils/types'

const L = adminLabels.groups
const { api } = useAdmin()
const { data: domains, error: dErr } = useApi<DomainSummary[]>('/api/domains')
const { data: groups, error: gErr, refresh } = useApi<Group[]>('/api/groups')

// Les groupes en arbre : chacun suivi de ses sous-groupes (trois niveaux au plus).
const tree = computed(() => groupTree(groups.value ?? []))
const pathOf = (id: string) => tree.value.find(it => it.group.id === id)?.path.join(' › ') ?? ''
const parentsFor = (g: Group) => possibleParents(groups.value ?? [], g.id)
// Les domaines que ses sous-groupes ajoutent au groupe (ils comptent dans la liste quand on filtre sur lui).
const fromSubgroups = (g: Group) => g.all_domain_ids.filter(id => !g.domain_ids.includes(id)).length

const route = useRoute()
const chosenId = ref<string | null>(typeof route.query.groupe === 'string' ? route.query.groupe : null)
const chosen = computed(() => (groups.value ?? []).find(g => g.id === chosenId.value) ?? null)
// Sans choix (ou si le groupe choisi a disparu), le premier groupe est ouvert.
watchEffect(() => {
  const list = groups.value
  if (!list) return
  if (!chosen.value) chosenId.value = list[0]?.id ?? null
})

const sorted = computed(() => [...(domains.value ?? [])].sort((a, b) => a.name.localeCompare(b.name, 'fr', { numeric: true })))
// Brouillons : les domaines d'un groupe tels que les flèches les ont mis, tant qu'ils ne sont pas enregistrés.
const drafts = reactive<Record<string, string[]>>({})
const sameSet = (a: string[], b: string[]) => a.length === b.length && a.every(x => b.includes(x))
const membersOf = (g: Group) => drafts[g.id] ?? g.domain_ids
const dirtyOf = (g: Group) => drafts[g.id] !== undefined && !sameSet(drafts[g.id]!, g.domain_ids)
function setDraft(g: Group, next: string[]) {
  if (sameSet(next, g.domain_ids)) delete drafts[g.id]
  else drafts[g.id] = next
}
const members = computed(() => (chosen.value ? membersOf(chosen.value) : []))
const dirty = computed(() => !!chosen.value && dirtyOf(chosen.value))
const anyDirty = computed(() => (groups.value ?? []).some(dirtyOf))
const inGroup = computed(() => new Set(members.value))
// Un domaine d'espace ne rejoint pas les groupes du site : il n'est proposé que s'il est déjà dans le groupe enregistré.
const outside = computed(() => sorted.value.filter(d => !inGroup.value.has(d.id) && (!d.space_id || !!chosen.value?.domain_ids.includes(d.id))))
const inside = computed(() => sorted.value.filter(d => inGroup.value.has(d.id)))
// Sélection de chaque rectangle. Changer de groupe la vide.
const pickedOut = ref<string[]>([])
const pickedIn = ref<string[]>([])
// Recherche dans chaque rectangle. Un domaine sélectionné reste affiché même quand la recherche change : on peut chercher,
// sélectionner, chercher autre chose, sélectionner, puis cliquer sur la flèche une seule fois.
const searchOut = ref('')
const searchIn = ref('')
const matching = (list: DomainSummary[], q: string) => {
  const t = q.trim().toLowerCase()
  return t ? list.filter(d => d.name.toLowerCase().includes(t)) : list
}
const matchOut = computed(() => matching(outside.value, searchOut.value)) // ceux qui correspondent à la recherche
const matchIn = computed(() => matching(inside.value, searchIn.value))
const shownWith = (list: DomainSummary[], match: DomainSummary[], picked: string[]) => {
  const ids = new Set(match.map(d => d.id))
  return list.filter(d => ids.has(d.id) || picked.includes(d.id)) // la liste garde son ordre
}
const outsideShown = computed(() => shownWith(outside.value, matchOut.value, pickedOut.value))
const insideShown = computed(() => shownWith(inside.value, matchIn.value, pickedIn.value))
watch(chosenId, () => { pickedOut.value = []; pickedIn.value = []; searchOut.value = ''; searchIn.value = '' })
// Les domaines sélectionnés sont tous affichés : ce sont ceux que la flèche déplace.
const selOut = computed(() => outside.value.filter(d => pickedOut.value.includes(d.id)).map(d => d.id))
const selIn = computed(() => inside.value.filter(d => pickedIn.value.includes(d.id)).map(d => d.id))
const flip = (list: string[], id: string) => (list.includes(id) ? list.filter(x => x !== id) : [...list, id])
const toggleOut = (id: string) => { pickedOut.value = flip(pickedOut.value, id) }
const toggleIn = (id: string) => { pickedIn.value = flip(pickedIn.value, id) }
// « Tout sélectionner » : les domaines qui correspondent à la recherche ; un second clic les désélectionne (les autres
// domaines déjà sélectionnés ne bougent pas).
const allOut = computed(() => matchOut.value.length > 0 && matchOut.value.every(d => pickedOut.value.includes(d.id)))
const allIn = computed(() => matchIn.value.length > 0 && matchIn.value.every(d => pickedIn.value.includes(d.id)))
const withAll = (picked: string[], match: DomainSummary[], all: boolean) => {
  const ids = match.map(d => d.id)
  return all ? picked.filter(id => !ids.includes(id)) : [...new Set([...picked, ...ids])]
}
const toggleAllOut = () => { pickedOut.value = withAll(pickedOut.value, matchOut.value, allOut.value) }
const toggleAllIn = () => { pickedIn.value = withAll(pickedIn.value, matchIn.value, allIn.value) }

const busy = ref(false)
const { message, failed } = useFeedback() // les résultats s'affichent en notification
async function run<T>(job: () => Promise<T>, done?: string): Promise<T | undefined> {
  busy.value = true
  message.value = ''
  failed.value = false
  try {
    const r = await job()
    await refresh()
    if (done) message.value = done
    return r
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    busy.value = false
  }
}

const name = ref('')
const newParent = ref('') // '' : premier niveau
const createParents = computed(() => possibleParents(groups.value ?? [], null))
async function create() {
  const created = await run(() => api<Group>('groups', { method: 'POST', body: { name: name.value, parent_id: newParent.value || null } }))
  if (created) {
    message.value = L.created(created.name)
    name.value = ''
    chosenId.value = created.id
  }
}

// Ranger un groupe dans un autre (ou au premier niveau) : enregistré tout de suite.
async function moveGroup(g: Group, parent: string) {
  const p = parent || null
  if (p === g.parent_id) return
  const done = await run(() => api<Group>(`groups/${g.id}/parent`, { method: 'PUT', body: { parent_id: p } }))
  if (done) message.value = L.moved(g.name, p ? (groups.value ?? []).find(x => x.id === p)?.name ?? '' : null)
}

const renaming = ref<string | null>(null) // groupe en cours de renommage
const renameValue = ref('')
function startRename(g: Group) {
  renaming.value = g.id
  renameValue.value = g.name
  nextTick(() => document.getElementById(`rename-${g.id}`)?.focus()) // le clavier écrit tout de suite, Échap annule
}
async function rename(g: Group) {
  const done = await run(() => api<Group>(`groups/${g.id}`, { method: 'PATCH', body: { name: renameValue.value } }))
  if (done) { message.value = L.renamed(g.name, done.name); renaming.value = null }
}
async function remove(g: Group) {
  await run(() => api(`groups/${g.id}`, { method: 'DELETE' }), L.removed(g.name))
  delete drafts[g.id]
}

function showDomains(g: Group) {
  chosenId.value = g.id
  nextTick(() => document.getElementById('g-move')?.scrollIntoView({ block: 'start' }))
}

// Les flèches ne font que préparer le groupe : rien n'est enregistré avant « Enregistrer les domaines ».
function move(add: boolean) {
  const g = chosen.value
  if (!g) return
  const picked = add ? selOut.value : selIn.value
  const now = membersOf(g)
  setDraft(g, add ? [...now, ...picked] : now.filter(id => !picked.includes(id)))
  pickedOut.value = pickedOut.value.filter(id => !picked.includes(id))
  pickedIn.value = pickedIn.value.filter(id => !picked.includes(id))
}
async function saveDomains() {
  const g = chosen.value
  if (!g || !dirty.value) return
  const known = new Set((domains.value ?? []).map(d => d.id)) // un domaine supprimé entre-temps n'est pas renvoyé
  const next = membersOf(g).filter(id => known.has(id))
  const done = await run(() => api<Group>(`groups/${g.id}/domains`, { method: 'PUT', body: { domain_ids: next } }))
  if (done) { delete drafts[g.id]; message.value = L.domainsSaved(g.name, next.length) }
}
function cancelChanges() {
  if (chosen.value) delete drafts[chosen.value.id]
  pickedOut.value = []
  pickedIn.value = []
}

// Les alertes d'un groupe se règlent dans une fenêtre : le groupe en cours de réglage, et la notification à l'enregistrement.
const alertsFor = ref<Group | null>(null)
async function alertsSaved(name: string) {
  await refresh()
  message.value = L.alertsSaved(name)
}

// Des modifications non enregistrées ne se perdent pas sans prévenir.
const anyUnsaved = anyDirty
onBeforeRouteLeave(() => !anyUnsaved.value || window.confirm(L.leave))
const warnUnload = (e: BeforeUnloadEvent) => { if (anyUnsaved.value) e.preventDefault() }
onMounted(() => window.addEventListener('beforeunload', warnUnload))
onBeforeUnmount(() => window.removeEventListener('beforeunload', warnUnload))
</script>

<template>
  <div class="groups">
    <p v-if="dErr || gErr" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!groups || !domains" />
    <template v-else>
      <section class="card" aria-labelledby="g-list">
        <div class="card-head">
          <h2 id="g-list" class="card-title">{{ L.listTitle }}</h2>
          <NuxtLink v-if="groups.length" class="all-alerts" :to="`/${$route.params.espace}/parametres/notifications/alertes-groupes`">{{ L.allAlerts }}</NuxtLink>
        </div>
        <p v-if="!groups.length" class="muted empty">{{ L.empty }}</p>
        <p v-if="groups.length" class="muted help">{{ L.treeHelp }}</p>
        <ul v-if="groups.length" class="list">
          <li v-for="{ group: g, depth } in tree" :key="g.id" class="item" :class="{ on: g.id === chosenId }" :style="{ '--depth': depth }">
            <form v-if="renaming === g.id" class="renaming" @submit.prevent="rename(g)">
              <input :id="`rename-${g.id}`" v-model="renameValue" type="text" class="input" :aria-label="L.renameLabel(g.name)" required maxlength="60" autocomplete="off" @keydown.esc="renaming = null">
              <button type="submit" class="btn primary" :disabled="busy || !renameValue.trim()">{{ L.renameSave }}</button>
              <button type="button" class="btn" @click="renaming = null">{{ L.cancel }}</button>
            </form>
            <template v-else>
              <button type="button" class="pick" :aria-pressed="g.id === chosenId" :aria-label="L.open(g.name)" @click="chosenId = g.id">
                <strong><span v-if="depth" class="sub-mark" aria-hidden="true">↳ </span>{{ g.name }}</strong>
                <span class="muted">{{ L.members(membersOf(g).length) }}<template v-if="fromSubgroups(g)">{{ ` ${L.fromSubgroups(fromSubgroups(g))}` }}</template><template v-if="g.alerts.down || g.alerts.slow"> · {{ L.alertsOn(g.alerts) }}</template><template v-if="dirtyOf(g)"> · <em class="unsaved">{{ L.unsavedShort }}</em></template></span>
              </button>
              <div class="acts">
                <label class="move">
                  <span class="muted">{{ L.parent }}</span>
                  <select class="input" :value="g.parent_id ?? ''" :disabled="busy" :aria-label="L.moveLabel(g.name)" @change="moveGroup(g, ($event.target as HTMLSelectElement).value)">
                    <option value="">{{ L.topLevel }}</option>
                    <option v-for="it in parentsFor(g)" :key="it.group.id" :value="it.group.id">{{ it.path.join(' › ') }}</option>
                  </select>
                </label>
                <button type="button" class="btn" :aria-pressed="g.id === chosenId" @click="showDomains(g)">{{ L.domains }}</button>
                <button type="button" class="btn" :disabled="busy" @click="startRename(g)">{{ L.rename }}</button>
                <button type="button" class="btn" :disabled="busy" @click="alertsFor = g">{{ L.configureAlerts }}</button>
                <ConfirmAction :ask="L.removeAsk(g.name)" :confirm="L.removeConfirm" :disabled="busy" @confirm="remove(g)">{{ L.remove }}</ConfirmAction>
              </div>
            </template>
          </li>
        </ul>
        <form class="create" @submit.prevent="create">
          <label class="field">
            <span>{{ L.name }}</span>
            <input v-model="name" type="text" class="input" :placeholder="L.namePlaceholder" required maxlength="60" autocomplete="off">
          </label>
          <label v-if="groups.length" class="field">
            <span>{{ L.parent }}</span>
            <select v-model="newParent" class="input">
              <option value="">{{ L.topLevel }}</option>
              <option v-for="it in createParents" :key="it.group.id" :value="it.group.id">{{ it.path.join(' › ') }}</option>
            </select>
          </label>
          <button type="submit" class="btn primary" :disabled="busy || !name.trim()">{{ busy ? L.creating : L.create }}</button>
        </form>
      </section>

      <section class="card" aria-labelledby="g-move">
        <h2 id="g-move" class="card-title">{{ chosen ? L.inGroup(pathOf(chosen.id) || chosen.name) : L.domains }}</h2>
        <p v-if="!chosen" class="muted empty">{{ L.pick }}</p>
        <p v-else-if="!sorted.length" class="muted empty">{{ L.noDomains }}</p>
        <template v-else>
          <p class="muted help">{{ L.moveHelp }}</p>
          <div class="shuttle">
            <div class="box">
              <div class="box-head">
                <strong>{{ L.domains }}</strong>
                <span class="muted">{{ L.domainsHint }} · {{ searchOut.trim() ? L.shownOf(outsideShown.length, outside.length) : outside.length }}<template v-if="selOut.length"> · {{ L.selected(selOut.length) }}</template></span>
                <div v-if="outside.length" class="tools">
                  <input v-model="searchOut" type="search" class="input find" :placeholder="L.search" :aria-label="`${L.search} : ${L.domains}`">
                  <button type="button" class="btn all" :disabled="busy || !matchOut.length" @click="toggleAllOut">{{ allOut ? L.deselectAll : L.selectAll }}</button>
                </div>
              </div>
              <p v-if="!outside.length" class="muted empty">{{ L.emptyDomains }}</p>
              <p v-else-if="!outsideShown.length" class="muted empty">{{ L.noMatch }}</p>
              <ul v-else class="doms" :aria-label="L.domains">
                <li v-for="d in outsideShown" :key="d.id">
                  <button type="button" class="dom" :aria-pressed="pickedOut.includes(d.id)" :disabled="busy" @click="toggleOut(d.id)">{{ d.name }}</button>
                </li>
              </ul>
            </div>

            <div class="arrows">
              <button type="button" class="btn arrow" :disabled="busy || !selOut.length" :title="L.add" :aria-label="L.add" @click="move(true)">
                <ArrowIcon dir="right" />
                <span>{{ tr('adm.groups.addShort') }}</span>
              </button>
              <button type="button" class="btn arrow" :disabled="busy || !selIn.length" :title="L.take" :aria-label="L.take" @click="move(false)">
                <ArrowIcon dir="left" />
                <span>{{ tr('adm.groups.takeShort') }}</span>
              </button>
            </div>

            <div class="box">
              <div class="box-head">
                <strong>{{ chosen.name }}</strong>
                <span class="muted">{{ searchIn.trim() ? L.shownOf(insideShown.length, inside.length) : L.members(inside.length) }}<template v-if="selIn.length"> · {{ L.selected(selIn.length) }}</template></span>
                <div v-if="inside.length" class="tools">
                  <input v-model="searchIn" type="search" class="input find" :placeholder="L.search" :aria-label="`${L.search} : ${chosen.name}`">
                  <button type="button" class="btn all" :disabled="busy || !matchIn.length" @click="toggleAllIn">{{ allIn ? L.deselectAll : L.selectAll }}</button>
                </div>
              </div>
              <p v-if="!inside.length" class="muted empty">{{ L.emptyGroup }}</p>
              <p v-else-if="!insideShown.length" class="muted empty">{{ L.noMatch }}</p>
              <ul v-else class="doms" :aria-label="chosen.name">
                <li v-for="d in insideShown" :key="d.id">
                  <button type="button" class="dom" :aria-pressed="pickedIn.includes(d.id)" :disabled="busy" @click="toggleIn(d.id)">{{ d.name }}</button>
                </li>
              </ul>
            </div>
          </div>
          <div class="save-row">
            <span v-if="dirty" class="unsaved-note">{{ L.unsaved }}</span>
            <button v-if="dirty" type="button" class="btn" :disabled="busy" @click="cancelChanges">{{ L.cancelChanges }}</button>
            <button type="button" class="btn primary" :disabled="busy || !dirty" @click="saveDomains">{{ busy ? L.saving : L.saveDomains }}</button>
          </div>
        </template>
      </section>

      <GroupAlertsDialog v-if="alertsFor" :group="alertsFor" @close="alertsFor = null" @saved="alertsSaved" />
      <AdminDependencies :groups="groups" />
    </template>
  </div>
</template>

<style scoped>
.groups { display: grid; gap: 24px; }
.card { display: grid; gap: 14px; padding: 18px 20px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.card-title { margin: 0; font-size: var(--step-1); }
.empty, .help { margin: 0; }
.list { list-style: none; margin: 0; padding: 0; display: grid; border: 1px solid var(--line-soft); border-radius: var(--radius); }
.card-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 6px 16px; }
.all-alerts { font-size: var(--step--1); color: var(--ink-2); }
/* Une grille par ligne : le nom, puis des actions de même hauteur, la liste « Dans » de largeur fixe pour s'aligner. */
.item { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 8px 16px; padding: 6px 8px 6px calc(6px + var(--depth, 0) * 22px); }
.item + .item { border-top: 1px solid var(--line-soft); }
.sub-mark { color: var(--ink-3); font-weight: 400; }
.move { display: flex; align-items: center; gap: 6px; font-size: var(--step--1); }
.move .input { width: 200px; height: 38px; padding: 0 8px; font-size: var(--step--1); }
.acts .btn[aria-pressed='true'] { border-color: var(--ink-2); background: var(--surface-2); }
.item.on { background: var(--surface-2); }
.pick { display: grid; gap: 1px; flex: 1 1 200px; min-width: 0; text-align: left; font: inherit; color: inherit; background: none; border: 0; padding: 6px 10px; border-radius: var(--radius); cursor: pointer; }
.pick:hover { background: var(--surface-2); }
.pick:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
.pick .muted { font-size: var(--step--1); }
.acts, .renaming { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.acts { justify-content: flex-end; }
.renaming { grid-column: 1 / -1; padding: 4px 4px 4px 6px; }
.renaming .input { flex: 1 1 220px; max-width: 360px; }
.create { display: flex; flex-wrap: wrap; align-items: end; gap: 12px; }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); flex: 1 1 240px; max-width: 360px; }

.shuttle { display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); gap: 14px; align-items: stretch; }
.box { display: grid; grid-template-rows: auto minmax(0, 1fr); border: 1px solid var(--line); border-radius: var(--radius); background: var(--paper); min-height: 220px; }
.box-head { display: grid; gap: 2px; padding: 10px 14px; border-bottom: 1px solid var(--line-soft); }
.box-head .muted { font-size: var(--step--1); }
.tools { display: flex; gap: 8px; margin-top: 6px; }
.find { flex: 1; min-width: 0; font-size: var(--step--1); padding: 6px 10px; }
.all { flex: none; padding: 5px 10px; font-size: var(--step--1); }
.save-row { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: 10px 12px; }
.unsaved { font-style: normal; color: var(--degraded); }
.unsaved-note { font-size: var(--step--1); color: var(--degraded); }
.box > .empty { padding: 14px; }
.doms { list-style: none; margin: 0; padding: 4px; max-height: 420px; overflow-y: auto; display: grid; align-content: start; gap: 1px; }
.dom {
  display: flex; align-items: center; gap: 10px; width: 100%; text-align: left; font: inherit; font-family: var(--font-mono); font-size: var(--step--1);
  color: var(--ink); background: none; border: 0; border-radius: 4px; padding: 7px 10px; cursor: pointer; overflow-wrap: anywhere;
}
.dom::before { content: ''; flex: none; width: 14px; height: 14px; border: 1.5px solid var(--ink-3); border-radius: 3px; }
.dom:hover:not(:disabled) { background: var(--surface-2); }
.dom[aria-pressed='true'] { background: var(--surface-2); }
.dom[aria-pressed='true']::before { background: var(--ink) center / 10px no-repeat url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 10 10'%3E%3Cpath d='M1.5 5.2 4 7.6 8.5 2.6' fill='none' stroke='%23000' stroke-width='1.8' stroke-linecap='round' stroke-linejoin='round'/%3E%3C/svg%3E"); border-color: var(--ink); }
.dom:focus-visible { outline: 2px solid var(--focus); outline-offset: -2px; }
.dom:disabled { cursor: wait; opacity: 0.6; }
.arrows { display: flex; flex-direction: column; justify-content: center; gap: 10px; }
.arrow { display: grid; justify-items: center; gap: 2px; min-width: 64px; min-height: 52px; padding: 6px 8px; }
.arrow .arrow-icon { width: 22px; height: 22px; }
.err { margin: 0; color: var(--down); font-weight: 600; }
@media (max-width: 960px) {
  .item { grid-template-columns: minmax(0, 1fr); }
  .acts { justify-content: flex-start; padding: 0 0 4px 10px; }
  .move { flex: 1 1 100%; }
}
@media (max-width: 760px) {
  .shuttle { grid-template-columns: minmax(0, 1fr); }
  .arrows { flex-direction: row; justify-content: center; }
  .arrow .arrow-icon { transform: rotate(90deg); }
}
@media (max-width: 560px) {
  /* Deux colonnes égales : aucun bouton ne reste seul sur sa ligne. */
  .acts { display: grid; grid-template-columns: 1fr 1fr; }
  .move, .acts :deep(.confirm-box) { grid-column: 1 / -1; }
  .move .input { flex: 1; min-width: 0; }
}
</style>
