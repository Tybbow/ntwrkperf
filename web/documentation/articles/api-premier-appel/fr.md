---
description: Lisez la liste des URL surveillées avec l’API et retrouvez l’identifiant de chacune.
tache: Lire les URL surveillées depuis un script
synonymes: [curl, JSON, premier appel, identifiant, id, adresse de l’api, récupérer les données par script]
verifie: 2.6.11
---

Ce premier appel vérifie que votre script atteint ntwrkperf. Il ne demande aucune clé, sauf si le site est en mode Privé.

## Adresse de l’API

L’API répond à la même adresse que le site, sous `/api/`. Pour un site ouvert à l’adresse `https://supervision.example`, la liste des URL se trouve à l’adresse `https://supervision.example/api/monitors`.

## Lire la liste des URL

```bash onglet="curl"
export NTWRKPERF_URL="https://supervision.example"
curl -s "$NTWRKPERF_URL/api/monitors"
```

```python onglet="Python"
import json
import os
import urllib.request

site = os.environ["NTWRKPERF_URL"]
with urllib.request.urlopen(f"{site}/api/monitors", timeout=30) as reponse:
    for url in json.load(reponse):
        print(url["id"], url["status"], url["url"])
```

```powershell onglet="PowerShell"
$env:NTWRKPERF_URL = "https://supervision.example"
(Invoke-RestMethod "$env:NTWRKPERF_URL/api/monitors") | Select-Object id, status, url
```

La réponse est un tableau JSON avec un objet par URL. Cet extrait ne montre que les champs principaux.

```json titre="Réponse, extrait"
[
  {
    "id": "7ZUayEpVtQ",
    "domain_id": "FAz5q3b9Sx",
    "domain": "boutique.example",
    "name": "Accueil",
    "url": "https://boutique.example/",
    "interval_seconds": 60,
    "status": "up",
    "uptime_24h": 100,
    "p95_total_24h": 412.6
  }
]
```

| Champ | Signification |
|---|---|
| `id` | Identifiant à utiliser dans les autres appels |
| `status` | État de l’URL, parmi `up`, `degraded`, `down`, `maintenance`, `nodata` et `paused` |
| `uptime_24h` | Disponibilité sur 24 heures, de 0 à 100, ou `null` sans contrôle |
| `p95_total_24h` | p95 du temps total sur 24 heures, en millisecondes |

En mode Privé, un appel sans clé reçoit une erreur 401. Créez une [clé personnelle](../api-cle-personnelle/fr.md), puis ajoutez l’en-tête `X-API-Key`.

## Retrouver un identifiant

Les identifiants sont des textes de 10 caractères, sensibles à la casse. Chaque liste donne ceux de ses éléments.

| Élément | Appel | Champ |
|---|---|---|
| URL | `GET /api/monitors` | `id` |
| Domaine | `GET /api/domains` | `id`, repris dans le champ `domain_id` de chaque URL |
| Groupe | `GET /api/groups` | `id` |
| Incident | `GET /api/incidents` | `id` |

Cette commande affiche l’identifiant et l’adresse de chaque URL. Elle utilise `jq`.

```bash
curl -s "$NTWRKPERF_URL/api/monitors" | jq -r '.[] | "\(.id)  \(.url)"'
```

L’adresse d’une page du site contient aussi l’identifiant de l’élément affiché, par exemple `/fr/monitors/7ZUayEpVtQ` pour une URL et `/fr/domains/FAz5q3b9Sx` pour un domaine.

## Format des réponses

L’API renvoie du JSON, sauf pour les exports CSV, les icônes et l’archive des journaux. Les durées sont en millisecondes, les tailles en octets et les pourcentages vont de 0 à 100. Les dates suivent le format ISO 8601, par exemple `2026-11-28T02:49:57Z`.

## Aller plus loin

- [S’authentifier avec une clé d’API](../api-authentification/fr.md) pour ajouter ou modifier une URL.
- [Choisir une période et parcourir les résultats](../api-periodes/fr.md) pour lire les mesures d’une journée ou d’un mois.
- [Opérations en masse](../api-masse/fr.md) pour agir sur plusieurs URL.
