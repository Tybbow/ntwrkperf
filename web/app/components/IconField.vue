<script setup lang="ts">
// Champ « Icône du domaine » : l'adresse d'une image, avec son aperçu. Le favicon du site se cherche tout seul quand
// l'URL change (`auto`, formulaire d'ajout) ou au clic sur « Chercher le favicon » : une roue crantée tourne pendant la recherche.
// Rien trouvé : le champ reste comme il était. `found` dit que l'adresse vient de la recherche (et non d'une saisie) :
// à l'enregistrement, le serveur refait alors lui-même la recherche, et l'icône reste « trouvée sur le site ».
// Une adresse saisie à la main se vérifie avec le même bouton, qui devient « Vérifier l'icône » : le serveur télécharge
// l'image et l'aperçu s'affiche (un site protégé par une page anti-robot ne laisse pas chercher son icône).
const props = defineProps<{ pageUrl: string; auto?: boolean; stored?: string; note?: string }>()
const { api } = useAdmin() // la recherche d'icône est une action de l'administration
const address = defineModel<string>({ default: '' })
const found = defineModel<boolean>('found', { default: false })

const preview = ref(props.stored ?? '') // image affichée : l'icône enregistrée, puis celle qu'on vient de trouver
const searching = ref(false)
const message = ref('')

// Origine d'une URL utilisable pour la recherche (adresse complète, hôte plausible), sinon ''.
function originOf(u: string) {
  try {
    const x = new URL(u.trim())
    return (x.protocol === 'http:' || x.protocol === 'https:') && /\.|^localhost$|^\[|^\d/.test(x.hostname) ? x.origin : ''
  } catch { return '' }
}
const canSearch = computed(() => !!originOf(props.pageUrl))
// Une adresse saisie à la main (et non trouvée par la recherche) : le bouton la vérifie au lieu de chercher sur le site.
// À la modification, l'adresse déjà enregistrée n'est pas une saisie : le bouton cherche de nouveau sur le site, comme avant.
const initial = address.value.trim()
const typedAddress = computed(() => !found.value && address.value.trim() !== '' && address.value.trim() !== initial)
const canClick = computed(() => (typedAddress.value ? /^https?:\/\/\S+$/i.test(address.value.trim()) : canSearch.value))

async function verify() {
  const mine = ++token
  searching.value = true
  message.value = ''
  try {
    const r = await api<{ icon_url: string; preview: string; reason?: string }>('favicon', { method: 'POST', body: { icon_url: address.value.trim() } })
    if (mine !== token) return
    if (r.icon_url) {
      preview.value = r.preview
      message.value = tr('adx.icon.verified')
    } else {
      preview.value = ''
      message.value = r.reason || 'Cette adresse ne renvoie pas une image utilisable.'
    }
  } catch {
    if (mine === token) message.value = tr('adx.icon.verifyFailed')
  } finally {
    if (mine === token) searching.value = false
  }
}
const click = () => (typedAddress.value ? verify() : search())

let token = 0 // une recherche plus récente rend les réponses précédentes caduques
let lastOrigin = ''
async function search() {
  const origin = originOf(props.pageUrl)
  if (!origin) return
  const mine = ++token
  searching.value = true
  message.value = ''
  try {
    const r = await api<{ icon_url: string; preview: string; reason?: string }>('favicon', { method: 'POST', body: { url: props.pageUrl.trim() } })
    if (mine !== token) return
    lastOrigin = origin
    if (r.icon_url) {
      address.value = r.icon_url
      preview.value = r.preview
      found.value = true
    } else {
      // Le site n'a pas répondu 200 (403 anti-robot, 404, 5xx…) : on dit lequel, c'est souvent la raison.
      message.value = r.reason || tr('adx.icon.none')
      if (found.value) { address.value = ''; preview.value = ''; found.value = false } // celle d'un autre site : on l'enlève
    }
  } catch {
    if (mine === token) message.value = tr('adx.icon.searchFailed')
  } finally {
    if (mine === token) searching.value = false
  }
}

// Formulaire d'ajout : la recherche part quand la frappe s'arrête, et seulement si le site a changé et que l'utilisateur
// n'a pas saisi d'adresse lui-même.
let timer: ReturnType<typeof setTimeout> | undefined
watch(() => props.pageUrl, (u) => {
  clearTimeout(timer)
  if (!props.auto) return
  timer = setTimeout(() => {
    const origin = originOf(u)
    if (origin && origin !== lastOrigin && (!address.value || found.value)) search()
  }, 800)
}, { immediate: true }) // une URL déjà remplie à l'ouverture (adresse proposée à l'ouverture du formulaire) lance aussi la recherche
onBeforeUnmount(() => { clearTimeout(timer); token++ })

function typed() { found.value = false; preview.value = ''; message.value = '' }
const hint = computed(() => message.value || props.note || tr('adx.icon.hint'))
</script>

<template>
  <div class="field">
    <label for="icon-address">{{ tr('adx.icon.label') }}</label>
    <div class="row">
      <img v-if="preview" :src="preview" class="prev" alt="" width="28" height="28">
      <input
        id="icon-address" v-model="address" type="url" class="input" :placeholder="tr('adx.icon.placeholder')"
        @input="typed"
      >
      <svg
        v-if="searching" class="gear" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"
        stroke-linejoin="round" role="img" :aria-label="tr('adx.icon.searching')"
      >
        <circle cx="12" cy="12" r="3" />
        <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1 0 2.83 2 2 0 0 1-2.83 0l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-2 2 2 2 0 0 1-2-2v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83 0 2 2 0 0 1 0-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1-2-2 2 2 0 0 1 2-2h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 0-2.83 2 2 0 0 1 2.83 0l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 2-2 2 2 0 0 1 2 2v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 0 2 2 0 0 1 0 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 2 2 2 2 0 0 1-2 2h-.09a1.65 1.65 0 0 0-1.51 1z" />
      </svg>
      <button type="button" class="btn" :disabled="searching || !canClick" @click="click">{{ typedAddress ? tr('adx.icon.verifyBtn') : tr('adx.icon.fetchBtn') }}</button>
    </div>
    <small class="faint hint" aria-live="polite">{{ hint }}</small>
  </div>
</template>

<style scoped>
.field { display: grid; gap: 4px; font-size: var(--step--1); color: var(--ink-2); }
.hint { font-size: var(--step--1); }
.row { display: flex; align-items: center; gap: 10px; }
.row .input { flex: 1; min-width: 0; }
.row .btn { flex: none; white-space: nowrap; }
/* Fond clair : les favicons sont dessinés pour un onglet clair, plusieurs disparaîtraient sur du noir. */
.prev { flex: none; box-sizing: content-box; padding: 3px; border-radius: 6px; background: #d9d7d3; object-fit: contain; }
.gear { flex: none; width: 22px; height: 22px; color: var(--ink-2); animation: turn 1.4s linear infinite; }
@keyframes turn { to { transform: rotate(360deg); } }
@media (prefers-reduced-motion: reduce) { .gear { animation-duration: 6s; } }
</style>
