<script setup lang="ts">
// Recherche de la documentation : l'index de la langue est chargé à la première ouverture. Raccourcis « / » et Ctrl+K.
import { searches } from '#build/documentation/index.mjs'
import { excerpt, highlightParts, prepareSearch, search, type SearchAnswer, type SearchEngine } from '#shared/docs/search'
import type { DocsLink } from '#shared/docs/types'

const { locale, t } = useI18n()
const wanted = useDocsSearch()
const dialog = ref<HTMLDialogElement>(), input = ref<HTMLInputElement>(), body = ref<HTMLElement>()
const query = ref(''), shortcuts = shallowRef<DocsLink[]>([]), engine = shallowRef<SearchEngine>()

async function load() {
  if (engine.value) return
  const index = await searches[locale.value]?.()
  if (!index) return
  shortcuts.value = index.shortcuts
  engine.value = prepareSearch(index)
}
watch(locale, () => { engine.value = undefined })
watch(wanted, async (on) => {
  if (!on) return dialog.value?.close()
  dialog.value?.showModal()
  await load()
  input.value?.select()
}, { immediate: false })
useDocsLeave(() => { wanted.value = false })

const answer = computed<SearchAnswer | null>(() => (query.value.trim() && engine.value ? search(engine.value, query.value.trim()) : null))
watch(answer, () => { if (body.value) body.value.scrollTop = 0 })
const summary = computed(() => {
  const a = answer.value
  if (!a) return ''
  if (a.near) return t('docs.near')
  if (!a.total) return t('docs.none', { q: query.value.trim() })
  return a.total > a.results.length ? t('docs.resultsLimited', { n: a.total, m: a.results.length }) : t('docs.results', { n: a.total }, a.total)
})
const rows = computed(() => (answer.value?.results ?? []).map((r) => {
  const words = answer.value!.words, section = r.a && !r.op ? r.entry.sections.find(s => s.a === r.a) : undefined
  return {
    key: `${r.entry.id}#${r.a ?? ''}`, to: `${r.entry.path}${r.a ? `#${r.a}` : ''}`, op: r.op,
    where: [r.entry.where || t('docs.sections'), r.op || r.section ? r.entry.title : ''].filter(Boolean).join(' › '),
    title: highlightParts(r.op?.t ?? r.section ?? r.entry.title, words),
    text: r.op ? [{ part: r.op.d, on: false }] : highlightParts(excerpt([section?.x, r.entry.text, ...r.entry.sections.map(s => s.x)].filter(x => !!x) as string[], words), words),
  }
}))

/** Un clic à côté ferme la fenêtre, comme le choix d'une réponse, même si sa page est déjà affichée. Ctrl garde la liste : la page s'ouvre dans un autre onglet. */
function onClick(e: MouseEvent) {
  if (e.target === dialog.value || (!e.ctrlKey && !e.metaKey && (e.target as Element).closest('a'))) wanted.value = false
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') { e.preventDefault(); wanted.value = false; return } // sinon le navigateur vide d'abord le champ
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
  const list = [input.value!, ...(body.value?.querySelectorAll<HTMLElement>('a') ?? [])], i = list.indexOf(document.activeElement as HTMLElement)
  e.preventDefault()
  list[Math.max(0, Math.min(list.length - 1, i + (e.key === 'ArrowDown' ? 1 : -1)))]?.focus()
}
function onGlobalKey(e: KeyboardEvent) {
  if (dialog.value?.open || document.querySelector('dialog[open]')) return
  const typing = (e.target as Element | null)?.closest?.('input, select, textarea, [contenteditable]')
  if ((e.key === '/' && !typing) || (e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey))) { e.preventDefault(); wanted.value = true }
}
onMounted(() => { document.addEventListener('keydown', onGlobalKey); if (wanted.value) wanted.value = false })
onBeforeUnmount(() => document.removeEventListener('keydown', onGlobalKey))
</script>

<template>
  <dialog ref="dialog" class="docs-dialog" :aria-label="t('docs.search')" @close="wanted = dialog?.open ?? false" @keydown="onKey" @click="onClick">
    <form role="search" class="docs-dialog-head" @submit.prevent="body?.querySelector('a')?.click()">
      <DocsIcon name="search" />
      <input ref="input" v-model="query" type="search" autocomplete="off" spellcheck="false" enterkeyhint="search" :placeholder="t('docs.search')" :aria-label="t('docs.search')">
      <button type="button" class="btn" @click="wanted = false">{{ t('docs.close') }}</button>
    </form>
    <p class="docs-dialog-status" role="status">{{ summary }}</p>
    <div ref="body" class="docs-dialog-body">
      <section v-if="answer?.intent" class="docs-intent">
        <h2>{{ answer.intent.question }}</h2>
        <ul><li v-for="c in answer.intent.choices" :key="c.path"><NuxtLink :to="c.path"><span class="what">{{ c.label }}</span><span class="where">{{ c.page }}</span></NuxtLink></li></ul>
      </section>
      <ul v-if="rows.length">
        <li v-for="r in rows" :key="r.key">
          <NuxtLink :to="r.to">
            <span class="where">{{ r.where }}</span>
            <span class="what"><span v-if="r.op" class="method">{{ r.op.m }}</span><template v-for="(p, i) in r.title" :key="i"><mark v-if="p.on">{{ p.part }}</mark><template v-else>{{ p.part }}</template></template></span>
            <span v-if="r.op" class="extract"><code>{{ r.op.c }}</code></span>
            <span class="extract"><template v-for="(p, i) in r.text" :key="i"><mark v-if="p.on">{{ p.part }}</mark><template v-else>{{ p.part }}</template></template></span>
          </NuxtLink>
        </li>
      </ul>
      <template v-else>
        <p v-if="answer" class="docs-none">{{ t('docs.noneHelp') }}</p>
        <ul><li v-for="s in shortcuts" :key="s.path"><NuxtLink :to="s.path"><span class="what">{{ s.title }}</span></NuxtLink></li></ul>
      </template>
    </div>
    <p class="docs-dialog-keys">{{ t('docs.keys') }}</p>
  </dialog>
</template>
