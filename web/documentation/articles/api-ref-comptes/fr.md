---
description: Référence des appels qui gèrent les comptes, les groupes d’utilisateurs, les espaces personnels et les clés d’API.
tache: Gérer les comptes et les droits avec l’API
synonymes: [users, user-groups, spaces, members, auth, keys, invite, invite_url, mail_sent, role, access, level, API comptes]
verifie: 2.6.11
---

[Comptes, droits et groupes d’utilisateurs](../comptes-droits/fr.md) présente les notions de compte, de droit et d’espace.

Les appels sur les clés personnelles et les espaces demandent la session d’un compte. L’interface les utilise pour « Mon compte » et « Mes URL ». Une clé d’API ne les remplace pas, ces appels n’ont donc pas d’exemple de commande.

```operation
get-api-auth-keys
```

L’appel renvoie les clés du compte connecté, sans leur valeur.

```json titre="Réponse"
{
  "keys": [
    {
      "id": "Sy3gU7zEm4",
      "name": "Rapport mensuel",
      "created_at": "2026-12-30T08:20:00Z",
      "last_used_at": "2026-12-30T08:25:00Z"
    }
  ],
  "max": 5
}
```

`max` donne le nombre de clés autorisées par compte. `last_used_at` vaut `null` pour une clé jamais utilisée.

```operation
post-api-auth-keys
```

L’appel crée une clé. Il attend `name`, le nom de la clé.

```json titre="Réponse"
{
  "id": "Sy3gU7zEm4",
  "name": "Rapport mensuel",
  "created_at": "2026-12-30T08:20:00Z",
  "key": "ntw_valeur-affichee-une-seule-fois"
}
```

Le champ `key` ne figure que dans cette réponse. Au-delà de cinq clés, l’API répond 400. [Créer et révoquer une clé personnelle](../api-cle-personnelle/fr.md) décrit les étapes dans l’interface.

```operation
delete-api-auth-keys-id
```

L’appel révoque une clé du compte connecté. Le code 204 confirme la révocation. La clé cesse de fonctionner immédiatement.

```operation
get-api-spaces
```

L’appel renvoie les [espaces](../espaces/fr.md) du compte connecté, les limites fixées par l’administrateur et les valeurs par défaut des nouvelles URL.

```json titre="Réponse, extrait"
{
  "defaults": {"interval_seconds": 300, "timeout_seconds": 10, "follow_redirects": true, "measure_scope": "path"},
  "limits": {"max_urls": 10, "min_interval": 60},
  "spaces": [
    {
      "id": "Rv9iL2xTd1",
      "name": "claire@boutique.example",
      "role": "admin",
      "owner": true,
      "urls": 3,
      "members": 2
    }
  ]
}
```

