---
description: Suivez l’état des groupes, des domaines et des URL dans un arbre et trouvez pourquoi un groupe est en échec.
tache: Comprendre l’état d’un groupe sur la carte
synonymes: [arbre, arborescence, pourquoi cet état, version texte, branche, racine rouge, cadenas, développer, réduire, topologie, map]
verifie: 2.6.11
---

Ouvrez la page « Domaines », puis choisissez l’affichage « Carte ». Le bouton « Groupes » ajoute le niveau des groupes et sous-groupes.

## Couleurs et symboles

Chaque point porte une couleur et un symbole.

| Symbole | Couleur | État |
|---|---|---|
| Coche | Vert | En ligne |
| Point d’exclamation | Jaune | Lent |
| Croix | Rouge | En échec |
| Clé | Violet | En maintenance |
| Deux barres | Gris | En pause |
| Point d’interrogation | Gris | Sans données, aucun contrôle connu |
| Horloge | Gris | Mesures trop anciennes |

Le cadenas à côté d’un domaine suit l’état de son certificat, sans lien avec celui du service. Un clic affiche le [certificat et la configuration TLS](../certificat-tls/fr.md).

## Développer et réduire les branches

- Cliquez sur le point d’un groupe ou d’un domaine pour ouvrir ou replier sa branche.
- Cliquez sur un nom pour ouvrir la page de l’élément.
- « Tout développer » ouvre toutes les branches. Le bouton devient ensuite « Tout réduire ».
- « Réduire les branches sans anomalie » replie les branches entièrement en ligne et laisse ouverts les chemins vers une anomalie, une maintenance ou une pause.

Une branche repliée garde un résumé, par exemple « 3 domaines · 2 en ligne · 1 en échec ». Si une anomalie apparaît dans une branche repliée, un cercle rouge et la mention « nouvelle anomalie » la signalent, sans ouvrir la branche.

La recherche porte sur les groupes et les domaines. Elle affiche aussi les groupes qui contiennent chaque résultat.

## Ouvrir « Pourquoi cet état ? »

Le bouton « i » de la racine et de chaque groupe ouvre une fenêtre qui explique son état.

- L’heure du calcul et la règle appliquée
- Le nombre de membres comptés
- Les membres en échec ou lents, avec un lien vers chacun
- Les éléments masqués par l’affichage, et la raison

« Afficher » révèle un élément masqué sans changer vos filtres. « Restaurer ma vue » le masque de nouveau. Si les données ne suffisent pas à expliquer l’état, la fenêtre indique « Origine de l’état non déterminée ».

### La racine est rouge alors que tous les groupes sont verts

La racine prend l’état le plus grave parmi vos domaines, sans appliquer les règles des groupes. Deux situations produisent cet écart.

| Cause | Vérification |
|---|---|
| Un groupe réglé sur ET contient un domaine en échec | Ouvrez l’explication du groupe. Elle indique que la règle d’échec n’est pas atteinte. |
| Un domaine sans groupe est en échec | Cochez « Domaines sans groupe ». |

Voir [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md).

## Anomalies uniquement

« Anomalies uniquement » ne garde que les branches qui mènent à une URL en échec, lente ou sans données récentes. Les éléments en ligne, en pause ou en maintenance disparaissent.

« Domaines sans groupe » ajoute une branche pour les domaines qui n’appartiennent à aucun groupe. Ils comptent dans l’état de la racine même si la case est décochée.

## Dépendances

« Afficher les dépendances » dessine les relations déclarées entre groupes. Elles n’influencent pas l’état affiché. Voir [Dépendances entre groupes](../dependances/fr.md).

## Version texte

« Version texte » présente la même arborescence sous forme de listes. Elle se parcourt au clavier et avec un lecteur d’écran.

## Données affichées

La carte ne contient que les domaines auxquels vous avez accès. Elle s’actualise toutes les 30 secondes. Si l’actualisation échoue, un message donne l’heure de la dernière réponse reçue et l’état affiché reste celui de cette heure.
