---
description: Référence des appels qui lisent les mesures, les statistiques, les séries, les erreurs, l’export et l’inspection TLS d’une URL.
tache: Lire ou exporter les mesures d’une URL
synonymes: [checks, stats, series, errors, codes, export, trace, tls, statistiques, mesures brutes, API mesures, measure_scope, phase_states, failed_phase, redirects, path_ms, final_ms, total_ms, scope_changes]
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
    "total_ms": 140.702,
    "size_bytes": 6878,
    "tls_expiry": "2027-03-14T01:34:37Z",
    "ip": "192.0.2.10",
    "dns_server": "192.0.2.53",
    "proxy_ms": 0,
    "redirects": 0,
    "measure_scope": "path"
  }
]
```

[Champs d’une mesure](#champs-d-une-mesure) décrit chaque champ, y compris ceux qui ne sont présents qu’après une redirection ou un échec.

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
heure_utc,succes,code,erreur,dns_ms,connexion_ms,tls_ms,ttfb_ms,download_ms,total_ms,taille_octets,ip,serveur_dns,proxy_ms,via_proxy,redirections,redirections_ms,parcours_ms,requete_finale_ms,perimetre,etats_phases,phase_echec,etape_echec
2026-12-28T23:00:07.56567Z,true,200,,7.662,11.2,24.1,69.325,1.3,113.841,6878,192.0.2.10,192.0.2.53,0,false,0,,113.841,113.841,path,,,
```

