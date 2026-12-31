---
description: Référence des appels qui lisent l’état, les statistiques, l’historique, l’icône et le certificat des domaines, ou qui suppriment un domaine.
tache: Lire l’état des domaines avec l’API
synonymes: [domains, overview, tls_expiry, domain_expiry, uptime_source, fields, counts, icon, API domaines]
verifie: 2.6.11
---

Un domaine est créé avec sa première URL et disparaît avec la dernière. Les paramètres `range` et `tz` sont décrits dans [Choisir une période et parcourir les résultats](../api-periodes/fr.md).

```operation
get-api-overview
```

L’appel résume l’état de tous les domaines visibles.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/overview"
```

```json titre="Réponse"
{
  "domains": 4,
  "monitors": 8,
  "status": "down",
  "counts": {"up": 5, "degraded": 0, "down": 1, "nodata": 0, "paused": 1, "maintenance": 1},
  "open_incidents": 1,
  "uptime_24h": 75,
  "checker": ""
}
```

| Champ | Signification |
|---|---|
| `status` | État le plus grave parmi les URL |
| `counts` | Nombre d’URL dans chaque [état](../etats-url/fr.md) |
| `uptime_24h` | Moyenne des disponibilités des domaines sur 24 heures |
| `checker` | État du service de collecte. La valeur est vide quand il fonctionne, `stopped` quand il ne donne plus de signal depuis 3 minutes et `network` quand son réseau est interrompu. |

Si `checker` n’est pas vide, les autres valeurs ne sont plus à jour.

```operation
get-api-domains
```

L’appel renvoie tous les domaines visibles, avec leur état et leurs indicateurs sur 24 heures.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains"
```

```json titre="Réponse, extrait"
[
  {
    "id": "FAz5q3b9Sx",
    "name": "boutique.example",
    "is_public": true,
    "monitors": 4,
    "status": "up",
    "counts": {"up": 3, "degraded": 0, "down": 0, "nodata": 0, "paused": 1, "maintenance": 0},
    "open_incidents": 0,
    "uptime_24h": 100,
    "uptime_source": "home",
    "uptime_urls_24h": 95.71,
    "p95_total_24h": 412.6,
    "tls_expiry": "2027-03-14T01:34:37Z",
    "domain_expiry": null,
    "icon_v": 1798614034
  }
]
```

