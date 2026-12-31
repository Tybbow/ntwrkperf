<script setup lang="ts">
// La page que le serveur a répondu à une requête (voir Check.trace) : un aperçu isolé, le texte et les en-têtes.
// L'aperçu est un cadre sans aucun droit (ni script, ni formulaire, ni ressource extérieure) : la page est celle d'un autre
// site, on la regarde sans la laisser agir.
import type { Check, TraceView } from '~/utils/types'

const props = defineProps<{ monitorId: string; check: Check }>()
const emit = defineEmits<{ close: [] }>()
const { t: tl } = useI18n()

const dialog = ref<HTMLDialogElement>()
const view = ref<TraceView | null>(null)
const failed = ref(false)
type Tab = 'preview' | 'text' | 'headers'
const tab = ref<Tab>('headers')

const bytes = computed(() => (view.value ? Uint8Array.from(atob(view.value.body), c => c.charCodeAt(0)) : new Uint8Array()))

// Jeu de caractères : celui de l'en-tête Content-Type, sinon celui de la balise meta, sinon UTF-8.
function charsetOf(v: TraceView, b: Uint8Array) {
  const fromType = /charset=["']?([\w-]+)/i.exec(v.content_type)?.[1]
  if (fromType) return fromType
  const head = new TextDecoder('latin1').decode(b.subarray(0, 2048))
  return /<meta[^>]+charset=["']?([\w-]+)/i.exec(head)?.[1] ?? 'utf-8'
}
const text = computed(() => {
  if (!view.value) return ''
  try { return new TextDecoder(charsetOf(view.value, bytes.value)).decode(bytes.value) } catch { return new TextDecoder().decode(bytes.value) }
})
const type = computed(() => view.value?.content_type.toLowerCase() ?? '')
const isText = computed(() => type.value === '' || /^text\/|json|xml|javascript|x-www-form-urlencoded/.test(type.value))
const isHtml = computed(() => (type.value === '' ? /^\s*(<!doctype html|<html)/i.test(text.value.slice(0, 300)) : type.value.includes('html')))

// Aucune ressource extérieure dans l'aperçu : images et feuilles de style du site ne sont pas chargées (le visiteur ne
// contacte ni le site surveillé ni ses CDN). Seuls les styles écrits dans la page s'appliquent.
const NO_FETCH = '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src data:">'
const srcdoc = computed(() => {
  const t = text.value
  return /<head[^>]*>/i.test(t) ? t.replace(/<head[^>]*>/i, h => h + NO_FETCH) : NO_FETCH + t
})

const tabs = computed<{ key: Tab; label: string }[]>(() => [
  ...(isHtml.value ? [{ key: 'preview' as const, label: tl('trace.preview') }] : []),
  ...(isText.value ? [{ key: 'text' as const, label: tl('trace.text') }] : []),
  { key: 'headers', label: tl('trace.headers') },
])

onMounted(async () => {
  dialog.value?.showModal()
  try {
    view.value = await $fetch<TraceView>(`/api/monitors/${props.monitorId}/checks/${props.check.id}/trace`)
    tab.value = isHtml.value ? 'preview' : isText.value ? 'text' : 'headers'
  } catch {
    failed.value = true
  }
})

// Un clic à côté de la fenêtre la ferme.
const outside = (e: MouseEvent) => { if (e.target === dialog.value) emit('close') }
</script>

<template>
  <dialog ref="dialog" class="trace" aria-labelledby="trace-title" @close="emit('close')" @click="outside">
    <header class="top">
      <div>
        <h2 id="trace-title" class="title">{{ tl('trace.title') }}</h2>
        <p class="sub muted"><LocalTime :iso="check.checked_at" /><template v-if="view">, {{ tl('trace.sub', { code: view.status_code, proto: view.proto, size: fmtBytes(view.size_bytes) }) }}</template></p>
      </div>
      <button type="button" class="close" :aria-label="tl('trace.close')" @click="dialog?.close()">{{ tl('trace.close') }}</button>
    </header>

    <p v-if="check.error" class="err">{{ errorAt(errorText(check.error), check) }}</p>
    <p v-if="failed" class="muted">{{ tl('trace.gone') }}</p>
    <LoadingSpinner v-else-if="!view" />
    <template v-else>
      <p v-if="view.truncated" class="muted note">{{ tl('trace.truncated') }}</p>
      <div class="picker" role="group" :aria-label="tl('trace.display')">
        <button v-for="t in tabs" :key="t.key" type="button" :aria-pressed="tab === t.key" @click="tab = t.key">{{ t.label }}</button>
      </div>
      <iframe v-if="tab === 'preview'" class="frame" sandbox="" referrerpolicy="no-referrer" :title="tl('trace.frameTitle')" :srcdoc="srcdoc" />
      <pre v-else-if="tab === 'text'" class="source">{{ text }}</pre>
      <div v-else class="table-scroll">
        <table class="grid-table">
          <thead><tr><th scope="col">{{ tl('trace.colHeader') }}</th><th scope="col">{{ tl('trace.colValue') }}</th></tr></thead>
          <tbody>
            <tr v-for="(h, i) in view.headers" :key="i"><th scope="row" class="hname">{{ h.name }}</th><td class="hval">{{ maskedText(h.value) }}</td></tr>
          </tbody>
        </table>
        <p v-if="!isText" class="muted note">{{ tl('trace.notText') }}</p>
      </div>
    </template>
  </dialog>
</template>

<style scoped>
.trace {
  width: min(1000px, 94vw); height: min(80vh, 760px); max-width: none; padding: 20px 24px; border: 1px solid var(--line);
  border-radius: var(--radius); background: var(--surface); color: var(--ink); flex-direction: column; gap: 12px;
}
.trace[open] { display: flex; }
.trace::backdrop { background: rgb(0 0 0 / 0.65); }
.top { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.title { margin: 0; font-size: var(--step-1); font-weight: 600; }
.sub { margin: 4px 0 0; font-size: var(--step--1); }
.close, .picker button { font: inherit; font-size: var(--step--1); cursor: pointer; }
.close { background: none; border: 1px solid var(--line); color: var(--ink); border-radius: 8px; padding: 6px 12px; }
.close:hover { border-color: var(--ink-2); }
.err { margin: 0; color: var(--down); font-weight: 600; overflow-wrap: anywhere; }
.note { margin: 0; font-size: var(--step--1); }
.picker { display: flex; gap: 2px; width: max-content; border: 1px solid var(--line); border-radius: 8px; padding: 2px; background: var(--paper); }
.picker button { border: 0; background: none; color: var(--ink-2); padding: 4px 12px; border-radius: 6px; font-stretch: 90%; }
.picker button[aria-pressed='true'] { background: var(--ink); color: var(--paper); }
.picker button:hover:not([aria-pressed='true']) { color: var(--ink); }
.frame { flex: 1; min-height: 0; width: 100%; border: 1px solid var(--line); border-radius: 8px; background: #fff; }
.source { flex: 1; min-height: 0; margin: 0; overflow: auto; padding: 12px; border: 1px solid var(--line); border-radius: 8px; background: var(--paper); font-family: var(--font-mono); font-size: var(--step--1); white-space: pre-wrap; overflow-wrap: anywhere; }
.table-scroll { flex: 1; min-height: 0; overflow: auto; }
.hname, .hval { font-family: var(--font-mono); font-size: var(--step--1); overflow-wrap: anywhere; vertical-align: baseline; text-align: left; }
.hname { padding-right: 24px; font-weight: 500; color: var(--ink-2); white-space: nowrap; }
</style>
