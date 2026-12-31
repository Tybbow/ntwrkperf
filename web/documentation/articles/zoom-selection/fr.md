---
description: Agrandissez une partie du graphique, déplacez-la dans la période et lisez les statistiques de la sélection.
tache: Agrandir une partie du graphique
synonymes: [zoom, sélection, agrandir, plage, dézoomer, réinitialiser le zoom, statistiques de la sélection, zoom in, brush]
verifie: 2.6.11
---

Le zoom s’applique au graphique « Latence par phase », sur la page d’une URL. La période choisie en haut de la page ne change pas.

## Sélectionner une plage

Faites glisser la souris ou le doigt horizontalement sur le graphique « Latence par phase ». Vous pouvez recommencer dans la plage obtenue pour aller plus loin.

Avec les courbes Minimum, Moyenne et Maximum, la plage s’aligne sur des tranches entières. En [données brutes](../donnees-brutes/fr.md), elle suit exactement votre sélection.

Au clavier, avancez avec la touche Tabulation jusqu’à « Choisir une plage au clavier », juste avant le graphique. Saisissez le début et la fin, puis choisissez « Appliquer ».

## Déplacer et étirer la plage

La barre d’historique, sous le graphique, garde toute la période. Un cadre y montre la plage affichée.

| Geste | Effet |
|---|---|
| Faire glisser le centre du cadre | Déplace la plage, sans changer sa durée |
| Faire glisser une poignée | Change uniquement le début ou la fin |
| Échap pendant le geste | Annule le déplacement en cours |
| Flèches, une fois le cadre sélectionné au clavier | Avance d’une case, ou de dix avec Maj |
| Origine et Fin | Va jusqu’au début ou à la fin de la période |

Le graphique suit le geste. Les statistiques sont calculées quand vous relâchez.

## Statistiques de la sélection

Sous le graphique agrandi, « Statistiques de la sélection » donne le nombre de contrôles et d’échecs de la plage. En données brutes s’y ajoutent le minimum, la moyenne, le maximum, la médiane et le p95.

- Les durées portent sur les contrôles réussis, hors maintenance. Si la plage contient un changement du périmètre de la mesure, seuls les contrôles comparables au plus récent sont retenus.
- Le filtre par code HTTP s’applique aussi à ces valeurs.
- La plage comprend son début et exclut sa fin.
- « — » signifie qu’aucun contrôle n’a été retenu pour ce calcul.

Sans les données brutes, seuls les nombres de contrôles sont donnés. Ils sont précédés de « ≈ » si le cadre coupe une tranche.

Le bouton « i » détaille les bornes, le premier et le dernier contrôle, et les mesures écartées.

## Revenir en arrière

Deux boutons apparaissent en haut à gauche du graphique agrandi.

- « Zoom précédent » revient à la plage précédente.
- « Réinitialiser le zoom » affiche de nouveau toute la période.

Changer de période ou d’URL supprime aussi le zoom.

## Limites

Le zoom ne concerne que ce graphique. Il n’est pas enregistré dans l’adresse de la page. Pour partager un moment précis, indiquez l’heure et la période, ou exportez les mesures.

Si la page reste ouverte, les contrôles les plus anciens finissent par sortir de la période. La plage est alors raccourcie et un message l’indique.
