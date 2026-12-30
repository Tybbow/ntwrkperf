<script setup lang="ts">
// Le texte d'une page, écrit à la construction (modules/documentation). Les liens du site suivent le routeur, et les boutons du
// texte répondent ici : copier, télécharger, lien d'une section, onglets.
defineProps<{ html: string }>()
const { t } = useI18n()
const { toast } = useToasts()

/** Copie un texte. Sans HTTPS, le navigateur refuse son presse-papiers : le code affiché est sélectionné, puis copié par l'ancienne commande. */
async function copy(text: string, shown?: Element | null) {
  try { await navigator.clipboard.writeText(text); return true } catch {
    if (!shown) return false
    getSelection()?.selectAllChildren(shown)
    return document.execCommand('copy')
  }
}
const codeOf = (el: Element) => el.closest('.code')?.querySelector('pre')

async function onClick(e: MouseEvent) {
  const el = e.target as Element
  const link = el.closest('a')
  if (link) {
    const href = link.getAttribute('href') ?? ''
    if (!href.startsWith('/') || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    return void navigateTo(href)
  }
  const button = el.closest('button')
  if (!button) return
  if (button.role === 'tab' || button.getAttribute('role') === 'tab') return select(button)
  if (button.dataset.link !== undefined) {
    const url = new URL(`#${button.dataset.link}`, location.href).href
    if (await copy(url)) toast({ kind: 'ok', title: t('docs.linkCopied'), ms: 3000 })
    else location.hash = button.dataset.link // le lien se copie alors depuis la barre d'adresse
  } else if (button.dataset.copy !== undefined) {
    if (!await copy(codeOf(button)?.textContent ?? '', codeOf(button))) return
    const label = button.textContent
    button.textContent = t('code.copied')
    setTimeout(() => { button.textContent = label }, 1500)
  } else if (button.dataset.download) {
    // Le fichier est le code affiché. Windows PowerShell et Excel lisent les accents avec un BOM : même règle que CodeBlock.vue.
    const name = button.dataset.download, bom = /\.(ps1|ini|csv)$/.test(name) ? '\ufeff' : ''
    const url = URL.createObjectURL(new Blob([bom, codeOf(button)?.textContent ?? '', '\n'], { type: 'text/plain;charset=utf-8' }))
    Object.assign(document.createElement('a'), { href: url, download: name }).click()
    URL.revokeObjectURL(url)
  }
}
function select(tab: Element, focus = false) {
  const tabs = [...tab.parentElement!.children] as HTMLElement[], panels = [...tab.closest('.tabs')!.children].filter(p => p.classList.contains('panel')) as HTMLElement[]
  tabs.forEach((x, i) => { const on = x === tab; x.setAttribute('aria-selected', String(on)); x.tabIndex = on ? 0 : -1; panels[i]!.hidden = !on })
  if (focus) (tab as HTMLElement).focus()
}
function onKey(e: KeyboardEvent) {
  const tab = (e.target as Element).closest('[role="tab"]')
  if (!tab || (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft')) return
  const tabs = [...tab.parentElement!.children], i = tabs.indexOf(tab) + (e.key === 'ArrowRight' ? 1 : -1)
  e.preventDefault()
  select(tabs[(i + tabs.length) % tabs.length]!, true)
}
</script>

<template>
  <div class="docs-prose" @click="onClick" @keydown="onKey" v-html="html" />
</template>
