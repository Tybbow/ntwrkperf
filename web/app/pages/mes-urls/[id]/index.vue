<script setup lang="ts">
// Modifier une URL d'un espace qu'on administre : le formulaire de l'administration, sans les réglages interdits aux URL d'espace.
// Les réglages viennent de /settings : la fiche publique masque les vérifications privées, les enregistrer les effacerait.
import type { Check, Monitor } from '~/utils/types'

const { t } = useI18n()
const route = useRoute()
const localePath = useLocalePath()
definePageMeta({ middleware: 'account' })
const id = computed(() => String(route.params.id ?? '').match(/^[0-9A-Za-z]{10}$/)?.[0] ?? '0000000000')
const L = adminLabels.form
const { data: m, error } = useFetch<Monitor>(() => `/api/monitors/${id.value}/settings`, { server: false, lazy: true })
const { data: spaces } = useFetch<{ limits: { min_interval: number } }>('/api/spaces', { server: false, lazy: true })
const back = computed(() => localePath('/mes-urls'))
useHead({ title: () => `${m.value?.name ?? L.editTitle} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })

// « Interroger maintenant » : une mesure tout de suite, enregistrée comme une mesure normale.
const polling = ref(false)
const poll = ref<{ ok: boolean; text: string } | null>(null)
async function pollNow() {
  polling.value = true
  poll.value = null
  try {
    const c = await accountApi<Check>(`monitors/${id.value}/poll`, { method: 'POST' })
    poll.value = c.success
      ? { ok: true, text: t('adx.urls.pollDone', { done: L.pollDone, code: c.status_code, ms: fmtMs(c.total_ms) }) }
      : { ok: false, text: `${L.pollDone}${t('lang.colon')} ${errorAt(errorText(c.error), c)}` }
  } catch (e) {
    poll.value = { ok: false, text: apiError(e) }
  } finally {
    polling.value = false
  }
}
</script>

<template>
  <div class="page">
    <BackLink :to="back" :label="t('acc.space.title')" />
    <p v-if="error" class="err" role="alert">{{ t('acc.space.notAdmin') }}</p>
    <LoadingSpinner v-else-if="!m || !spaces" />
    <template v-else>
      <header class="head">
        <h1 class="headline">{{ L.editTitle }}</h1>
        <div class="tools">
          <button type="button" class="btn" :disabled="polling" :title="L.pollHelp" @click="pollNow">{{ polling ? L.polling : L.pollNow }}</button>
          <NuxtLinkLocale :to="`/mes-urls/${m.id}/maintenance`" class="btn">{{ t('acc.space.maintenance') }}</NuxtLinkLocale>
          <NuxtLinkLocale :to="`/monitors/${m.id}`" class="btn">{{ t('adx.urls.seePage') }}</NuxtLinkLocale>
        </div>
      </header>
      <p class="muted intro">{{ L.editIntro }}</p>
      <p v-if="poll" class="pollres" :class="poll.ok ? 'up-t' : 'down-t'" role="status">{{ poll.text }}</p>
      <AdminMonitorForm :key="m.id" :monitor="m" :space="{ id: '', minInterval: spaces.limits.min_interval, cancelTo: back }" />
    </template>
  </div>
</template>

<style scoped>
.page { display: grid; gap: 16px; }
.page > * { min-width: 0; }
.head { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 24px; }
.head .headline { margin: 0; }
.tools { display: flex; flex-wrap: wrap; gap: 8px; }
.tools a { text-decoration: none; }
.intro { margin: 0; max-width: 60ch; }
.pollres { margin: 0; font-size: var(--step--1); font-weight: 600; overflow-wrap: anywhere; }
.up-t { color: var(--up); }
.down-t, .err { color: var(--down); }
.err { font-weight: 600; }
</style>
