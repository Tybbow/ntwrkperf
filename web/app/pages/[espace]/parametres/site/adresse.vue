<script setup lang="ts">
// Adresse publique du site et référencement : en lecture seule (PUBLIC_URL vient du .env).
const { t } = useI18n()
const S = settingsLabels
useHead({ title: () => `${t('adx.adresse.title')} · ${S.title} · ${t('adx.admin')} · ntwrkperf` })

const config = useRuntimeConfig()
const { isPublic } = useSite()
const url = computed(() => String(config.public.siteUrl ?? '').trim().replace(/\/+$/, ''))
const local = computed(() => /^https?:\/\/(localhost|127\.|\[::1\])/.test(url.value))
const secure = computed(() => url.value.startsWith('https://'))
const verdict = computed(() => {
  if (!url.value) return { cls: 'sp-bad', text: t('adx.adresse.notSet') }
  if (local.value) return { cls: 'sp-warn', text: t('adx.adresse.local') }
  if (!secure.value) return { cls: 'sp-warn', text: t('adx.adresse.noHttps') }
  return { cls: 'sp-ok', text: t('adx.adresse.https') }
})
</script>

<template>
  <SettingsPanel :title="t('adx.adresse.title')" :intro="t('adx.adresse.intro')" :help="settingsHelp.adresse">
    <div class="sp-card">
      <div class="sp-card-head">{{ t('adx.adresse.publicAddress') }} <span class="sp-tag">{{ S.fromEnv }}</span></div>
      <div class="sp-card-body">
        <div class="sp-row"><span class="sp-label">PUBLIC_URL</span><span class="sp-value">{{ url || t('adx.adresse.notDefined') }}</span></div>
        <div class="sp-row"><span class="sp-label">{{ t('adx.adresse.check') }}</span><span class="sp-value" :class="verdict.cls">{{ verdict.text }}</span></div>
      </div>
    </div>

    <div class="sp-card">
      <div class="sp-card-head">{{ t('adx.adresse.engines') }}</div>
      <div class="sp-card-body">
        <div class="sp-row"><span class="sp-label">{{ t('adx.adresse.indexing') }}</span><span class="sp-value" :class="isPublic ? 'sp-ok' : 'sp-warn'">{{ t(isPublic ? 'adx.adresse.allowed' : 'adx.adresse.forbidden') }}</span></div>
        <div class="sp-row"><span class="sp-label">robots.txt</span><span class="sp-value"><a href="/robots.txt" target="_blank" rel="noopener">/robots.txt</a></span></div>
        <div class="sp-row"><span class="sp-label">sitemap.xml</span><span class="sp-value"><template v-if="isPublic"><a href="/sitemap.xml" target="_blank" rel="noopener">/sitemap.xml</a></template><template v-else><span class="muted">{{ t('adx.adresse.onlyPublic') }}</span></template></span></div>
      </div>
    </div>
  </SettingsPanel>
</template>
