<script setup lang="ts">
// Une section du tableau de bord n'a pas pu être lue : on le dit à sa place, avec une nouvelle tentative qui ne relit que
// cette section. Les autres sections restent affichées. Le dernier état connu, s'il existe, reste visible au-dessus.
import type { DashSection } from '~/utils/types'

const props = defineProps<{ section: DashSection; kept?: boolean; compact?: boolean }>() // kept : un dernier état est affiché ; compact : sans bouton (la relance est ailleurs sur la page)
const { t } = useI18n()
const dash = inject(dashKey)!
const failed = computed(() => dash.failed.value.includes(props.section))
const busy = computed(() => dash.retrying.value.includes(props.section))
</script>

<template>
  <p v-if="failed" class="retry" :class="{ compact }" :role="compact ? undefined : 'status'">
    <span>{{ t('adm.dash.err.title') }} <template v-if="kept">{{ t('adm.dash.err.kept') }}</template><template v-else>{{ t('adm.dash.err.none') }}</template></span>
    <button v-if="!compact" type="button" class="btn small" :disabled="busy" @click="dash.refresh([section])">{{ busy ? t('adm.dash.err.retrying') : t('adm.dash.err.retry') }}</button>
  </p>
</template>

<style scoped>
.retry { display: flex; flex-wrap: wrap; align-items: center; gap: 6px 12px; margin: 0 0 12px; padding: 8px 12px; border: 1px solid var(--degraded); border-radius: var(--radius); background: color-mix(in srgb, var(--degraded) 8%, transparent); font-size: var(--step--1); color: var(--ink); }
.retry.compact { padding: 0; border: 0; background: none; color: var(--degraded); }
.btn.small { padding: 3px 10px; font-size: var(--step--1); }
</style>
