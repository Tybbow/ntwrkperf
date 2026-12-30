---
description: Vérifiez que la collecte fonctionne, puis traitez les incidents ouverts depuis la page d’accueil de l’administration.
tache: Vérifier l’état général
synonymes: [tableau de bord, accueil de l’administration, incidents à traiter, collecte opérationnelle, données anciennes, dashboard, overview]
verifie: 2.6.11
---

Le tableau de bord est la page d’accueil de l’administration. Il indique d’abord si les mesures arrivent, puis ce qui demande une action.

## État de la collecte

La ligne sous le titre donne l’état de la collecte et trois heures.

| Indication | Signification |
|---|---|
| Dernière mesure | Dernier contrôle enregistré |
| Signal du service | Dernier signal du service de collecte |
| Écran actualisé | Dernière lecture par votre navigateur, toutes les 30 secondes |

Un écran actualisé ne prouve pas que de nouvelles mesures sont arrivées. Lisez les trois.

| État | Action |
|---|---|
| Collecte opérationnelle | Aucune |
| Collecte dégradée | Une partie des contrôles manque. Voir [Santé de la plateforme](../sante/fr.md). |
| Mesures en retard, Signal du service en retard | Attendez une minute. Si l’état persiste, consultez la santé de la plateforme. |
| Collecte interrompue | Aucun signal depuis plus de 3 minutes. Voir [La collecte est interrompue](../cas-collecte/fr.md). |

> [!WARNING]
> Quand la mention « Données anciennes » apparaît, les chiffres datent d’avant l’interruption. L’absence d’incident affiché ne permet alors aucune conclusion.

## Lire les quatre compteurs

| Compteur | Ce qui est compté |
|---|---|
| URL surveillées | Toutes les URL, chacune dans un seul état |
| Groupes affectés | Les groupes en échec ou lents selon leurs règles ET / OU |
| Incidents ouverts | Les incidents d’URL et de groupes en cours |
| Maintenance | Les URL en maintenance planifiée ou détectée au dernier contrôle |

« 3 incidents ouverts au cours des dernières 24 h » compte aussi les incidents résolus. Ce nombre peut dépasser celui des incidents en cours.

## Incidents à traiter

Les pannes figurent avant les lenteurs, et les plus anciennes en premier. Chaque ligne donne le dernier constat, par exemple « HTTP 503 » ou les phases trop lentes. « Ouvrir la fiche » mène à l’URL et « Voir le groupe » au groupe.

La partie « À surveiller » liste les URL en échec qui n’ont pas d’incident ouvert.

| Mention | Explication |
|---|---|
| « 2 échecs consécutifs sur 3 requis » | L’incident s’ouvrira si le contrôle suivant échoue aussi. |
| « En échec, alertes coupées pour cette URL » | Aucun incident de panne ne s’ouvrira tant que l’alerte « Panne » est décochée. |

## Groupes et dépendances

« Groupes à examiner » liste les groupes touchés. « Dépendance affectée » signale un groupe qui fonctionne, mais dont une [dépendance déclarée](../dependances/fr.md) est en difficulté. Ce lien vous oriente. Il ne prouve pas la cause.

## Maintenances

Cette partie réunit les maintenances planifiées, avec leur heure de fin, et celles reconnues dans la réponse du site. Une URL en pause n’y figure pas.

## Derniers rétablissements

Les incidents terminés récemment sont affichés avec leur durée. Vérifiez-y qu’un service est revenu.

## Chiffres d’exploitation

| Partie | À vérifier |
|---|---|
| Incidents ouverts par heure | Un pic sur la même heure peut indiquer une cause commune. Une heure hachurée n’a reçu aucune mesure. |
| Collecte | La couverture. Sous 90 %, des contrôles manquent. |
| Notifications | L’envoi des e-mails et les connecteurs dont le dernier envoi a échoué. |
| Stockage | La taille de la base et le nombre de mesures enregistrées. |

Un connecteur configuré ne garantit pas que ses messages arrivent. Testez-le après chaque changement.

Si une partie ne s’actualise pas, « Réessayer » relit cette partie. Les autres restent affichées.
