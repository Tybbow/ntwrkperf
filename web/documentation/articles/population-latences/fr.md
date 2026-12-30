---
description: Retrouvez les contrôles retenus pour chaque indicateur et expliquez l’écart entre deux valeurs d’une même période.
tache: Comprendre quelles mesures sont comptées
synonymes: [mesures retenues, contrôles exclus, échecs exclus, effectif, nombre de mesures, latences retenues, maintenance exclue, sample size, excluded checks]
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

## Pourquoi exclure les échecs

La durée d’un contrôle en échec ne décrit pas la vitesse du site. Une erreur renvoyée immédiatement donnerait l’impression d’un site rapide. Un délai dépassé ajouterait 10 secondes sans rapport avec le temps de réponse habituel.

Une page de maintenance est exclue pour la même raison. Elle répond souvent très vite et ferait baisser les durées.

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
| Le rapport CSV et la page donnent des p95 différents | Vérifiez que la période et le fuseau horaire sont les mêmes. |
| La disponibilité diffère entre la liste et la page de l’URL | La liste compte les contrôles en maintenance comme disponibles. Voir [Disponibilité](../disponibilite/fr.md). |
