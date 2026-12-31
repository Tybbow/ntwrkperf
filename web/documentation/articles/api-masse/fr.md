---
description: Choisissez entre l’appel groupé qui règle les alertes et les appels individuels qui créent, modifient ou suppriment une URL.
tache: Automatiser une opération sur plusieurs URL
synonymes: [bulk, batch, en masse, ajout en masse, traitement par lot, plusieurs url, automatiser, lot, historique, importer des mesures, bulk update]
verifie: 2.6.11
---

Un seul appel règle les alertes d’une liste d’URL. La création, la modification et la suppression demandent un appel par URL.

| Votre besoin | Opération | Appels |
|---|---|---|
| Créer une liste d’URL à partir d’un CSV | [Importer des URL depuis un fichier CSV](../url-import-csv/fr.md) | Un par URL |
| Activer ou couper des alertes | [`POST /api/monitors/alerts`](../api-ref-url/fr.md#post-api-monitors-alerts) | Un seul, jusqu’à 10 000 URL |
| Modifier, mettre en pause ou reprendre | [`PATCH /api/monitors/{id}`](../api-ref-url/fr.md#patch-api-monitors-id) | Un par URL |
| Supprimer | [`DELETE /api/monitors/{id}`](../api-ref-url/fr.md#delete-api-monitors-id) | Un par URL |
| Importer des mesures passées | Aucune | [Non disponible](#import-de-mesures-historiques) |

## Droits requis

Un script qui écrit utilise la clé d’API de l’installation. Une clé personnelle lit la liste des URL, mais l’API répond 403 à toute écriture. Voir [S’authentifier avec une clé d’API](../api-authentification/fr.md).

Les exemples lisent l’adresse du site dans `NTWRKPERF_URL` et la clé dans `API_KEY`. Remplacez `exemple.example` par le domaine à modifier.

## Régler les alertes de plusieurs URL

Un seul appel reçoit tous les identifiants. `alert_enabled` règle les alertes de panne et `alert_slow` celles de lenteur. Un champ absent ne change rien.

```bash onglet="curl et jq"
curl -s "$NTWRKPERF_URL/api/monitors" -H "X-API-Key: $API_KEY" |
  jq '{ids: [.[] | select(.domain == "exemple.example") | .id], alert_slow: false}' |
  curl -s -X POST "$NTWRKPERF_URL/api/monitors/alerts" \
    -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" -d @-
```

```python onglet="Python"
import json
import os
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")
EN_TETES = {"X-API-Key": os.environ["API_KEY"], "Content-Type": "application/json"}


def appeler(methode, chemin, corps=None):
    donnees = json.dumps(corps).encode("utf-8") if corps is not None else None
    requete = urllib.request.Request(SITE + chemin, donnees, EN_TETES, method=methode)
    with urllib.request.urlopen(requete, timeout=60) as reponse:
        return json.load(reponse)


ids = [url["id"] for url in appeler("GET", "/api/monitors") if url["domain"] == "exemple.example"]
bilan = appeler("POST", "/api/monitors/alerts", {"ids": ids, "alert_slow": False})
print(f"{len(ids)} URL sélectionnées, {bilan['updated']} modifiées")
```

```powershell onglet="PowerShell"
$ErrorActionPreference = "Stop"
$site = $env:NTWRKPERF_URL
$entetes = @{ "X-API-Key" = $env:API_KEY }

$urls = Invoke-RestMethod "$site/api/monitors" -Headers $entetes
$ids = @($urls | Where-Object domain -eq "exemple.example" | ForEach-Object id)
$corps = @{ ids = $ids; alert_slow = $false } | ConvertTo-Json
$bilan = Invoke-RestMethod "$site/api/monitors/alerts" -Method Post -Headers $entetes `
  -ContentType "application/json" -Body $corps
Write-Output "$($ids.Count) URL sélectionnées, $($bilan.updated) modifiées"
```

```json titre="Réponse"
{"updated": 2, "ignored": 0}
```

`updated` est le nombre d’URL dont le réglage a changé. Une URL qui avait déjà ce réglage n’est pas comptée. `ignored` est le nombre d’URL qui appartiennent à un espace et que l’appel laisse telles quelles. Si la liste est vide, l’API répond 400.

Pour agir depuis l’interface, voir [Régler les alertes de plusieurs URL](../alertes-plusieurs-url/fr.md).

## Modifier ou supprimer des URL une par une

Parcourez la liste et envoyez un appel par URL. Cet exemple met en pause toutes les URL d’un domaine.

```bash onglet="curl et jq"
curl -s "$NTWRKPERF_URL/api/monitors" -H "X-API-Key: $API_KEY" |
  jq -r '.[] | select(.domain == "exemple.example") | .id' |
  while read -r id; do
    curl -s -X PATCH "$NTWRKPERF_URL/api/monitors/$id" \
      -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
      -d '{"enabled": false}' | jq -r '"En pause : \(.name)"'
  done
```

```python onglet="Python"
import json
import os
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")
EN_TETES = {"X-API-Key": os.environ["API_KEY"], "Content-Type": "application/json"}


def appeler(methode, chemin, corps=None):
    donnees = json.dumps(corps).encode("utf-8") if corps is not None else None
    requete = urllib.request.Request(SITE + chemin, donnees, EN_TETES, method=methode)
    with urllib.request.urlopen(requete, timeout=60) as reponse:
        return json.load(reponse)


for url in appeler("GET", "/api/monitors"):
    if url["domain"] == "exemple.example":
        appeler("PATCH", f"/api/monitors/{url['id']}", {"enabled": False})
        print("En pause :", url["name"])
```

```powershell onglet="PowerShell"
$ErrorActionPreference = "Stop"
$site = $env:NTWRKPERF_URL
$entetes = @{ "X-API-Key" = $env:API_KEY }

$urls = Invoke-RestMethod "$site/api/monitors" -Headers $entetes
foreach ($url in $urls | Where-Object domain -eq "exemple.example") {
  Invoke-RestMethod "$site/api/monitors/$($url.id)" -Method Patch -Headers $entetes `
    -ContentType "application/json" -Body '{"enabled": false}' | Out-Null
  Write-Output "En pause : $($url.name)"
}
```

Pour reprendre la surveillance, envoyez `true` à la place de `false`. Pour changer la fréquence, envoyez `{"interval_seconds": 300}`.

> [!WARNING]
> `DELETE` supprime aussi les mesures et les incidents de l’URL, sans possibilité de retour. Affichez d’abord la liste des URL sélectionnées, sans envoyer de modification.

## Reprendre après une erreur

L’appel groupé s’applique à toute la liste ou échoue sans rien changer. Une série d’appels individuels, elle, s’arrête en cours de route. Les URL déjà traitées gardent leur nouvelle valeur.

| Opération relancée | Résultat |
|---|---|
| `POST /api/monitors` | L’API répond 409 pour une URL déjà enregistrée et ne crée pas de doublon. |
| `POST /api/monitors/alerts` | Les URL déjà réglées ne changent pas. |
| `PATCH /api/monitors/{id}` | La même valeur est enregistrée de nouveau, sans autre effet. |
| `DELETE /api/monitors/{id}` | L’API répond 404 pour une URL déjà supprimée. |

[Erreurs et limites de l’API](../api-erreurs/fr.md) indique quand un nouvel essai est utile.

## Import de mesures historiques

L’import de mesures historiques n’est pas disponible dans cette version. L’historique d’une URL commence à son premier contrôle.

| Votre besoin | Solution |
|---|---|
| Déplacer une installation avec son historique | [Sauvegarder et restaurer](../sauvegarde/fr.md) la base complète |
| Analyser des mesures dans Power BI ou un tableur | Les fichiers CSV du [rapport de disponibilité](../rapport-generer/fr.md), que ntwrkperf ne sait pas relire |
| Surveiller une nouvelle liste d’URL | [Importer des URL depuis un fichier CSV](../url-import-csv/fr.md) |

N’écrivez pas de mesures directement dans PostgreSQL. Les statistiques, les agrégats et les incidents sont calculés à l’enregistrement et ne seraient pas cohérents.
