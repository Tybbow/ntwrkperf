---
description: Trouvez pourquoi une courbe s’interrompt ou pourquoi une URL n’affiche aucune donnée.
tache: Comprendre une interruption des mesures
synonymes: [trou dans les mesures, trou, absence de données, aucune donnée, sans données, courbe interrompue]
verifie: 2.6.11
---

Une interruption signifie qu’aucun contrôle n’a été enregistré à ce moment. Elle ne prouve ni une panne du site, ni son bon fonctionnement.

> [!NOTE]
> Une panne du site surveillé ne suffit pas à interrompre la courbe. Le contrôle en échec est enregistré, et sa durée apparaît sur le graphique dès qu’une phase a été mesurée.

## Vérifier l’étendue de l’interruption

1. Ouvrez la page de l’URL et relevez le début et la fin de l’interruption.
2. Ouvrez une autre URL sur la même période.
3. Comparez les deux graphiques.

Si une seule URL est concernée, consultez la section suivante. Si toutes les URL s’interrompent au même moment, passez à [Causes communes à toutes les URL](#causes-communes-a-toutes-les-url).

## Causes propres à une URL

| Ce que vous constatez | Cause | Action |
|---|---|---|
| L’état est « En pause ». | La surveillance de cette URL a été suspendue. | Choisissez « Reprendre » dans « URL surveillées ». |
| La barre d’historique est violette pendant l’interruption. | Une maintenance planifiée suspendait les contrôles. | Aucune. Pour conserver des mesures la prochaine fois, choisissez de continuer les contrôles pendant la plage. |
| Les données commencent après le début de la période. | L’URL a été ajoutée en cours de période. | Choisissez une période plus courte. |
| « Données brutes » n’affiche rien au début de la période. | Les mesures les plus anciennes ont été supprimées à la fin de leur durée de conservation. | Choisissez « Moyenne », qui lit aussi les agrégats par heure et par jour. |

## Causes communes à toutes les URL

| Ce que vous constatez | Cause | Action |
|---|---|---|
| Un bandeau rouge indique « Les mesures sont interrompues ». | Le service de collecte ne donne plus de signal depuis 3 minutes. | Suivez [La collecte est interrompue](../cas-collecte/fr.md). |
| Un bandeau jaune indique « Le réseau du service de collecte est interrompu ». | Le serveur ntwrkperf n’atteint plus le réseau. Les contrôles en échec sont écartés pour ne pas signaler de fausses pannes. | [Vérifiez le réseau de mesure](../cas-collecte/fr.md#verifier-le-reseau-de-mesure). |
| Aucun bandeau, et les mesures ont repris. | L’interruption est terminée. Un arrêt du serveur, une mise à jour ou une coupure du réseau peuvent l’expliquer. | Consultez « Chronologie » dans « Paramètres > Exploitation > Santé de la plateforme ». |

« Chronologie » indique les redémarrages, les interruptions du réseau et les écritures en échec. Comparez ces heures avec celles que vous avez relevées.

## Effet sur la disponibilité

Une période sans mesure ne compte ni comme une panne, ni comme une période disponible. La disponibilité se calcule sur les contrôles enregistrés. Avant de comparer deux périodes, vérifiez le nombre total de contrôles affiché avec les échecs, par exemple « 3 / 1 440 ».

ntwrkperf ne reconstitue pas les mesures absentes. [Couverture des mesures](../couverture/fr.md) explique comment suivre la part des contrôles attendus qui ont été enregistrés.
