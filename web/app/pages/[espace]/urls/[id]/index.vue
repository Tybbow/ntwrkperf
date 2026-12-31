<script setup lang="ts">
import type { Check, Monitor } from '~/utils/types'

const L = adminLabels.form
const route = useRoute()
const root = computed(() => `/${String(route.params.espace)}`)
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
const { data: m, error, refresh } = useAdminData<Monitor>(() => `monitors/${id.value}`)
// La confirmation « Modifications enregistrées » est affichée par le formulaire, sous le bouton Enregistrer.
const saved = () => refresh()
const { back } = useUrlsList()

const busy = ref(false)
const failure = ref('')
async function act(method: 'PATCH' | 'DELETE', body?: Record<string, unknown>) {
  busy.value = true
  failure.value = ''
  try {
    await api(`monitors/${id.value}`, { method, body })
    if (method === 'DELETE') await navigateTo(`${root.value}/urls`)
    else await refresh()
  } catch (e) {
    failure.value = apiError(e)
  } finally {
    busy.value = false
  }
}

// « Interroger maintenant » : une mesure tout de suite, enregistrée comme une mesure normale.
const { api } = useAdmin()
const polling = ref(false)
const poll = ref<{ ok: boolean; text: string } | null>(null)
async function pollNow() {
  polling.value = true
  poll.value = null
  try {
    const c = await api<Check>(`monitors/${id.value}/poll`, { method: 'POST' })
    poll.value = c.success
      ? { ok: true, text: tr('adx.urls.pollDone', { done: L.pollDone, code: c.status_code, ms: fmtMs(c.total_ms) }) }
      : { ok: false, text: `${L.pollDone}${tr('lang.colon')} ${errorAt(errorText(c.error), c)}` }
    await refresh()
  } catch (e) {
    poll.value = { ok: false, text: apiError(e) }
  } finally {
    polling.value = false
  }
}
useHead({ title: computed(() => `${m.value?.name ?? L.editTitle} · Administration · ntwrkperf`) })
</script>

<template>
  <div>
    <BackLink :to="back" :label="L.back" />
    <p v-if="error" class="err" role="alert">{{ adminLabels.common.error }}</p>
    <LoadingSpinner v-else-if="!m" />
    <template v-else>
      <header class="head">
        <h1 class="headline">{{ L.editTitle }}</h1>
        <div class="tools">
          <button type="button" class="btn" :disabled="polling" :title="L.pollHelp" @click="pollNow">{{ polling ? L.polling : L.pollNow }}</button>
          <NuxtLinkLocale :to="`/monitors/${m.id}`" class="btn">{{ tr('adx.urls.seePage') }}<SiteMark /></NuxtLinkLocale>
        </div>
      </header>
      <p class="muted intro">{{ L.editIntro }}</p>
      <p v-if="poll" class="pollres" :class="poll.ok ? 'up-t' : 'down-t'" role="status">{{ poll.text }}</p>
      <AdminMonitorForm :key="m.id" :monitor="m" @saved="saved" />
      <div class="manage">
        <button type="button" class="btn" :disabled="busy" :title="m.enabled ? adminLabels.urls.pauseHint : undefined" @click="act('PATCH', { enabled: !m.enabled })">{{ m.enabled ? adminLabels.urls.pause : adminLabels.urls.resume }}</button>
        <ConfirmAction :ask="adminLabels.urls.removeAsk" :confirm="adminLabels.urls.removeConfirm" :disabled="busy" @confirm="act('DELETE')">{{ adminLabels.urls.remove }}</ConfirmAction>
        <p v-if="failure" class="err" role="alert">{{ failure }}</p>
      </div>
    </template>
  </div>
</template>

<style scoped>
.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; }
.tools { display: flex; flex-wrap: wrap; gap: 8px; }
.intro { margin: 12px 0 28px; max-width: 60ch; }
.err { color: var(--down); font-weight: 600; }
.up-t { color: var(--up); }
.down-t { color: var(--down); }
.pollres { margin: -12px 0 24px; font-size: var(--step--1); font-weight: 600; overflow-wrap: anywhere; }
.manage { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; max-width: 760px; margin-top: 28px; padding-top: 20px; border-top: 1px solid var(--line); }
</style>