[Exporter les mesures en CSV](../export-csv/fr.md#colonnes-du-fichier) décrit les colonnes. En JSON, chaque élément a la forme d’une [mesure](#champs-d-une-mesure) ou d’une tranche de [série](#get-api-monitors-id-series), complétée par `measure_scope`.

Une nouvelle colonne s’ajoute toujours à la fin d’une ligne. Un programme qui lit les colonnes par leur position continue donc de fonctionner.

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
  },
  "measure_scope": "path",
  "latency_checks": 1438,
  "excluded_checks": 0,
  "undetermined_checks": 0,
  "latency_from": "2026-12-28T23:00:07Z",
  "latency_to": "2026-12-29T22:59:37Z",
  "redirected_checks": 0
}
```

| Champ | Signification |
|---|---|
| `since`, `until` | Période demandée |
| `checks`, `successes` | Contrôles faits et contrôles comptés comme disponibles |
| `uptime_pct` | [Disponibilité](../disponibilite/fr.md) de 0 à 100. Les contrôles en maintenance y comptent comme disponibles. |
| `up_pct`, `down_pct`, `maintenance_pct` | Parts disponible, indisponible et en maintenance, dont la somme fait 100 |
| `maintenance`, `maintenance_unknown` | Contrôles en maintenance, et `true` si une partie ancienne de la période ne les distingue pas |
| `avg_dns_ms` à `avg_total_ms` | Moyennes par phase et moyenne du temps total. La moyenne d’une phase porte sur les contrôles où elle a eu lieu. |
| `phase_checks` | Pour chaque phase qui n’a pas eu lieu dans tous les contrôles, le nombre de contrôles compris dans sa moyenne. Absent sinon. |
| `min_total_ms`, `p50_total_ms`, `p95_total_ms`, `p99_total_ms`, `max_total_ms` | Minimum, médiane, p95, p99 et maximum du temps total |
| `trim_mean_total_ms` | Moyenne sans les 5 % de contrôles les plus lents, décrite dans [Moyenne, médiane et moyenne tronquée](../moyennes/fr.md) |
| `avg_size_bytes` | Taille moyenne des réponses |
| `estimated` | `true` si une partie du calcul repose sur des agrégats |
| `coverage` | Période réellement lue et niveau de détail utilisé |

Ces champs décrivent la population des durées et les redirections :

| Champ | Signification |
|---|---|
| `measure_scope` | Périmètre des durées, `path`, `final` ou `first_response`. Absent si aucun contrôle retenu ne l’a enregistré. |
| `latency_checks` | Contrôles retenus pour les durées |
| `excluded_checks` | Contrôles réussis exclus des durées, car leur périmètre ne se compare pas au dernier |
| `undetermined_checks` | Parmi les contrôles retenus, ceux dont le périmètre n’a pas été enregistré |
| `latency_from`, `latency_to` | Premier et dernier contrôles retenus |
| `scope_changes` | Changements de périmètre pendant la période, avec `at`, `from` et `to`. Absent sans changement. |
| `redirected_checks` | Contrôles retenus qui ont suivi au moins une redirection |
| `avg_redirect_ms`, `avg_path_ms`, `avg_final_ms` | Durées moyennes des redirections, du parcours complet et de la requête finale pour ces contrôles. Absentes sans redirection. |

L’extrait suivant vient d’une URL passée du parcours complet à la requête finale pendant la période.

```json titre="Réponse après un changement de périmètre, extrait"
{
  "checks": 1451,
  "successes": 1451,
  "avg_total_ms": 108.34,
  "measure_scope": "final",
  "latency_checks": 371,
  "excluded_checks": 1080,
  "undetermined_checks": 0,
  "latency_from": "2026-12-30T19:25:05Z",
  "latency_to": "2026-12-31T01:34:06Z",
  "scope_changes": [
    {"at": "2026-12-30T19:25:05Z", "from": "path", "to": "final"}
  ],
  "redirected_checks": 371,
  "avg_redirect_ms": 426.25,
  "avg_path_ms": 534.59,
  "avg_final_ms": 108.34
}
```

La disponibilité porte sur les 1 451 contrôles et les durées sur les 371 derniers. [Modifier le périmètre d’une URL](../redirections-http/fr.md#modifier-le-perimetre-d-une-url) explique cette règle.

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

`t` donne le début de la tranche et `step_seconds` sa durée. ntwrkperf choisit cette durée d’après `points` et la fréquence des contrôles. `violations` compte les contrôles réussis au-delà d’un seuil de lenteur. Une tranche sans contrôle garde des compteurs à 0 et des durées à `null`.

Les champs `avg_dns_ms` à `avg_download_ms` rapportent chaque phase à tous les contrôles de la tranche. Leur somme est ainsi proche de `avg_total_ms`, pour un graphique empilé. Une phase qui n’a eu lieu dans aucun contrôle vaut `null`.

La réponse contient aussi `measure_scope` et `scope_changes`, comme les [statistiques](#get-api-monitors-id-stats). Si le périmètre change dans une tranche, ses durées portent sur le nouveau et `excluded` compte les contrôles réussis qui en sont exclus.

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

L’appel renvoie la dernière inspection TLS de l’hôte de l’URL et le certificat de chaque destination HTTPS que rencontrent ses contrôles, redirections comprises. L’inspection a lieu une fois par jour et dès qu’un contrôle constate un nouveau certificat.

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
  "changes": [],
  "destinations": [
    {
      "step": 1,
      "host": "boutique.example",
      "port": "443",
      "issuer": "Intermédiaire d’exemple",
      "not_after": "2027-03-14T01:34:37Z",
      "seen_at": "2026-12-30T07:29:11Z"
    },
    {
      "step": 2,
      "host": "paiement.example",
      "port": "443",
      "issuer": "Intermédiaire d’exemple",
      "not_after": "2027-01-05T14:15:45Z",
      "seen_at": "2026-12-30T07:29:11Z"
    }
  ]
}
```

| Champ | Signification |
|---|---|
| `report.chain` | Certificats envoyés par le serveur, celui du site en premier |
| `report.accepted` | Versions de TLS que le serveur accepte |
| `report.findings` | Constats, du plus grave au moins grave. `level` vaut `crit` pour un défaut, `warn` pour une faiblesse et `info` pour une information. |
| `changes` | Changements de certificat observés, conservés un an |
| `destinations` | Certificats relevés par les contrôles, une fois par hôte et par port, dans l’ordre du parcours |

Chaque élément de `destinations` contient les champs suivants.

