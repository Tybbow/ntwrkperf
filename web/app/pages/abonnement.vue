<script setup lang="ts">
// Page des liens envoyés par mail (/abonnement?jeton=…) : confirmer ses alertes, en arrêter une partie ou toutes.
// Rien ne se fait à l'ouverture du lien, seulement au clic : les messageries qui ouvrent les liens pour les analyser
// ne confirment ni ne désabonnent personne à sa place.
import { LOCALES } from '#shared/locales'
import type { Subscriber } from '~/utils/types'

const { t } = useI18n()
const { site } = useSite()

useHead({ title: () => t('abo.seoTitle'), meta: [{ name: 'robots', content: 'noindex' }] })
const route = useRoute()
const token = computed(() => typeof route.query.jeton === 'string' ? route.query.jeton : '')

const sub = ref<Subscriber | null>(null)
const gone = ref(false) // plus aucun abonnement (ou lien inconnu)
const loading = ref(true)
const busy = ref(false)
const message = ref('')
const failed = ref(false)

onMounted(async () => {
  if (!token.value) { gone.value = true; loading.value = false; return }
  try {
    sub.value = await $fetch<Subscriber>('/api/subscription', { query: { token: token.value } })
  } catch {
    gone.value = true
  } finally {
    loading.value = false
  }
})

async function act(path: 'confirm' | 'unsubscribe', domainId?: string, done?: string, groupId?: string) {
  busy.value = true
  failed.value = false
  message.value = ''
  try {
    const r = await $fetch<Subscriber & { gone?: boolean }>(`/api/subscription/${path}`, {
      method: 'POST', body: { token: token.value, domain_id: domainId, group_id: groupId },
    })
    if (r.gone) { gone.value = true; sub.value = null } else sub.value = r
    message.value = done ?? ''
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    busy.value = false
  }
}
// Langue des mails : celle de l'abonné, sinon celle du site. Changer la langue ne change rien d'autre à l'abonnement.
const mailLang = computed(() => sub.value?.language || site.value?.language || 'fr')
async function setMailLang(e: Event) {
  const language = (e.target as HTMLSelectElement).value
  busy.value = true
  failed.value = false
  message.value = ''
  try {
    sub.value = await $fetch<Subscriber>('/api/subscription/language', { method: 'POST', body: { token: token.value, language } })
    message.value = t('subscription.languageSaved')
  } catch (err) {
    failed.value = true
    message.value = apiError(err)
  } finally {
    busy.value = false
  }
}
const followed = (s: Subscriber) => [...s.domains.map(d => d.name), ...(s.groups ?? []).map(g => t('abo.groupWord', { name: g.name }))].join(', ')
// L'API ne rend pas le nom de ce que l'adresse n'a pas le droit de suivre : elle dit seulement qu'il en manque (suspended).
const everything = computed(() => !!sub.value?.all_domains && !sub.value.all_suspended)
const nothing = computed(() => !!sub.value?.suspended && !everything.value && !followed(sub.value))
</script>

<template>
  <div class="page">
    <h1 class="headline">{{ t('abo.title') }}</h1>

    <LoadingSpinner v-if="loading" />
    <div v-else-if="gone" class="card">
      <p v-if="message && !failed" class="done">{{ message }}</p>
      <p v-else>{{ t('abo.gone') }}</p>
      <p class="muted">{{ t('abo.goneHelp') }}</p>
    </div>
    <div v-else-if="sub" class="card">
      <template v-if="nothing">
        <p v-if="message && !failed" class="done" role="status">{{ message }}</p>
        <i18n-t keypath="abo.suspendedAll" tag="p"><template #email><strong>{{ sub.email }}</strong></template></i18n-t>
        <div class="actions">
          <button type="button" class="btn danger" :disabled="busy" @click="act('unsubscribe', undefined, t('abo.stoppedAll'))">{{ t('abo.stopAll') }}</button>
        </div>
      </template>
      <template v-else-if="!sub.confirmed">
        <i18n-t :keypath="everything ? 'abo.confirmAll' : 'abo.confirmSome'" tag="p">
          <template #email><strong>{{ sub.email }}</strong></template>
          <template #list>{{ followed(sub) }}</template>
        </i18n-t>
        <div class="actions">
          <button type="button" class="btn primary" :disabled="busy" @click="act('confirm', undefined, t('abo.confirmed'))">{{ t('abo.confirm') }}</button>
          <button type="button" class="btn" :disabled="busy" @click="act('unsubscribe', undefined, t('abo.cancelled'))">{{ t('abo.notMe') }}</button>
        </div>
      </template>
      <template v-else>
        <p v-if="message && !failed" class="done" role="status">{{ message }}</p>
        <i18n-t :keypath="sub.all_limited ? 'abo.receivesAccount' : everything ? 'abo.receivesAll' : sub.groups?.length ? 'abo.receivesMixed' : 'abo.receivesDomains'" tag="p">
          <template #email><strong>{{ sub.email }}</strong></template>
        </i18n-t>
        <p v-if="sub.suspended && !sub.all_limited" class="muted">{{ t('abo.suspendedSome') }}</p>
        <ul v-if="!everything" class="domains">
          <li v-for="d in sub.domains" :key="d.id">
            <span>{{ d.space ? t('subs.useless', { name: d.name }) : d.name }}</span>
            <button type="button" class="btn" :disabled="busy" @click="act('unsubscribe', d.id, t('abo.stoppedDomain', { name: d.name }))">{{ t('abo.stop') }}</button>
          </li>
          <li v-for="g in sub.groups" :key="`g${g.id}`">
            <span>{{ t('abo.groupItem', { name: g.name }) }}</span>
            <button type="button" class="btn" :disabled="busy" @click="act('unsubscribe', undefined, t('abo.stoppedGroup', { name: g.name }), g.id)">{{ t('abo.stop') }}</button>
          </li>
        </ul>
        <div class="actions">
          <button type="button" class="btn danger" :disabled="busy" @click="act('unsubscribe', undefined, t('abo.stoppedAll'))">{{ t('abo.stopAll') }}</button>
        </div>
      </template>
      <div class="mail-lang">
        <label for="mail-lang">{{ t('subscription.mailLanguage') }}</label>
        <select id="mail-lang" class="input" :value="mailLang" :disabled="busy" @change="setMailLang">
          <option v-for="l in LOCALES" :key="l.code" :value="l.code" :lang="l.code">{{ l.name }}</option>
        </select>
      </div>
      <p v-if="failed" class="down-t" role="alert">{{ message }}</p>
    </div>
  </div>
</template>

<style scoped>
.page { max-width: 640px; }
.headline { margin: 8px 0 28px; }
.card { display: grid; gap: 16px; padding: 22px 24px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.card p { margin: 0; }
.done { color: var(--up); }
.actions { display: flex; flex-wrap: wrap; gap: 10px; }
.domains { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.domains li { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--line-soft); }
.down-t { color: var(--down); }
.mail-lang { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding-top: 4px; }
.mail-lang label { color: var(--ink-2); }
.mail-lang select { width: auto; min-width: 12rem; }
</style>
