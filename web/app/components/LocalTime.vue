<script setup lang="ts">
// Date affichée dans le fuseau du navigateur. Formatée seulement après le montage :
// le serveur (conteneur en UTC) ne connaît pas l'heure locale du visiteur.
const props = withDefaults(defineProps<{ iso: string | null | undefined; mode?: 'datetime' | 'date' }>(), { mode: 'datetime' })
const mounted = useMounted()
const text = computed(() => {
  if (!props.iso) return '—'
  if (!mounted.value) return ''
  return props.mode === 'date' ? new Date(props.iso).toLocaleDateString(langTag()) : fmtDateTime(props.iso)
})
</script>

<template>
  <time :datetime="iso ?? undefined">{{ text }}</time>
</template>
