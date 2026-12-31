---
description: Choisissez entre la moyenne, la médiane et la moyenne tronquée selon ce que vous cherchez à savoir.
tache: Choisir entre moyenne et médiane
synonymes: [moyenne, médiane, p50, moyenne tronquée, moy. tronquée, pic isolé, temps habituel, mean, average, median, trimmed mean]
verifie: 2.6.11
---

Ces trois indicateurs résument les temps de réponse d’une période par une seule valeur. Ils réagissent différemment à quelques requêtes très lentes.

## Un exemple

Voici dix contrôles réussis, du plus rapide au plus lent.

```text titre="Temps de réponse en millisecondes"
180, 190, 195, 200, 205, 210, 215, 220, 230, 2400
```

| Indicateur | Valeur | Lecture |
|---|---|---|
| Moyenne | 425 ms | Aucun contrôle habituel n’a duré ce temps. Un seul contrôle l’a doublée. |
| Médiane | 208 ms | La moitié des contrôles a duré moins, l’autre moitié davantage. |

## Moyenne

La moyenne est la somme des durées divisée par le nombre de contrôles. Un seul pic l’augmente nettement si les contrôles sont peu nombreux.

C’est aussi la valeur du graphique en mode « Moyenne ». Chaque phase y est représentée par sa durée moyenne dans la tranche.

## Médiane

La médiane est la durée du milieu. Quelques contrôles très lents la modifient à peine. Regardez-la pour connaître le temps de réponse habituel d’un site.

Elle demande les mesures brutes. Au-delà de leur durée de conservation, ntwrkperf affiche « — ».

## Moyenne tronquée

La moyenne tronquée écarte les 5 % de contrôles les plus lents, puis calcule la moyenne des autres. Les pics isolés n’ont donc pas d’effet tant qu’ils restent sous cette proportion.

Avec moins de 20 contrôles, 5 % représentent moins d’un contrôle. Rien n’est écarté et la moyenne tronquée est égale à la moyenne. C’est le cas de l’exemple précédent.

Sur la page de l’URL, elle s’affiche sous le nom « Moy. tronquée ».

## Choisir un indicateur

| Question | Indicateur |
|---|---|
| Combien de temps le site met-il habituellement à répondre ? | Médiane ou moyenne tronquée |
| Jusqu’où montent les temps de réponse ? | [p95](../p95/fr.md) |
| Quelle a été la requête la plus lente ? | Le [maximum](../extremes/fr.md) |
| Le site ralentit-il d’une semaine à l’autre ? | Médiane et p95 ensemble |

Le p95 et la moyenne tronquée utilisent tous deux la limite de 95 %, mais pas de la même façon. Sur 100 contrôles, le p95 correspond à la durée du 95ᵉ plus rapide. La moyenne tronquée est la moyenne de ces 95 contrôles. Elle est donc plus basse.

## Contrôles retenus

Les contrôles en échec, les réponses de maintenance et les contrôles faits avec un périmètre de mesure différent du plus récent n’entrent pas dans ces calculs. Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md).
