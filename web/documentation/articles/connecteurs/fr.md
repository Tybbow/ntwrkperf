---
description: Reliez ntwrkperf à Slack, Discord, Teams, Telegram ou ntfy et choisissez les alertes transmises.
tache: Envoyer les alertes vers une messagerie
synonymes: [Slack, Teams, Discord, Telegram, ntfy, Mattermost, Rocket.Chat, canal, notification, message instantané, téléphone, mobile, push, chat, intégration]
verifie: 2.6.11
---

Un connecteur transmet les alertes de panne et de rétablissement à une messagerie ou à un autre service. Il fonctionne sans serveur SMTP.

## Ajouter un connecteur

La variable `SECRETS_KEY` doit être définie dans le fichier `.env`, car les adresses et les jetons sont chiffrés.

1. Ouvrez « Paramètres > Notifications > Connecteurs », puis choisissez « Ajouter un connecteur ».
2. Choisissez le type et donnez un nom au connecteur.
3. Renseignez les champs demandés par le service.
4. Choisissez « Tous les domaines », ou « Certains domaines » pour sélectionner des domaines et des groupes.
5. Choisissez « Tester ». Un vrai message est envoyé.
6. Vérifiez sa réception, puis enregistrez.

| Service | Informations à fournir |
|---|---|
| Slack | L’adresse d’un webhook entrant. Mattermost et Rocket.Chat acceptent le même format. |
| Discord | L’adresse du webhook, dans « Salon > Modifier > Intégrations > Webhooks » de Discord |
| Microsoft Teams | L’adresse d’un flux « Workflows » déclenché par la réception d’une requête webhook |
| Telegram | Le jeton du bot, donné par @BotFather, et l’identifiant de la conversation. Ajoutez d’abord le bot à la conversation. |
| ntfy | L’adresse du sujet, par exemple `https://ntfy.sh/mon-sujet`, et un jeton si le sujet est protégé |
| Webhook | Une adresse qui accepte une requête POST en JSON. Voir [Recevoir les alertes sur un webhook](../webhook/fr.md). |
| Jira, ServiceNow | Voir [Créer des tickets Jira ou ServiceNow](../tickets/fr.md). |

> [!WARNING]
> Toute personne qui connaît l’adresse d’un webhook entrant peut écrire dans le salon. ntwrkperf la chiffre et ne l’affiche plus après l’enregistrement.

## Choisir les alertes transmises

| Sélection | Alertes reçues |
|---|---|
| Tous les domaines | Celles de toutes les URL et de tous les groupes, plus les [alertes du système](../alertes-systeme/fr.md) |
| Un domaine | Celles des URL de ce domaine |
| Un groupe | Celles du groupe entier et de ses sous-groupes, selon leurs règles ET / OU |

Un connecteur ne reçoit que les incidents qui commencent après sa création. Les URL des espaces personnels n’en déclenchent aucun.

Le contenu suit les cases « Panne » et « Lenteur » de chaque URL. À chaque envoi, les URL d’un même domaine sont réunies dans un seul message.

## Reprise après un échec

La liste des connecteurs affiche le résultat du dernier envoi. Si le service ne répond pas, ntwrkperf essaie de nouveau après 30 secondes, puis 1 minute, 2 minutes et ainsi de suite jusqu’à 15 minutes d’écart, pendant 24 heures. Un message déjà accepté n’est pas renvoyé.

| Erreur affichée | Action |
|---|---|
| « réponse 401 » ou « réponse 403 » | Créez une nouvelle adresse ou un nouveau jeton dans le service, puis modifiez le connecteur. |
| « réponse 404 : destination introuvable » | Vérifiez l’adresse. Le webhook a peut-être été supprimé dans le service. |
| « la destination redirige » | Saisissez l’adresse finale. ntwrkperf ne suit pas les redirections. |
| « délai dépassé » ou « nom introuvable (DNS) » | Vérifiez que le serveur ntwrkperf peut joindre ce service, directement ou par le [proxy de sortie](../proxy-sortie/fr.md). |

## Modifier, suspendre ou supprimer

Lors d’une modification, laissez vides les champs confidentiels pour conserver leur valeur. Décochez « Actif » pour suspendre les envois sans perdre la configuration.

Un jeton, un mot de passe ou une clé de signature ne sert que pour la destination et le compte avec lesquels vous l’avez saisi. Saisissez-le de nouveau si vous modifiez l’un des champs suivants, y compris pour un test.

| Service | Champs qui désignent la destination et le compte |
|---|---|
| Webhook, ntfy | L’adresse entière, sujet compris |
| Telegram | L’identifiant de la conversation |
| Jira | L’adresse, l’e-mail du compte et la clé du projet |
| ServiceNow | L’adresse, l’utilisateur et la table |

Sans cette saisie, le test et l’enregistrement sont refusés, et le connecteur garde ses réglages. Pour une nouvelle adresse qui ne demande ni jeton ni clé, créez un autre connecteur.

Si la clé `SECRETS_KEY` change, les connecteurs existants deviennent illisibles. Saisissez de nouveau toutes leurs informations.
