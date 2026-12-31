---
description: Affichez chaque contrôle séparément pour retrouver une requête précise et repérer les interruptions.
tache: Voir chaque contrôle sur le graphique
synonymes: [raw, données brutes, point par requête, sans moyenne, toutes les requêtes, détail, raw data]
verifie: 2.6.11
---

Le mode « Données brutes » affiche un point par contrôle, sans regroupement ni moyenne. Utilisez-le pour examiner un incident, une lenteur isolée ou une interruption.

## Activer l’affichage

1. Ouvrez la page de l’URL.
2. Choisissez une période, de 15 minutes à 30 jours.
3. Dans « Latence par phase », choisissez « Données brutes ».

Minimum, Moyenne et Maximum se désactivent, car ils n’ont plus de sens sur un seul contrôle. Choisissez l’un d’eux pour revenir à l’affichage par tranches.

L’adresse de la page contient alors `?data=raw`. Vous pouvez la partager ou l’enregistrer dans vos favoris.

## Lire une requête sans réponse

Un contrôle interrompu affiche les phases qu’il a atteintes. Si presque toute sa durée se trouve dans la phase DNS, par exemple, la résolution n’a pas abouti avant le délai maximum.

## Interruptions de la courbe

La courbe s’interrompt quand des contrôles manquent, sans relier les points de part et d’autre. Il peut s’agir d’une pause, d’un arrêt du service de collecte ou d’une maintenance qui suspend les contrôles. Voir [Interpréter une période sans données](../absence-donnees/fr.md).

Elle s’interrompt aussi au trait « Périmètre modifié », car les durées placées de part et d’autre ne couvrent pas les mêmes requêtes.

## Longues périodes

Le graphique charge toutes les mesures de la période. Le volume dépend de la fréquence.

| Fréquence | Mesures sur 30 jours | Volume chargé |
|---|---|---|
| 5 minutes | 8 640 | Environ 3,5 Mo |
| 1 minute | 43 200 | Environ 17 Mo |
| 10 secondes | 259 200 | Environ 100 Mo |

Au-delà de 4 000 points à l’écran, le graphique trace le minimum et le maximum de chaque colonne de pixels. Aucun pic ne disparaît. Pour revoir chaque point, [sélectionnez une plage plus courte](../zoom-selection/fr.md).

Les mesures brutes sont conservées 40 jours par défaut. Une période plus ancienne n’est disponible que sous forme d’[agrégats](../agregats/fr.md).

## Obtenir les valeurs

La liste « Requêtes », en bas de la page, donne l’heure, le code, l’adresse IP, la durée de chaque phase et le résultat de chaque contrôle. Pour travailler dans un tableur, choisissez [Exporter les mesures en CSV](../export-csv/fr.md).
