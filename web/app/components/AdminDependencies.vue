<script setup lang="ts">
// Dépendances fonctionnelles entre groupes : « A dépend de B ». Une couche facultative de la carte, qui signale un impact
// potentiel sans changer l'état d'un groupe, ses alertes ni ses incidents. Ajouter (le serveur refuse un groupe qui
// dépendrait de lui-même, un doublon et une boucle, chemin à l'appui), changer le libellé ou le caractère indispensable,
// supprimer. Un groupe supprimé emporte ses dépendances.
import type { DependencyView, Group, GroupDependency } from '~/utils/types'

const props = defineProps<{ groups: Group[] }>()
const { t } = useI18n()
const { api } = useAdmin()
const { site } = useSite()
const { data, error, refresh } = useApi<DependencyView>('/api/groups/dependencies')
watch(() => props.groups, () => { refresh() }) // un groupe supprimé emporte ses dépendances

const tree = computed(() => groupTree(props.groups))
const pathOf = (id: string) => tree.value.find(it => it.group.id === id)?.path.join(' › ') ?? '?'
const options = computed(() => tree.value.map(it => ({ id: it.group.id, label: `${'   '.repeat(it.depth)}${it.depth ? '↳ ' : ''}${it.group.name}` })))
const edges = computed(() => [...(data.value?.edges ?? [])].sort((a, b) => pathOf(a.group_id).localeCompare(pathOf(b.group_id), langTag()) || pathOf(a.depends_on).localeCompare(pathOf(b.depends_on), langTag())))

const from = ref('')
const to = ref('')
const label = ref('')
const required = ref(true)
const busy = ref(false)
const { message, failed } = useFeedback()
async function run(job: () => Promise<unknown>, done: string) {
  busy.value = true
  failed.value = false
  message.value = ''
  try {
    await job()
    await refresh()
    message.value = done
    return true
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
    return false
  } finally {
    busy.value = false
  }
}
async function add() {
  const ok = await run(() => api('groups/dependencies', { method: 'POST', body: { group_id: from.value, depends_on: to.value, label: label.value, required: required.value } }),
    t('adm.deps.added', { from: pathOf(from.value), to: pathOf(to.value) }))
  if (ok) { label.value = ''; to.value = '' }
}
const setRequired = (d: GroupDependency, v: boolean) => run(() => api(`groups/dependencies/${d.id}`, { method: 'PATCH', body: { required: v } }), t('adm.deps.saved'))
const labels = reactive<Record<string, string>>({})
const labelOf = (d: GroupDependency) => labels[d.id] ?? d.label
async function saveLabel(d: GroupDependency) {
  if (labelOf(d).trim() === d.label) return
  if (await run(() => api(`groups/dependencies/${d.id}`, { method: 'PATCH', body: { label: labelOf(d) } }), t('adm.deps.saved'))) delete labels[d.id]
}
const remove = (d: GroupDependency) => run(() => api(`groups/dependencies/${d.id}`, { method: 'DELETE' }), t('adm.deps.removed', { from: pathOf(d.group_id), to: pathOf(d.depends_on) }))
</script>

