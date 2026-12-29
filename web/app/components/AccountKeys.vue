<script setup lang="ts">
// Mes clés d'API : un script lit avec elles les domaines et les URL du compte, sans rien pouvoir modifier. La clé n'est montrée
// qu'une fois, à sa création : le serveur n'en garde que l'empreinte.
interface ApiKey { id: string; name: string; created_at: string; last_used_at: string | null }
const { t } = useI18n()
const { message: msg, failed } = useFeedback()
const keys = ref<ApiKey[]>([])
const max = ref(5)
const ready = ref(false)
const busy = ref(false)
const name = ref('')
const fresh = ref('') // la clé qui vient d'être créée
const copied = ref(false)

const error = (e: any) => e?.data?.statusMessage || e?.statusMessage || t('acc.space.error')
async function load() {
  const r = await $fetch<{ keys: ApiKey[]; max: number }>('/api/auth/keys')
  keys.value = r.keys
  max.value = r.max
  ready.value = true
}
async function run(action: () => Promise<string>) {
  busy.value = true
  msg.value = ''
  try {
    const done = await action()
    await load()
    failed.value = false
    msg.value = done
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
const create = () => run(async () => {
  fresh.value = ''
  copied.value = false
  fresh.value = (await $fetch<{ key: string }>('/api/auth/keys', { method: 'POST', body: { name: name.value } })).key
  name.value = ''
  return t('acc.keys.created')
})
const revoke = (k: ApiKey) => run(async () => {
  fresh.value = ''
  await $fetch(`/api/auth/keys/${k.id}`, { method: 'DELETE' })
  return t('acc.keys.revoked')
})
async function copy() {
  try {
    await navigator.clipboard.writeText(fresh.value)
    copied.value = true
  } catch { /* presse-papiers indisponible (page non sécurisée) : la clé reste sélectionnable */ }
}
onMounted(() => load().catch((e) => {
  failed.value = true
  msg.value = error(e)
}))
</script>

<template>
  <section class="card keys">
    <h2>{{ t('acc.keys.title') }}</h2>
    <p class="muted small">{{ t('acc.keys.help') }} <NuxtLinkLocale to="/rapport">{{ t('acc.keys.reportLink') }}</NuxtLinkLocale></p>
    <template v-if="ready">
      <div v-if="fresh" class="fresh">
        <p class="small">{{ t('acc.keys.copyNow') }}</p>
        <div class="row">
          <input :value="fresh" type="text" readonly :aria-label="t('acc.keys.title')" @focus="($event.target as HTMLInputElement).select()">
          <button type="button" class="btn" @click="copy">{{ copied ? t('code.copied') : t('code.copy') }}</button>
        </div>
      </div>
      <p v-if="!keys.length" class="muted small">{{ t('acc.keys.none') }}</p>
      <ul v-else>
        <li v-for="k in keys" :key="k.id">
          <span class="who">
            <strong>{{ k.name }}</strong>
            <small class="muted">{{ t('acc.keys.createdOn', { date: fmtDateTime(k.created_at) }) }} · {{ k.last_used_at ? t('acc.keys.lastUsed', { date: fmtDateTime(k.last_used_at) }) : t('acc.keys.neverUsed') }}</small>
          </span>
          <ConfirmAction :ask="t('acc.keys.revokeAsk', { name: k.name })" :confirm="t('acc.keys.revoke')" :disabled="busy" @confirm="revoke(k)">
            {{ t('acc.keys.revoke') }}
          </ConfirmAction>
        </li>
      </ul>
      <p v-if="keys.length >= max" class="muted small">{{ t('acc.keys.max', { n: max }) }}</p>
      <form v-else class="row" @submit.prevent="create">
        <label class="field"><span>{{ t('acc.keys.name') }}</span><input v-model="name" type="text" required maxlength="40" autocomplete="off"></label>
        <button type="submit" class="btn" :disabled="busy || !name.trim()">{{ t('acc.keys.create') }}</button>
      </form>
      <p class="muted small">{{ t('acc.keys.password') }}</p>
    </template>
  </section>
</template>

<style scoped>
.card { display: grid; gap: 12px; padding: 18px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.card h2 { margin: 0; font-size: var(--step-1); }
.card p { margin: 0; }
.small { font-size: var(--step--1); }
ul { list-style: none; margin: 0; padding: 0; }
li { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; padding: 10px 0; border-top: 1px solid var(--line); }
li:last-child { border-bottom: 1px solid var(--line); }
.who { display: grid; gap: 2px; min-width: 0; overflow-wrap: anywhere; }
.fresh { display: grid; gap: 8px; padding: 10px 14px; border: 1px solid var(--up); border-radius: var(--radius); }
.row { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 10px; }
.field { display: grid; flex: 1 1 220px; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
input { font: inherit; color: var(--ink); background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; min-width: 0; }
.fresh input { flex: 1 1 220px; font-family: var(--font-mono); font-size: var(--step--1); }
.btn { font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
</style>
