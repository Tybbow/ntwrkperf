---
description: Comprenez ce que recouvre l’attente du premier octet, du trajet réseau au travail du serveur.
tache: Comprendre le TTFB
synonymes: [TTFB, time to first byte, premier octet, temps serveur, temps de traitement, attente, waiting time, server time]
verifie: 2.6.11
---

Le TTFB (*Time To First Byte*) mesure l’attente entre la fin de l’envoi de la requête et la réception du premier octet de la réponse. C’est souvent la phase la plus longue et celle qui varie le plus.

## Ce qui est mesuré

Cette attente comprend plusieurs étapes que ntwrkperf ne peut pas séparer.

- Le trajet de la requête jusqu’au serveur, puis celui de la réponse
- Le passage par les intermédiaires, comme un CDN, un répartiteur de charge ou un proxy inverse
- Le travail du serveur, avec l’application et sa base de données

Un TTFB élevé désigne souvent le serveur, sans le prouver.

## Lire une valeur élevée

Comparez d’abord le TTFB à la phase Connexion, qui représente environ un aller-retour réseau. Si la connexion prend 12 ms et le TTFB 480 ms, le réseau n’explique qu’une petite partie de l’attente.

| Observation | Piste à vérifier |
|---|---|
| TTFB et Connexion augmentent ensemble | Le réseau |
| Le TTFB augmente seul, à certaines heures | La charge de l’application ou une tâche planifiée |
| Le TTFB est élevé sur une seule page | Le traitement propre à cette page, par exemple une requête lente en base |
| Le TTFB varie fortement d’un contrôle à l’autre | Un cache parfois vide ou plusieurs serveurs derrière un répartiteur |

[Expliquer un délai élevé avant le premier octet](../cas-ttfb/fr.md) décrit la recherche étape par étape.

## Réponses provisoires

Certains serveurs envoient une réponse provisoire, comme `103 Early Hints`, avant la réponse complète. Elle compte comme premier octet. L’attente de la réponse finale passe alors dans la phase suivante, le [téléchargement](../phase-telechargement/fr.md). Un TTFB très court suivi d’un long téléchargement peut avoir cette origine.

## Comparer deux périodes

1. Ouvrez la page de l’URL et choisissez une période qui contient les deux moments à comparer, par exemple 7 jours.
2. Dans la légende du graphique, cliquez sur TTFB pour n’afficher que cette phase. Un second clic rétablit les autres.
3. Comparez les mêmes heures de deux jours différents. La charge d’un site change au cours de la journée.
4. Vérifiez que la phase Connexion est restée stable. Si elle a changé aussi, le réseau intervient.

Pour être averti quand le TTFB dépasse une valeur, réglez son seuil. Voir [Régler les seuils de lenteur](../seuils/fr.md).
