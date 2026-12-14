<script setup lang="ts">
// Lien d'invitation reçu par mail : la personne choisit son mot de passe, puis elle est connectée.
const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => `${t('acc.invite.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })

const route = useRoute()
const { user } = useUser()
const { home } = useSite()
const token = computed(() => String(route.query.token ?? ''))
const email = ref('')
const invalid = ref(false)
const password = ref('')
const again = ref('')
const displayName = ref('')
const busy = ref(false)
const error = ref('')
const MIN = 12

// unknown : le service ne répond pas ; le lien est peut-être bon, on propose de réessayer au lieu de le dire périmé.
const unknown = ref(false)
async function check() {
  unknown.value = false
  try {
    email.value = (await $fetch<{ email: string }>('/api/auth/invite', { query: { token: token.value } })).email
  } catch (e: any) {
    const status = e?.statusCode ?? e?.response?.status
    if (status === 400 || status === 404) invalid.value = true
    else unknown.value = true
  }
}
onMounted(check)

const problem = computed(() => {
  if (password.value && [...password.value].length < MIN) return t('acc.invite.short', { n: MIN })
  if (again.value && again.value !== password.value) return t('acc.invite.mismatch')
  return ''
})

async function submit() {
  if (problem.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await $fetch<{ user: User }>('/api/auth/invite/accept', { method: 'POST', body: { token: token.value, password: password.value, display_name: displayName.value } })
    user.value = res.user
    await navigateTo(localePath(home.value), { replace: true }) // la liste des domaines (/domaines en mode public)
  } catch (e: any) {
    error.value = e?.data?.statusMessage || e?.statusMessage || t('acc.invite.failed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="login"><!-- le <main> est celui de la mise en page -->
    <section v-if="invalid" class="panel">
      <h1 class="headline">{{ t('acc.invite.title') }}</h1>
      <p class="err" role="alert">{{ t('acc.invite.invalid') }}</p>
      <NuxtLinkLocale to="/connexion" class="btn">{{ t('acc.login.title') }}</NuxtLinkLocale>
    </section>
    <section v-else-if="unknown" class="panel">
      <h1 class="headline">{{ t('acc.invite.title') }}</h1>
      <p class="err" role="alert">{{ t('load.unavailable') }}</p>
      <button type="button" class="btn" @click="check">{{ t('acc.retry') }}</button>
    </section>
    <form v-else class="panel" @submit.prevent="submit">
      <h1 class="headline">{{ t('acc.invite.title') }}</h1>
      <p class="muted">{{ email ? t('acc.invite.intro', { email }) : '…' }}</p>
      <label class="field">
        <span>{{ t('acc.invite.displayName') }}</span>
        <input v-model="displayName" type="text" autocomplete="nickname" maxlength="30">
        <small class="muted">{{ t('acc.invite.displayNameHint') }}</small>
      </label>
      <label class="field">
        <span>{{ t('acc.invite.password') }}</span>
        <input v-model="password" type="password" required autocomplete="new-password" :minlength="MIN" maxlength="200">
        <small class="muted">{{ t('acc.invite.hint', { n: MIN }) }}</small>
      </label>
      <label class="field">
        <span>{{ t('acc.invite.confirm') }}</span>
        <input v-model="again" type="password" required autocomplete="new-password" maxlength="200">
      </label>
      <p class="err" role="alert">{{ problem || error }}</p>
      <button type="submit" class="btn primary" :disabled="busy || !email || !password || !again || !!problem">{{ busy ? t('acc.invite.busy') : t('acc.invite.submit') }}</button>
    </form>
  </div>
</template>

<style scoped>
.login { display: grid; place-items: start center; padding: 48px 16px; }
.panel { width: min(100%, 400px); display: grid; gap: 14px; }
.field { display: grid; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
.field input { font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; }
.err { margin: 0; min-height: 1.4em; font-size: var(--step--1); color: var(--down); }
.btn { justify-self: start; font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); text-decoration: none; }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
</style>
