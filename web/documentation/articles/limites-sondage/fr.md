---
description: Estimez quelles pannes un contrôle périodique peut détecter et choisissez une fréquence adaptée.
tache: Choisir la fréquence des contrôles
synonymes: [panne courte, coupure brève, micro-coupure, intervalle, fréquence, entre deux contrôles, panne non détectée, short outage, missed outage, polling interval]
verifie: 2.6.11
---

ntwrkperf contrôle chaque URL à intervalles réguliers. Entre deux contrôles, il ne sait pas si le site fonctionne. Une panne plus courte que l’intervalle peut donc ne laisser aucune trace.

## Ce que la fréquence permet de voir

La fréquence se règle pour chaque URL, de 5 secondes à 24 heures. Le tableau suivant suppose le réglage par défaut, qui ouvre un incident après 3 échecs de suite.

| Fréquence | Contrôles par jour | Panne que ntwrkperf voit à coup sûr | Délai avant l’incident |
|---|---|---|---|
| 30 secondes | 2 880 | Plus de 30 secondes | De 1 minute à 1 minute 30 |
| 1 minute | 1 440 | Plus de 1 minute | De 2 à 3 minutes |
| 5 minutes | 288 | Plus de 5 minutes | De 10 à 15 minutes |
| 1 heure | 24 | Plus de 1 heure | De 2 à 3 heures |

Le délai compte à partir du début réel de la panne. Il s’allonge au plus de la durée d’un contrôle, soit 10 secondes par défaut.

## Panne entre deux contrôles

Une panne plus courte que l’intervalle peut tomber entre deux contrôles. Elle n’apparaît alors ni dans la disponibilité, ni dans les incidents. À l’inverse, un seul contrôle en échec ne prouve pas que la panne a duré tout l’intervalle.

L’heure de début d’un incident est celle du premier contrôle en échec. La panne réelle a pu commencer jusqu’à un intervalle plus tôt.

## Disponibilité observée

La [disponibilité](../disponibilite/fr.md) est la part des contrôles réussis. Elle décrit ce que le service de collecte a observé, depuis son emplacement. Un utilisateur situé ailleurs, ou qui consulte une autre page, peut avoir une expérience différente.

La [couverture](../couverture/fr.md) complète cette information. Elle indique si tous les contrôles attendus ont eu lieu.

## Choisir une fréquence

- Réservez les intervalles courts aux services importants. Une URL contrôlée toutes les 30 secondes produit dix fois plus de mesures qu’à 5 minutes.
- Pour réduire le délai d’alerte, diminuez l’intervalle avant de diminuer le nombre d’échecs demandés. Une alerte au premier échec se déclenche aussi pour un simple incident réseau.
- Vérifiez que le site accepte ce rythme. Certains pare-feu bloquent des requêtes trop fréquentes avec un code 429. Voir [Diagnostiquer les erreurs HTTP 403 et 429](../cas-403/fr.md).

La fréquence, les seuils et les alertes se règlent dans [Modifier, mettre en pause ou supprimer une URL](../url-modifier/fr.md).
