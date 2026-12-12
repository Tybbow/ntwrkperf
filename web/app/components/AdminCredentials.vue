<script setup lang="ts">
// Identifiants (Basic, Bearer, en-tête) : créés ici, choisis dans le formulaire de chaque URL. La valeur secrète n'est
// jamais renvoyée par le serveur : à la modification, un champ vide la conserve.
import type { Credential } from '~/utils/types'

const L = adminLabels.credentials
const { api } = useAdmin()
const { data: list, error, refresh } = useAdminData<Credential[]>('credentials')

type Draft = { id: string | null; name: string; kind: Credential['kind']; header_name: string; username: string; secret: string }
const blank = (): Draft => ({ id: null, name: '', kind: 'bearer', header_name: '', username: '', secret: '' })
const draft = ref<Draft | null>(null)
const asking = ref<string | null>(null) // identifiant dont on demande la confirmation de suppression
const { message, failed } = useFeedback(m => /SECRETS_KEY/.test(m)) // notification ; le cas SECRETS_KEY a son encadré
const busy = ref(false)

const secretLabel = computed(() => !draft.value ? '' : draft.value.kind === 'basic' ? L.secretBasic : draft.value.kind === 'bearer' ? L.secretBearer : L.secretHeader)

function open(c?: Credential) {
  message.value = ''
  asking.value = null
  draft.value = c ? { id: c.id, name: c.name, kind: c.kind, header_name: c.header_name, username: c.username, secret: '' } : blank()
}

async function run(job: () => Promise<unknown>, done: string) {
  busy.value = true
  message.value = ''
  failed.value = false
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

async function save() {
  const d = draft.value!
  const body = { name: d.name, kind: d.kind, header_name: d.header_name, username: d.username, secret: d.secret }
  const ok = await run(
    () => d.id ? api(`credentials/${d.id}`, { method: 'PATCH', body }) : api('credentials', { method: 'POST', body }),
    tr(d.id ? 'adx.cred.modified' : 'adx.cred.added'),
  )
  if (ok) draft.value = null
}

async function remove(c: Credential) {
  if (await run(() => api(`credentials/${c.id}`, { method: 'DELETE' }), tr('adx.cred.removed'))) asking.value = null
  else asking.value = null
}

const hasKeyProblem = computed(() => failed.value && /SECRETS_KEY/.test(message.value))
</script>

<template>
  <section class="creds">
    <p class="muted lead">{{ L.intro }}</p>
    <p v-if="hasKeyProblem" class="msg down-t" role="alert">{{ L.noKey }}</p>

    <p v-if="error" class="msg down-t" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!list" />
    <template v-else>
      <p v-if="!list.length && !draft" class="muted">{{ L.empty }}</p>
      <ul v-if="list.length" class="list">
        <li v-for="c in list" :key="c.id" class="item">
          <div class="who">
            <strong>{{ c.name }}</strong>
            <span class="muted">{{ L.kindShort[c.kind] }}<template v-if="c.kind === 'basic'"> · {{ c.username }}</template><template v-if="c.kind === 'header'"> · {{ c.header_name }}</template> · {{ L.used(c.used_by) }}</span>
          </div>
          <div v-if="asking === c.id" class="ask">
            <span>{{ L.removeAsk(c.name) }}</span>
            <button type="button" class="btn danger" :disabled="busy" @click="remove(c)">{{ L.removeConfirm }}</button>
            <button type="button" class="btn" @click="asking = null">{{ L.cancel }}</button>
          </div>
          <div v-else class="acts">
            <button type="button" class="btn" @click="open(c)">{{ L.edit }}</button>
            <button type="button" class="btn" @click="asking = c.id; draft = null">{{ L.remove }}</button>
          </div>
        </li>
      </ul>

      <form v-if="draft" class="form" @submit.prevent="save">
        <label class="field">
          <span>{{ L.name }}</span>
          <input v-model="draft.name" type="text" class="input" :placeholder="L.namePlaceholder" required maxlength="80" autocomplete="off">
        </label>
        <label class="field">
          <span>{{ L.kind }}</span>
          <select v-model="draft.kind" class="input">
            <option v-for="(label, k) in L.kinds" :key="k" :value="k">{{ label }}</option>
          </select>
        </label>
        <label v-if="draft.kind === 'basic'" class="field">
          <span>{{ L.username }}</span>
          <input v-model="draft.username" type="text" class="input" required autocomplete="off">
        </label>
        <label v-if="draft.kind === 'header'" class="field">
          <span>{{ L.headerName }}</span>
          <input v-model="draft.header_name" type="text" class="input mono" :placeholder="L.headerPlaceholder" required autocomplete="off" spellcheck="false">
        </label>
        <label class="field">
          <span>{{ secretLabel }}</span>
          <input v-model="draft.secret" type="password" class="input mono" :required="!draft.id" autocomplete="new-password" spellcheck="false"
                 :placeholder="draft.id ? L.secretKeep : ''">
        </label>
        <div class="acts">
          <button type="submit" class="btn primary" :disabled="busy">{{ busy ? L.saving : L.save }}</button>
          <button type="button" class="btn" @click="draft = null">{{ L.cancel }}</button>
        </div>
      </form>
      <div v-else class="acts"><button type="button" class="btn" @click="open()">{{ L.add }}</button></div>

    </template>
  </section>
</template>

<style scoped>
.creds { display: grid; gap: 14px; }
.lead { margin: 0; max-width: 66ch; }
.list { list-style: none; margin: 0; padding: 0; display: grid; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.item { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px 16px; padding: 12px 16px; }
.item + .item { border-top: 1px solid var(--line-soft); }
.who { display: grid; gap: 2px; min-width: 0; }
.who .muted { font-size: var(--step--1); overflow-wrap: anywhere; }
.acts, .ask { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.ask span { font-size: var(--step--1); }
.form { display: grid; gap: 14px; max-width: 460px; padding: 16px; border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.mono { font-family: var(--font-mono); font-size: var(--step--1); }
.up-t { color: var(--up); }
.down-t { color: var(--down); }
.msg { margin: 0; font-weight: 600; overflow-wrap: anywhere; }
</style>
