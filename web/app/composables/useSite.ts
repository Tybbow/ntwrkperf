import type { SiteInfo } from '~/utils/types'

/**
 * Le mode du site, lu une fois par chargement de page (côté serveur, puis repris tel quel par le navigateur).
 * Public : « / » est la page de présentation et la liste des domaines passe à /domaines.
 * Interne : « / » est la liste des domaines, sans page de présentation.
 */
export function useSite() {
  const site = useState<SiteInfo | null>('site', () => null)
  const isPublic = computed(() => !!site.value?.presentation)
  const isPrivate = computed(() => !!site.value?.private)
  const home = computed(() => (isPublic.value ? '/domaines' : '/'))
  async function refreshSite() {
    site.value = await $fetch<SiteInfo>('/api/site').catch(() => site.value) // API indisponible : on garde le dernier mode connu
  }
  // Certificat : jours restants sous lesquels il passe en orange, puis en rouge (réglés dans l'administration).
  const certWarnDays = computed(() => site.value?.cert_warn_days || 30)
  const certCritDays = computed(() => site.value?.cert_crit_days || 7)
  return { site, isPublic, isPrivate, home, refreshSite, certWarnDays, certCritDays }
}
