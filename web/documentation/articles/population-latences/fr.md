---
description: Retrouvez les contrôles retenus pour chaque indicateur et expliquez l’écart entre deux valeurs d’une même période.
tache: Comprendre quelles mesures sont comptées
synonymes: [mesures retenues, contrôles exclus, échecs exclus, effectif, nombre de mesures, latences retenues, maintenance exclue, périmètre modifié, contrôles comparables, sample size, excluded checks]
verifie: 2.6.11
---

Tous les indicateurs d’une page n’utilisent pas les mêmes contrôles. La disponibilité les compte tous, alors que les durées ne retiennent que les contrôles réussis hors maintenance.

## Contrôles retenus selon l’indicateur

| Résultat du contrôle | Disponibilité | p95, médiane, moyennes, minimum et maximum | Courbe du graphique |
|---|---|---|---|
| Réussi | Compté | Retenu | Affiché |
| En échec avec une durée, par exemple une réponse 503 ou un délai dépassé | Compté comme échec | Exclu | Affiché |
| En échec sans durée | Compté comme échec | Exclu | Absent |
| Terme de maintenance trouvé dans la réponse | Compté en maintenance | Exclu | Affiché, avec une mention |
| Réussi pendant une maintenance planifiée | Compté en maintenance | Retenu | Affiché |
| En échec pendant une maintenance planifiée | Compté en maintenance | Exclu | Affiché |
| Réussi, avant un changement du périmètre de la mesure | Compté | Exclu, sauf si le contrôle n’a rencontré aucune redirection | Affiché, avant le trait « Périmètre modifié » |

## Pourquoi exclure les échecs

La durée d’un contrôle en échec ne décrit pas la vitesse du site. Une erreur renvoyée immédiatement donnerait l’impression d’un site rapide. Un délai dépassé ajouterait 10 secondes sans rapport avec le temps de réponse habituel.

Une page de maintenance est exclue pour la même raison. Elle répond souvent très vite et ferait baisser les durées.

## Pourquoi séparer les périmètres

Le périmètre de la mesure décide des requêtes comprises dans la durée d’un contrôle. Après son changement, les anciennes et les nouvelles durées ne décrivent plus la même chose et une moyenne commune n’aurait pas de sens. ntwrkperf retient donc les contrôles comparables au dernier périmètre de la période.

Une note placée sous les indicateurs donne la date du changement, les bornes utilisées et le nombre de contrôles exclus. La disponibilité compte toujours tous les contrôles. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

## Moyenne d’une phase

La moyenne d’une phase retient seulement les contrôles où cette phase a eu lieu. Pour une URL contrôlée tantôt par un proxy, tantôt directement, la moyenne de la phase Proxy ne porte donc que sur une partie des contrôles.

Les mesures enregistrées avant l’ajout de l’[état des phases](../requete-phases/fr.md#etat-d-une-phase) gardent l’ancien calcul. Une phase absente y compte pour 0 ms.

## Un exemple

Sur une heure, une URL contrôlée chaque minute donne les résultats suivants.

| Résultat | Contrôles |
|---|---|
| Réussis | 54 |
| Réponse 503 | 4 |
| Réponse contenant le terme de maintenance | 2 |
| Total | 60 |

- La disponibilité est de 54 sur 60, soit 90 %.
- L’indisponibilité est de 4 sur 60, soit 6,7 %.
- La maintenance est de 2 sur 60, soit 3,3 %.
- Le p95 et les autres durées reposent sur 54 contrôles.

## Vérifier les effectifs

1. Ouvrez la page de l’URL et affichez les [données brutes](../donnees-brutes/fr.md).
2. Sélectionnez une plage sur le graphique.
3. Dans « Statistiques de la sélection », comparez « Contrôles » et « Latences retenues ».

Le bouton « i » indique le nombre de mesures exclues.

## Écarts fréquents entre deux valeurs

| Écart | Explication |
|---|---|
| Le p95 du graphique dépasse celui de l’indicateur | La courbe retient aussi les échecs qui ont une durée. |
| Les indicateurs changent après une modification de l’URL | Le périmètre de la mesure a peut-être changé. Lisez la note sous les indicateurs. |
| La somme des phases dépasse le temps total moyen | Une phase n’a pas eu lieu dans tous les contrôles. Voir [Comprendre la durée totale](../duree-totale/fr.md). |
| Le rapport CSV et la page donnent des p95 différents | Vérifiez que la période et le fuseau horaire sont les mêmes. |
| La disponibilité diffère entre la liste et la page de l’URL | La liste compte les contrôles en maintenance comme disponibles. Voir [Disponibilité](../disponibilite/fr.md). |