<template>
  <section class="card" aria-labelledby="deps-title">
    <h2 id="deps-title" class="card-title">{{ t('adm.deps.title') }}</h2>
    <p class="muted help">{{ t('adm.deps.help') }}</p>
    <p v-if="site?.dependencies === false" class="muted help">{{ t('adm.deps.off') }}</p>
    <p v-if="error" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <template v-else-if="data">
      <p v-if="groups.length < 2" class="muted">{{ t('adm.deps.needTwo') }}</p>
      <p class="muted help">{{ t('adm.deps.convention') }}</p>
      <p v-if="!edges.length" class="muted">{{ t('adm.deps.empty') }}</p>
      <ul v-else class="list">
        <li v-for="d in edges" :key="d.id" class="item">
          <span class="rel"><strong>{{ pathOf(d.group_id) }}</strong> <ArrowIcon /><span class="sr-only">{{ t('adm.deps.dependsOn') }}</span> <strong>{{ pathOf(d.depends_on) }}</strong></span>
          <input
            :value="labelOf(d)" type="text" class="input small" maxlength="120" :aria-label="t('adm.deps.labelOf', { from: pathOf(d.group_id), to: pathOf(d.depends_on) })"
            @input="labels[d.id] = ($event.target as HTMLInputElement).value" @change="saveLabel(d)" @keydown.enter.prevent="saveLabel(d)"
          >
          <label class="check"><input type="checkbox" :checked="d.required" :disabled="busy" @change="setRequired(d, ($event.target as HTMLInputElement).checked)">{{ t('adm.deps.required') }}</label>
          <ConfirmAction :ask="t('adm.deps.removeAsk', { from: pathOf(d.group_id), to: pathOf(d.depends_on) })" :confirm="t('adm.deps.remove')" :disabled="busy" @confirm="remove(d)">{{ t('adm.deps.remove') }}</ConfirmAction>
        </li>
      </ul>
      <form v-if="groups.length >= 2" class="add" @submit.prevent="add">
        <div class="pair">
          <label class="field">{{ t('adm.deps.from') }}
            <select v-model="from" class="input" required>
              <option value="" disabled>{{ t('adm.deps.pick') }}</option>
              <option v-for="o in options" :key="o.id" :value="o.id">{{ o.label }}</option>
            </select>
          </label>
          <span class="arrow"><ArrowIcon /></span>
          <label class="field">{{ t('adm.deps.to') }}
            <select v-model="to" class="input" required>
              <option value="" disabled>{{ t('adm.deps.pick') }}</option>
              <option v-for="o in options" :key="o.id" :value="o.id" :disabled="o.id === from">{{ o.label }}</option>
            </select>
          </label>
        </div>
        <label class="field">{{ t('adm.deps.label') }}
          <input v-model="label" type="text" class="input" maxlength="120" autocomplete="off" :placeholder="t('adm.deps.labelHint')">
        </label>
        <label class="check"><input v-model="required" type="checkbox">{{ t('adm.deps.required') }}</label>
        <button type="submit" class="btn primary" :disabled="busy || !from || !to">{{ t('adm.deps.add') }}</button>
      </form>
    </template>
    <LoadingSpinner v-else />
  </section>
</template>

<style scoped>
.card { display: grid; gap: 14px; padding: 18px 20px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.card-title { margin: 0; font-size: var(--step-1); }
.help { margin: 0; max-width: 85ch; }
.add { display: flex; flex-wrap: wrap; align-items: end; gap: 12px; }
.pair { flex: 2 1 440px; max-width: 640px; display: grid; grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr); gap: 12px; align-items: end; }
.pair .field { max-width: none; }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); flex: 1 1 200px; max-width: 300px; min-width: 0; }
.arrow { display: grid; place-items: center; height: 40px; color: var(--ink-2); }
.check { display: inline-flex; align-items: center; gap: 6px; min-height: 40px; font-size: var(--step--1); white-space: nowrap; }
.list { list-style: none; margin: 0; padding: 0; display: grid; border: 1px solid var(--line-soft); border-radius: var(--radius); }
.item { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; padding: 8px 10px; }
.item + .item { border-top: 1px solid var(--line-soft); }
.rel { flex: 1 1 260px; min-width: 0; overflow-wrap: anywhere; }
.rel strong { font-weight: 500; }
.input.small { padding: 5px 8px; font-size: var(--step--1); flex: 1 1 160px; max-width: 260px; }
.item > .btn { margin-left: auto; }
@media (max-width: 640px) {
  .pair { flex-basis: 100%; grid-template-columns: minmax(0, 1fr); gap: 6px; }
  .arrow { height: auto; transform: rotate(90deg); justify-self: center; }
  .add > .field { max-width: none; }
}
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
</style>
