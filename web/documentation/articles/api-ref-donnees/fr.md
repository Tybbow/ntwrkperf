---
description: Référence des appels qui règlent les journaux, la conservation des pages reçues et la conservation des mesures.
tache: Régler les journaux et la durée de conservation avec l’API
synonymes: [settings, /api/settings, API réglages, API paramètres, logs, traces, retention, raw_days, hourly_days, daily_days, keep_hours, max_size_mb, niveau de journal, log level, purge]
verifie: 2.6.11
---

Ces appels règlent ce que ntwrkperf garde sur le disque et dans la base. Dans l’API, `traces` désigne les pages reçues lors des contrôles. Le niveau `trace` des journaux se règle avec `/api/settings/logs`.

## Modifier un réglage sans en perdre un autre

L’effet d’un champ absent dépend du réglage.

| Réglage | Effet d’un champ absent |
|---|---|
| Journaux | Le champ garde sa valeur. Envoyez seulement ce qui change. |
| Conservation des pages reçues | `keep_hours` est le seul champ, et il est obligatoire. |
| Conservation des mesures | Le champ reprend sa valeur d’origine. |

Pour la conservation des mesures :

1. Lisez le réglage avec `GET`.
2. Reprenez les champs du tableau de l’opération, avec leur valeur actuelle.
3. Changez le champ voulu, puis envoyez le tout avec `PUT`.

La réponse d’un `GET` contient aussi des champs de lecture, comme `stored`, `defaults` ou `usage`. Retirez-les, car un champ inconnu est refusé avec « requête invalide ».

Les réglages s’appliquent sans redémarrage.

```operation
get-api-settings-logs
```

L’appel renvoie le niveau des journaux, leur rotation et la place occupée.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/logs" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "config": {
    "level": "info",
    "files": "single",
    "max_size_mb": 10,
    "max_files": 5,
    "min_free_unit": "percent",
    "min_free": 10
  },
  "defaults": {
    "level": "info",
    "files": "single",
    "max_size_mb": 10,
    "max_files": 5,
    "min_free_unit": "percent",
    "min_free": 10
  },
  "status": {
    "dir": "/var/log/ntwrkperf",
    "files": [{"name": "ntwrkperf.log", "size": 3500, "modified": "2026-12-30T08:20:00Z"}],
    "total_bytes": 3500,
    "free_bytes": 8104378368,
    "disk_bytes": 8386252800,
    "low": false,
    "lost": 0
  },
  "stored": false
}
```

`low` signale un disque sous l’espace libre minimum. Les fichiers ne reçoivent alors plus rien. `lost` compte les lignes absentes des fichiers depuis le démarrage de l’API.

```operation
put-api-settings-logs
```

L’appel change les réglages des journaux. Un champ absent garde sa valeur.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `level` | texte | inchangé | `none`, `error`, `warn`, `info`, `debug` ou `trace` |
| `files` | texte | inchangé | `single` pour un fichier commun, `split` pour un fichier par service |
| `max_size_mb` | nombre de 1 à 1 000 | inchangé | Taille maximum d’un fichier, en Mo |
| `max_files` | nombre de 2 à 50 | inchangé | Nombre de fichiers gardés |
| `min_free_unit` | texte | inchangé | `percent` ou `gb` |
| `min_free` | nombre | inchangé | Espace libre à préserver, de 1 à 90 % ou de 1 à 10 000 Go |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/logs" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"level": "debug"}'
```

Le changement prend effet en une dizaine de secondes. Revenez au niveau `info` après un diagnostic. Voir [Journaux et archive pour le support](../journaux/fr.md).

```operation
delete-api-settings-logs
```

L’appel revient aux réglages d’origine et les renvoie. Les fichiers existants restent en place.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/logs" -H "X-API-Key: $API_KEY"
```

```operation
get-api-settings-traces
```

L’appel renvoie la durée de conservation des pages reçues et leur nombre.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/traces" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{"keep_hours": 48, "default_hours": 48, "max_hours": 720, "bytes": 278528, "count": 405}
```

```operation
put-api-settings-traces
```

L’appel change cette durée.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `keep_hours` | nombre de 1 à 720 | obligatoire | Durée de conservation, en heures |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/traces" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"keep_hours": 72}'
```

Pour revenir à la valeur d’origine, envoyez `48`.

```operation
get-api-settings-retention
```

L’appel renvoie la durée de conservation des mesures et la place occupée par chaque niveau.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/retention" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "raw_days": 40,
  "hourly_days": 183,
  "daily_days": 0,
  "defaults": {"raw_days": 40, "hourly_days": 183, "daily_days": 0},
  "stored": false,
  "usage": {
    "raw": {"rows": 40916, "bytes": 12632064, "oldest": "2026-11-20T08:00:07Z"},
    "hourly": {"rows": 672, "bytes": 81920, "oldest": "2026-12-26T01:00:00Z"},
    "daily": {"rows": 231, "bytes": 155648, "oldest": "2026-10-31T00:00:00Z"}
  }
}
```

`rows` est un nombre de lignes, `bytes` une taille en octets et `oldest` la date de la donnée la plus ancienne.

```operation
put-api-settings-retention
```

L’appel change les durées de conservation, en jours.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `raw_days` | nombre de 2 à 3 650 | `40` | Mesures brutes |
| `hourly_days` | `0`, ou de `raw_days` à 3 650 | `183` | Agrégats par heure. `0` les désactive. |
| `daily_days` | `0`, ou de `hourly_days` à 36 500 | `0` | Agrégats par jour. `0` les garde sans limite. |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/retention" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"raw_days": 90, "hourly_days": 365, "daily_days": 0}'
```

> [!WARNING]
> Une durée plus courte supprime les mesures plus anciennes au prochain nettoyage. Exportez-les d’abord si vous en avez besoin. Voir [Conservation des mesures et des pages reçues](../conservation/fr.md).

```operation
delete-api-settings-retention
```

L’appel revient aux durées d’origine et les renvoie. Des mesures sont supprimées si les durées enregistrées étaient plus longues.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/retention" -H "X-API-Key: $API_KEY"
```
