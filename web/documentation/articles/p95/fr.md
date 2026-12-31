---
description: Apprenez à lire le p95, à le comparer au p99 et à la moyenne, et à reconnaître une valeur estimée ou calculée sur trop peu de contrôles.
tache: Interpréter le p95 d’une URL
synonymes: [p95, p99, percentile, 95e percentile, 99e percentile, minimum, maximum, faible effectif]
verifie: 2.6.11
---

Le p95 est la durée sous laquelle se terminent 95 % des requêtes réussies. Il indique jusqu’où montent les temps de réponse, sans dépendre de la requête la plus lente.

```figure
type: p95
legende: 40 contrôles classés du plus rapide au plus lent. Ajoutez un pic isolé pour comparer la réaction de chaque indicateur.
```

## Lire la valeur

Un p95 de 420 ms signifie que 95 requêtes sur 100 ont duré 420 ms au plus. Les 5 autres ont été plus lentes. Le p95 décrit donc ce que subit environ un visiteur sur vingt.

Un p95 stable n’exclut pas quelques requêtes très lentes. Consultez aussi le maximum et le p99 si ces cas comptent pour votre service.

## Comparer au p99 et à la moyenne

| Indicateur | Ce qu’il montre | Effet d’un pic isolé |
|---|---|---|
| Médiane | La durée du milieu. La moitié des requêtes est plus rapide. | Presque aucun |
| Moyenne | La somme des durées, divisée par le nombre de requêtes. | Un seul pic l’augmente |
| Moyenne tronquée | La moyenne sans les 5 % de requêtes les plus lentes. | Aucun tant que les pics restent sous 5 % des requêtes |
| p95 | La durée que 95 % des requêtes ne dépassent pas. | Faible |
| p99 | La durée que 99 % des requêtes ne dépassent pas. | Visible dès que 1 % des requêtes ralentissent |
| Maximum | La requête la plus lente. | Direct |

Pour connaître le temps de réponse habituel, regardez la médiane ou la moyenne tronquée. Pour suivre les cas défavorables, regardez le p95. [Moyenne, médiane et moyenne tronquée](../moyennes/fr.md) détaille ces calculs.

## Requêtes retenues

Dans les indicateurs et les listes, le p95 porte sur les contrôles réussis. Les contrôles dont la réponse contient le terme de maintenance de l’URL sont écartés. Si le [périmètre de la mesure](../redirections-http/fr.md) a changé pendant la période, seuls les contrôles comparables au plus récent sont retenus.

Le graphique de latence retient aussi les contrôles en échec dont une durée a été mesurée, par exemple une réponse 503. Sa courbe p95 peut donc différer de l’indicateur affiché au-dessus.

## Effet d’un faible effectif

Le p95 dépend beaucoup de chaque requête quand la période contient peu de contrôles. Jusqu’à 21 contrôles réussis, il se situe entre les deux mesures les plus lentes. Une seule requête lente suffit alors à le déplacer. Pour le p99, cette limite est de 101 contrôles.

Avec une fréquence de 5 minutes, une heure compte 12 contrôles et une journée 288. Avant de comparer deux p95, choisissez des périodes qui contiennent assez de contrôles. Le nombre total s’affiche avec les échecs, par exemple « 3 / 288 ».

ntwrkperf ne calcule pas le p99 quand une partie de la période se lit dans les agrégats par heure ou par jour. La valeur affichée est alors « — ».

## Valeur estimée

Le signe « ≈ » précède un p95 estimé. ntwrkperf conserve chaque mesure pendant 40 jours par défaut, puis lit des agrégats par heure et par jour. Le p95 d’une période longue devient alors la moyenne pondérée des p95 de chaque agrégat.

Cette estimation peut masquer une lenteur concentrée sur quelques heures. Sur deux jours dont un seul est ralenti, un p95 réel de 1 010 ms peut s’afficher « ≈ 510 ms ». Pour obtenir une valeur exacte, choisissez une période plus courte, couverte par les mesures brutes. Voir [Agrégats et valeurs estimées](../agregats/fr.md).

## Comparer deux périodes

1. Sur la page de l’URL, choisissez une période qui contient les deux moments à comparer.
2. Dans « Latence par phase », activez « Données brutes ».
3. Sélectionnez la première plage sur le graphique. « Statistiques de la sélection » affiche sa médiane et son p95.
4. Dans la barre d’historique, faites glisser le centre du cadre jusqu’au second moment. La durée de la plage ne change pas.

Si seul le p95 augmente, une partie des requêtes ralentit. Si la médiane augmente aussi, la plupart des requêtes sont concernées. [Analyser une lenteur](../cas-lenteur/fr.md) indique la suite de l’examen.
