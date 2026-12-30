---
description: Vérifiez ce qu’une maintenance change dans la disponibilité, les graphiques, les incidents et les alertes.
tache: Comprendre l’effet d’une maintenance sur les chiffres
synonymes: [violet, disponibilité pendant une maintenance, alertes coupées, maintenance et disponibilité, SLA et maintenance, 503 pendant une maintenance]
verifie: 2.6.11
---

Une maintenance écarte les incidents et les alertes de l’URL et s’affiche en violet. Les calculs diffèrent selon qu’elle est planifiée ou détectée dans la réponse.

## Résumé

| Élément | Planifiée, contrôles maintenus | Planifiée, contrôles suspendus | Détectée |
|---|---|---|---|
| Requêtes envoyées | Oui | Non | Oui |
| Part « Maintenance » sur la page de l’URL | Tous les contrôles de la plage | Aucun contrôle | Contrôles dont la réponse contient le terme |
| Moyennes et p95 | Contrôles réussis pris en compte | Aucune mesure | Exclus |
| Courbe | Continue | Vide | Continue |
| Incidents et alertes | Aucun | Aucun | Aucun |

## Disponibilité

Sur la page d’une URL, la disponibilité, l’indisponibilité et la maintenance totalisent 100 % des contrôles.

Pendant une plage planifiée, un contrôle compte en maintenance quel que soit son résultat. Une réponse HTTP 503 n’est donc pas comptée comme un échec. Son code et son erreur restent visibles dans le tableau des requêtes.

Dans les listes et sur la page d’un domaine, une seule valeur résume la disponibilité. Un contrôle en maintenance y compte comme disponible. Les deux pages peuvent donc afficher des valeurs différentes pour la même période. Voir [Disponibilité](../disponibilite/fr.md).

> [!NOTE]
> « Inconnue » à la place du pourcentage de maintenance signale que la période contient des agrégats enregistrés avant le suivi des maintenances. Ces contrôles comptent comme disponibles.

## Temps de réponse et graphiques

La courbe continue pendant une maintenance et l’infobulle affiche « Mesuré pendant une maintenance ». Une plage qui suspend les contrôles n’a aucune mesure. La courbe y reste vide et la [couverture](../couverture/fr.md) n’attend aucun contrôle.

Une page de maintenance répond souvent très vite. Ses durées sont exclues des moyennes et du p95, car elles ne décrivent pas la vitesse habituelle du site.

## Incidents ouverts avant la maintenance

Un incident déjà ouvert reste ouvert. Les contrôles effectués pendant la maintenance ne le ferment pas, même s’ils réussissent.

Après une plage planifiée, l’URL affiche « En attente du prochain contrôle » jusqu’à la mesure suivante. Si le site est encore en échec, le nombre de contrôles nécessaires pour ouvrir un incident est compté à partir de la fin de la plage.

ntwrkperf n’envoie pas après coup les alertes écartées pendant la maintenance.

## Alertes maintenues

| Alerte | Pendant une maintenance planifiée |
|---|---|
| Expiration ou changement d’autorité d’un certificat | Envoyée |
| Expiration d’un nom de domaine | Envoyée |
| Alertes du système | Envoyées |
| Panne d’une autre URL du même groupe | Envoyée |

Les contrôles de l’URL en maintenance n’ouvrent pas d’incident de groupe. Une panne d’une autre URL peut en ouvrir un, selon les [règles du groupe](../regles-et-ou/fr.md).

## Pause et maintenance

Une URL en pause n’est pas contrôlée, même si une maintenance est prévue. Son état affiché reste « En pause ».
