---
description: Référence des appels qui listent, créent, modifient et suppriment les identifiants envoyés aux sites protégés.
tache: Gérer avec l’API les identifiants des URL protégées
synonymes: [credentials, /api/credentials, credential_id, API identifiants, basic, bearer, jeton, mot de passe, en-tête personnalisé, SECRETS_KEY]
verifie: 2.6.11
---

ntwrkperf envoie ces identifiants aux sites surveillés qui demandent une authentification. Ils ne donnent aucun accès à l’API.

## Ne pas confondre avec une clé d’API

| | Identifiant d’authentification | Clé d’API |
|---|---|---|
| Rôle | Ouvrir un site surveillé | Ouvrir l’API de ntwrkperf |
| Qui l’envoie | ntwrkperf, à chaque contrôle des URL associées | Votre script, dans l’en-tête `X-API-Key` |
| Où le créer | Avec ces appels, ou dans « Paramètres > Surveillance > Identifiants » | `API_KEY` dans le fichier `.env`, ou une clé personnelle dans « Mon compte », partie « Clés d’API » |

[S’authentifier avec une clé d’API](../api-authentification/fr.md) décrit les deux clés de ntwrkperf. Les appels de cette page demandent celle de l’installation.

```operation
get-api-credentials
```

L’appel liste les identifiants utilisés pour surveiller des URL protégées. La valeur secrète n’est jamais renvoyée.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/credentials" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
[
  {
    "id": "Mp1aD9uXr2",
    "name": "Compte de contrôle",
    "kind": "basic",
    "header_name": "",
    "username": "supervision",
    "used_by": 0,
    "created_at": "2026-12-30T08:20:00Z",
    "updated_at": "2026-12-30T08:20:00Z"
  }
]
```

`used_by` est le nombre d’URL qui utilisent l’identifiant.

```operation
post-api-credentials
```

L’appel enregistre un identifiant. Associez-le ensuite à une URL avec son champ `credential_id`.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `name` | texte | obligatoire | Nom unique, 80 caractères au plus |
| `kind` | texte | obligatoire | `basic`, `bearer` ou `header` |
| `username` | texte | obligatoire avec `basic` | Nom d’utilisateur |
| `header_name` | texte | obligatoire avec `header` | Nom de l’en-tête envoyé |
| `secret` | texte | obligatoire | Mot de passe, jeton ou valeur de l’en-tête |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/credentials" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Accès intranet", "kind": "basic", "username": "supervision", "secret": "MOT_DE_PASSE"}'
```

| Message du code 400 | Que faire |
|---|---|
| « un identifiant porte déjà ce nom » | Une première création a peut-être réussi. Lisez la liste avant de recommencer. |
| « la valeur secrète est obligatoire » | Ajoutez `secret` |
| « nom d’en-tête invalide » | Donnez un nom d’en-tête HTTP, par exemple `X-Token` |
| Le message cite `SECRETS_KEY` | Définissez cette variable dans le fichier `.env`, puis redémarrez |

```operation
patch-api-credentials-id
```

L’appel modifie un identifiant. Un champ absent garde sa valeur, et un `secret` absent ou vide conserve la valeur enregistrée. Les URL associées utilisent le nouvel identifiant dès leur prochain contrôle.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/credentials/Mp1aD9uXr2" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Compte de lecture"}'
```

```operation
delete-api-credentials-id
```

L’appel supprime un identifiant inutilisé et répond 204, sans contenu.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/credentials/Mp1aD9uXr2" -H "X-API-Key: $API_KEY"
```

Si une URL l’utilise encore, l’API répond 400 et cite les URL concernées. Retirez-leur d’abord cet identifiant. Voir [Surveiller une URL protégée](../url-authentification/fr.md).
