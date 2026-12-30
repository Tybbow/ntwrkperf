/**
 * Les adresses de la page affichée, dans les langues où son texte existe. Un article de la documentation les donne : son adresse change
 * avec la langue, et une langue sans texte n'a pas d'alternative (hreflang). Lu par app.vue, pour cette page seulement.
 * Dans son propre fichier : app.vue est chargé partout et ne doit pas emporter la table des adresses de la documentation.
 */
export const usePagePaths = () => useState<{ path: string; paths: Record<string, string> } | null>('page-paths', () => null)
