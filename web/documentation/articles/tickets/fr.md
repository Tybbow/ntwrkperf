---
description: Ouvrez un ticket Jira ou ServiceNow pour chaque incident et mettez-le à jour lors du rétablissement.
tache: Créer un ticket à chaque incident
synonymes: [Jira, ServiceNow, ticket, ITSM, transition, sys_id, incident management, helpdesk]
verifie: 2.6.11
---

Jira et ServiceNow s’ajoutent comme les autres [connecteurs](../connecteurs/fr.md), dans « Paramètres > Notifications > Connecteurs ». Chaque incident d’URL ou de groupe a son propre ticket.

## Configurer Jira

Jira Cloud et Jira Data Center sont pris en charge.

| Champ | Valeur |
|---|---|
| Adresse de Jira | Par exemple `https://entreprise.atlassian.net` |
| E-mail du compte (Cloud) | L’adresse du compte Atlassian. Laissez vide pour Data Center. |
| Jeton | Un jeton d’API Atlassian pour Cloud, un jeton personnel pour Data Center |
| Clé du projet | Par exemple `OPS` |
| Type de ticket | `Bug` par défaut. Le type doit exister dans le projet. |
| Priorité (facultative) | Une priorité définie dans le projet, par exemple `High` |
| Transition de fermeture (facultative) | Le numéro de la transition qui ferme un ticket dans votre workflow |

Sans transition, le ticket reçoit un commentaire au rétablissement et reste à fermer à la main.

## Configurer ServiceNow

| Champ | Valeur |
|---|---|
| Adresse de l’instance | Par exemple `https://entreprise.service-now.com` |
| Utilisateur et mot de passe | Un compte de service qui peut créer et modifier les tickets de la table |
| Table | `incident` par défaut |
| Urgence et impact | De 1 (élevé) à 3 (faible), 2 par défaut |
| Groupe d’affectation (facultatif) | L’identifiant `sys_id` du groupe |
| État « résolu » (facultatif) | Le code de cet état dans votre instance, 6 par défaut |

Si vous modifiez ensuite l’adresse, le compte, le projet ou la table, saisissez de nouveau le jeton ou le mot de passe. Voir [Modifier, suspendre ou supprimer un connecteur](../connecteurs/fr.md#modifier-suspendre-ou-supprimer).

## Tester la connexion

« Tester » vérifie l’accès en lecture, sans créer de ticket. Pour Jira, le test vérifie aussi que le projet existe. Un test réussi ne garantit pas que le compte a le droit de créer un ticket.

## Ouverture et rétablissement

| Moment | Jira | ServiceNow |
|---|---|---|
| Ouverture de l’incident | Un ticket avec le titre, la cause, l’heure de début, les mesures et un lien | Le même contenu, avec l’urgence et l’impact choisis |
| Rétablissement | Un commentaire, puis la transition de fermeture si elle est réglée | L’état « résolu », avec un code et une note de clôture |
| [Suivi interrompu](../incident-cycle/fr.md#suivi-interrompu) d’une lenteur | Un commentaire. Le ticket reste ouvert. | Une note de travail. Le ticket reste ouvert. |

La référence du ticket est enregistrée. Une nouvelle tentative après un échec ne crée donc pas de second ticket.

Les alertes de certificat, de nom de domaine et du système ne créent pas de ticket.

## Fermeture refusée

Votre instance peut refuser la fermeture, par exemple à cause d’un champ obligatoire ou d’un workflow différent. Le commentaire ou la note de travail est tout de même ajouté et l’erreur s’affiche sur le connecteur. Fermez alors le ticket à la main, puis corrigez le numéro de transition ou le code de l’état.

> [!NOTE]
> Ces deux connecteurs ont été vérifiés avec des serveurs simulés, pas avec de vraies instances de Jira ou de ServiceNow. Faites un essai sur un projet de test avant de les utiliser en production.

Pour un autre outil de tickets, comme GLPI, utilisez le [webhook signé](../webhook/fr.md).
