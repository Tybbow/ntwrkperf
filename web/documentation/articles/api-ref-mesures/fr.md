---
description: Référence des appels qui lisent les mesures, les statistiques, les séries, les erreurs, l’export et l’inspection TLS d’une URL.
tache: Lire ou exporter les mesures d’une URL
synonymes: [checks, stats, series, errors, codes, export, trace, tls, statistiques, mesures brutes, API mesures]
verifie: 2.6.11
---

Remplacez `{id}` par l’identifiant de l’URL. Les paramètres `range` et `tz` sont décrits dans [Choisir une période et parcourir les résultats](../api-periodes/fr.md).

```operation
get-api-monitors-id-checks
```

L’appel renvoie les mesures brutes, de la plus récente à la plus ancienne. Les mesures brutes sont conservées 40 jours par défaut.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range` | texte | aucune limite | Période lue, sans `from` ni `to` |
| `tz` | nom IANA | `UTC` | Fuseau horaire de `yesterday`, `week` et `last_month` |
| `from`, `to` | date et heure | aucune limite | Bornes de la période, `from` incluse et `to` exclue |
| `limit` | nombre de 1 à 1 000 | `100` | Nombre de mesures par page |
| `before`, `before_id` | date et identifiant | première page | Dernière mesure reçue, pour lire la [page suivante](../api-periodes/fr.md#parcourir-les-pages) |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/checks?range=yesterday&tz=Europe/Paris&limit=1000"
```

```json titre="Réponse, extrait"
[
  {
    "id": "Bq4nZ8rTy1",
    "monitor_id": "7ZUayEpVtQ",
    "checked_at": "2026-12-29T22:59:37Z",
    "success": true,
    "status_code": 200,
    "dns_ms": 2.557,
    "connect_ms": 11.204,
    "tls_ms": 24.118,
    "ttfb_ms": 101.264,
    "download_ms": 1.307,
    "total_ms": 140.45,
    "size_bytes": 6878,
    "tls_expiry": "2027-03-14T01:34:37Z",
    "ip": "192.0.2.10",
    "dns_server": "192.0.2.53",
    "proxy_ms": 0
  }
]
```

Sans `range` ni bornes, l’appel renvoie les mesures les plus récentes. Une valeur illisible dans `from`, `to` ou `before` est ignorée. L’API répond 400 si `range` accompagne `from` ou `to`.

```operation
get-api-monitors-id-checks-check-trace
```

L’appel renvoie la page reçue lors d’un contrôle. Seuls les contrôles dont le champ `trace` vaut `true` en ont une. Une page est gardée après un échec ou une maintenance détectée, ou à chaque contrôle si l’URL le demande.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/checks/Bq4nZ8rTy1/trace"
```

```json titre="Réponse, corps abrégé"
{
  "proto": "HTTP/2.0",
  "status_code": 503,
  "content_type": "text/html; charset=utf-8",
  "headers": [{"name": "Content-Type", "value": "text/html; charset=utf-8"}],
  "truncated": false,
  "size_bytes": 205,
  "body": "PCFkb2N0eXBlIGh0bWw+…"
}
```

`body` contient le corps encodé en Base64. Pour le lire, ajoutez `| jq -r .body | base64 -d` à la commande. `truncated` vaut `true` si la page dépassait la taille gardée. L’API répond 404 si aucune page n’est gardée ou si elle a été effacée après la durée de [conservation](../conservation/fr.md#pages-recues).

> [!WARNING]
> Dans les en-têtes, `[masqué]` remplace les valeurs des cookies, des jetons et des paramètres d’adresse. Le corps n’est pas modifié. Relisez une page avant de la partager.

```operation
get-api-monitors-id-export
```

L’appel télécharge toutes les mesures d’une période en une fois, sans pagination.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range`, `tz` | texte | `24h`, `UTC` | Période exportée |
| `format` | texte | `csv` | `csv` ou `json` |
| `precision` | texte | `raw` | `raw` pour une ligne par contrôle, `hour` ou `day` pour des agrégats |

```bash titre="Appel"
curl -fsS "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/export?range=yesterday&tz=Europe/Paris" -o requetes.csv
```

```csv titre="Début du fichier"
heure_utc,succes,code,erreur,dns_ms,connexion_ms,tls_ms,ttfb_ms,download_ms,total_ms,taille_octets,ip,serveur_dns,proxy_ms,via_proxy
2026-12-28T23:00:07.56567Z,true,200,,7.662,11.2,24.1,69.325,1.3,113.587,6878,192.0.2.10,192.0.2.53,0,false
```

