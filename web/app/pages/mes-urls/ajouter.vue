<script setup lang="ts">
// Ajouter une URL dans un espace, de deux façons. Basique : l'adresse, la fréquence, un texte attendu et les alertes. Avancé :
// le formulaire de l'administration, sans les réglages interdits aux URL d'espace (voir AdminMonitorForm).
import type { Monitor, MonitorDefaults, SpaceInfo } from '~/utils/types'

const { t } = useI18n()
const localePath = useLocalePath()
const route = useRoute()
const router = useRouter()
useHead({ title: () => `${t('acc.space.add')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })
definePageMeta({ middleware: 'account' })

const { data, error } = useFetch<{ spaces: SpaceInfo[]; limits: { max_urls: number; min_interval: number }; defaults: MonitorDefaults }>('/api/spaces', { server: false, lazy: true })
const space = computed(() => {
  const list = (data.value?.spaces ?? []).filter(s => s.role === 'admin')
  return list.find(s => s.id === route.query.espace) ?? list[0]
})
const min = computed(() => data.value?.limits.min_interval ?? 60)
const back = computed(() => localePath({ path: '/mes-urls', query: space.value ? { espace: space.value.id } : {} }))

const advanced = computed(() => route.query.mode === 'avance')
const setMode = (on: boolean) => router.replace({ query: { ...route.query, mode: on ? 'avance' : undefined } })

// ---- mode basique ----
const form = reactive({ url: '', name: '', interval: 0, isPublic: false, fetchIcon: true, expectedBody: '', alert: alertFormFrom() })
// La fréquence par défaut de la plateforme, sans descendre sous le minimum des espaces.
const usual = computed(() => Math.max(data.value?.defaults.interval_seconds ?? 0, min.value))
// Fréquences proposées : celles de la liste que l'administration permet, avec toujours le minimum et la valeur par défaut exacts (90 s, 2 h…).
const intervals = computed(() => [...new Set([min.value, 60, 120, 300, 600, 1800, 3600, usual.value])].filter(i => i >= min.value).sort((a, b) => a - b))
// Les valeurs par défaut préremplissent ce formulaire ; il n'envoie pas celles qu'il ne montre pas, et l'API les applique.
watch(data, (d) => { if (d) { form.interval = usual.value; form.alert = alertFormFrom(d.defaults) } }, { immediate: true })

const { toast } = useToasts()
async function added(m: { id: string; name: string; url: string }) {
  toast({ id: `ajoutee-${m.id}`, kind: 'ok', title: t('acc.space.added'), text: m.name || m.url, to: localePath(`/monitors/${m.id}`), ms: 5000 })
  await navigateTo(back.value)
}
const busy = ref(false)
const failure = ref('')
async function add() {
  busy.value = true
  failure.value = ''
  try {
    const m = await accountApi<Monitor>('monitors', {
      method: 'POST',
      body: {
        url: form.url.trim(), name: form.name.trim() || undefined, interval_seconds: form.interval, expected_body: form.expectedBody,
        is_public: form.isPublic, fetch_icon: form.fetchIcon, space_id: space.value!.id, ...alertPayload(form.alert),
      },
    })
    await added(m)
  } catch (e) {
    failure.value = apiError(e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="page">
    <BackLink :to="back" :label="t('acc.space.title')" />
    <h1 class="headline">{{ t('acc.space.add') }}</h1>
    <p v-if="error" class="err" role="alert">{{ t('acc.space.error') }}</p>
    <LoadingSpinner v-else-if="!data" />
    <p v-else-if="!space" class="muted">{{ t('acc.space.notAdmin') }}</p>
    <template v-else>
      <p class="muted small">{{ t('acc.space.quota', { n: space.urls, max: data.limits.max_urls }) }} · {{ t('acc.space.limits', { s: min }) }}</p>
      <div class="toggle" role="group" :aria-label="t('acc.space.mode')">
        <button type="button" :aria-pressed="!advanced" @click="setMode(false)">{{ t('acc.space.basic') }}</button>
        <button type="button" :aria-pressed="advanced" @click="setMode(true)">{{ t('acc.space.advanced') }}</button>
      </div>

      <form v-if="!advanced" class="form" @submit.prevent="add">
        <label class="field"><span>{{ t('acc.space.url') }}</span><input v-model="form.url" type="url" class="input" required placeholder="https://example.com/" maxlength="2000"></label>
        <label class="field"><span>{{ t('acc.space.name') }}</span><input v-model="form.name" class="input" maxlength="120"></label>
        <label class="field narrow">
          <span>{{ t('acc.space.interval') }}</span>
          <select v-model.number="form.interval" class="input"><option v-for="s in intervals" :key="s" :value="s">{{ everyLabel(t, s) }}</option></select>
        </label>
        <label class="field">
          <span>{{ adminLabels.form.text }}</span>
          <input v-model="form.expectedBody" class="input" :placeholder="adminLabels.form.textPlaceholder">
        </label>
        <label class="check"><input v-model="form.isPublic" type="checkbox">{{ t('acc.space.makePublicOnAdd') }}</label>
        <label class="check">
          <input v-model="form.fetchIcon" type="checkbox" aria-describedby="fetch-icon-hint">{{ t('acc.space.fetchIcon') }}
        </label>
        <small id="fetch-icon-hint" class="muted">{{ t('acc.space.fetchIconHint') }}</small>

        <fieldset class="alerts">
          <legend class="section-title">{{ adminLabels.form.alerts }}</legend>
          <p class="muted small">{{ t('acc.space.alertsMail') }} <NuxtLinkLocale to="/compte">{{ t('acc.space.alertsNoteLink') }}</NuxtLinkLocale></p>
          <AlertFields :form="form.alert" />
        </fieldset>

        <p v-if="failure" class="err" role="alert">{{ failure }}</p>
        <div class="actions">
          <button type="submit" class="btn primary" :disabled="busy || !form.url">{{ busy ? adminLabels.form.adding : adminLabels.form.add }}</button>
          <NuxtLink :to="back" class="btn">{{ adminLabels.urls.cancel }}</NuxtLink>
        </div>
      </form>
      <!-- L'adresse et le nom déjà saisis suivent d'un mode à l'autre. -->
      <AdminMonitorForm
        v-else :key="space.id" :space="{ id: space.id, minInterval: min, cancelTo: back, url: form.url, name: form.name, defaults: data.defaults }"
        @saved="added"
      />
    </template>
  </div>
</template>

<style scoped>
.page { display: grid; gap: 16px; }
.page > * { min-width: 0; }
.headline { margin: 0; }
.small { margin: 0; font-size: var(--step--1); }
.toggle { display: inline-flex; justify-self: start; gap: 2px; border: 1px solid var(--line); border-radius: var(--radius); padding: 2px; background: var(--surface); }
.toggle button { border: 0; background: none; color: var(--ink-2); font: inherit; font-size: var(--step--1); padding: 6px 16px; border-radius: 4px; cursor: pointer; }
.toggle button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.toggle button:hover:not([aria-pressed='true']) { color: var(--ink); }
.form { display: grid; gap: 16px; max-width: 760px; }
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.field.narrow { max-width: 260px; }
.check { display: flex; align-items: center; gap: 8px; font-size: var(--step--1); }
.alerts { display: grid; gap: 12px; margin: 8px 0 0; padding: 16px 0 0; border: 0; border-top: 1px solid var(--line); }
.alerts legend { float: left; width: 100%; padding: 0; }
.actions { display: flex; flex-wrap: wrap; gap: 12px; }
.actions a { text-decoration: none; }
.err { margin: 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
@media (max-width: 640px) {
  .toggle { display: grid; grid-template-columns: 1fr 1fr; justify-self: stretch; }
  .toggle button, .actions .btn, .check { min-height: 44px; }
}
</style>
