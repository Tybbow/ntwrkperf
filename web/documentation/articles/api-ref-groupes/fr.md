---
description: Référence des appels qui lisent l’état des groupes et qui gèrent leurs domaines, leurs sous-groupes, leurs alertes et leurs dépendances.
tache: Gérer les groupes avec l’API
synonymes: [groups, dependencies, parent_id, domain_ids, down_domain, down_group, any, all, API groupes]
verifie: 2.6.11
---

[Créer un groupe et des sous-groupes](../groupes-creer/fr.md) présente les mêmes fonctions dans l’interface.

```operation
get-api-groups
```

L’appel renvoie tous les groupes visibles, avec leurs domaines et leurs règles d’alerte.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups"
```

```json titre="Réponse"
[
  {
    "id": "1a9lrXRwQs",
    "name": "Production",
    "created_at": "2026-12-01T08:00:00Z",
    "parent_id": null,
    "domain_ids": ["FAz5q3b9Sx"],
    "all_domain_ids": ["FAz5q3b9Sx"],
    "alerts": {
      "down": true,
      "slow": false,
      "down_domain": "any",
      "down_group": "any",
      "slow_domain": "any",
      "slow_group": "any"
    }
  }
]
```

`parent_id` désigne le groupe qui contient celui-ci, ou vaut `null` au premier niveau. `domain_ids` liste ses propres domaines et `all_domain_ids` y ajoute ceux de ses sous-groupes. Les champs de `alerts` sont décrits avec [Régler les alertes d’un groupe](#put-api-groups-id-alerts).

```operation
get-api-groups-overview
```

L’appel renvoie l’état calculé de chaque groupe. L’élément dont `ungrouped` vaut `true` rassemble les domaines sans groupe.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups/overview"
```

```json titre="Réponse, extrait"
[
  {
    "id": "1a9lrXRwQs",
    "name": "Production",
    "ungrouped": false,
    "domains": 2,
    "monitors": 5,
    "counts": {"up": 4, "degraded": 0, "down": 1, "nodata": 0, "paused": 0, "maintenance": 0},
    "domains_down": 1,
    "domains_degraded": 0,
    "status": "down",
    "open_incident": "down",
    "why": {"members": 2, "counted": 2, "down": [], "slow": []}
  }
]
```

| Champ | Signification |
|---|---|
| `status` | État du groupe selon ses [règles](../regles-et-ou/fr.md) |
| `counts` | Nombre d’URL dans chaque état, sous-groupes compris |
| `domains_down`, `domains_degraded` | Domaines dont une URL au moins est en panne, ou lente |
| `open_incident` | Incident de groupe en cours, `down` ou `slow`. La valeur est vide sans incident. |
| `why` | Membres pris en compte et membres à l’origine de l’état. `group` vaut `true` quand le membre est un sous-groupe. |

```operation
get-api-groups-series
```

L’appel renvoie les compteurs de chaque groupe par tranche de temps, pour tracer son historique.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range`, `tz` | texte | `24h`, `UTC` | [Période](../api-periodes/fr.md#valeurs-de-range) découpée |
| `points` | nombre de 1 à 500 | `120` | Nombre approximatif de tranches |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups/series?range=24h&points=24"
```

```json titre="Réponse, extrait"
[
  {
    "id": "1a9lrXRwQs",
    "step_seconds": 3600,
    "buckets": [{"t": "2026-12-29T07:00:00Z", "checks": 300, "successes": 299, "violations": 2}]
  }
]
```

```operation
get-api-groups-alerts
```

L’appel renvoie les alertes de chaque groupe avec leurs destinataires. Il correspond à la page « Paramètres > Notifications > Alertes par groupe ».

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups/alerts" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse, extrait"
{
  "groups": [
    {
      "id": "1a9lrXRwQs",
      "name": "Production",
      "alerts": {"down": true, "slow": false},
      "urls": {"domains": 2, "urls": 5, "alert_down": 5, "alert_slow": 1},
      "open_incident": "",
      "channels": [],
      "subscribers": 2,
      "pending": 0
    }
  ],
  "everyone": {"channels": [], "subscribers": 1, "pending": 0},
  "ungrouped": {"domains": 1, "urls": 1, "alert_down": 1, "alert_slow": 0}
}
```

`everyone` regroupe les connecteurs et les abonnés de tous les domaines. `pending` compte les abonnements qui attendent leur confirmation. `suspended` compte ceux qui n’envoient rien, faute de droit, et n’apparaît que s’il y en a. `alert_down` et `alert_slow` comptent les URL dont l’alerte est active.

```operation
post-api-groups
```

L’appel crée un groupe vide.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `name` | texte de 60 caractères au plus | obligatoire | Nom du groupe, unique |
| `parent_id` | identifiant | premier niveau | Groupe qui contient le nouveau |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/groups" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Paiement"}'
```

```json titre="Réponse, extrait"
{
  "id": "6dHs3KpNz8",
  "name": "Paiement",
  "parent_id": null,
  "domain_ids": []
}
```

L’API répond 400 si le nom est vide ou déjà utilisé, si le groupe parent n’existe pas, au-delà de trois niveaux ou au-delà de 200 groupes. Relancer le même appel ne crée donc pas de second groupe.

```operation
patch-api-groups-id
```

