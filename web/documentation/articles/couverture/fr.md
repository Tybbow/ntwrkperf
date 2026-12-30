---
description: Vérifiez que tous les contrôles attendus ont eu lieu et distinguez une perte de mesures d’une panne des sites.
tache: Vérifier que les contrôles ont bien lieu
synonymes: [couverture, contrôles manqués, créneaux, complétude, mesures perdues, taux de collecte, coverage, missed checks]
verifie: 2.6.11
---

La couverture est la part des contrôles prévus dont le résultat a été enregistré. Elle décrit le travail du service de collecte, pas l’état des sites.

Vous la trouvez dans « Paramètres > Exploitation > Santé de la plateforme », partie « Collecte des mesures », et dans le tableau de bord de l’administration.

## Couverture et disponibilité

Les deux valeurs répondent à des questions différentes.

| Situation | Couverture | Disponibilité |
|---|---|---|
| 60 contrôles prévus et enregistrés, tous réussis | 100 % | 100 % |
| 60 contrôles prévus et enregistrés, dont 3 réponses 503 | 100 % | 95 % |
| 60 contrôles prévus, 54 enregistrés, tous réussis | 90 % | 100 % |

Une réponse 503 est un contrôle réalisé. Elle réduit la disponibilité, pas la couverture. À l’inverse, des contrôles manquants ne réduisent pas la disponibilité. Vérifiez la couverture avant de vous fier à un taux de 100 %.

## Suivre les contrôles prévus

Chaque URL active a un créneau par intervalle. Avec une fréquence de 60 secondes, ntwrkperf attend 60 contrôles par heure. La page « Santé de la plateforme » répartit ces créneaux.

| Créneaux | Signification | Effet sur la couverture |
|---|---|---|
| Attendus | Tous les créneaux dont l’heure est passée | |
| Résultat enregistré | Le contrôle a eu lieu, quel que soit son résultat | L’augmente |
| Manqués | Le contrôle précédent de cette URL n’était pas terminé | La réduit |
| Écartés | L’échec a été ignoré, car le réseau du service de collecte était interrompu | La réduit |
| Écriture perdue | Le résultat n’a pas pu être enregistré dans la base | La réduit |
| Abandonnés | L’URL a été modifiée ou le service arrêté pendant le contrôle | La réduit |
| Suspendus | Une maintenance planifiée suspendait les contrôles | Aucun |
| En cours | Le contrôle n’est pas terminé | Aucun |

Une URL en pause n’a pas de créneau.

## Lire une couverture incomplète

Une légère baisse après la modification d’une URL est normale. Sous 90 %, et à partir de 10 créneaux, la page signale la collecte comme dégradée.

| Observation | Cause probable | Action |
|---|---|---|
| Beaucoup de créneaux manqués | Le délai maximum est plus long que l’intervalle et le site répond lentement | Réduisez le délai ou espacez les contrôles. |
| Des contrôles écartés | Coupure de l’accès réseau du serveur ntwrkperf | Vérifiez le réseau, puis [Alertes du système et panne du réseau de mesure](../alertes-systeme/fr.md). |
| Des écritures perdues | La base est arrêtée, saturée ou son disque est plein | Consultez [Santé de la plateforme](../sante/fr.md) et les journaux. |

Les compteurs repartent de zéro au démarrage du service de collecte. Les contrôles qui auraient dû avoir lieu pendant un arrêt ne sont donc pas comptés. Pour repérer cette période, regardez l’historique des URL et suivez [Mesures absentes ou graphique interrompu](../cas-mesures-absentes/fr.md).
