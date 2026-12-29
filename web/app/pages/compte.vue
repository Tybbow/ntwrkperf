<script setup lang="ts">
// Mon compte : l'adresse, les façons de se connecter, le mot de passe, les clés d'API et la suppression du compte.
const { t, locales } = useI18n()
const LANGUAGES = computed(() => locales.value.map(l => (typeof l === 'string' ? [l, l] : [l.code, l.name ?? l.code]) as [string, string]))
const localePath = useLocalePath()
useHead({ title: () => `${t('acc.account.title')} · ntwrkperf`, meta: [{ name: 'robots', content: 'noindex' }] })
definePageMeta({ middleware: 'account' })

const { user, unavailable, loadUser, logout, setUser } = useUser()
interface Prefs { enabled: boolean; urls: boolean; certs: boolean; names: boolean; groups: boolean; public: boolean; language: string }
interface Account { email: string; has_password: boolean; identities: string[]; admin: boolean; prefs: Prefs; mail_configured: boolean }
const info = ref<Account | null>(null)
const ready = ref(false)
const { message: msg, failed } = useFeedback() // les résultats s'affichent en notification (haut à droite)
const busy = ref(false)
const pw = reactive({ current: '', next: '', again: '' })
const nick = ref('')
const alerts = reactive<Prefs>({ enabled: false, urls: true, certs: true, names: true, groups: true, public: false, language: '' })
const alertsDirty = computed(() => !!info.value && (Object.keys(alerts) as (keyof Prefs)[]).some(k => alerts[k] !== info.value!.prefs[k]))
const del = reactive({ password: '', confirm: '' })

const problem = computed(() => {
  if (pw.next && [...pw.next].length < 12) return t('acc.invite.short', { n: 12 })
  if (pw.again && pw.again !== pw.next) return t('acc.invite.mismatch')
  return ''
})
const error = (e: any) => e?.data?.statusMessage || e?.statusMessage || t('acc.space.error')

async function load() {
  info.value = await $fetch<Account>('/api/auth/account')
  Object.assign(alerts, info.value.prefs)
}
// unknown : l'API ne répond pas, on ne sait pas si la session est encore valide : pas de renvoi vers la connexion. La connexion
// est vérifiée par le middleware « account » ; « Réessayer » la relit.
const unknown = ref(false)
async function start(retry = false) {
  unknown.value = false
  await loadUser(retry)
  if (!user.value) {
    if (unavailable.value) {
      unknown.value = true
      return
    }
    return navigateTo({ path: localePath('/connexion'), query: { suite: '/compte' } })
  }
  await load().catch(() => {
    failed.value = true
    msg.value = t('acc.space.error')
  })
  nick.value = user.value?.display_name ?? ''
  ready.value = true
}
onMounted(() => start())

