<script setup lang="ts">
// « Période de calcul » : quand les mesures brutes ont été purgées, les statistiques se lisent dans des cumuls d'une heure ou
// d'un jour, lus en entier. La période réellement analysée peut alors différer de celle qu'on a demandée ; cette note dit
// laquelle, et à quelle résolution. Rien n'est affiché quand les bornes n'ont pas été déplacées. Les dates suivent le fuseau
// et le format du navigateur. Ne pas confondre avec « ≈ » (estimation du p95), qui se lit sur la valeur elle-même.
import type { Coverage } from '~/utils/types'

const props = defineProps<{ coverage: Coverage; since: string; until: string }>()
const { t } = useI18n()
const open = ref(false)
const root = ref<HTMLElement>()
const popId = `period-${useId()}`
const range = (from: string, to: string) => t('period.range', { from: fmtDateTime(from), to: fmtDateTime(to) })
const resLabel = (r: string) => t(`period.res.${r}`)
// Une seule résolution : son nom ; plusieurs : le détail de chaque segment, de l'ancien au récent.
const single = computed(() => (props.coverage.resolutions.length === 1 ? resLabel(props.coverage.resolutions[0]!) : ''))

const away = (e: Event) => { if (open.value && !root.value?.contains(e.target as Node)) open.value = false }
onMounted(() => document.addEventListener('pointerdown', away))
onBeforeUnmount(() => document.removeEventListener('pointerdown', away))
</script>

<template>
  <div v-if="coverage.bounds_adjusted" ref="root" class="period" @keydown.esc="open = false">
    <button type="button" class="trigger" :aria-expanded="open" :aria-controls="popId" :aria-label="t('period.buttonLabel')" @click="open = !open">
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="9.5" /><path d="M12 11v5.5" /><path d="M12 7.6h.01" />
      </svg>
      <span>{{ t('period.button') }}</span>
    </button>
    <div v-if="open" :id="popId" class="pop" role="region" :aria-label="t('period.title')">
      <dl>
        <dt>{{ t('period.requested') }}</dt>
        <dd class="num">{{ range(since, until) }}</dd>
        <dt>{{ t('period.effective') }}</dt>
        <dd class="num">{{ range(coverage.effective_from, coverage.effective_to) }}</dd>
        <dt>{{ t('period.resolution') }}</dt>
        <dd v-if="single">{{ single }}</dd>
        <dd v-else>
          <ul class="segs">
            <li v-for="s in coverage.segments" :key="`${s.resolution}${s.from}`"><strong>{{ resLabel(s.resolution) }}</strong> <span class="num">{{ range(s.from, s.to) }}</span></li>
          </ul>
        </dd>
      </dl>
      <p class="info">{{ t('period.info') }}</p>
    </div>
  </div>
</template>

<style scoped>
.period { position: relative; display: flex; justify-content: flex-end; margin: 0 0 6px; }
.trigger { display: inline-flex; align-items: center; gap: 6px; padding: 3px 8px; font: inherit; font-size: var(--step--1); color: var(--ink-2); background: none; border: 1px solid transparent; border-radius: 6px; cursor: pointer; }
.trigger:hover, .trigger[aria-expanded='true'] { color: var(--ink); border-color: var(--line); background: var(--surface); }
.trigger:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
.pop {
  position: absolute; top: calc(100% + 4px); right: 0; z-index: 20; width: min(420px, calc(100vw - 32px)); padding: 14px 16px;
  background: var(--surface); color: var(--ink); border: 1px solid var(--line); border-radius: var(--radius); box-shadow: 0 8px 28px rgb(0 0 0 / .45);
  font-size: var(--step--1);
}
dl { display: grid; gap: 2px 0; margin: 0; }
dt { margin-top: 8px; color: var(--ink-2); }
dt:first-child { margin-top: 0; }
dd { margin: 0; overflow-wrap: anywhere; }
.segs { margin: 0; padding: 0; list-style: none; display: grid; gap: 4px; }
.info { margin: 12px 0 0; padding-top: 10px; border-top: 1px solid var(--line-soft); color: var(--ink-2); text-wrap: pretty; }
</style>
