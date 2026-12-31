---
description: Lisez le temps total le plus court et le plus long d’une période et retrouvez les contrôles concernés.
tache: Retrouver le contrôle le plus lent
synonymes: [minimum, maximum, min, max, pire temps, requête la plus lente, valeur extrême, pic, slowest request, worst case]
verifie: 2.6.11
---

Le minimum et le maximum sont le temps total du contrôle réussi le plus rapide et du plus lent de la période. Une seule requête suffit à les déterminer.

## Lire le minimum et le maximum

Un maximum élevé ne signifie pas que le site est lent. Comparez-le aux autres indicateurs.

| Observation | Lecture |
|---|---|
| Maximum élevé, p95 et médiane stables | Un ou quelques contrôles isolés ont été lents. |
| Maximum et p95 élevés, médiane stable | Une partie des contrôles ralentit régulièrement. |
| Les trois augmentent | Le site entier ralentit. |

Le minimum se rapproche du meilleur temps possible depuis le service de collecte. S’il augmente durablement, le trajet réseau ou le travail minimal du serveur a changé.

## Pas de minimum ni de maximum par phase

ntwrkperf ne conserve ces valeurs que pour le temps total. Vous ne trouverez donc pas le TTFB le plus long d’une période parmi les indicateurs. Le contrôle le plus lent au total n’est d’ailleurs pas forcément celui dont le TTFB est le plus long.

Pour chercher la valeur extrême d’une phase, affichez les données brutes et isolez cette phase dans la légende, ou triez un [export CSV](../export-csv/fr.md).

## Retrouver le contrôle le plus lent

1. Ouvrez la page de l’URL et choisissez la période.
2. Dans « Latence par phase », activez « Maximum ». Le point le plus haut indique la tranche concernée.
3. Sélectionnez cette tranche, puis choisissez « Données brutes ».
4. Survolez le point le plus haut. L’infobulle donne l’heure et la durée de chaque phase.
5. Dans la liste « Requêtes », retrouvez la même heure pour lire le code, l’adresse IP et le résultat.

> [!NOTE]
> Le maximum du graphique peut dépasser celui de l’indicateur. Le graphique affiche aussi les contrôles en échec dont une durée a été mesurée, et ceux d’avant un changement du périmètre de la mesure.

## Sur une longue période

Les agrégats par heure et par jour conservent le minimum et le maximum. Ces valeurs restent donc exactes au-delà des mesures brutes. En revanche, vous ne pouvez plus retrouver le contrôle correspondant, seulement l’heure ou le jour où il a eu lieu. Voir [Agrégats et valeurs estimées](../agregats/fr.md).
