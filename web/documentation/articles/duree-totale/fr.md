---
description: Découvrez où commence et où s’arrête le temps total d’un contrôle, et pourquoi il diffère un peu de la somme des phases.
tache: Comprendre le temps total d’une requête
synonymes: [temps total, somme des phases, chronométrage, durée d’une requête, temps de réponse, non attribué, temps résiduel, écart, total time, sum of phases, response time, unattributed time]
verifie: 2.6.11
---

Le temps total est la durée d’un contrôle, dans le périmètre choisi pour l’URL. Le p95, la moyenne et le temps habituel d’une URL sont calculés à partir de cette valeur.

## Début et fin de la mesure

Le chronomètre démarre au lancement de la requête, avant la résolution DNS. Il s’arrête au dernier octet lu de la réponse. La vérification du code, des en-têtes et du contenu se fait ensuite et n’allonge pas la durée.

Après une redirection, les bornes dépendent du périmètre de la mesure. Voir [Suivre les redirections HTTP](../redirections-http/fr.md).

| Périmètre | Début | Fin |
|---|---|---|
| Première réponse, redirections non suivies | Lancement de la première requête | Dernier octet lu de sa réponse |
| Parcours complet, redirections comprises | Lancement de la première requête | Dernier octet lu de la dernière réponse |
| Requête finale uniquement | Lancement de la dernière requête | Dernier octet lu de sa réponse |

Une étape se termine au moment où la suivante commence. La durée des redirections et celle de la requête finale font donc exactement la durée du parcours complet.

## Écart avec la somme des phases

Le temps total est chronométré à part. Il est très proche de la somme des phases, sans lui être toujours égal. Ces opérations n’appartiennent à aucune phase.

- La préparation de la requête
- L’envoi de la requête, sensible avec un corps volumineux en POST
- Les courts intervalles entre la fin d’une phase et le début de la suivante, ou entre deux étapes

« Dernière requête » donne cet écart à la ligne « Non attribué ». Un contrôle réel donne par exemple 36,2 ms pour la somme des phases et 36,5 ms au total.

| Écart | Lecture |
|---|---|
| Moins de 1 ms | Cas habituel |
| Élevé, pour une URL qui envoie un corps | Le temps d’envoi de ce corps. L’appel de l’API qui [teste une URL](../api-ref-url/fr.md#post-api-probe) le donne dans `send_ms`. |
| Élevé pour plusieurs URL au même moment, sans corps à envoyer | La machine qui héberge ntwrkperf manque peut-être de temps processeur. Vérifiez sa charge. |
| Négatif, en jaune | Un même temps est compté dans deux phases. ntwrkperf l’affiche tel quel. |

## Requête interrompue

Une requête qui échoue garde le temps écoulé jusqu’à l’erreur. La phase en cours à ce moment porte la mention « interrompue » si le délai maximum est atteint, ou « en erreur » dans les autres cas.

Le délai maximum couvre tout le parcours, même si seule la requête finale est mesurée. Sans redirection, un contrôle arrêté par ce délai affiche donc une durée très proche, par exemple 10 s. Après une redirection de 2 secondes, la requête finale en affiche environ 8.

Ces durées n’entrent pas dans le p95 ni dans la moyenne, qui ne portent que sur les contrôles réussis. Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md).

## Temps total et phases dans les statistiques

Le p95 du temps total n’est pas la somme des p95 de chaque phase. Les contrôles les plus lents d’une phase ne sont pas forcément ceux d’une autre. La somme des p95 est donc souvent plus grande que le p95 total. [Comprendre le p95](../p95/fr.md) explique ce calcul.

La moyenne d’une phase ne porte que sur les contrôles où cette phase a eu lieu. Si une partie des contrôles passe par un proxy, par exemple, la moyenne de la phase Proxy ne compte que ceux-là. La somme des moyennes peut alors dépasser la moyenne du temps total. Sur le graphique, chaque phase est au contraire rapportée à tous les contrôles de la tranche, pour que la pile corresponde au temps total.

Les valeurs minimale et maximale ne sont conservées que pour le temps total. Voir [Lire les valeurs minimales et maximales](../extremes/fr.md).
