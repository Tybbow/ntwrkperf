---
description: Référence des appels qui gèrent les abonnements aux alertes par e-mail, la liste des abonnés et les connecteurs.
tache: Gérer les destinataires des alertes avec l’API
synonymes: [subscriptions, subscription, subscribers, channels, token, webhook, API abonnés, API connecteurs]
verifie: 2.6.11
---

[S’abonner aux alertes par e-mail](../abonnement-email/fr.md) et [Envoyer les alertes vers Slack, Teams ou un autre service](../connecteurs/fr.md) présentent les mêmes fonctions dans l’interface.

```operation
post-api-subscriptions
```

L’appel demande l’abonnement d’une adresse aux alertes d’un domaine, d’un groupe ou de tous les domaines. Une nouvelle adresse reçoit un e-mail de confirmation et n’est abonnée qu’après avoir suivi son lien.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `email` | texte | obligatoire | Adresse à abonner |
| `domain_id` | identifiant | aucun | Domaine à suivre |
| `group_id` | identifiant | aucun | Groupe à suivre |
| `all` | booléen | `false` | Suit tous les domaines |
| `language` | texte | langue du site | Langue des e-mails, `fr`, `en`, `de`, `es` ou `pt` |

Envoyez une seule cible, parmi `domain_id`, `group_id` et `all`.

| Appelant | Adresses et cibles acceptées |
|---|---|
| Sans clé, en modes Interne et Public | Toute adresse, pour un domaine visible sans connexion, un groupe ou tous les domaines |
| Compte connecté, en mode Privé | L’adresse de son compte, pour un domaine ou un groupe qu’il voit |
| Clé de l’installation | Toute adresse et toute cible. L’appel autorise l’adresse à recevoir ces alertes, même en mode Privé et sans compte. |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/subscriptions" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"email": "astreinte@boutique.example", "domain_id": "FAz5q3b9Sx", "language": "fr"}'
```

```json titre="Réponse"
{"email": "astreinte@boutique.example", "status": "pending"}
```

| `status` | Signification |
|---|---|
| `pending` | L’e-mail de confirmation est parti. |
| `pending_recent` | Un e-mail de confirmation est déjà parti il y a moins de 10 minutes. Aucun autre n’est envoyé. |
| `subscribed` | L’adresse était déjà confirmée. Le nouvel abonnement est actif. |
| `already` | L’adresse suivait déjà cette cible. |

| Code | Cause | Que faire |
|---|---|---|
| 400 | L’adresse est invalide, aucune cible n’est donnée ou l’envoi des e-mails n’est pas configuré | Corrigez le champ, ou suivez [Configurer l’envoi des e-mails](../envoi-email/fr.md) |
| 403 | Le compte abonne une autre adresse que la sienne, ou demande tous les domaines en mode Privé | Utilisez l’adresse du compte, ou demandez à un administrateur |
| 404 | Le domaine ou le groupe n’existe pas, ou l’appelant ne le voit pas | Relisez l’identifiant et vérifiez les droits du compte |
| 409 | Le domaine appartient à un espace personnel, dont les alertes ne se suivent pas par abonnement | Le propriétaire et les membres règlent les alertes dans « Mon compte » |
| 429 | La limite horaire d’e-mails de confirmation est atteinte | Recommencez plus tard |
| 502 | Le serveur SMTP n’a pas accepté l’e-mail | Vérifiez la configuration de l’envoi |

```operation
get-api-subscription
```

L’appel renvoie l’abonnement désigné par le jeton d’un e-mail. Chaque e-mail d’alerte ou de confirmation contient ce jeton dans son lien, après `jeton=`.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `token` | texte | obligatoire | Jeton de l’abonnement |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/subscription?token=JETON_DE_L_E_MAIL"
```

```json titre="Réponse"
{
  "id": "Jx8cP4oVa3",
  "email": "astreinte@boutique.example",
  "confirmed": false,
  "all_domains": false,
  "domains": [{"id": "FAz5q3b9Sx", "name": "boutique.example"}],
  "groups": [],
  "language": "fr",
  "created_at": "2026-12-30T08:20:00Z"
}
```

`suspended` apparaît avec la valeur `true` quand l’adresse n’a pas le droit de suivre une partie de ses abonnements. L’API ne nomme pas les éléments concernés.

L’API répond 404 si le jeton est inconnu ou mal copié. Toute personne qui possède ce jeton peut modifier l’abonnement.

```operation
post-api-subscription-confirm
```

L’appel confirme l’abonnement. Il correspond au bouton « Confirmer » de la page ouverte depuis l’e-mail.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/subscription/confirm" \
  -H "Content-Type: application/json" -d '{"token": "JETON_DE_L_E_MAIL"}'
