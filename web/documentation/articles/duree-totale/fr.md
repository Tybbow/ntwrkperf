---
description: Découvrez où commence et où s’arrête le temps total d’une requête, et pourquoi il diffère un peu de la somme des phases.
tache: Comprendre le temps total d’une requête
synonymes: [temps total, somme des phases, chronométrage, durée d’une requête, temps de réponse, total time, sum of phases, response time]
verifie: 2.6.11
---

Le temps total est la durée complète d’un contrôle. Le p95, la moyenne et le temps habituel d’une URL sont calculés à partir de cette valeur.

## Début et fin de la mesure

Le chronomètre démarre au lancement de la requête, avant la résolution DNS. Il s’arrête au dernier octet lu de la réponse. La vérification du code, des en-têtes et du contenu se fait ensuite et n’allonge pas la durée.

Quand l’URL suit les redirections, le temps total couvre toute la chaîne.

## Écart avec la somme des phases

Le temps total est chronométré à part. Il est très proche de la somme des phases, sans lui être toujours égal. Deux éléments n’appartiennent à aucune phase.

- L’envoi de la requête, sensible avec un corps volumineux en POST
- Les courts intervalles entre la fin d’une phase et le début de la suivante

L’écart est en général très faible. Un contrôle réel donne par exemple 36,2 ms pour la somme des phases et 36,5 ms au total.

## Requête interrompue

Une requête qui échoue garde le temps écoulé jusqu’à l’erreur. Un contrôle arrêté par le délai maximum affiche donc une durée très proche de ce délai, par exemple 10 s. La phase en cours à ce moment porte la mention « bloqué ici ».

Ces durées n’entrent pas dans le p95 ni dans la moyenne, qui ne portent que sur les contrôles réussis. Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md).

## Temps total et phases dans les statistiques

Le p95 du temps total n’est pas la somme des p95 de chaque phase. Les contrôles les plus lents d’une phase ne sont pas forcément ceux d’une autre. La somme des p95 est donc souvent plus grande que le p95 total. [Comprendre le p95](../p95/fr.md) explique ce calcul.

Les valeurs minimale et maximale ne sont conservées que pour le temps total. Voir [Lire les valeurs minimales et maximales](../extremes/fr.md).
