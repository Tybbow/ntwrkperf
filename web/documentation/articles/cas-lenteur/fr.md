---
description: Situez la phase responsable d’une lenteur, vérifiez si elle se répète et choisissez ce qu’il faut examiner ensuite.
tache: Trouver pourquoi un site est lent
synonymes: [lent, lenteur, site lent, temps de réponse, ralentissement, diagnostic, page longue à charger, met longtemps à charger, ralentissement soudain]
verifie: 2.6.11
---

Suivez ces étapes quand un site répond plus lentement que d’habitude ou après une alerte de lenteur.

## Repérer la phase qui augmente

1. Ouvrez la page de l’URL concernée.
2. Choisissez une période qui contient la lenteur et plusieurs heures habituelles.
3. Dans « Latence par phase », comparez la hauteur de chaque phase avant et pendant la lenteur.
4. Survolez le graphique, ou touchez-le sur un écran tactile, pour lire les durées exactes.

```figure
type: comparaison
legende: Le TTFB passe de 96 à 612 ms. Les autres phases changent peu. L’examen doit commencer par le serveur et les intermédiaires placés devant lui.
avant: { titre: Période habituelle, phases: { dns: 9, connect: 15, tls: 33, ttfb: 96, download: 21 }, total: 176 }
apres: { titre: Pendant la lenteur, phases: { dns: 10, connect: 16, tls: 35, ttfb: 612, download: 24 }, total: 699 }
```

## Vérifier que la lenteur se répète

Comparez la médiane et le p95 de la période avec ceux d’une période habituelle.

| Médiane | p95 | Interprétation |
|---|---|---|
| Stable | Stable | Le pic est isolé. Il n’apparaît que dans le maximum. |
| Stable | En hausse | Une partie des requêtes ralentit. Cherchez les heures concernées. |
| En hausse | En hausse | La plupart des requêtes ralentissent. |

[Comprendre le p95](../p95/fr.md) explique comment comparer deux moments à partir des données brutes.

## Interpréter la phase

Une phase élevée indique où le temps est passé, sans prouver la cause à elle seule.

| Phase | Ce qui peut l’allonger | À vérifier en premier |
|---|---|---|
| DNS | Le serveur DNS répond plus lentement. | Le « Serveur DNS » indiqué dans « Dernière requête », puis les autres URL qui l’utilisent. |
| TCP | Le trajet réseau est plus long ou le serveur tarde à accepter la connexion. | L’adresse IP contactée. Un changement d’adresse peut modifier la distance réseau. |
| Proxy | Le proxy tarde à ouvrir le tunnel. | Les autres URL contrôlées à travers ce proxy. Voir [Connexion au proxy et méthode HTTP CONNECT](../proxy-connect/fr.md). |
| TLS | Le serveur est chargé ou sa chaîne de certificats est longue. | La date du dernier changement de certificat. |
| TTFB | L’application, sa base de données ou un intermédiaire tarde à répondre. | Les journaux et la charge du serveur au moment de la lenteur. |
| Téléchargement | La réponse est plus lourde ou le débit est plus faible. | La taille de la réponse au début et à la fin de la période. |

Si l’URL suit des redirections, une hausse peut venir d’une étape intermédiaire et non de l’application. Suivez [Identifier une lenteur due aux redirections](../cas-redirections/fr.md).

Si le graphique montre un trait « Périmètre modifié », les durées placées avant et après ne couvrent pas les mêmes requêtes. Comparez alors deux moments situés du même côté.

## Déterminer l’étendue

Ouvrez d’autres URL sur la même période.

- Une seule URL ralentit. Examinez la page ou le traitement qui lui est propre.
- Toutes les URL d’un domaine ralentissent. Examinez le serveur ou l’hébergement de ce domaine.
- Des sites sans lien entre eux ralentissent au même moment. Vérifiez d’abord le réseau et la charge de la machine qui héberge ntwrkperf.

## Suivre la correction

1. Après votre intervention, choisissez « Interroger maintenant » dans l’administration pour obtenir une mesure immédiate.
2. Attendez plusieurs contrôles avant de conclure. Une seule mesure ne suffit pas.
3. Comparez la médiane et le p95 avec ceux de la période habituelle.

Pour être prévenu si la lenteur revient, [réglez un seuil](../seuils/fr.md) sur la phase concernée.