Le tableau [Champs d’un domaine](#champs-d-un-domaine) décrit chaque valeur. L’état est calculé à l’instant de l’appel et la liste n’est pas découpée en pages.

```operation
get-api-domains-stats
```

L’appel calcule la disponibilité et le p95 de tous les domaines pour une même période.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range`, `tz` | texte | `24h`, `UTC` | Période calculée |
| `fields` | texte | tous les champs | `counts` laisse le p95 de côté et répond plus vite |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/stats?range=yesterday&tz=Europe/Paris"
```

```json titre="Réponse, extrait"
{
  "since": "2026-12-28T23:00:00Z",
  "until": "2026-12-29T23:00:00Z",
  "uptime_pct": 99.9,
  "coverage": {"resolutions": ["raw"], "bounds_adjusted": false},
  "domains": [
    {
      "id": "FAz5q3b9Sx",
      "checks": 5760,
      "successes": 5748,
      "uptime_pct": 99.86,
      "uptime_source": "home",
      "uptime_urls_pct": 99.79,
      "p95_total_ms": 412.6
    }
  ]
}
```

`p95_total_ms` vaut `null` si une partie de la période n’a plus de mesures brutes, ou avec `fields=counts`. `coverage` donne la période réellement lue, comme l’explique [Agrégats et valeurs estimées](../agregats/fr.md).

```operation
get-api-domains-series
```

L’appel renvoie l’historique de tous les domaines, découpé en tranches de même durée.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range`, `tz` | texte | `24h`, `UTC` | Période découpée |
| `points` | nombre de 1 à 500 | `120` | Nombre approximatif de tranches |
| `fields` | texte | tous les champs | `counts` ne renvoie que les compteurs, dans une réponse plus légère |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/series?range=24h&points=24&fields=counts"
```

```json titre="Réponse, extrait"
[
  {
    "id": "FAz5q3b9Sx",
    "step_seconds": 3600,
    "buckets": [
      {"t": "2026-12-29T07:00:00Z", "checks": 240, "successes": 240, "violations": 0}
    ]
  }
]
```

Chaque tranche additionne les contrôles de toutes les URL du domaine. Sans `fields=counts`, chaque tranche contient aussi les durées décrites avec la [série d’une URL](../api-ref-mesures/fr.md#get-api-monitors-id-series). Chaque URL y compte avec le [périmètre de la mesure](../redirections-http/fr.md) choisi pour elle.

```operation
get-api-domains-id
```

L’appel renvoie un domaine avec la liste de ses URL, dans le champ `urls`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx"
```

```json titre="Réponse, extrait"
{
  "id": "FAz5q3b9Sx",
  "name": "boutique.example",
  "status": "up",
  "urls": [
    {"id": "7ZUayEpVtQ", "name": "Accueil", "url": "https://boutique.example/", "status": "up", "is_home": true}
  ]
}
```

Chaque élément de `urls` a les champs d’une [URL](../api-ref-url/fr.md#etat-d-une-url). L’API répond 404 si le domaine n’existe pas ou si l’accès utilisé ne permet pas de le voir.

```operation
get-api-domains-id-tls
```

L’appel renvoie chaque destination HTTPS que rencontrent les contrôles du domaine, avec son certificat et sa dernière inspection TLS. Les hôtes des URL viennent en premier, puis ceux où mènent leurs redirections.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx/tls"
```

```json titre="Réponse, extrait"
[
  {
    "host": "www.boutique.example",
    "port": "443",
    "certificate": {"step": 1, "issuer": "Intermédiaire d’exemple", "not_after": "2027-03-14T01:34:37Z", "seen_at": "2026-12-30T07:29:11Z"},
    "monitors": [{"id": "7ZUayEpVtQ", "name": "Accueil", "url": "https://www.boutique.example/"}],
    "report": {"version": "TLS 1.3", "accepted": ["TLS 1.2", "TLS 1.3"], "findings": []},
    "checked_at": "2026-12-30T01:37:01Z",
    "changes": []
  },
  {
    "host": "paiement.example",
    "port": "443",
    "redirect": true,
    "certificate": {"step": 2, "issuer": "Intermédiaire d’exemple", "not_after": "2027-01-05T14:15:45Z", "seen_at": "2026-12-30T07:29:11Z"},
    "monitors": [{"id": "7ZUayEpVtQ", "name": "Accueil", "url": "https://www.boutique.example/"}],
    "report": null,
    "checked_at": null,
    "changes": []
  }
]
```

| Champ | Signification |
|---|---|
| `certificate` | Dernier certificat relevé par un contrôle, avec les champs d’une [destination](../api-ref-mesures/fr.md#get-api-monitors-id-tls). Absent avant le premier contrôle. |
| `redirect` | `true` si aucune URL du domaine ne surveille directement cet hôte, absent sinon |
| `target_ip` | Adresse IP imposée par l’URL, absente sinon |
| `monitors` | URL dont les contrôles rencontrent cet hôte |
| `report`, `checked_at`, `changes` | Dernière [inspection](../api-ref-mesures/fr.md#get-api-monitors-id-tls), sa date et les changements observés. `report` vaut `null` avant la première inspection et pour un hôte atteint seulement par une redirection. |

La liste est vide si le domaine n’a aucune URL en `https://` et si aucune de ses redirections ne mène à une adresse HTTPS.

```operation
get-api-domains-id-stats
```

L’appel calcule la disponibilité d’un domaine et de chacune de ses URL, avec `range` et `tz`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx/stats?range=yesterday&tz=Europe/Paris"
```

```json titre="Réponse, extrait"
{
  "id": "FAz5q3b9Sx",
  "since": "2026-12-28T23:00:00Z",
  "until": "2026-12-29T23:00:00Z",
  "checks": 5760,
  "successes": 5748,
  "uptime_pct": 99.86,
  "uptime_source": "home",
  "uptime_urls_pct": 99.79,
  "p95_total_ms": 412.6,
  "urls": [
    {"id": "7ZUayEpVtQ", "checks": 1440, "successes": 1438, "uptime_pct": 99.86, "p95_total_ms": 286.9}
  ]
}
```

`checks` et `successes` comptent les contrôles de toutes les URL du domaine. `uptime_pct` est la disponibilité de la page d’accueil, ou la moyenne des URL quand `uptime_source` vaut `urls`.

```operation
get-api-domains-id-series
```

L’appel renvoie l’historique de chaque URL du domaine, avec un élément par URL. Les paramètres sont ceux de l’[historique de tous les domaines](#get-api-domains-series), sauf `fields`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx/series?range=24h&points=24"
```

```json titre="Réponse, extrait"
[
  {
    "id": "7ZUayEpVtQ",
    "step_seconds": 3600,
    "buckets": [
      {"t": "2026-12-29T07:00:00Z", "checks": 60, "successes": 60, "violations": 0, "avg_total_ms": 188.7, "p95_total_ms": 402.1}
    ],
    "measure_scope": "path"
  }
]
```

```operation
get-api-domains-id-icon
```

L’appel renvoie l’image de l’icône du domaine, au format d’origine.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx/icon" -o icone.png -w "%{http_code} %{content_type}\n"
```

L’API répond 404 si le domaine n’a pas d’icône, ce que signale aussi `icon_v` à `0`. Les navigateurs gardent l’image en cache. Ajoutez `?v=` suivi de la valeur d’`icon_v` à l’adresse pour obtenir la nouvelle image après un changement.

```operation
patch-api-domains-id
```

L’appel rend visible de tous, ou privé, un domaine qui appartient à un [espace personnel](../espaces/fr.md).

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `is_public` | booléen | obligatoire | `true` pour rendre le domaine public, `false` pour le rendre privé |

L’interface utilise cet appel avec la session du compte, et l’API renvoie la nouvelle valeur. La visibilité d’un domaine du site dépend du [mode du site](../mode-site/fr.md) et ne se règle pas ici.

```operation
delete-api-domains-id
```

L’appel supprime le domaine, toutes ses URL, leurs mesures et leurs incidents, sans possibilité de retour.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/domains/FAz5q3b9Sx" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression. Un second appel répond 404.

## Champs d’un domaine

| Champ | Type | Signification |
|---|---|---|
| `id`, `name` | texte | Identifiant et nom du domaine |
| `is_public` | booléen | Visibilité d’un domaine d’espace |
| `space_id` | identifiant, absent sinon | Espace auquel appartient le domaine |
| `monitors` | nombre | Nombre d’URL |
| `status` | texte | État le plus grave parmi les URL |
| `counts` | objet | Nombre d’URL dans chaque état |
| `open_incidents` | nombre | Incidents en cours |
| `uptime_24h` | nombre ou `null` | Disponibilité sur 24 heures, celle de la page d’accueil ou la moyenne des URL |
| `uptime_source` | texte | `home` quand la page d’accueil donne la disponibilité, `urls` sinon |
| `uptime_urls_24h` | nombre ou `null` | Moyenne des disponibilités de toutes les URL |
| `p95_total_24h` | nombre ou `null` | p95 du temps total sur 24 heures, en millisecondes |
| `tls_expiry` | date ou `null` | Fin du certificat qui expire le premier, redirections comprises |
| `domain_expiry` | date ou `null` | Fin du nom de domaine, si elle est connue |
| `tls` | objet, absent sinon | Synthèse des certificats, décrite avec l’[état d’une URL](../api-ref-url/fr.md#etat-d-une-url). `hosts` donne en plus le nombre d’hôtes inspectés. |
| `icon_v` | nombre | Version de l’icône, `0` sans icône |
| `created_at` | date | Création du domaine |
