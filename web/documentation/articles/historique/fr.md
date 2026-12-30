---
description: Lisez les barres d’historique, leurs couleurs et les tranches qui réunissent plusieurs résultats.
tache: Lire la barre d’historique d’un site
synonymes: [historique, barres, vert, rouge, violet, gris, frise, page de statut, timeline, status bars, history]
verifie: 2.6.11
---

La barre d’historique découpe la période choisie en tranches de même durée. La couleur de chaque tranche résume les contrôles qu’elle contient.

Elle apparaît dans la liste, dans la grille, sur la page d’un domaine et sous le graphique d’une URL.

## Couleurs

| Couleur | Signification |
|---|---|
| Vert | Tous les contrôles ont réussi, sans dépasser de seuil. |
| Jaune | Un contrôle au moins a dépassé un seuil, sans échec. |
| Rouge | Un contrôle au moins a échoué. |
| Violet | La tranche contient des contrôles en maintenance, ou une maintenance qui les suspendait. |
| Gris | Aucun contrôle n’a été enregistré. |

Un seul échec suffit pour colorer toute la tranche en rouge. Sur 30 jours, une tranche rouge peut donc correspondre à un seul contrôle en échec parmi plusieurs dizaines. Survolez-la pour lire les nombres.

## Lire le détail d’une tranche

Survolez une tranche pour afficher son début, sa fin et le nombre de contrôles, d’échecs, de dépassements de seuil et de contrôles en maintenance. Sur la page d’une URL, ce détail s’obtient aussi au clavier et au toucher.

## Tranches avec maintenance

Quand une tranche contient des contrôles en maintenance et d’autres résultats, les couleurs s’empilent. De bas en haut viennent les échecs, la maintenance, les lenteurs, puis les contrôles normaux. La hauteur suit leur proportion, avec un minimum pour que chaque couleur reste visible. Elle n’indique pas l’ordre des événements.

Un contrôle en échec pendant une maintenance planifiée est compté en maintenance, pas en rouge. Le détail de la tranche mentionne tout de même ces échecs.

Un liseré violet au-dessus d’une tranche verte, jaune ou rouge indique qu’une maintenance planifiée a eu lieu pendant une partie de celle-ci.

## Tranches sans mesure

Une tranche grise signale une absence de contrôle, pas une panne. L’URL n’existait peut-être pas encore, était en pause, ou le service de collecte était arrêté. Voir [Interpréter une période sans données](../absence-donnees/fr.md).

## Historique et état actuel

La barre porte sur la période entière, alors que la pastille indique la situation du moment. Une URL peut être « En ligne » avec une tranche rouge plus ancienne, ou « En échec » avec une seule tranche rouge à droite. Voir [États d’une URL, d’un domaine et d’un groupe](../etats-url/fr.md).