| Champ | Signification |
|---|---|
| `step` | Étape du parcours, `1` pour l’adresse de l’URL |
| `host`, `port` | Hôte et port contactés |
| `issuer` | Émetteur du certificat |
| `not_after` | Fin de validité |
| `sha256` | Empreinte du certificat |
| `refused` | `true` si le contrôle a refusé ce certificat, absent sinon |
| `seen_at` | Dernier relevé. Tant que le certificat ne change pas, cette date avance une fois par heure. |

`destinations` ne contient jamais le certificat d’un proxy. Une destination que les contrôles n’ont plus rencontrée depuis 24 heures en est retirée.

`report` vaut `null` pour une URL en `http://` et avant la première inspection. Une redirection vers HTTPS remplit tout de même `destinations`. [Certificat et configuration TLS](../certificat-tls/fr.md) explique chaque constat.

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
| `total_ms` | nombre | Durée totale dans le [périmètre de la mesure](#perimetre-et-etat-des-phases), en millisecondes |
| `size_bytes` | nombre | Taille du corps reçu, en octets |
| `tls_expiry` | date, absente sinon | Fin de validité du certificat de la dernière destination HTTPS jointe par le contrôle |
| `ip`, `dns_server` | texte | Adresse contactée et serveur DNS utilisé |
| `via_proxy` | booléen, absent sinon | `true` si la requête est passée par un proxy |
| `maintenance` | booléen, absent sinon | `true` si la réponse contenait le terme de maintenance |
| `planned_id` | identifiant, absent sinon | Maintenance planifiée en cours pendant le contrôle |
| `trace` | booléen, absent sinon | `true` si la page reçue est gardée |

### Périmètre et état des phases

`total_ms` et les durées des phases dépendent du périmètre appliqué par le contrôle.

| `measure_scope` | Ce que couvrent `total_ms` et les phases |
|---|---|
| `first_response` | La première requête. L’URL ne suit pas les redirections. |
| `path` | Toutes les requêtes, du départ de la première à la fin de la dernière |
| `final` | La dernière requête seulement, quel que soit son résultat |

Les champs suivants complètent la mesure.

| Champ | Type | Signification |
|---|---|---|
| `redirects` | nombre | Redirections suivies, `0` sans redirection |
| `redirect_ms` | nombre, absent sans redirection | Durée cumulée des redirections |
| `path_ms`, `final_ms` | nombre, absents sans redirection | Durées du parcours complet et de la dernière requête, quel que soit le périmètre |
| `phase_states` | objet, absent sinon | État des phases sans mesure complète, `skipped` (non exécutée), `interrupted`, `failed` ou `unavailable` |
| `failed_phase` | texte, absent sinon | Où la requête s’est arrêtée, `dns`, `connect`, `proxy`, `tls`, `ttfb` ou `download`. En dehors d’une phase, `setup` (préparation), `send` (envoi) ou `redirect` (redirection refusée). |
| `failed_step` | nombre, absent sinon | Étape où la requête s’est arrêtée, `1` pour la première requête |
| `redirect_ignored` | booléen, absent sinon | `true` si la réponse demandait une redirection que l’URL ne suit pas |

```json titre="Échec DNS après une redirection, extrait"
{
  "success": false,
  "status_code": 0,
  "dns_ms": 8.445,
  "connect_ms": 0.134,
  "ttfb_ms": 60.776,
  "download_ms": 0.091,
  "total_ms": 69.609,
  "redirects": 1,
  "redirect_ms": 61.097,
  "measure_scope": "path",
  "path_ms": 69.609,
  "final_ms": 8.512,
  "phase_states": {"dns": "failed", "tls": "skipped"},
  "failed_phase": "dns",
  "failed_step": 2
}
```

Une phase non exécutée garde une durée de 0 dans la mesure. Pour la distinguer d’une phase très courte, appliquez cette règle.

- Si `measure_scope` est présent, une phase absente de `phase_states` a été mesurée, même quand sa durée vaut 0.
- Si `measure_scope` est absent, la mesure est antérieure à cet enregistrement. Son périmètre et l’état de ses phases sont inconnus.

`total_ms` est chronométré à part et dépasse un peu la somme des phases. Voir [Comprendre la durée totale](../duree-totale/fr.md).
