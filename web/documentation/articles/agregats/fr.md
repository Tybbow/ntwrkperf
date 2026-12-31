---
description: Découvrez quand une période se lit dans des agrégats par heure ou par jour, et ce que signifie le signe « ≈ ».
tache: Comprendre une valeur estimée
synonymes: [agrégat, résumé, cumul, estimation, ≈, valeur approchée, période de calcul, période analysée, rollup, aggregate, estimated]
verifie: 2.6.11
---

ntwrkperf garde chaque mesure pendant 40 jours par défaut. Au-delà, il utilise des agrégats par heure, puis par jour. Certains indicateurs restent exacts, d’autres deviennent des estimations.

## Des mesures aux agrégats

| Niveau | Contenu | Conservation par défaut |
|---|---|---|
| Mesures brutes | Une ligne par contrôle | 40 jours |
| Agrégats par heure | Une ligne par URL et par heure | 183 jours |
| Agrégats par jour | Une ligne par URL et par jour | Sans limite |

Un agrégat contient le nombre de contrôles et de succès, la durée moyenne de chaque phase, le minimum, le maximum, le p95 et la moyenne tronquée. Il compte aussi les redirections suivies et leur durée. Les durées de conservation se règlent dans l’administration. Voir [Conservation des mesures et des pages reçues](../conservation/fr.md).

## Valeurs exactes et valeurs estimées

| Indicateur | Avec les mesures brutes | Avec les agrégats |
|---|---|---|
| Disponibilité, nombre de contrôles et d’échecs | Exact | Exact |
| Moyenne, minimum, maximum | Exact | Exact |
| p95, moyenne tronquée | Exact | Estimé, précédé de « ≈ » |
| Médiane, p99 | Exact | Non disponible |
| Filtre par code HTTP, liste des requêtes, erreurs | Disponible | Non disponible |

Le p95 estimé est la moyenne des p95 de chaque agrégat, pondérée par le nombre de contrôles. Il peut masquer une lenteur concentrée sur quelques heures. Sur deux jours dont un seul contient six requêtes lentes, un p95 réel de 1 010 ms s’affiche « ≈ 510 ms ».

Dans la liste des domaines et sur la page d’un domaine, le p95 n’est pas estimé. Il affiche « — » dès qu’une partie des mesures brutes de la période a été supprimée.

## Période demandée et période analysée

Un agrégat se lit en entier. Si la période demandée commence à 00:30, ntwrkperf ne peut pas prendre la moitié de l’heure 00:00. Il retient uniquement les heures qui commencent pendant la période.

Quand les bornes changent, le bouton « Période de calcul » apparaît au-dessus des indicateurs de l’URL. Il affiche la période demandée, la période effectivement analysée et la résolution.

Prenons un site en panne de 00:00 à 01:00, puis disponible de 01:00 à 02:00, contrôlé chaque minute. Vous demandez la période de 00:30 à 01:30.

| Données disponibles | Période analysée | Disponibilité |
|---|---|---|
| Mesures brutes | De 00:30 à 01:30 | 50 % |
| Agrégats par heure | De 01:00 à 02:00 | 100 % |

Le calcul est le même, mais les contrôles retenus sont différents. Lisez toujours une valeur ancienne avec sa période analysée.

Une longue période peut combiner des jours, des heures et des mesures brutes. La fenêtre « Période de calcul » détaille alors chaque partie.

## Changement du périmètre de la mesure

Si le périmètre d’une URL change au milieu d’une heure ou d’une journée, l’agrégat garde les durées de chaque périmètre à part. Les indicateurs portent donc encore sur un seul périmètre après la suppression des mesures brutes, et le nombre de contrôles exclus reste connu.

Les agrégats créés avant l’ajout de ce réglage ont un périmètre inconnu. Ils restent comptés tant que l’URL garde son périmètre d’origine. Voir [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url).

## Obtenir une valeur exacte

- Choisissez une période entièrement couverte par les mesures brutes.
- Prolongez leur conservation si vous comparez souvent des mois entiers. Prévoyez l’espace disque nécessaire.
- Exportez les mesures avant leur suppression. Voir [Produire un rapport de disponibilité](../rapport-generer/fr.md).
