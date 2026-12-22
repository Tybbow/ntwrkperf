/**
 * La page affiche-t-elle une erreur de chargement (introuvable, service indisponible) ? Une telle page n'a ni adresse canonique ni
 * alternatives par langue : un moteur de recherche la prendrait pour une vraie page. Pendant le rendu serveur, c'est le code de la
 * réponse qui le dit, dans le navigateur c'est LoadError. À appeler au démarrage du composant, à lire dans les balises <head>.
 */
export function usePageFailed() {
  const shown = useState('page-failed', () => false)
  const event = useRequestEvent()
  return () => shown.value || (event?.node.res.statusCode ?? 200) >= 400
}