```

La réponse contient l’abonnement, avec `confirmed` à `true`. Confirmer une seconde fois ne change rien.

```operation
post-api-subscription-language
```

L’appel change la langue des e-mails de cet abonné.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `token` | texte | obligatoire | Jeton de l’abonnement |
| `language` | texte | obligatoire | `fr`, `en`, `de`, `es` ou `pt` |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/subscription/language" \
  -H "Content-Type: application/json" -d '{"token": "JETON_DE_L_E_MAIL", "language": "en"}'
```

```operation
post-api-subscription-unsubscribe
```

L’appel retire un domaine ou un groupe de l’abonnement. Sans cible, il supprime tout l’abonnement.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `token` | texte | obligatoire | Jeton de l’abonnement |
| `domain_id`, `group_id` | identifiant | tout l’abonnement | Domaine ou groupe à ne plus suivre |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/subscription/unsubscribe" \
  -H "Content-Type: application/json" -d '{"token": "JETON_DE_L_E_MAIL", "domain_id": "FAz5q3b9Sx"}'
```

La réponse contient ce qui reste de l’abonnement, ou `{"gone": true}` quand il ne suit plus rien.

```operation
get-api-subscribers
```

L’appel renvoie toutes les adresses abonnées, confirmées ou non, avec ce qu’elles suivent.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `id` | identifiant | aucun | Ne renvoie que cet abonné, avec les noms des domaines qui lui viennent des groupes. La liste est vide si l’identifiant est inconnu. |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/subscribers" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
[
  {
    "id": "Jx8cP4oVa3",
    "email": "astreinte@boutique.example",
    "confirmed": true,
    "all_domains": false,
    "domains": [{"id": "FAz5q3b9Sx", "name": "boutique.example", "suspended": true}],
    "groups": [],
    "suspended": true,
    "coverage": {"domains": 0, "groups": 0, "urls": 0, "inherited": 0},
    "language": "fr",
    "created_at": "2026-12-30T08:20:00Z"
  }
]
```

ntwrkperf relit les droits de chaque adresse à l’appel. Les champs suivants n’apparaissent que s’ils valent `true`.

| Champ | Signification |
|---|---|
| `suspended`, sur un domaine ou un groupe | L’adresse n’a pas le droit de suivre cet élément. Aucune alerte n’est envoyée. |
| `all_suspended` | L’abonnement à tous les domaines est suspendu, car l’adresse n’a pas de compte actif en mode Privé. |
| `all_limited` | L’abonnement à tous les domaines se limite à ceux que voit le compte de l’adresse. |
| `suspended`, sur l’abonné | Au moins un de ses abonnements est suspendu ou limité. |
| `authorized` | Au moins un de ses abonnements dépend de l’autorisation d’un administrateur. |
| `space`, sur un domaine | Le domaine appartient à un espace personnel. Aucune alerte n’est envoyée par cet abonnement. |
| `account` | Un compte actif porte cette adresse. |

Chaque abonné porte aussi `coverage`, ce que ses abonnements actifs couvrent parmi les domaines du site, chaque domaine compté une fois.

| Champ de `coverage` | Signification |
|---|---|
| `domains` | Nombre de domaines couverts, directement ou par un groupe |
| `groups` | Nombre de groupes suivis |
| `urls` | Nombre d’URL de ces domaines, en pause ou sans alerte comprises |
| `inherited` | Parmi `domains`, nombre de domaines couverts seulement par un groupe |
| `inherited_names` | Noms de ces domaines. Ce champ n’est présent que pour un abonné demandé seul avec `?id=`. |

```operation
patch-api-subscribers-id
```

L’appel autorise une adresse à recevoir les alertes de ses abonnements suspendus, ou retire cette autorisation. Il ne supprime aucun abonnement.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `authorized` | booléen | obligatoire | `true` autorise les abonnements suspendus ou limités. `false` retire toutes les autorisations de cette adresse. |

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/subscribers/Jx8cP4oVa3" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"authorized": true}'
```

La réponse contient l’abonné et l’état de ses abonnements. L’autorisation porte sur les abonnements actuels. Un abonnement ajouté ensuite par la personne suit ses droits.

```operation
delete-api-subscribers-id
```

L’appel supprime une adresse et tous ses abonnements. La personne peut s’abonner de nouveau.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/subscribers/Jx8cP4oVa3" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression.

```operation
get-api-channels
```

L’appel renvoie les connecteurs et le résultat de leur dernier envoi. Les adresses et les jetons n’apparaissent jamais.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/channels" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
[
  {
    "id": "Ln7eS5iWg0",
    "name": "Astreinte",
    "kind": "webhook",
    "enabled": true,
    "all_domains": false,
    "domains": [{"id": "FAz5q3b9Sx", "name": "boutique.example"}],
    "groups": [],
    "hint": "hooks.example",
    "last_attempt_at": "2026-12-30T08:21:00Z",
    "last_sent_at": "2026-12-30T08:21:00Z",
    "last_error": "",
    "created_at": "2026-12-30T08:20:00Z"
  }
]
```

