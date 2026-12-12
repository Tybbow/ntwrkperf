<script setup lang="ts">
// Connexion d'un compte : adresse mail et mot de passe. Le serveur limite les essais et ne dit jamais lequel des deux est faux.
const { t } = useI18n()
const localePath = useLocalePath()
useHead({ title: () => `${t('acc.login.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })

const route = useRoute()
const { user, loadUser, logout } = useUser()
const { site } = useSite()
const oidcError = computed(() => {
  const k = String(route.query.oidc ?? '')
  return k === 'closed' || k === 'unverified' || k === 'failed' ? t(`acc.login.oidc.${k}`) : ''
})
// Inscription par adresse mail : un lien est envoyé, qui sert à choisir le mot de passe.
const signupEmail = ref('')
const signupBusy = ref(false)
const signupDone = ref(false)
const signupError = ref('')
async function signup() {
  signupBusy.value = true
  signupError.value = ''
  try {
    await $fetch('/api/auth/register', { method: 'POST', body: { email: signupEmail.value } })
    signupDone.value = true
  } catch (e: any) {
    signupError.value = e?.data?.statusMessage || e?.statusMessage || t('acc.login.failed')
  } finally {
    signupBusy.value = false
  }
}
const oidcUrl = (p: string) => `/api/auth/oidc/${p}/start?next=${encodeURIComponent(String(route.query.suite ?? ''))}`
const email = ref('')
const password = ref('')
const busy = ref(false)
const error = ref('')
const field = ref<HTMLInputElement>()

// Après la connexion : la page demandée au départ, si c'est une page de ce site.
const next = computed(() => {
  const s = String(route.query.suite ?? '')
  return s.startsWith('/') && !s.startsWith('//') ? localePath(s) : localePath('/')
})

onMounted(async () => {
  await loadUser(true)
  if (!user.value) field.value?.focus()
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    const res = await $fetch<{ user: User }>('/api/auth/login', { method: 'POST', body: { email: email.value, password: password.value } })
    user.value = res.user
    await navigateTo(next.value, { replace: true })
  } catch (e: any) {
    error.value = e?.data?.statusMessage || e?.statusMessage || t('acc.login.failed')
    password.value = ''
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <main class="login">
    <section v-if="user" class="panel">
      <h1 class="headline">{{ t('acc.login.title') }}</h1>
      <p class="muted">{{ t('acc.login.as', { email: user.email }) }}</p>
      <div class="row">
        <NuxtLinkLocale to="/" class="btn">{{ t('acc.login.home') }}</NuxtLinkLocale>
        <button type="button" class="btn" @click="logout">{{ t('acc.login.logout') }}</button>
      </div>
    </section>
    <form v-else class="panel" @submit.prevent="submit">
      <h1 class="headline">{{ t('acc.login.title') }}</h1>
      <p class="muted">{{ site?.signup ? t('acc.login.introOpen') : t('acc.login.intro') }}</p>
      <label class="field">
        <span>{{ t('acc.login.email') }}</span>
        <input ref="field" v-model="email" type="email" required autocomplete="username" :aria-invalid="error ? 'true' : undefined" aria-describedby="login-error">
      </label>
      <label class="field">
        <span>{{ t('acc.login.password') }}</span>
        <input v-model="password" type="password" required autocomplete="current-password" :aria-invalid="error ? 'true' : undefined" aria-describedby="login-error">
      </label>
      <p id="login-error" class="err" role="alert">{{ error }}</p>
      <button type="submit" class="btn primary" :disabled="busy || !email || !password">{{ busy ? t('acc.login.busy') : t('acc.login.submit') }}</button>
      <p class="muted small">{{ t('acc.login.forgot') }}</p>
    </form>
    <section v-if="!user && (site?.google || site?.microsoft)" class="panel sso">
      <p v-if="oidcError" class="err" role="alert">{{ oidcError }}</p>
      <a v-if="site?.google" class="btn" :href="oidcUrl('google')">{{ t('acc.login.with', { name: 'Google' }) }}</a>
      <a v-if="site?.microsoft" class="btn" :href="oidcUrl('microsoft')">{{ t('acc.login.with', { name: 'Microsoft' }) }}</a>
    </section>
    <section v-if="!user && site?.signup" class="panel">
      <h2 class="sub">{{ t('acc.login.createTitle') }}</h2>
      <p v-if="signupDone" class="ok" role="status">{{ t('acc.login.createDone') }}</p>
      <form v-else class="panel" @submit.prevent="signup">
        <p class="muted small">{{ t('acc.login.createIntro') }}</p>
        <label class="field"><span>{{ t('acc.login.email') }}</span><input v-model="signupEmail" type="email" required autocomplete="email" maxlength="254"></label>
        <p class="err" role="alert">{{ signupError }}</p>
        <button type="submit" class="btn primary" :disabled="signupBusy || !signupEmail">{{ t('acc.login.createSubmit') }}</button>
      </form>
    </section>
  </main>
</template>

<style scoped>
.login { display: grid; justify-items: center; align-content: start; padding: 48px 16px; }
.panel { width: min(100%, 400px); display: grid; gap: 14px; }
.field { display: grid; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
.field input { font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; }
.err { margin: 0; min-height: 1.4em; font-size: var(--step--1); color: var(--down); }
.row { display: flex; gap: 10px; flex-wrap: wrap; }
.btn { justify-self: start; font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); text-decoration: none; }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
.small { margin: 0; font-size: var(--step--1); }
.sso { gap: 10px; }
.sub { margin: 8px 0 0; font-size: var(--step-1); }
.ok { margin: 0; color: var(--up); }
.login { gap: 28px; }
</style>