| Champ | Signification |
|---|---|
| `defaults` | Valeurs d’une nouvelle URL quand l’ajout ne les précise pas, avec tous les champs de [`GET /api/settings/defaults`](../api-ref-surveillance/fr.md#get-api-settings-defaults) |
| `limits.max_urls` | Nombre maximum d’URL par espace |
| `limits.min_interval` | Intervalle minimum entre deux contrôles, en secondes |
| `role` | Rôle du compte dans l’espace, `admin` ou `user` |
| `owner` | `true` si l’espace appartient au compte |

```operation
get-api-spaces-id-members
```

L’appel renvoie les membres d’un espace, y compris les invitations en attente.

```json titre="Réponse"
[
  {
    "user_id": "Nt6fG3yZk5",
    "email": "claire@boutique.example",
    "role": "admin",
    "owner": true,
    "pending": false
  }
]
```

```operation
post-api-spaces-id-members
```

L’appel invite une personne dans l’espace. Si aucun compte n’existe pour cette adresse, il en crée un.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `email` | texte | obligatoire | Adresse de la personne |
| `role` | texte | obligatoire | `user` pour consulter, `admin` pour gérer les URL et les membres |

```json titre="Réponse, extrait"
{
  "created": true,
  "mail_sent": true,
  "user": {"id": "Nt6fG3yZk5", "email": "luc@boutique.example", "pending": true}
}
```

`created` indique qu’un compte a été créé. Si l’e-mail n’a pas pu partir, `mail_sent` vaut `false` et `invite_url` contient le lien à transmettre. L’API répond 429 quand l’espace a atteint sa limite quotidienne d’invitations.

```operation
patch-api-spaces-id-members-user
```

L’appel change le rôle d’un membre. Il attend `role`, avec `user` ou `admin`. Le code 204 confirme le changement. Le propriétaire reste administrateur de son espace.

```operation
delete-api-spaces-id-members-user
```

L’appel retire un membre de l’espace. Le code 204 confirme le retrait. Le compte de la personne n’est pas supprimé. Le propriétaire ne peut pas quitter son espace.

```operation
put-api-admin-spaces-id-suspension
```

L’appel suspend un espace personnel, ou le réactive. Il est réservé à l’administration. L’identifiant de l’espace se lit dans [l’utilisation de la plateforme](../api-ref-exploitation/fr.md#get-api-admin-usage), champ `space.id`.

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/admin/spaces/DYxCTJSbe1/suspension" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"suspended": true}'
```

```json titre="Réponse"
{"suspended_at": "2026-12-31T14:00:00Z", "notified": 2, "failed": 0}
```

| Champ | Signification |
|---|---|
| `suspended` | Envoyé. `true` suspend, `false` réactive |
| `suspended_at` | Date de la suspension, `null` après une réactivation |
| `notified`, `failed` | Membres prévenus par e-mail, et e-mails qui n’ont pas pu partir. `0` quand l’envoi n’est pas réglé, ou que l’espace était déjà dans cet état |

Pendant la suspension, les URL de l’espace ne sont plus mesurées et ses alertes ne partent plus. Un test d’URL et un contrôle immédiat sont refusés avec le code 409. Les incidents ouverts se ferment avec `closed_reason` à `suspended`, sans être annoncés comme un retour à la normale. Rien n’est effacé, et la pause de chaque URL est gardée. Les mesures déjà faites suivent la durée de conservation habituelle.

```operation
get-api-users
```

L’appel renvoie tous les comptes, avec leurs groupes d’utilisateurs.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/users" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
[
  {
    "id": "Nt6fG3yZk5",
    "email": "claire@boutique.example",
    "display_name": "",
    "pending": true,
    "admin": false,
    "groups": [],
    "created_at": "2026-12-30T08:20:00Z"
  }
]
```

`pending` vaut `true` tant que la personne n’a pas choisi son mot de passe. `last_login_at` s’ajoute après sa première connexion.

```operation
post-api-users
```

L’appel crée un compte et envoie une invitation valable 7 jours.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `email` | texte | obligatoire | Adresse de la personne |
| `groups` | liste d’identifiants | aucun | Groupes d’utilisateurs du compte |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/users" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"email": "luc@boutique.example", "groups": []}'
```

```json titre="Réponse, extrait"
{
  "mail_sent": false,
  "invite_url": "https://supervision.example/fr/invitation?token=jeton-de-l-invitation",
  "user": {"id": "Zk4mT8vBn2", "email": "luc@boutique.example", "pending": true, "groups": []}
}
```

`invite_url` n’apparaît que si l’e-mail n’a pas pu partir. Transmettez alors ce lien vous-même. L’API répond 400 si un compte existe déjà pour cette adresse. L’appel demande que les comptes soient [activés](../comptes-droits/fr.md#activer-les-comptes).

```operation
patch-api-users-id
```

L’appel remplace les groupes d’utilisateurs d’un compte. Envoyez dans `groups` tous les groupes à conserver.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/users/Zk4mT8vBn2" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"groups": []}'
```

La réponse contient le compte à jour. L’API répond 400 si le changement retire le dernier administrateur.

```operation
post-api-users-id-invite
```

L’appel envoie une nouvelle invitation à un compte qui n’a pas encore de mot de passe. Le lien précédent cesse de fonctionner.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/users/Zk4mT8vBn2/invite" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "mail_sent": false,
  "invite_url": "https://supervision.example/fr/invitation?token=jeton-de-l-invitation"
}
```

L’API répond 400 si le compte a déjà un mot de passe.

```operation
delete-api-users-id
```

L’appel supprime le compte, ses clés d’API et son espace personnel, avec les URL et les mesures de cet espace.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/users/Zk4mT8vBn2" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression. L’API refuse de supprimer le dernier administrateur.

```operation
get-api-user-groups
```

L’appel renvoie les groupes d’utilisateurs et les groupes de domaines auxquels ils donnent accès.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/user-groups" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
[
  {
    "id": "Qe4hB8wCj7",
    "name": "Administrateurs",
    "description": "Voient et gèrent tout",
    "is_admin": true,
    "members": 1,
    "access": [],
    "created_at": "2026-12-01T08:00:00Z"
  }
]
```

Les membres du groupe dont `is_admin` vaut `true` sont administrateurs. Ce groupe n’a pas de liste d’accès, car il voit et gère toutes les URL du site. Le contenu privé d’un espace personnel reste à ses membres.

```operation
post-api-user-groups
```

L’appel crée un groupe d’utilisateurs.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `name` | texte de 1 à 60 caractères | obligatoire | Nom du groupe |
| `description` | texte de 300 caractères au plus | vide | Usage du groupe |
| `access` | liste d’objets | aucun accès | Groupes de domaines ouverts à ses membres |

Chaque élément d’`access` contient `group_id`, l’identifiant d’un [groupe de domaines](../api-ref-groupes/fr.md#get-api-groups), et `level`, avec `read` pour consulter ou `manage` pour gérer.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/user-groups" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Équipe web", "access": [{"group_id": "1a9lrXRwQs", "level": "read"}]}'
```

```json titre="Réponse"
{
  "id": "Xc7rF1dHs9",
  "name": "Équipe web",
  "description": "",
  "is_admin": false,
  "members": 0,
  "access": [{"group_id": "1a9lrXRwQs", "level": "read"}],
  "created_at": "2026-12-30T08:20:00Z"
}
```

```operation
patch-api-user-groups-id
```

L’appel modifie les champs envoyés et garde les autres. `access` remplace toute la liste.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/user-groups/Xc7rF1dHs9" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"access": [{"group_id": "1a9lrXRwQs", "level": "manage"}]}'
```

Le changement s’applique dès la requête suivante de chaque membre.

```operation
delete-api-user-groups-id
```

L’appel supprime le groupe d’utilisateurs. Ses membres gardent leur compte et perdent les accès que ce groupe leur donnait.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/user-groups/Xc7rF1dHs9" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression. Le groupe des administrateurs ne se supprime pas.