[Exporter les mesures en CSV](../export-csv/fr.md#colonnes-du-fichier) décrit les colonnes. En JSON, chaque élément a la forme d’une [mesure](#champs-d-une-mesure) ou d’une tranche de [série](#get-api-monitors-id-series).

| Code | Cause | Que faire |
|---|---|---|
| 400 | `precision` contient une autre valeur | Envoyez `raw`, `hour` ou `day` |
| 429 | Deux exports sont déjà en cours | Attendez le délai de l’en-tête `Retry-After`, puis relancez le même appel |

Les agrégats sont découpés en heures et en jours UTC. Une heure ou un jour incomplet n’est pas exporté. Un nom de format inconnu donne un fichier CSV.

```operation
get-api-monitors-id-stats
```

L’appel calcule la disponibilité et les durées d’une période, avec `range` et `tz`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/stats?range=yesterday&tz=Europe/Paris"
```

```json titre="Réponse, extrait"
{
  "since": "2026-12-29T00:00:00+01:00",
  "until": "2026-12-30T00:00:00+01:00",
  "checks": 1440,
  "successes": 1438,
  "uptime_pct": 99.86,
  "maintenance_pct": 0,
  "avg_total_ms": 191.2,
  "p50_total_ms": 187.3,
  "p95_total_ms": 412.6,
  "p99_total_ms": 604.8,
  "max_total_ms": 911.4,
  "estimated": false,
  "coverage": {
    "effective_from": "2026-12-28T23:00:00Z",
    "effective_to": "2026-12-29T23:00:00Z",
    "resolutions": ["raw"],
    "bounds_adjusted": false
  }
}
```

| Champ | Signification |
|---|---|
| `since`, `until` | Période demandée |
| `checks`, `successes` | Contrôles faits et contrôles comptés comme disponibles |
| `uptime_pct` | [Disponibilité](../disponibilite/fr.md) de 0 à 100. Les contrôles en maintenance y comptent comme disponibles. |
| `up_pct`, `down_pct`, `maintenance_pct` | Parts disponible, indisponible et en maintenance, dont la somme fait 100 |
| `maintenance`, `maintenance_unknown` | Contrôles en maintenance, et `true` si une partie ancienne de la période ne les distingue pas |
| `avg_dns_ms` à `avg_total_ms` | Moyennes par phase et moyenne du temps total |
| `min_total_ms`, `p50_total_ms`, `p95_total_ms`, `p99_total_ms`, `max_total_ms` | Minimum, médiane, p95, p99 et maximum du temps total |
| `trim_mean_total_ms` | Moyenne sans les 5 % de contrôles les plus lents, décrite dans [Moyenne, médiane et moyenne tronquée](../moyennes/fr.md) |
| `avg_size_bytes` | Taille moyenne des réponses |
| `estimated` | `true` si une partie du calcul repose sur des agrégats |
| `coverage` | Période réellement lue et niveau de détail utilisé |

Les durées ne retiennent que les contrôles réussis, hors maintenance détectée. Une valeur sans mesure vaut `null`. Sur une période ancienne, le p95 devient une estimation et `p50_total_ms` et `p99_total_ms` valent `null`, comme l’explique [Agrégats et valeurs estimées](../agregats/fr.md).

```operation
get-api-monitors-id-series
```

L’appel découpe une période en tranches de même durée, pour tracer un graphique.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `range`, `tz` | texte | `24h`, `UTC` | Période découpée |
| `points` | nombre de 1 à 500 | `120` | Nombre approximatif de tranches |
| `status` | texte | tous les codes | Codes retenus, par exemple `404` ou `2xx,404`. `0` désigne les contrôles sans réponse HTTP. |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/series?range=yesterday&tz=Europe/Paris&points=24"
```

```json titre="Réponse, extrait"
{
  "id": "7ZUayEpVtQ",
  "step_seconds": 3600,
  "buckets": [
    {
      "t": "2026-12-28T23:00:00Z",
      "checks": 60,
      "successes": 60,
      "violations": 0,
      "avg_ttfb_ms": 101.3,
      "avg_total_ms": 188.7,
      "p95_total_ms": 402.1,
      "trim_mean_total_ms": 180.4,
      "min_total_ms": 134.2,
      "max_total_ms": 430.9
    }
  ]
}
```

`t` donne le début de la tranche et `step_seconds` sa durée. ntwrkperf choisit cette durée d’après `points` et la fréquence des contrôles. `violations` compte les contrôles réussis au-delà d’un seuil de lenteur. Les champs `avg_dns_ms` à `avg_download_ms` donnent la moyenne de chaque phase. Une tranche sans contrôle garde des compteurs à 0 et des durées à `null`.

```operation
get-api-monitors-id-errors
```

L’appel regroupe les échecs d’une période par message et par code, avec `range` et `tz`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/errors?range=7d"
```

```json titre="Réponse"
[
  {
    "error": "statut 503",
    "status_code": 503,
    "count": 12,
    "first": "2026-12-27T03:00:07Z",
    "last": "2026-12-27T03:11:07Z"
  }
]
```

`status_code` vaut 0 quand aucune réponse HTTP n’est arrivée. Une liste vide signifie qu’aucun contrôle n’a échoué pendant la période ou qu’aucun n’a eu lieu.

```operation
get-api-monitors-id-codes
```

L’appel compte les codes HTTP reçus pendant une période, avec `range` et `tz`.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/codes?range=24h"
```

```json titre="Réponse"
[
  {"code": 200, "count": 1428},
  {"code": 503, "count": 12}
]
```

Le code 0 regroupe les contrôles restés sans réponse HTTP. Pour voir leur répartition dans le temps, passez ces codes au paramètre `status` de la [série](#get-api-monitors-id-series).

```operation
get-api-monitors-id-tls
```

L’appel renvoie la dernière inspection TLS de l’hôte de l’URL. L’inspection a lieu une fois par jour, indépendamment des contrôles.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/tls"
```

```json titre="Réponse, extrait"
{
  "report": {
    "host": "boutique.example",
    "port": "443",
    "version": "TLS 1.3",
    "cipher": "TLS_AES_128_GCM_SHA256",
    "chain": [
      {
        "subject": "boutique.example",
        "issuer": "Intermédiaire d’exemple",
        "not_after": "2027-03-14T01:34:37Z",
        "key_algorithm": "RSA",
        "key_bits": 2048
      }
    ],
    "accepted": ["TLS 1.2", "TLS 1.3"],
    "findings": [{"code": "cbc", "level": "info", "detail": "TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA"}]
  },
  "checked_at": "2026-12-30T01:37:01Z",
  "changes": []
}
```

| Champ | Signification |
|---|---|
| `report.chain` | Certificats envoyés par le serveur, celui du site en premier |
| `report.accepted` | Versions de TLS que le serveur accepte |
| `report.findings` | Constats, du plus grave au moins grave. `level` vaut `crit` pour un défaut, `warn` pour une faiblesse et `info` pour une information. |
| `changes` | Changements de certificat observés, conservés un an |

`report` vaut `null` pour une URL en `http://` et avant la première inspection. [Certificat et configuration TLS](../certificat-tls/fr.md) explique chaque constat.

## Champs d’une mesure

Les mesures brutes, le contrôle immédiat, l’essai et `last_check` utilisent les mêmes champs.

| Champ | Type | Signification |
|---|---|---|
| `id`, `monitor_id` | identifiant | Mesure et URL contrôlée |
| `checked_at` | date | Début du contrôle |
| `success` | booléen | `true` si la réponse remplit toutes les conditions de l’URL |
| `status_code` | nombre | Code HTTP reçu, `0` sans réponse |
| `error` | texte, absent sinon | Cause de l’échec. Si elle cite une adresse, `[masqué]` remplace les valeurs de ses paramètres |
| `dns_ms`, `connect_ms`, `proxy_ms`, `tls_ms`, `ttfb_ms`, `download_ms` | nombre | Durée de chaque [phase](../requete-phases/fr.md), en millisecondes |
| `total_ms` | nombre | Durée totale, en millisecondes |
| `size_bytes` | nombre | Taille du corps reçu, en octets |
| `tls_expiry` | date, absente sinon | Fin de validité du certificat du site |
| `ip`, `dns_server` | texte | Adresse contactée et serveur DNS utilisé |
| `via_proxy` | booléen, absent sinon | `true` si la requête est passée par un proxy |
| `maintenance` | booléen, absent sinon | `true` si la réponse contenait le terme de maintenance |
| `planned_id` | identifiant, absent sinon | Maintenance planifiée en cours pendant le contrôle |
| `trace` | booléen, absent sinon | `true` si la page reçue est gardée |
