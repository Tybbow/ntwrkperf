---
description: Référence des appels qui lisent et modifient le mode du site, les alertes internes de la plateforme et les règles des comptes.
tache: Lire et modifier les réglages du site et des comptes avec l’API
synonymes: [settings, /api/settings, /api/site, API réglages, API paramètres, site mode, presentation, private, default_view, signup, signup_open, max_urls, min_interval, alert_mode, cert_warn_days]
verifie: 2.6.11
---

Ces appels règlent le site lui-même, les alertes internes de ntwrkperf et les limites des comptes. [Paramètres d’administration](../reglages/fr.md) indique la page de chaque réglage dans l’interface.

## Modifier un réglage sans en perdre un autre

L’effet d’un champ absent dépend du réglage.

| Réglage | Effet d’un champ absent |
|---|---|
| Site | Le champ garde sa valeur. Envoyez seulement ce qui change. |
| Plateforme | `alert_mode` est le seul champ, et il est obligatoire. |
| Comptes | `max_urls` et `min_interval` sont obligatoires. `signup_open` et `local` passent à `false`. Google et Microsoft sont désactivés. |

Pour les comptes :

1. Lisez le réglage avec `GET`.
2. Reprenez les champs du tableau de l’opération, avec leur valeur actuelle.
3. Changez le champ voulu, puis envoyez le tout avec `PUT`.

La réponse d’un `GET` contient aussi des champs de lecture, comme `secret_set`, `defaults` ou `mail_configured`. Retirez-les, car un champ inconnu est refusé avec « requête invalide ».

Un secret déjà enregistré n’est jamais renvoyé. Pour Google et Microsoft, il reste en place si `secret` est absent.

Les réglages s’appliquent sans redémarrage.

```operation
get-api-site
```

L’appel renvoie le mode du site, les affichages proposés et quelques totaux. Il n’existe pas de lecture de `/api/settings/site`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/site" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "presentation": false,
  "private": false,
  "accounts": true,
  "signup": false,
  "google": false,
  "microsoft": false,
  "domains": 4,
  "monitors": 7,
  "checks": 40904,
  "alerts": false,
  "cert_warn_days": 30,
  "cert_crit_days": 7,
  "language": "fr",
  "proxy_display": "proxy",
  "views": ["liste", "grille", "ruche", "favicons", "carte"],
  "default_view": "liste",
  "dependencies": true
}
```

| Champ | Signification |
|---|---|
| `presentation`, `private` | Mode du site. Les deux à `false` correspondent au mode Interne, `presentation` à `true` au mode Public, `private` à `true` au mode Privé. |
| `accounts` | `PASSWORD_PEPPER` est défini, les comptes sont donc disponibles |
| `signup`, `google`, `microsoft` | Moyens d’inscription ouverts aux visiteurs |
| `domains`, `monitors`, `checks` | Nombre de domaines, d’URL et de mesures |
| `alerts` | Les visiteurs peuvent s’abonner par e-mail |
| `proxy_display` | Affichage du temps du proxy, `detailed`, `proxy` ou `none` |

Sans clé et en mode Privé, la réponse contient seulement le mode, les moyens d’inscription, la langue et les affichages. Les totaux valent alors `0`.

```operation
put-api-settings-site
```

L’appel change le mode du site, sa langue ou les affichages proposés. Au moins un champ est nécessaire.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `presentation` | booléen | inchangé | `true` active le mode Public |
| `private` | booléen | inchangé | `true` active le mode Privé |
| `language` | texte | inchangé | Langue par défaut, `fr`, `en`, `de`, `es` ou `pt` |
| `views` | liste | inchangé | Affichages proposés, parmi `liste`, `grille`, `ruche`, `favicons` et `carte` |
| `default_view` | texte | aucun | Affichage d’ouverture, lu seulement avec `views` |
| `dependencies` | booléen | inchangé | Affiche les dépendances sur la carte |
| `reset_user_views` | booléen | `false` | Efface les affichages masqués par les comptes |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/site" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"language": "fr", "views": ["liste", "grille", "carte"], "default_view": "liste"}'
```

La réponse a la forme de `GET /api/site`. Le site applique un changement de mode en 15 secondes au plus.

| Message du code 400 | Que faire |
|---|---|
| « le mode privé nécessite les comptes… » | Définissez `PASSWORD_PEPPER` dans le fichier `.env` |
| « le mode privé n’a pas de page de présentation » | N’envoyez pas `presentation` et `private` à `true` ensemble |
| « il faut garder au moins un affichage » | Laissez un affichage dans `views` |
| « l’affichage par défaut doit être l’un des affichages proposés » | Ajoutez `default_view` à la liste `views` |

> [!WARNING]
> Après une erreur, relisez `GET /api/site`. Les affichages peuvent avoir été enregistrés même si un autre champ a été refusé.

```operation
get-api-settings-platform
```

L’appel renvoie le mode des alertes internes de la plateforme.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/platform" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{"alert_mode": "observe"}
```

```operation
put-api-settings-platform
```

L’appel change ce mode.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `alert_mode` | texte | obligatoire | `off` n’enregistre rien, `observe` ajoute les épisodes à l’historique, `notify` prévient aussi les destinataires des alertes du système |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/platform" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"alert_mode": "notify"}'
```

Voir [Métriques et seuils de la plateforme](../metriques/fr.md).

```operation
get-api-settings-accounts
```

L’appel renvoie les règles d’inscription et les limites des espaces personnels.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/accounts" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "signup_open": false,
  "local": true,
  "google": {"enabled": false, "client_id": "", "secret_set": false},
  "microsoft": {"enabled": false, "client_id": "", "secret_set": false},
  "max_urls": 10,
  "min_interval": 60,
  "invites_per_day": 20,
  "defaults": {"max_urls": 10, "min_interval": 60, "invites_per_day": 20},
  "mail_configured": false
}
```

```operation
put-api-settings-accounts
```

L’appel remplace ces règles.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `signup_open` | booléen | `false` | Permet à un visiteur de créer un compte |
| `local` | booléen | `false` | Accepte l’inscription par adresse e-mail. L’envoi des e-mails doit être configuré. |
| `google`, `microsoft` | objet | désactivé | Fournisseur de connexion, avec `enabled`, `client_id` et `secret` |
| `max_urls` | nombre de 1 à 1 000 | obligatoire | Nombre maximum d’URL par espace |
| `min_interval` | nombre de 5 à 86 400 | obligatoire | Fréquence la plus courte d’une URL d’espace, en secondes |
| `invites_per_day` | nombre de 1 à 1 000 | `20` | Invitations par espace et par jour |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/accounts" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"signup_open": false, "local": true, "max_urls": 20, "min_interval": 60, "invites_per_day": 20}'
```

Le code 400 signale une limite hors bornes, ou un fournisseur activé sans `client_id` ou sans secret. Voir [Inscription libre, Google et Microsoft](../inscription/fr.md).
