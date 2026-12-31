---
description: Vérifiez dans l’ordre le serveur d’envoi, l’abonnement, l’incident et les envois en attente.
tache: Retrouver des alertes qui n’arrivent pas
synonymes: [mail non reçu, pas d’e-mail, alerte non reçue, alerte manquante, SMTP, spam, courrier indésirable, email not received, missing alert, notify.pass_failed]
verifie: 2.6.11
---

Suivez ces étapes quand une panne est visible dans ntwrkperf mais qu’aucun e-mail n’arrive. L’ordre va de la cause la plus générale à la plus particulière.

## Vérifier l’envoi

1. Ouvrez « Paramètres > Notifications > Envoi des e-mails ».
2. Dans « Envoyer un e-mail de test », saisissez l’adresse concernée et choisissez « Envoyer ».

| Résultat | Suite |
|---|---|
| Une erreur s’affiche | Corrigez-la avec le tableau de [Configurer l’envoi des e-mails](../envoi-email/fr.md#envoyer-un-e-mail-de-test). |
| L’envoi réussit, mais rien n’arrive | Cherchez dans les courriers indésirables, puis demandez à l’administrateur de la messagerie ce qu’il a fait du message. Donnez-lui l’heure et l’expéditeur. |
| L’e-mail arrive | Enregistrez les réglages s’ils ont changé, puis continuez. |

Le test utilise les valeurs du formulaire, même si elles ne sont pas enregistrées. Un test réussi ne prouve donc pas que les réglages actifs sont corrects.

## Vérifier l’abonnement

Ouvrez « Paramètres > Notifications > Abonnés » et cherchez l’adresse.

| État de l’adresse | Action |
|---|---|
| Absente | Abonnez-la à tous les domaines ou à un groupe. |
| « en attente de confirmation » | La personne doit ouvrir le lien reçu. Si elle ne l’a plus, renouvelez la demande après 10 minutes. |
| « confirmé » | Vérifiez que « Domaines et groupes suivis » contient le domaine en panne. |
| Domaine d’un espace personnel | Aucun e-mail ne part par abonnement. La personne règle ses alertes dans « Mon compte ». |
| Domaine ou groupe suivi de « (suspendu) » | L’adresse n’a pas le droit de le suivre. Ouvrez l’accès à son compte, ou choisissez « Autoriser… ». Voir [Droits d’une adresse](../abonnement-email/fr.md#droits-d-une-adresse). |

Un abonnement à un groupe annonce les incidents du groupe entier, selon ses règles, et non chaque URL de ses domaines. Voir [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md).

Une personne qui a un compte reçoit les alertes de ses propres URL si elle les a activées dans « Mon compte », partie « Alertes par e-mail ».

## Vérifier les alertes de l’URL

Ouvrez la page « Incidents ». Un e-mail ne part que si un incident s’est ouvert.

| Ce que vous constatez | Explication |
|---|---|
| Aucun incident pour cette URL | Le nombre d’échecs consécutifs demandé n’a pas été atteint, ou l’alerte « Panne » est décochée. |
| Un incident de lenteur, sans e-mail | L’alerte « Lenteur » est décochée. |
| Un incident très court | Il s’est ouvert et refermé entre deux envois, espacés de 30 secondes. Il n’est pas annoncé. |
| Une maintenance planifiée au même moment | Les alertes étaient suspendues. |

Les cases « Panne » et « Lenteur » se trouvent dans « URL surveillées ». [Régler les alertes de plusieurs URL](../alertes-plusieurs-url/fr.md) permet de les corriger en une fois.

## Contrôler les e-mails en attente

Si le serveur SMTP ne répond pas, ntwrkperf recommence après 30 secondes, puis à intervalles plus longs, pendant 24 heures. Au-delà, l’alerte est abandonnée. La partie « Envois » de [Santé de la plateforme](../sante/fr.md) indique les échecs et l’âge du plus ancien.

Sur le serveur, les journaux donnent le résultat de chaque envoi.

```bash titre="Afficher les derniers envois"
docker compose logs --no-log-prefix checker | grep 'event=notify\.' | tail
```

| Ligne | Signification |
|---|---|
| `event=notify.mails … sent=1 failed=0` | Le serveur SMTP a accepté le message. La suite dépend de la messagerie. |
| `event=notify.delivery_failed … decision=retry` | L’envoi a échoué. `err_code` donne la raison, par exemple `connection_refused`. |
| `event=notify.pass_failed … next_in_s=30` | Un nouvel essai aura lieu dans 30 secondes. |
| Aucune ligne au moment de la panne | ntwrkperf n’avait rien à envoyer. Reprenez les deux étapes précédentes. |

Une fois le serveur rétabli, les alertes en attente partent d’elles-mêmes. Un destinataire qui a déjà reçu un message ne le reçoit pas une seconde fois.
