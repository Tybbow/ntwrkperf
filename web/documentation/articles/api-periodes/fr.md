---
description: Choisissez la période lue par l’API, fixez le fuseau horaire et parcourez un long journal page par page.
tache: Lire les mesures d’une période avec l’API
synonymes: [range, tz, from, to, limit, before, before_id, pagination, last_month, yesterday, période, fuseau horaire]
verifie: 2.6.11
---

Le paramètre `range` désigne la période de tous les appels qui portent sur une durée. Les mesures brutes acceptent aussi deux bornes précises, `from` et `to`.

## Valeurs de range

| Valeur | Période |
|---|---|
| `90m`, `24h`, `7d` | Les dernières minutes (`m`), heures (`h`) ou journées de 24 heures (`d`), jusqu’à maintenant. Le maximum est `365d`. |
| `yesterday` | Hier, de minuit à minuit |
| `week` | La semaine en cours, depuis lundi à minuit |
| `last_month` | Le mois civil précédent, du 1er à minuit au 1er suivant |

Sans `range`, l’API lit les dernières 24 heures. Les statistiques, les séries, les erreurs, les codes, l’export, les mesures brutes et les incidents acceptent ce paramètre.

> [!WARNING]
> Une valeur que l’API ne reconnaît pas ne provoque pas d’erreur. `range=400d` ou `range=hier` renvoient les dernières 24 heures. Vérifiez les champs `since` et `until` des statistiques, qui donnent les bornes lues.

Une période retient aussi les incidents ouverts avant elle s’ils duraient encore à son début.

## Fuseau horaire

Hier, la semaine et le mois commencent à minuit dans le fuseau du paramètre `tz`. Sa valeur est un nom IANA, par exemple `Europe/Paris`. Sans `tz`, ou avec un nom inconnu, l’API utilise UTC. La journée d’hier est alors décalée d’une ou deux heures par rapport à l’heure française.

```bash
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/stats?range=yesterday&tz=Europe/Paris"
```

```json titre="Réponse, extrait"
{
  "since": "2026-12-29T00:00:00+01:00",
  "until": "2026-12-30T00:00:00+01:00",
  "checks": 1440,
  "uptime_pct": 100
}
```

## Bornes from et to

Seule la lecture des [mesures brutes](../api-ref-mesures/fr.md#get-api-monitors-id-checks) accepte `from` et `to`. La mesure faite exactement à `from` est incluse, celle faite à `to` ne l’est pas.

```bash
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/checks?from=2026-12-29T08:00:00Z&to=2026-12-29T09:00:00Z&limit=1000"
```

- Écrivez la date, l’heure et le fuseau, par exemple `2026-12-29T08:00:00Z`. L’API ignore une date sans heure et renvoie alors les mesures les plus récentes.
- Préférez des dates en UTC terminées par `Z`. Avec un décalage comme `+01:00`, le signe plus s’écrit `%2B` dans une adresse.
- N’utilisez pas `range` avec `from` ou `to`. L’API répond 400.

Les autres appels ignorent `from` et `to`. Pour des statistiques sur une période précise, calculez-les à partir des mesures brutes ou de l’[export CSV](../export-csv/fr.md).

## Parcourir les pages

Une page de mesures brutes contient 100 mesures par défaut et 1 000 au plus, de la plus récente à la plus ancienne. Pour lire la page suivante, envoyez dans `before` la date de la dernière mesure reçue et dans `before_id` son identifiant. Les deux ensemble évitent de perdre une mesure enregistrée au même instant.

```python onglet="Python"
import json
import os
import urllib.parse
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")
URL_ID = "7ZUayEpVtQ"


def lire_page(**parametres):
    adresse = f"{SITE}/api/monitors/{URL_ID}/checks?" + urllib.parse.urlencode(parametres)
    with urllib.request.urlopen(adresse, timeout=60) as reponse:
        return json.load(reponse)


periode = {"range": "yesterday", "tz": "Europe/Paris", "limit": 1000}
mesures = page = lire_page(**periode)
while len(page) == 1000:
    page = lire_page(**periode, before=page[-1]["checked_at"], before_id=page[-1]["id"])
    mesures += page

print(len(mesures), "mesures")
```

```powershell onglet="PowerShell"
$site = $env:NTWRKPERF_URL
$id = "7ZUayEpVtQ"
$adresse = "$site/api/monitors/$id/checks?range=yesterday&tz=Europe/Paris&limit=1000"

$mesures = @()
$suite = ""
do {
  $page = @((Invoke-WebRequest "$adresse$suite" -UseBasicParsing).Content | ConvertFrom-Json | ForEach-Object { $_ })
  $mesures += $page
  if ($page.Count -gt 0) {
    $date = $page[-1].checked_at
    if ($date -is [datetime]) { $date = $date.ToString("o") }
    $suite = "&before=$([uri]::EscapeDataString($date))&before_id=$($page[-1].id)"
  }
} while ($page.Count -eq 1000)

"$($mesures.Count) mesures"
```

Pour récupérer toute une période en un seul appel, utilisez plutôt l’[export](../api-ref-mesures/fr.md#get-api-monitors-id-export). L’API parcourt alors les mesures à la place du script.
