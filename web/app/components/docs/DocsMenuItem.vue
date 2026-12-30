<script setup lang="ts">
// Un article du sommaire. Un article de référence de l'API a ses opérations en dessous, repliées.
import type { DocsMenuPage } from '#shared/docs/types'

const props = defineProps<{ page: DocsMenuPage; open: boolean; controls: string; op: string }>()
defineEmits<{ toggle: [] }>()
const { t } = useI18n()
const route = useRoute()
const here = computed(() => route.path === props.page.path)
</script>

<template>
  <li>
    <div v-if="page.ops" class="row">
      <NuxtLink :to="page.path" :aria-current="here ? 'page' : undefined">{{ page.title }}</NuxtLink>
      <button type="button" class="chevron" :aria-expanded="open" :aria-controls="open ? controls : undefined" :aria-label="t('docs.operationsOf', { t: page.title })" @click="$emit('toggle')"><DocsIcon name="chevron" /></button>
    </div>
    <NuxtLink v-else :to="page.path" :aria-current="here ? 'page' : undefined">{{ page.title }}</NuxtLink>
    <ul v-if="page.ops && open" :id="controls" class="level ops">
      <li v-for="o in page.ops" :key="o.id"><NuxtLink :to="`${page.path}#${o.id}`" :aria-current="here && o.id === op ? 'location' : undefined"><span class="method">{{ o.method }}</span><span>{{ o.title }}</span></NuxtLink></li>
    </ul>
  </li>
</template>
