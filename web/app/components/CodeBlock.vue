<script setup lang="ts">
// Un exemple de code coloré, avec « Copier » et, si `file` est donné, « Télécharger ».
// Un script PowerShell ou un .ini téléchargé reçoit un BOM : Windows PowerShell 5.1 lit sinon les accents de travers.
import type { CodeLang } from '~/utils/highlight'

const props = defineProps<{ code: string; lang: CodeLang; file?: string }>()
const { t: tl } = useI18n()

const LABELS: Record<CodeLang, string> = { python: 'Python', powershell: 'PowerShell', bash: 'Shell', json: 'JSON', dax: 'DAX', ini: 'INI', text: 'Text' }
const html = computed(() => highlight(props.code, props.lang))

const copied = ref(false)
async function copy() {
  try {
    await navigator.clipboard.writeText(props.code)
    copied.value = true
    setTimeout(() => { copied.value = false }, 1500)
  } catch { /* presse-papiers indisponible (page non sécurisée) : le code reste sélectionnable */ }
}

function download() {
  const bom = props.file?.endsWith('.ps1') || props.file?.endsWith('.ini') ? String.fromCharCode(0xFEFF) : '' // BOM UTF-8
  const url = URL.createObjectURL(new Blob([bom + props.code], { type: 'text/plain;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = props.file!
  a.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <div class="code-block">
    <div class="bar">
      <span class="lang">{{ LABELS[lang] }}<template v-if="file"> · {{ file }}</template></span>
      <span class="actions">
        <button type="button" @click="copy">{{ copied ? tl('code.copied') : tl('code.copy') }}</button>
        <button v-if="file" type="button" @click="download">{{ tl('code.download') }}</button>
      </span>
    </div>
    <pre tabindex="0"><code v-html="html" /></pre>
  </div>
</template>

<style>
/* Non limité au composant : le HTML coloré est inséré par v-html. Aucune couleur de statut (vert, ambre, rouge) :
   elles disent « en ligne », « lent » et « en panne » dans tout le site. */
.code-block {
  --tok-com: #8a93a3; --tok-str: #8fd8e8; --tok-kw: #c4a8ff; --tok-fn: #8cb8ff;
  --tok-num: #e6c9a8; --tok-var: #b9d5ff; --tok-param: #e0b0ff; --tok-type: #9ad9c4; --tok-key: #8cb8ff;
  margin: 0 0 18px; border: 1px solid var(--line); border-radius: 10px; background: var(--surface); overflow: hidden;
}
.code-block .bar {
  display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 6px 8px 6px 14px;
  border-bottom: 1px solid var(--line-soft); font-size: var(--step--1); color: var(--ink-3);
}
.code-block .actions { display: flex; gap: 6px; }
.code-block .actions button {
  font: inherit; font-size: var(--step--1); color: var(--ink-2); background: none; border: 1px solid var(--line);
  border-radius: 6px; padding: 3px 10px; cursor: pointer;
}
.code-block .actions button:hover { color: var(--ink); border-color: var(--ink-2); }
@media (max-width: 640px) { .code-block .bar { flex-wrap: wrap; } .code-block .lang { min-width: 0; overflow-wrap: anywhere; } }
.code-block pre { margin: 0; padding: 14px 16px; overflow-x: auto; font-size: 0.82rem; line-height: 1.6; tab-size: 4; }
.code-block pre code { background: none; border: 0; padding: 0; font-size: inherit; font-family: var(--font-mono); color: var(--ink); }
.code-block .tok-com { color: var(--tok-com); font-style: italic; }
.code-block .tok-str { color: var(--tok-str); }
.code-block .tok-kw { color: var(--tok-kw); }
.code-block .tok-fn { color: var(--tok-fn); }
.code-block .tok-num { color: var(--tok-num); }
.code-block .tok-var { color: var(--tok-var); }
.code-block .tok-param { color: var(--tok-param); }
.code-block .tok-type { color: var(--tok-type); }
.code-block .tok-key { color: var(--tok-key); }
</style>
