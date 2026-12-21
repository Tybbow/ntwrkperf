<script setup lang="ts">
// Groupes d'utilisateurs : un compte appartient à un ou plusieurs groupes. Le groupe des administrateurs voit et gère tout.
import type { Group, UserGroup } from '~/utils/types'

const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('menu.systeme.groupes-utilisateurs.label')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })
const { api } = useAdmin()
const { data: groups, error, refresh } = useAdminData<UserGroup[]>('user-groups')
const { data: dgroups } = useAdminData<Group[]>('groups')
const { message, failed } = useFeedback()

const name = ref('')
const description = ref('')
const editing = ref<string | null>(null)
const draft = reactive({ name: '', description: '' })
const newAccess = ref<Record<string, string>>({})
const draftAccess = ref<Record<string, string>>({})
const toAccess = (m: Record<string, string>) => Object.entries(m).filter(([, level]) => level).map(([group_id, level]) => ({ group_id, level }))
const toMap = (g: UserGroup) => Object.fromEntries(g.access.map(a => [a.group_id, a.level]))
const busy = ref(false)

async function run(fn: () => Promise<unknown>, ok?: string) {
  busy.value = true
  try { await fn(); await refresh(); failed.value = false; if (ok) message.value = ok } catch (e: any) { failed.value = true; message.value = e?.data?.statusMessage || e?.statusMessage || t('adm.common.error') } finally { busy.value = false }
}
const create = () => run(async () => {
  await api('user-groups', { method: 'POST', body: { name: name.value, description: description.value, access: toAccess(newAccess.value) } })
  name.value = ''
  description.value = ''
  newAccess.value = {}
}, t('set.saved'))
const startEdit = (g: UserGroup) => { editing.value = g.id; draft.name = g.name; draft.description = g.description; draftAccess.value = toMap(g) }
const save = (g: UserGroup) => run(async () => {
  await api(`user-groups/${g.id}`, { method: 'PATCH', body: { name: draft.name, description: draft.description, ...(g.is_admin ? {} : { access: toAccess(draftAccess.value) }) } })
  editing.value = null
}, t('set.saved'))
const remove = (g: UserGroup) => run(() => api(`user-groups/${g.id}`, { method: 'DELETE' }))
</script>

<template>
  <SettingsPanel :title="t('menu.systeme.groupes-utilisateurs.label')" :intro="t('adx.userGroups.intro')" :help="settingsHelp.groupesUtilisateurs">
    <p v-if="error" class="sp-msg sp-bad" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!groups" />
    <template v-else>

      <div class="sp-card">
        <div class="sp-card-head">{{ t('adx.userGroups.list') }}</div>
        <div class="sp-card-body">
          <div v-for="g in groups" :key="g.id" class="grp sp-row">
            <div v-if="editing === g.id" class="edit">
              <input v-model="draft.name" class="input" maxlength="60" :disabled="g.is_admin" :aria-label="t('adx.userGroups.name')">
              <input v-model="draft.description" class="input" maxlength="300" :aria-label="t('adx.userGroups.description')">
              <UserGroupAccess v-if="!g.is_admin" v-model="draftAccess" :groups="dgroups ?? []" />
              <small v-else class="sp-note">{{ t('adx.userGroups.accessAll') }}</small>
            </div>
            <div v-else>
              <strong>{{ g.name }}</strong>
              <span v-if="g.is_admin" class="sp-tag">{{ t('adx.userGroups.adminTag') }}</span>
              <small class="sp-note">{{ g.description }}</small>
              <small class="sp-note">{{ t('adx.userGroups.members', { n: g.members }, g.members) }}</small>
              <small class="sp-note">{{ g.is_admin ? t('adx.userGroups.accessAll') : t('adx.userGroups.accessCount', { n: g.access.length }, g.access.length) }}</small>
            </div>
            <div class="acts">
              <template v-if="editing === g.id">
                <button type="button" class="btn primary" :disabled="busy" @click="save(g)">{{ S.save }}</button>
                <button type="button" class="btn" @click="editing = null">{{ t('adx.users.cancel') }}</button>
              </template>
              <template v-else>
                <button type="button" class="btn" @click="startEdit(g)">{{ t('adx.userGroups.edit') }}</button>
                <ConfirmAction v-if="!g.is_admin" :ask="t('adx.userGroups.deleteAsk', { name: g.name })" :confirm="t('adx.users.delete')" :disabled="busy" @confirm="remove(g)">{{ t('adx.users.delete') }}</ConfirmAction>
              </template>
            </div>
          </div>
        </div>
      </div>
      <form class="sp-card" @submit.prevent="create">
        <div class="sp-card-head">{{ t('adx.userGroups.add') }}</div>
        <div class="sp-card-body">
          <div class="sp-row">
            <label class="sp-label" for="g-name">{{ t('adx.userGroups.name') }}</label>
            <span class="sp-value"><input id="g-name" v-model="name" class="input" required maxlength="60" autocomplete="off"></span>
          </div>
          <div class="sp-row">
            <label class="sp-label" for="g-desc">{{ t('adx.userGroups.description') }}</label>
            <span class="sp-value"><input id="g-desc" v-model="description" class="input" maxlength="300" autocomplete="off"></span>
          </div>
          <div class="sp-row">
            <span class="sp-label">{{ t('adx.userGroups.access') }}<small class="sp-note">{{ t('adx.userGroups.accessHelp') }}</small></span>
            <span class="sp-value"><UserGroupAccess v-model="newAccess" :groups="dgroups ?? []" /></span>
          </div>
        </div>
        <div class="sp-actions"><button type="submit" class="btn primary" :disabled="busy || !name.trim()">{{ t('adx.userGroups.create') }}</button></div>
      </form>
    </template>
  </SettingsPanel>
</template>

<style scoped>
.grp { grid-template-columns: minmax(0, 1fr) auto; align-items: start; }
.grp .sp-tag { margin-left: 8px; }
.grp .sp-note { display: block; }
.edit { display: grid; gap: 8px; }
.acts { display: flex; flex-wrap: wrap; gap: 8px; justify-content: flex-end; }
</style>
