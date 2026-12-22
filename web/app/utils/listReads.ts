// Ce que la liste des domaines (et des groupes) lit selon ce qu'elle affiche : une adresse dont rien d'affiché ne se sert n'est
// lue ni au chargement, ni au changement de période, ni à l'actualisation (voir DomainsPage, option enabled de useApi).
//
//   view       l'affichage : liste, grille, ruche, favicons ou carte
//   inGroups   l'affichage par groupe est choisi
//   groupMode  il est montré (des groupes existent), ou en attente de la lecture des groupes
export interface ListShown { view: string; inGroups: boolean; groupMode: boolean }

export function listReads(s: ListShown) {
  const history = s.view !== 'carte' // la carte ne montre aucun historique
  return {
    groupsOverview: s.inGroups, // l'état des groupes (il ne dépend pas de la période)
    domainSeries: history && !s.groupMode, // barres, tri par historique, infobulles de la ruche et des favicons
    groupSeries: history && s.groupMode,
    monitors: s.view === 'carte', // la carte dessine aussi les URL
    p95: history && !s.groupMode, // colonne et infobulles des domaines : un groupe n'a pas de p95
  }
}