async function saveAlerts() {
  busy.value = true
  msg.value = ''
  try {
    await $fetch('/api/auth/preferences', { method: 'POST', body: { ...alerts } })
    failed.value = false
    msg.value = t('acc.account.alertsSaved')
    await load()
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
async function saveNick() {
  busy.value = true
  msg.value = ''
  try {
    const r = await $fetch<{ user: User }>('/api/auth/profile', { method: 'POST', body: { display_name: nick.value } })
    setUser(r.user)
    nick.value = r.user.display_name
    failed.value = false
    msg.value = t('acc.account.profileSaved')
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
// Affichages de la liste : ceux que le site propose, moins ceux que le compte masque (il en reste toujours un).
const { offered: offeredViews } = useViews()
const shownViews = ref<View[]>([])
const resetViews = () => { shownViews.value = offeredViews.value.filter(v => !(user.value?.hidden_views ?? []).includes(v)) }
watch([offeredViews, () => user.value?.hidden_views], resetViews, { immediate: true })
const viewsDirty = computed(() => shownViews.value.join() !== offeredViews.value.filter(v => !(user.value?.hidden_views ?? []).includes(v)).join())
async function saveViews() {
  if (!shownViews.value.length || !user.value) return
  busy.value = true
  msg.value = ''
  try {
    const hidden = offeredViews.value.filter(v => !shownViews.value.includes(v))
    const r = await $fetch<{ hidden_views: string[] }>('/api/auth/views', { method: 'POST', body: { hidden_views: hidden } })
    setUser({ ...user.value, hidden_views: r.hidden_views })
    failed.value = false
    msg.value = t('acc.account.viewsSaved')
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
async function changePassword() {
  if (problem.value) return
  busy.value = true
  msg.value = ''
  try {
    await $fetch('/api/auth/password', { method: 'POST', body: { current: pw.current, password: pw.next } })
    pw.current = pw.next = pw.again = ''
    failed.value = false
    msg.value = t('acc.account.passwordSaved')
    await load()
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
async function deleteAccount() {
  if (!confirm(t('acc.account.deleteAsk'))) return
  busy.value = true
  msg.value = ''
  try {
    await $fetch('/api/auth/account', { method: 'DELETE', body: { password: del.password, confirm: del.confirm } })
    await logout()
    await navigateTo(localePath('/'))
  } catch (e) {
    failed.value = true
    msg.value = error(e)
  } finally {
    busy.value = false
  }
}
const label = (p: string) => (p === 'google' ? 'Google' : p === 'microsoft' ? 'Microsoft' : p)
</script>

<template>
  <div class="acct"><!-- le <main> est celui de la mise en page -->
    <h1 class="headline">{{ t('acc.account.title') }}</h1>
    <p v-if="unknown" class="unknown" role="alert">
      {{ t('acc.unknown') }} <button type="button" class="btn" @click="start(true)">{{ t('acc.retry') }}</button>
    </p>
    <LoadingSpinner v-else-if="!ready" />
    <template v-else-if="info">
      <section class="card">
        <h2>{{ t('acc.account.signIn') }}</h2>
        <p><strong>{{ info.email }}</strong></p>
        <p class="muted small">
          {{ info.has_password ? t('acc.account.withPassword') : t('acc.account.noPassword') }}
          <template v-if="info.identities.length"> · {{ info.identities.map(label).join(', ') }}</template>
        </p>
        <NuxtLinkLocale to="/mes-urls" class="btn">{{ t('acc.header.mine') }}</NuxtLinkLocale>
      </section>
      <section class="card">
        <h2>{{ t('acc.account.profile') }}</h2>
        <form class="col" @submit.prevent="saveNick">
          <label class="field"><input v-model="nick" type="text" autocomplete="nickname" maxlength="30" :aria-label="t('acc.account.profile')"></label>
          <p class="muted small">{{ t('acc.account.profileHint') }}</p>
          <button type="submit" class="btn" :disabled="busy || nick === (user?.display_name ?? '')">{{ t('acc.account.profileSave') }}</button>
        </form>
      </section>
      <section class="card">
        <h2>{{ t('acc.account.alerts') }}</h2>
        <form class="col" @submit.prevent="saveAlerts">
          <label class="check"><input v-model="alerts.enabled" type="checkbox">{{ t('acc.account.alertsOn') }}</label>
          <p class="muted small">{{ t('acc.account.alertsHelp') }}</p>
          <p v-if="alerts.enabled && !info.mail_configured" class="msg bad" role="status">{{ t('acc.account.alertsNoMail') }}</p>
          <fieldset v-if="alerts.enabled" class="kinds">
            <legend class="small muted">{{ t('acc.account.alertKinds') }}</legend>
            <label v-for="k in (['urls', 'certs', 'names', 'groups'] as const)" :key="k" class="check"><input v-model="alerts[k]" type="checkbox">{{ t(`acc.account.kind.${k}`) }}</label>
            <label class="check"><input v-model="alerts.public" type="checkbox" aria-describedby="alerts-public-hint">{{ t('acc.account.alertsPublic') }}</label>
            <small id="alerts-public-hint" class="muted">{{ t('acc.account.alertsPublicHint') }}</small>
          </fieldset>
          <label class="field"><span>{{ t('acc.account.mailLanguage') }}</span>
            <select v-model="alerts.language">
              <option value="">{{ t('acc.account.languageSite') }}</option>
              <option v-for="[code, name] in LANGUAGES" :key="code" :value="code">{{ name }}</option>
            </select>
          </label>
          <button type="submit" class="btn primary" :disabled="busy || !alertsDirty">{{ t('acc.account.alertsSave') }}</button>
        </form>
      </section>
      <section v-if="offeredViews.length > 1" class="card">
        <h2>{{ t('acc.account.views') }}</h2>
        <form class="col" @submit.prevent="saveViews">
          <p class="muted small">{{ t('acc.account.viewsHelp') }}</p>
          <label v-for="v in offeredViews" :key="v" class="check">
            <input v-model="shownViews" type="checkbox" :value="v" :disabled="shownViews.length === 1 && shownViews.includes(v)">{{ t(VIEW_LABEL[v]) }}
          </label>
          <button type="submit" class="btn" :disabled="busy || !viewsDirty || !shownViews.length">{{ t('acc.account.viewsSave') }}</button>
        </form>
      </section>
      <section class="card">
        <h2>{{ info.has_password ? t('acc.account.changePassword') : t('acc.account.setPassword') }}</h2>
        <form class="col" @submit.prevent="changePassword">
          <label v-if="info.has_password" class="field"><span>{{ t('acc.account.current') }}</span><input v-model="pw.current" type="password" autocomplete="current-password" required maxlength="200"></label>
          <label class="field"><span>{{ t('acc.invite.password') }}</span><input v-model="pw.next" type="password" autocomplete="new-password" required maxlength="200"><small class="muted">{{ t('acc.invite.hint', { n: 12 }) }}</small></label>
          <label class="field"><span>{{ t('acc.invite.confirm') }}</span><input v-model="pw.again" type="password" autocomplete="new-password" required maxlength="200"></label>
          <p v-if="problem" class="msg bad" role="alert">{{ problem }}</p>
          <button type="submit" class="btn primary" :disabled="busy || !pw.next || !pw.again || !!problem">{{ t('acc.account.save') }}</button>
        </form>
      </section>
      <AccountKeys />
      <section class="card danger">
        <h2>{{ t('acc.account.deleteTitle') }}</h2>
        <p class="muted">{{ t('acc.account.deleteHelp') }}</p>
        <form class="col" @submit.prevent="deleteAccount">
          <label v-if="info.has_password" class="field"><span>{{ t('acc.invite.password') }}</span><input v-model="del.password" type="password" autocomplete="current-password" required maxlength="200"></label>
          <label v-else class="field"><span>{{ t('acc.account.retype') }}</span><input v-model="del.confirm" type="email" required maxlength="254"></label>
          <button type="submit" class="btn bad" :disabled="busy">{{ t('acc.account.deleteButton') }}</button>
        </form>
      </section>
    </template>
  </div>
</template>

<style scoped>
.unknown { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
.acct { display: grid; gap: 20px; max-width: 560px; }
.card { display: grid; gap: 12px; padding: 18px; background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius); }
.card h2 { margin: 0; font-size: var(--step-1); }
.card p { margin: 0; }
.col { display: grid; gap: 12px; }
.kinds { display: grid; gap: 8px; border: 0; padding: 0; margin: 0; }
.field select { font: inherit; color: var(--ink); background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; }
.check { display: inline-flex; align-items: center; gap: 8px; }
.field { display: grid; gap: 6px; font-size: var(--step--1); color: var(--ink-2); }
.field input { font: inherit; color: var(--ink); background: var(--paper); border: 1px solid var(--line); border-radius: 6px; padding: 9px 11px; }
.btn { justify-self: start; font: inherit; cursor: pointer; padding: 8px 16px; border-radius: 6px; border: 1px solid var(--line); background: var(--surface); color: var(--ink); text-decoration: none; }
.btn.primary { background: var(--ink); color: var(--paper); border-color: var(--ink); }
.btn.bad { color: var(--down); border-color: var(--down); }
.btn:disabled { opacity: 0.5; cursor: default; }
.danger { border-color: var(--down); }
.small { font-size: var(--step--1); }
.msg { margin: 0; font-size: var(--step--1); }
.ok { color: var(--up); }
.bad { color: var(--down); }
</style>
