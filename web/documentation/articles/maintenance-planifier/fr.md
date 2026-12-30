---
description: Programmez une plage ponctuelle ou récurrente pour une URL, avec ou sans contrôles, et modifiez-la ensuite.
tache: Planifier une intervention
synonymes: [intervention, plage, récurrence, fuseau horaire, occurrence, travaux, couper les alertes, suspendre la surveillance, downtime window, planned work, ne peut pas commencer dans le passé, fuseau horaire inconnu, cette heure n’existe pas]
verifie: 2.6.11
---

Planifiez une maintenance pour qu’une intervention sur votre site n’ouvre pas d’incident et n’envoie pas d’alerte. Elle se règle pour chaque URL.

L’administrateur peut planifier une maintenance pour toutes les URL. Un compte le peut pour les URL de ses espaces, depuis « Mes URL ».

## Créer une plage

1. Ouvrez « URL surveillées » dans l’administration, ou « Mes URL » avec un compte.
2. Choisissez « Maintenance » sous l’URL, puis « Créer une maintenance ».
3. Donnez un nom à l’intervention. Ce nom et le commentaire ne sont jamais publiés.
4. Choisissez « Ponctuelle » ou « Récurrente ».
5. Indiquez le début, puis la durée ou la date de fin.
6. Vérifiez le fuseau horaire. Le champ propose celui de votre navigateur.
7. Choisissez ce qui se passe « Pendant la maintenance ».
8. Relisez l’aperçu, puis choisissez « Créer une maintenance ».

L’aperçu donne les cinq prochaines occurrences et signale les plages déjà prévues au même moment. La nouvelle plage est prise en compte en 10 secondes au plus.

Pour une intervention déjà commencée, choisissez « Ponctuelle » et cochez « Commencer maintenant ».

| Limite | Valeur |
|---|---|
| Durée d’une plage | De 1 minute à 31 jours |
| Nombre d’occurrences d’une série | 1 000 au plus, ou « Sans date de fin » |
| Nom | 120 caractères |
| Commentaire | 2 000 caractères |

## Répéter une maintenance

| Fréquence | Choix |
|---|---|
| Quotidienne | Chaque jour à la même heure |
| Hebdomadaire | Un ou plusieurs jours de la semaine |
| Mensuelle | Un jour du mois, ou un rang comme « le premier dimanche » |

L’heure de début est une heure locale. Elle reste la même toute l’année, y compris après un changement d’heure.

| Cas | Conséquence |
|---|---|
| L’heure n’existe pas le jour du passage à l’heure d’été | Refusée pour une plage ponctuelle, avec une proposition d’heure. L’occurrence d’une série est ignorée. |
| L’heure existe deux fois au passage à l’heure d’hiver | La plage a lieu au premier passage. |
| Le mois n’a pas le jour demandé, par exemple le 31 | L’occurrence est ignorée ce mois-là. |

## Continuer ou suspendre les contrôles

| Choix | Effet |
|---|---|
| Continuer les contrôles sans envoyer d’alertes | Les mesures continuent. Vous pouvez suivre le retour du site pendant l’intervention. |
| Suspendre les contrôles | ntwrkperf n’envoie aucune requête pendant la plage. Aucune mesure n’est créée. |

Suspendez les contrôles si les requêtes gênent l’intervention. Dans les autres cas, gardez-les pour savoir quand le site répond de nouveau.

Si deux plages se recoupent, la suspension l’emporte. L’affichage et les calculs sont décrits dans [Effets sur les mesures et les alertes](../maintenance-effets/fr.md).

## Modifier ou ignorer une occurrence

La partie « Prochaines occurrences » présente les plages à venir.

| Action | Effet |
|---|---|
| Modifier | Change la plage. Pour une série, choisissez « Cette occurrence » ou « Cette occurrence et les suivantes ». |
| Ignorer cette occurrence | Cette date n’a pas lieu. La série continue ensuite. |
| Annuler la maintenance | Supprime une plage ponctuelle à venir. |
| Annuler celle-ci et les suivantes | Arrête la série à partir de cette date. |

La partie « Programmations récurrentes » permet de suspendre une série, de la reprendre ou de l’annuler. Suspendre une série n’interrompt pas l’intervention en cours.

Une occurrence commencée ne peut plus être modifiée.

## Terminer avant l’heure

Pendant une intervention, choisissez « Terminer maintenant » dans la partie « En cours ». Les alertes reprennent au contrôle suivant.

L’historique conserve l’heure de fin prévue, l’heure réelle et le nombre de contrôles en échec pendant la plage.

## Messages d’erreur

| Message | Action |
|---|---|
| « Une maintenance ne peut pas commencer dans le passé. » | Corrigez la date, ou cochez « Commencer maintenant ». |
| « Fuseau horaire inconnu. » | Choisissez un fuseau de la liste, par exemple `Europe/Paris`. |
| « Cette heure n’existe pas ce jour-là » | Utilisez l’heure proposée dans le message. |
| « Cette règle ne donne aucune occurrence à venir. » | Vérifiez les jours choisis et la fin de la série. |
| « Cette occurrence a commencé » | Utilisez « Terminer maintenant » ou modifiez l’occurrence suivante. |

La même programmation est possible par l’API. Voir [Maintenances](../api-ref-maintenances/fr.md).
