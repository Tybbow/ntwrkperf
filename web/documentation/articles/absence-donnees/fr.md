---
description: Comprenez pourquoi une période ne contient aucune mesure et comment cette absence influence les indicateurs.
tache: Comprendre un trou dans les mesures
synonymes: [trou, lacune, période vide, sans données, aucune mesure, données manquantes, trou dans les mesures, courbe interrompue, missing data, gap, no data]
verifie: 2.6.11
---

Une période sans données est une période pendant laquelle ntwrkperf n’a enregistré aucun contrôle. Elle ne dit rien de l’état du site.

## Distinguer absence et échec

| Situation | Barre d’historique | Graphique | Disponibilité |
|---|---|---|---|
| Le site n’a pas répondu | Rouge | Un point ou une tranche, si une durée a été mesurée | Baisse |
| Aucun contrôle n’a eu lieu | Grise | Interruption de la courbe | Inchangée |

Un délai dépassé est un résultat. Le contrôle a eu lieu, il a échoué et il est compté.

## Causes possibles

| Cause | Comment la reconnaître |
|---|---|
| L’URL n’existait pas encore | L’interruption se trouve au début de la période, avant l’ajout de l’URL. |
| L’URL était en pause | Une seule URL est concernée. |
| Une maintenance suspendait les contrôles | La barre d’historique est violette et la maintenance figure dans l’historique de l’URL. |
| Le service de collecte était arrêté | Toutes les URL s’interrompent au même moment. |
| Le réseau du service de collecte était coupé | Toutes les URL sont concernées et la page « Santé de la plateforme » compte des contrôles écartés. |
| Les mesures brutes ont été supprimées | Seules les données brutes sont vides, au-delà de leur durée de conservation. |
| La fréquence est plus longue que la période | Une URL contrôlée une fois par jour n’a aucune mesure sur la dernière heure. |

[Mesures absentes ou graphique interrompu](../cas-mesures-absentes/fr.md) décrit la recherche étape par étape.

## Effets sur les indicateurs

- La disponibilité est calculée sur les contrôles effectués. Une journée de 24 heures dont 6 sans mesure peut afficher 100 %.
- Le p95 et les moyennes reposent sur moins de contrôles et varient davantage.
- La [couverture](../couverture/fr.md) indique la part des contrôles manquants, sauf pour les pauses, les maintenances et les arrêts du service de collecte.
- Aucun incident ne s’ouvre pendant l’absence. Un incident déjà ouvert le reste jusqu’à un contrôle réussi, sauf si l’URL est mise en pause.

Quand l’absence se prolonge, l’état de l’URL devient « Sans données ». Voir [États d’une URL, d’un domaine et d’un groupe](../etats-url/fr.md).

## Compléter les mesures manquantes

ntwrkperf ne permet pas d’ajouter des mesures passées. Dans un rapport, signalez la période concernée plutôt que de la compter comme disponible ou comme une panne.
