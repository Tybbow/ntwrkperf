---
description: Découvrez comment se calcule la disponibilité d’une URL et d’un domaine, et ce que ce pourcentage ne garantit pas.
tache: Comprendre la disponibilité affichée
synonymes: [uptime, taux de disponibilité, SLA, pourcentage, perte de disponibilité, baisse de disponibilité, indisponibilité, échecs, 99,9 %, 100 %, uptime percentage, downtime, availability]
verifie: 2.6.11
---

La disponibilité est la part des contrôles qui ont réussi pendant la période choisie. Elle porte sur les contrôles effectués, pas sur le temps écoulé.

## Calcul pour une URL

Sur la page d’une URL, trois indicateurs se partagent les contrôles de la période. Leur total fait 100 %.

| Indicateur | Contrôles comptés |
|---|---|
| Disponibilité | Les contrôles réussis, sans ceux en maintenance |
| Indisponibilité | Les contrôles en échec, par exemple un code inattendu, un délai dépassé ou un texte absent |
| Maintenance | Les contrôles faits pendant une maintenance planifiée, et ceux dont la réponse contient le terme de maintenance de l’URL |

L’indicateur « Échecs » donne les nombres correspondants. « 3 / 1 440 » signifie que 3 contrôles ont échoué sur 1 440.

Prenons 1 440 contrôles, dont 1 380 réussis, 45 pendant une maintenance planifiée et 15 en échec. La disponibilité est de 95,8 %, la maintenance de 3,1 % et l’indisponibilité de 1,0 %.

## Calcul pour un domaine

Un domaine a deux chiffres.

| Chiffre | Calcul | Question à laquelle il répond |
|---|---|---|
| Disponibilité du site | Celle de sa [page d’accueil](../page-accueil/fr.md) | Le site est-il ouvert ? |
| Disponibilité moyenne des URL | La moyenne des disponibilités de toutes ses URL. Chaque URL pèse autant, quelle que soit sa fréquence. | L’ensemble fonctionne-t-il ? |

Une page secondaire en échec réduit la seconde valeur, pas la première. Sans page d’accueil définie, la disponibilité du site est la moyenne de ses URL et la page du domaine l’indique. La disponibilité affichée dans la barre de gauche est la moyenne des sites.

> [!NOTE]
> Dans les listes et sur la page d’un domaine, un contrôle fait pendant une maintenance compte comme disponible. La page de l’URL le compte à part. Les deux pourcentages peuvent donc différer.

## Ce que la disponibilité ne garantit pas

ntwrkperf contrôle un site à intervalles réguliers et ne sait rien de ce qui se passe entre deux contrôles. Si un site répond à 10 h 00 et à 10 h 01, sa disponibilité est de 100 % sur ces deux contrôles, même s’il a redémarré à 10 h 00 min 20 s. Voir [Ce qu’un contrôle périodique peut détecter](../limites-sondage/fr.md).

Un pourcentage calculé sur peu de contrôles est peu significatif. Deux contrôles réussis dans une journée donnent aussi 100 %.

Une période sans mesure ne compte ni comme une panne, ni comme du temps disponible. La [couverture](../couverture/fr.md) indique si tous les contrôles attendus ont eu lieu.

Pour un engagement de service, précisez avec votre client la fréquence des contrôles, l’écart maximal entre deux mesures et la façon de compter les maintenances.

## Lire 99,99 %

L’affichage réserve 100 % et 0 % aux valeurs exactes. Un seul échec sur 43 200 contrôles s’affiche « > 99,99 % », et un seul succès « < 0,01 % ».

| Disponibilité sur 30 jours | Contrôles en échec, à un contrôle par minute | Durée correspondante |
|---|---|---|
| 99,9 % | 43 | Environ 43 minutes |
| 99,99 % | 4 | Environ 4 minutes |
| 99,999 % | Moins de 1 | Non mesurable à cette fréquence |

La durée est une estimation. Un contrôle en échec ne prouve pas que la panne a duré toute la minute.

## Période ancienne

La disponibilité reste exacte au-delà des 40 jours de mesures brutes. Elle est lue dans des agrégats qui conservent le nombre de contrôles et de succès. Voir [Agrégats et valeurs estimées](../agregats/fr.md).
