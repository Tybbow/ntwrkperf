<script setup lang="ts">
// L'infobulle des redirections : une seule pour tout l'historique, remplie à la demande. Elle écoute le bloc qui la contient, où une
// mention est un bouton « data-redirects » qui porte l'identifiant de sa mesure : une ligne de plus ne coûte que ce bouton.
// C'est un « popover » du navigateur, comme dans SelectionStats : Échap et clic à côté le referment, et le tableau ne le coupe pas.
import type { Check } from '~/utils/types'

const props = defineProps<{ checks: Check[] }>()
const { t } = useI18n()
const tip = ref<HTMLElement>()
const check = shallowRef<Check>()
const content = computed(() => (check.value ? redirectSummary(check.value) : null))
let anchor: HTMLElement | null = null
let leaving: ReturnType<typeof setTimeout> | undefined

function show(e: Event) {
  const el = (e.target as Element).closest<HTMLElement>('[data-redirects]')
  const found = el && props.checks.find(c => c.id === el.dataset.redirects)
  if (!found) return
  release()
  anchor = el
  el.setAttribute('aria-describedby', 'redirect-tip')
  check.value = found
  nextTick(place) // une fois remplie : sa taille décide de sa place
}
function place() {
  if (!anchor || !tip.value) return
  tip.value.togglePopover(true)
  placeTip(tip.value, anchor)
}
const hide = () => { tip.value?.togglePopover(false) }
function release() {
  anchor?.removeAttribute('aria-describedby')
  anchor = null
}

// Souris : un court délai laisse passer de la mention à l'infobulle. Une mention qui a le focus la garde ouverte.
function leave() {
  clearTimeout(leaving)
  if (anchor) leaving = setTimeout(() => { if (document.activeElement !== anchor) hide() }, 150)
}
function over(e: PointerEvent) {
  if (e.pointerType === 'touch') return // le toucher passe par le clic
  leave()
  const at = e.target as Element
  if (tip.value?.contains(at) || at.closest('[data-redirects]')) clearTimeout(leaving)
  show(e)
}

const off = new AbortController()
onMounted(() => {
  const box = tip.value!.parentElement!, on = { signal: off.signal }
  box.addEventListener('pointerover', over, on)
  box.addEventListener('pointerleave', leave, on)
  box.addEventListener('focusin', show, on)
  box.addEventListener('focusout', (e) => { if (e.relatedTarget) hide() }, on)
  box.addEventListener('click', show, on)
})
onBeforeUnmount(() => {
  clearTimeout(leaving)
  off.abort()
})
// De nouvelles requêtes arrivent en tête : la ligne descend, ou disparaît si l'URL affichée a changé.
watch(() => props.checks, () => { if (anchor) (anchor.isConnected ? place : hide)() }, { flush: 'post' })
</script>

<template>
  <div id="redirect-tip" ref="tip" popover role="tooltip" class="tip" @toggle="($event as ToggleEvent).newState === 'closed' && release()">
    <template v-if="content">
      <p class="title">{{ t('scope.tip.title') }}</p>
      <table>
        <tbody>
          <tr v-for="[label, value] in content.rows" :key="label"><th scope="row">{{ label }}</th><td class="num">{{ value }}</td></tr>
        </tbody>
      </table>
      <p v-for="note in content.notes" :key="note">{{ note }}</p>
    </template>
  </div>
</template>

<style scoped>
.tip {
  position: absolute; inset: auto; margin: 0; width: max-content; max-width: min(380px, calc(100vw - 16px)); padding: 12px 14px;
  border: 1px solid var(--line); border-radius: var(--radius); background: var(--surface); color: var(--ink); font-size: var(--step--1); line-height: 1.45;
}
.tip table { width: 100%; border-collapse: collapse; }
.tip th { padding: 2px 24px 2px 0; text-align: left; font-weight: 400; color: var(--ink-2); }
.tip td { padding: 2px 0; text-align: right; white-space: nowrap; }
.tip tr:last-child > * { padding-top: 6px; font-weight: 600; color: var(--ink); }
.tip p { margin: 8px 0 0; color: var(--ink-2); text-wrap: pretty; }
.tip p + p { margin-top: 2px; }
.tip .title { margin: 0 0 6px; font-weight: 650; color: var(--ink); }
</style>