L’appel change le nom du groupe. Ses domaines, ses alertes et ses dépendances ne changent pas.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/groups/6dHs3KpNz8" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"name": "Paiements"}'
```

```operation
put-api-groups-id-parent
```

L’appel place le groupe dans un autre. `null` le ramène au premier niveau.

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/groups/6dHs3KpNz8/parent" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"parent_id": "1a9lrXRwQs"}'
```

L’API répond 400 si le déplacement dépasse trois niveaux ou place le groupe dans l’un de ses sous-groupes.

```operation
put-api-groups-id-domains
```

L’appel change les domaines du groupe de deux façons, au choix. `domain_ids` remplace toute la liste : envoyez aussi les domaines à conserver. `add` et `remove` ne touchent que les domaines cités. Un domaine peut appartenir à plusieurs groupes.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `domain_ids` | liste d’identifiants | aucun | Tous les domaines du groupe. Une liste vide les retire tous. |
| `add`, `remove` | listes d’identifiants | aucun | Domaines à ajouter et à retirer. Les autres restent dans le groupe. |

Pour l’administration, la liste des groupes ne cite pas les domaines privés d’un espace. Leur nombre figure dans `hidden_domains`, et `domain_ids` les conserve dans le groupe.

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/groups/6dHs3KpNz8/domains" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"domain_ids": ["FAz5q3b9Sx"]}'
```

```bash titre="Ajouter un domaine sans toucher aux autres"
curl -s -X PUT "$NTWRKPERF_URL/api/groups/6dHs3KpNz8/domains" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"add": ["FAz5q3b9Sx"]}'
```

L’API répond 400 si l’appel ne contient aucune de ces listes, s’il mélange `domain_ids` avec `add` ou `remove`, si l’un des domaines à ajouter n’existe pas, ou si vous ajoutez le domaine d’un espace. La liste actuelle reste alors inchangée.

```operation
put-api-groups-id-alerts
```

L’appel règle les alertes du groupe et la façon de calculer son état. Un champ absent garde sa valeur.

| Champ | Type | Valeur d’origine | Rôle |
|---|---|---|---|
| `down`, `slow` | booléen | `false` | Active les alertes de panne et de lenteur du groupe |
| `down_domain`, `slow_domain` | `any` ou `all` | `any` | Un domaine est touché quand une seule de ses URL l’est (`any`) ou quand toutes le sont (`all`) |
| `down_group`, `slow_group` | `any` ou `all` | `any` | Le groupe est touché quand un seul de ses membres l’est, ou quand tous le sont |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/groups/6dHs3KpNz8/alerts" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"down": true, "down_group": "all"}'
```

Ces quatre appels de modification renvoient le groupe à jour, avec les champs de la [liste des groupes](#get-api-groups). [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md) illustre chaque combinaison.

```operation
delete-api-groups-id
```

L’appel supprime le groupe et ses dépendances. Ses domaines restent surveillés et ses sous-groupes remontent au premier niveau.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/groups/6dHs3KpNz8" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression.

```operation
get-api-groups-dependencies
```

L’appel renvoie les dépendances déclarées et leurs effets au moment de l’appel.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups/dependencies"
```

```json titre="Réponse, extrait"
{
  "enabled": true,
  "edges": [],
  "impacts": []
}
```

| Champ | Signification |
|---|---|
| `enabled` | `false` quand l’administrateur a désactivé les dépendances. Les deux listes sont alors vides. |
| `edges` | Dépendances, avec les champs de [Déclarer une dépendance](#post-api-groups-dependencies) |
| `impacts` | Groupes qui dépendent d’un groupe en panne, lent ou sans données. `path` donne les groupes traversés et `target_status` l’état du groupe à l’origine. |

```operation
post-api-groups-dependencies
```

L’appel déclare que le fonctionnement d’un groupe dépend d’un autre.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `group_id` | identifiant | obligatoire | Groupe qui dépend de l’autre |
| `depends_on` | identifiant | obligatoire | Groupe dont il dépend |
| `label` | texte de 120 caractères au plus | vide | Raison de la dépendance, sur une ligne |
| `required` | booléen | `true` | `true` si le groupe ne fonctionne pas sans l’autre, `false` si la dépendance est facultative |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/groups/dependencies" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"group_id": "1a9lrXRwQs", "depends_on": "5tR8mWk2Lc", "label": "Authentification", "required": true}'
```

```json titre="Réponse"
{
  "id": "Tu5kO1nHb6",
  "group_id": "1a9lrXRwQs",
  "depends_on": "5tR8mWk2Lc",
  "label": "Authentification",
  "required": true,
  "created_at": "2026-12-30T08:20:00Z"
}
```

L’API répond 400 si la dépendance existe déjà, si le groupe dépend de lui-même ou si l’ajout forme une boucle. Dans ce dernier cas, le message donne le chemin de la boucle.

```operation
patch-api-groups-dependencies-id
```

L’appel change `label`, `required` ou les deux. Un champ absent garde sa valeur. Pour changer les groupes, supprimez la dépendance et déclarez-en une autre.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/groups/dependencies/Tu5kO1nHb6" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"required": false}'
```

```operation
delete-api-groups-dependencies-id
```

L’appel supprime une dépendance. Les deux groupes ne changent pas.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/groups/dependencies/Tu5kO1nHb6" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression. [Dépendances entre groupes](../dependances/fr.md) explique leur affichage sur la carte.