`hint` rappelle le serveur de destination. `last_error` contient la cause du dernier échec, ou une valeur vide si le dernier envoi a réussi.

```operation
post-api-channels
```

L’appel crée un connecteur. Les informations confidentielles sont chiffrées avec `SECRETS_KEY`, qui doit être définie dans le fichier `.env`.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `name` | texte de 80 caractères au plus | obligatoire | Nom du connecteur, unique |
| `kind` | texte | obligatoire | `webhook`, `slack`, `discord`, `teams`, `telegram`, `ntfy`, `jira` ou `servicenow` |
| `enabled` | booléen | `true` | `false` suspend les envois |
| `all_domains` | booléen | `true` | Transmet les alertes de tous les domaines |
| `domain_ids`, `group_ids` | listes d’identifiants | aucun | Domaines et groupes suivis, avec `all_domains` à `false` |

Les réponses ne nomment pas les domaines privés d’un espace, pour les connecteurs comme pour les abonnés. `hidden_domains` en donne le nombre. Ajouter l’un d’eux est refusé, et une modification conserve ceux qui étaient déjà suivis.
| `config` | objet | obligatoire | Informations de connexion, selon `kind` |

| `kind` | Champs de `config` |
|---|---|
| `webhook` | `url`, et `secret` pour [signer les messages](../webhook/fr.md#verifier-la-signature) |
| `slack`, `discord`, `teams` | `url` |
| `ntfy` | `url`, qui se termine par le nom du sujet, et `token` pour un sujet protégé |
| `telegram` | `token` et `chat_id` |
| `jira` | `url`, `token` et `project`, puis `user`, `issue_type`, `priority` et `transition` selon votre configuration |
| `servicenow` | `url`, `user` et `secret`, puis `table`, `impact`, `priority`, `assign_group` et `resolve_state` selon votre configuration |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/channels" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{
    "name": "Astreinte",
    "kind": "webhook",
    "all_domains": false,
    "domain_ids": ["FAz5q3b9Sx"],
    "config": {"url": "https://hooks.example/alertes", "secret": "une-longue-valeur"}
  }'
```

La réponse contient le connecteur, sous la forme de la [liste](#get-api-channels). Un nom déjà utilisé donne une erreur 400, si bien que relancer l’appel ne crée pas de doublon. [Créer des tickets Jira ou ServiceNow](../tickets/fr.md) détaille les champs des deux derniers types.

```operation
post-api-channels-test
```

L’appel envoie un vrai message d’essai. Désignez un connecteur enregistré avec `id`, ou décrivez-en un nouveau avec `kind` et `config`.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `id` | identifiant | aucun | Connecteur enregistré, dont les champs absents de `config` sont repris |
| `kind` | texte | obligatoire | Type du connecteur |
| `config` | objet | vide | Informations à essayer |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/channels/test" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"id": "Ln7eS5iWg0", "kind": "webhook"}'
```

```json titre="Réponse"
{"ok": true}
```

Si le service refuse le message, le code reste 200, `ok` vaut `false` et `error` donne la cause. Chaque appel envoie un nouveau message.

Avec `id`, un essai vers une autre destination ou un autre compte doit contenir le secret correspondant, comme une [modification](#patch-api-channels-id).

```operation
patch-api-channels-id
```

L’appel modifie les champs envoyés et garde les autres. Dans `config`, une valeur absente ou vide conserve l’information enregistrée.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/channels/Ln7eS5iWg0" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"enabled": false}'
```

Un secret enregistré reste lié à sa destination et à son compte. Si un champ de la deuxième colonne change, envoyez aussi ceux de la troisième.

| `kind` | Destination et compte | À envoyer de nouveau |
|---|---|---|
| `webhook` | `url` | `secret` |
| `ntfy` | `url` | `token` |
| `telegram` | `chat_id` | `token` |
| `jira` | `url`, `user` et `project` | `token`, et `user` si `url` change |
| `servicenow` | `url`, `user` et `table` | `secret`, et `user` si `url` change |

Sans ces champs, la modification et l’essai répondent 400, avant toute connexion, et le connecteur ne change pas. Deux adresses sont identiques si leur protocole, leur hôte, leur port, leur chemin et leurs paramètres le sont.

`kind` ne se change pas. Pour passer à un autre service, créez un autre connecteur.

```operation
delete-api-channels-id
```

L’appel supprime le connecteur. Les alertes en attente ne lui sont plus envoyées.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/channels/Ln7eS5iWg0" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression.
