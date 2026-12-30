<script setup lang="ts">
// Formulaire d'abonnement aux alertes par mail : un domaine (page d'un domaine), un groupe ou tous les domaines (espace
// d'administration : admin, l'abonnement vaut alors autorisation).
// L'adresse ne reçoit rien tant qu'elle n'a pas cliqué sur le lien de confirmation envoyé par mail.
// ownOnly : ces alertes ne sont pas publiques, un compte n'y abonne que son adresse (l'API refuse les autres), sauf un administrateur.

const props = defineProps<{ domainId?: string; domainName?: string; groupId?: string; groupName?: string; all?: boolean; label: string; admin?: boolean; ownOnly?: boolean }>()
const emit = defineEmits<{ done: [] }>()

const { site } = useSite()
const { t, locale } = useI18n()
const { api } = useAdmin()
const { user } = useUser()
const ready = computed(() => props.admin || !!site.value?.alerts)

const ownEmail = computed(() => (props.ownOnly && user.value && !user.value.admin ? user.value.email : ''))
const email = ref('')
watch(ownEmail, (own) => { email.value = own }, { immediate: true })
const sending = ref(false)
const message = ref('')
const failed = ref(false)
const what = computed(() => props.all ? t('sub.whatAll') : props.groupId ? t('sub.whatGroup', { name: props.groupName ?? '' }) : t('sub.whatDomain', { name: props.domainName ?? t('sub.thisDomain') }))

async function submit() {
  sending.value = true
  message.value = ''
  failed.value = false
  try {
    const call = { method: 'POST' as const, body: { email: email.value.trim(), domain_id: props.domainId, group_id: props.groupId, all: !!props.all, language: locale.value } }
    type Answer = { status: string; email: string }
    const r = props.admin ? await api<Answer>('subscriptions', call) : await $fetch<Answer>('/api/subscriptions', call)
    const key = ({ pending: 'sub.pending', pending_recent: 'sub.pendingRecent', already: 'sub.already', subscribed: 'sub.subscribed' } as Record<string, string>)[r.status]
    message.value = key ? t(key, { email: r.email, what: what.value }) : t('sub.saved')
    email.value = ownEmail.value
    emit('done')
  } catch (e) {
    failed.value = true
    message.value = apiError(e)
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <form class="sub-form" @submit.prevent="submit">
    <label :for="`sub-${domainId ?? groupId ?? 'all'}`" class="sub-label">{{ label }}</label>
    <template v-if="ready">
      <div class="sub-row">
        <input
          :id="`sub-${domainId ?? groupId ?? 'all'}`" v-model="email" type="email" class="input" required autocomplete="email"
          :placeholder="t('sub.placeholder')" :readonly="!!ownEmail"
        >
        <button type="submit" class="btn" :disabled="sending || !email.trim()">{{ sending ? t('sub.sending') : t('sub.button') }}</button>
      </div>
      <p v-if="message" class="sub-msg" :class="failed ? 'down-t' : 'muted'" role="status">{{ message }}</p>
      <p v-else class="sub-msg faint">{{ t(groupId ? 'sub.hintGroup' : 'sub.hintDomain') }} {{ t('sub.hintConfirm') }}</p>
    </template>
    <p v-else-if="site" class="sub-msg faint">
      {{ t('sub.notConfigured') }}
    </p>
  </form>
</template>

<style scoped>
.sub-form { display: grid; gap: 6px; max-width: 560px; }
.sub-label { font-size: var(--step--1); color: var(--ink-2); }
.sub-row { display: flex; gap: 10px; }
.sub-row .input { flex: 1; min-width: 0; }
.sub-row .btn { flex: none; white-space: nowrap; }
.sub-msg { margin: 0; font-size: var(--step--1); }
.down-t { color: var(--down); }
</style>
