---
description: Lisez les phases empilées, les courbes minimum et maximum, le p95 et la ligne de seuil du graphique d’une URL.
tache: Lire le graphique d’une URL
synonymes: [courbe, graphique, tranche, seuil, légende, infobulle, latence par phase, ligne orange, filtre par code, périmètre modifié, trait vertical, chart, graph]
verifie: 2.6.11
---

Le graphique « Latence par phase » montre l’évolution du temps de réponse d’une URL et la part de chaque phase. Il suit la période choisie en haut de la page.

## Tranches de temps

Les contrôles sont regroupés en tranches de même durée, par exemple 1 minute, 5 minutes ou 1 heure. Le graphique compte environ 120 tranches. Une tranche n’est jamais plus courte que la fréquence de l’URL.

Sur 24 heures, une tranche regroupe donc plusieurs contrôles. Un contrôle lent isolé peut être atténué par la moyenne. Affichez « Maximum » ou les [données brutes](../donnees-brutes/fr.md) pour le retrouver.

## Choisir les courbes

| Bouton | Ce qui est affiché |
|---|---|
| Minimum | Le temps total du contrôle le plus rapide de chaque tranche |
| Moyenne | La durée moyenne de chaque phase, empilées. Le haut de la pile est proche du temps total moyen. |
| Maximum | Le temps total du contrôle le plus lent de chaque tranche |
| Données brutes | Un point par contrôle, à la place des trois courbes précédentes |

Les trois premiers boutons se combinent.

Deux autres courbes apparaissent quand chaque tranche contient assez de contrôles, c’est-à-dire sur 24 heures ou plus avec au moins un contrôle par minute.

- Le p95, en tirets
- La moyenne tronquée, en pointillés

Elles disparaissent si « Minimum » et « Maximum » sont affichés ensemble.

La ligne orange « Seuil » correspond au seuil Total de l’URL, s’il est réglé.

## Lire une valeur

Placez la souris sur le graphique. Une ligne verticale indique le moment choisi et l’infobulle donne la date, la durée de chaque phase et les courbes affichées.

La légende sert aussi de filtre.

- Survolez une entrée pour la mettre en évidence.
- Cliquez dessus pour n’afficher qu’elle. L’échelle s’adapte.
- Cliquez sur d’autres entrées pour les ajouter, et de nouveau pour les retirer.

Le bouton « ? » à droite de la légende ouvre un rappel de chaque élément.

## Échecs et maintenance sur la courbe

Un contrôle en échec est représenté si une durée a été mesurée, par exemple avec une réponse 503 ou un délai dépassé. Une panne fait donc souvent monter la courbe. Les indicateurs au-dessus du graphique n’utilisent que les contrôles réussis et peuvent donner des valeurs différentes.

Pendant une maintenance, la courbe continue et l’infobulle indique « Mesuré pendant une maintenance ». Si la maintenance suspend les contrôles, la courbe s’interrompt.

## Changement de périmètre

Un trait vertical « Périmètre modifié » marque un changement du périmètre de la mesure. La courbe s’interrompt à cet endroit, car les durées placées avant et après ne couvrent pas les mêmes requêtes. Un écart de niveau de part et d’autre ne prouve donc ni un gain ni une lenteur.

Dans la tranche où le changement a eu lieu, seuls les contrôles du nouveau périmètre sont représentés. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

## Filtrer par code HTTP

Le filtre « Filtrer par code HTTP » limite le graphique à une classe de réponses, comme 5xx, ou à un code précis. « Sans réponse » garde les contrôles qui n’ont reçu aucun code. Seuls les codes observés pendant la période sont proposés. Le filtre demande les mesures brutes.

## Zoom vertical

Un seul contrôle très long peut écraser le reste de la courbe. Faites glisser vers le bas le curseur gris, à droite du graphique, pour agrandir les petites valeurs. Les pics sortent alors du cadre, mais l’infobulle garde leur valeur exacte. Un double-clic sur le curseur rétablit l’échelle.

Pour agrandir une partie de la période, suivez [Zoom et navigation temporelle](../zoom-selection/fr.md).
