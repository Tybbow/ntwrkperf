<script setup lang="ts">
// Inscription libre : on donne son adresse mail, un lien confirme l'adresse et sert à choisir le mot de passe. L'inscription
// n'existe que si l'administrateur l'a ouverte et que les mails partent (le serveur le vérifie aussi).
const { t } = useI18n()
useHead({ title: () => `${t('acc.signup.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })

const route = useRoute()
const { user, loadUser } = useUser()
const { site } = useSite()
const email = ref('')
const busy = ref(false)
const done = ref(false)
const error = ref('')
const field = ref<HTMLInputElement>()

onMounted(async () => {
  await loadUser(true)
  if (!user.value) field.value?.focus()
})

async function submit() {
  busy.value = true
  error.value = ''
  try {
    await $fetch('/api/auth/register', { method: 'POST', body: { email: email.value } })
    done.value = true
  } catch (e: any) {
    error.value = e?.data?.statusMessage || e?.statusMessage || t('acc.login.failed')
  } finally {
    busy.value = false
  }
}
const oidcUrl = (p: string) => `/api/auth/oidc/${p}/start?next=${encodeURIComponent(String(route.query.suite ?? ''))}`
</script>

<template>
  <div class="login"><!-- le <main> est celui de la mise en page -->
    <section v-if="user" class="panel">
      <h1 class="headline">{{ t('acc.signup.title') }}</h1>
      <p class="muted">{{ t('acc.login.as', { email: user.email }) }}</p>
      <NuxtLinkLocale to="/" class="btn">{{ t('acc.login.home') }}</NuxtLinkLocale>
    </section>
    <section v-else-if="!site?.signup" class="panel">
      <h1 class="headline">{{ t('acc.signup.title') }}</h1>
      <p class="muted">{{ t('acc.signup.closed') }}</p>
      <NuxtLinkLocale to="/connexion" class="btn">{{ t('acc.login.submit') }}</NuxtLinkLocale>
    </section>
    <template v-else>
      <section class="panel">
        <h1 class="headline">{{ t('acc.signup.title') }}</h1>
        <p v-if="done" class="ok" role="status">{{ t('acc.login.createDone') }}</p>
        <form v-else class="panel" @submit.prevent="submit">
          <p class="muted">{{ t('acc.login.createIntro') }}</p>
          <label class="field">
            <span>{{ t('acc.login.email') }}</span>
            <input ref="field" v-model="email" type="email" required autocomplete="email" maxlength="254" :aria-invalid="error ? 'true' : undefined" aria-describedby="signup-error">
          </label>
          <p id="signup-error" class="err" role="alert">{{ error }}</p>
          <button type="submit" class="btn primary" :disabled="busy || !email">{{ t('acc.login.createSubmit') }}</button>
        </form>
        <p class="muted small">{{ t('acc.signup.haveAccount') }} <NuxtLinkLocale to="/connexion">{{ t('acc.login.submit') }}</NuxtLinkLocale></p>
      </section>
      <section v-if="site?.google || site?.microsoft" class="panel sso">
        <a v-if="site?.google" class="btn" :href="oidcUrl('google')">{{ t('acc.signup.with', { name: 'Google' }) }}</a>
        <a v-if="site?.microsoft" class="btn" :href="oidcUrl('microsoft')">{{ t('acc.signup.with', { name: 'Microsoft' }) }}</a>
      </section>
    </template>
  </div>
</template>

<style scoped>
.login { display: grid; justify-items: center; align-content: start; gap: 28px; padding: 48px 16px; }
.panel { width: min(100%, 400px); display: grid; gap: 14px; }
.field { display: grid; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
.field input { font: inherit; color: var(--ink); background: var(--surface); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; }
.err { margin: 0; min-height: 1.4em; font-size: var(--step--1); color: var(--down); }
.btn { justify-self: start; font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); text-decoration: none; }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn:disabled { opacity: 0.5; cursor: default; }
.small { margin: 0; font-size: var(--step--1); }
.sso { gap: 10px; }
.ok { margin: 0; color: var(--up); }
</style>
