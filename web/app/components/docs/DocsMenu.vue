<script setup lang="ts">
// Sommaire de la documentation : rubriques, groupes, articles et opérations d'API. Une branche fermée n'est pas dans la page.
// La branche de la page affichée s'ouvre toute seule. Les autres restent comme le lecteur les a laissées (sessionStorage), y compris
// entre la colonne et le tiroir des téléphones.
import type { DocsMenuSection } from '#shared/docs/types'

const props = defineProps<{ sections: DocsMenuSection[] }>()
const { t } = useI18n()
const route = useRoute()
const id = useId()
const open = useState<Record<string, boolean>>('docs-open', () => ({}))
const isOpen = (key: string, byDefault = false) => open.value[key] ?? byDefault // un groupe est ouvert tant qu'on ne le ferme pas
const toggle = (key: string, byDefault = false) => { open.value = { ...open.value, [key]: !isOpen(key, byDefault) } }

/** Chemin des identifiants jusqu'à la page affichée : rubrique, groupe, article. */
const trail = computed(() => {
  for (const s of props.sections) {
    if (s.path === route.path) return [s.id]
    for (const x of s.items) {
      const p = 'group' in x ? x.pages.find(p => p.path === route.path) : x.path === route.path ? x : undefined
      if (p) return [s.id, ...('group' in x ? [x.id] : []), p.id]
    }
  }
  return []
})
const op = ref('') // l'opération de l'ancre, lue une fois la page affichée : le serveur ne reçoit pas l'ancre d'une adresse
function openTrail() {
  const page = trail.value.at(-1), add = Object.fromEntries(trail.value.slice(0, trail.value.length > 1 ? -1 : undefined).map(k => [k, true]))
  const hasOp = props.sections.some(s => s.items.flatMap(x => ('group' in x ? x.pages : [x])).some(p => p.id === page && p.ops?.some(o => o.id === op.value)))
  open.value = { ...open.value, ...add, ...(hasOp ? { [page!]: true } : {}) }
}
openTrail()

const root = ref<HTMLElement>(), KEY = 'docs-open'
onMounted(() => {
  try { open.value = { ...JSON.parse(sessionStorage.getItem(KEY) ?? '{}'), ...open.value } } catch { /* stockage refusé */ }
  follow()
})
watch(open, (v) => { try { sessionStorage.setItem(KEY, JSON.stringify(v)) } catch { /* stockage refusé */ } })
watch(() => route.fullPath, follow)
function follow() {
  op.value = route.hash.slice(1)
  openTrail()
  void nextTick(show)
}
/** Garde la page affichée visible dans la zone qui défile, sans déplacer le reste de la page. */
function show() {
  const current = root.value?.querySelector('[aria-current="location"], [aria-current="page"]'), box = root.value?.closest<HTMLElement>('[data-scroll]')
  if (!current || !box) return
  const c = current.getBoundingClientRect(), b = box.getBoundingClientRect()
  if (c.top < b.top + 40) box.scrollTop -= b.top + 72 - c.top
  else if (c.bottom > b.bottom - 40) box.scrollTop += c.bottom - b.bottom + 120
}
</script>

<template>
  <nav ref="root" class="docs-menu" :aria-label="t('nav.documentation')">
    <ul>
      <li v-for="s in sections" :key="s.id" :class="{ branch: trail[0] === s.id }">
        <div class="row">
          <NuxtLink :to="s.path" :aria-current="route.path === s.path ? 'page' : undefined">{{ s.title }}</NuxtLink>
          <button type="button" class="chevron" :aria-expanded="isOpen(s.id)" :aria-controls="isOpen(s.id) ? `${id}-${s.id}` : undefined" :aria-label="t('docs.pagesOf', { t: s.title })" @click="toggle(s.id)"><DocsIcon name="chevron" /></button>
        </div>
        <ul v-if="isOpen(s.id)" :id="`${id}-${s.id}`" class="level">
          <template v-for="x in s.items" :key="x.id">
            <li v-if="'group' in x" :class="{ branch: trail[1] === x.id }">
              <button type="button" class="group" :aria-expanded="isOpen(x.id, true)" :aria-controls="isOpen(x.id, true) ? `${id}-${x.id}` : undefined" @click="toggle(x.id, true)">{{ x.group }}<DocsIcon name="chevron" /></button>
              <ul v-if="isOpen(x.id, true)" :id="`${id}-${x.id}`" class="level">
                <DocsMenuItem v-for="p in x.pages" :key="p.id" :page="p" :open="isOpen(p.id)" :controls="`${id}-${p.id}`" :op="op" @toggle="toggle(p.id)" />
              </ul>
            </li>
            <DocsMenuItem v-else :page="x" :open="isOpen(x.id)" :controls="`${id}-${x.id}`" :op="op" @toggle="toggle(x.id)" />
          </template>
        </ul>
      </li>
    </ul>
  </nav>
</template>
