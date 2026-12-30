---
description: Choisissez entre la liste, la grille, la ruche, les favicons et la carte, puis triez et filtrez les domaines.
tache: Choisir la façon d’afficher les domaines
synonymes: [vue, ruche, alvéole, grille, cartes, favicons, mosaïque, tri, trier, pages, mur d’écran, vue par groupe, mes sites, display]
verifie: 2.6.11
---

La page « Domaines » propose cinq affichages des mêmes données. Tous suivent la période choisie en haut de la page, la recherche et le filtre par groupe.

| Affichage | Usage |
|---|---|
| Liste | Comparer les chiffres et trier. C’est l’affichage d’origine. |
| Grille | Lire une carte par domaine, avec son historique. |
| Ruche | Surveiller beaucoup de domaines sur un seul écran. |
| Favicons | Reconnaître les sites à leur icône. |
| Carte | Voir les groupes, les domaines et les URL en arbre. Voir [Lire la carte](../carte/fr.md). |

Votre navigateur retient le dernier affichage choisi.

## Liste et tri

Chaque ligne présente un domaine, le nombre d’URL en ligne, son historique, son p95, sa disponibilité et le nombre d’URL en échec ou lentes. Survolez ces deux derniers nombres pour afficher les URL concernées. Un clic sur le domaine ouvre sa page.

Au départ, les domaines en échec sont en tête, suivis des domaines lents, puis de ceux sans données. Un clic sur un en-tête de colonne trie la liste, un second clic inverse l’ordre.

| Colonne | Valeur utilisée pour le tri |
|---|---|
| En ligne | Part des URL en ligne, sans les URL en pause |
| Historique | Nombre de tranches de la période avec un échec ou une lenteur |
| p95, Dispo. | Valeur affichée. Les domaines sans valeur sont toujours à la fin. |

La liste et la grille affichent 25, 50 ou 100 domaines par page.

## Grille

Chaque carte contient la disponibilité, le p95, le nombre d’URL en échec ou lentes et l’historique du domaine. Sa pastille indique l’état le plus défavorable parmi ses URL.

## Ruche

Chaque alvéole représente un domaine, avec les deux premières lettres de son nom et sa disponibilité. Les domaines en difficulté se trouvent en haut à gauche. Survolez une alvéole pour afficher les indicateurs et l’historique.

Lisez d’abord le contour. Le fond reste vert tant que le domaine a des données récentes, même si une URL est en échec.

| Élément | Couleur | Signification |
|---|---|---|
| Contour | Rouge | Une URL au moins est en échec. |
| Contour | Jaune | Une URL au moins est lente, sans échec. |
| Fond et contour | Violet | Le domaine est en maintenance. |
| Fond et contour | Gris | Le domaine est sans données ou en pause. |

Sur un téléphone, « Agrandir » grossit les alvéoles et « Vue entière » revient à l’ensemble. Touchez une alvéole pour afficher son nom et son état, puis « Ouvrir la fiche ».

## Favicons

Chaque tuile montre l’icône du site, ou les deux premières lettres de son nom s’il n’en a pas. Son contour est vert, jaune, rouge ou violet selon l’état. Une tuile assombrie signale un domaine en pause ou sans données récentes. Voir [Page d’accueil et icône d’un domaine](../page-accueil/fr.md) pour changer une icône.

## Affichage par groupe

Des boutons apparaissent à côté de la période quand des groupes existent ou que vous êtes connecté à un compte.

| Bouton | Contenu |
|---|---|
| Domaines | Une entrée par domaine |
| Groupes | Une entrée par groupe, avec ses sous-groupes, puis « Sans groupe » pour les autres domaines |
| Mes sites | Les domaines de votre espace. « Y compris mes abonnements » ajoute ceux que vous suivez. Il faut être connecté à un compte. |

Dans l’affichage par groupe, l’état suit les règles ET / OU du groupe. Un groupe peut être « En ligne » alors qu’un de ses domaines est en échec. Les compteurs montrent toujours ce domaine.

La colonne « Contrôles réussis » donne la part des contrôles réussis de tous les domaines du groupe. Ce taux ne suit pas les règles ET / OU et n’est donc pas la disponibilité du groupe.

## Affichages proposés aux visiteurs

L’administrateur choisit les affichages disponibles.

1. Ouvrez « Paramètres > Site public > Affichages ».
2. Cochez les affichages à proposer. Il en faut au moins un.
3. Choisissez celui qui s’ouvre à la première visite.
4. Choisissez « Enregistrer ».

Un lien qui demande un affichage retiré ouvre l’affichage par défaut.

Chaque compte peut ensuite masquer ceux qu’il n’utilise pas dans « Mon compte », partie « Affichages ». « Réinitialiser les choix des comptes » les rend de nouveau visibles pour tous.
