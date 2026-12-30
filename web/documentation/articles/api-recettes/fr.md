---
description: Adaptez trois scripts courts qui relèvent la disponibilité, exportent les mesures d’une période et listent les incidents.
tache: Partir d’un script existant pour appeler l’API
synonymes: [recette, exemple, exemple de code, script, Python, PowerShell, curl, jq, cron, supervision]
verifie: 2.6.11
---

Ces scripts lisent des données sans rien modifier. Ils utilisent curl et jq, Python sans module à installer, ou PowerShell.

Indiquez d’abord l’adresse de votre site. En mode Privé, ajoutez l’en-tête `X-API-Key` à chaque appel, comme l’explique [S’authentifier avec une clé d’API](../api-authentification/fr.md).

```bash onglet="Linux et macOS"
export NTWRKPERF_URL="https://supervision.example"
```

```powershell onglet="Windows"
$env:NTWRKPERF_URL = "https://supervision.example"
```

## Relever la disponibilité

Le script affiche une ligne par domaine, avec son état, sa disponibilité sur 24 heures et le nombre d’URL en panne ou lentes.

```bash onglet="curl et jq"
curl -s "$NTWRKPERF_URL/api/domains" |
  jq -r '.[] | [.status, .name, (.uptime_24h // "-"), .counts.down, .counts.degraded] | @tsv'
```

```python onglet="Python"
import json
import os
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")

with urllib.request.urlopen(f"{SITE}/api/domains", timeout=30) as reponse:
    domaines = json.load(reponse)

for d in domaines:
    dispo = "-" if d["uptime_24h"] is None else f"{d['uptime_24h']:.2f} %"
    print(f"{d['status']:12} {d['name']:32} {dispo:>9}  "
          f"{d['counts']['down']} en panne, {d['counts']['degraded']} lente(s)")
```

```powershell onglet="PowerShell"
$domaines = Invoke-RestMethod "$env:NTWRKPERF_URL/api/domains"
$domaines | Select-Object status, name, uptime_24h,
  @{ n = "en_panne"; e = { $_.counts.down } },
  @{ n = "lentes"; e = { $_.counts.degraded } } | Format-Table -AutoSize
```

La valeur `uptime_24h` est vide pour un domaine sans contrôle sur la période. Pour un rapport mensuel de tous les domaines, utilisez les [scripts de rapport](../rapport-generer/fr.md).

## Exporter les mesures d’une période

Le script enregistre dans `requetes.csv` toutes les mesures d’une URL pour la journée d’hier. Remplacez l’identifiant par celui de votre URL. La période suit les [valeurs de range](../api-periodes/fr.md#valeurs-de-range).

```bash onglet="curl"
URL_ID="7ZUayEpVtQ"
PERIODE="yesterday"
curl -sf "$NTWRKPERF_URL/api/monitors/$URL_ID/export?range=$PERIODE&tz=Europe/Paris" -o requetes.csv &&
  echo "$(($(wc -l < requetes.csv) - 1)) mesures dans requetes.csv"
```

```python onglet="Python"
import os
import shutil
import urllib.parse
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")
URL_ID = "7ZUayEpVtQ"
PERIODE = "yesterday"

parametres = urllib.parse.urlencode({"range": PERIODE, "tz": "Europe/Paris"})
adresse = f"{SITE}/api/monitors/{URL_ID}/export?{parametres}"
with urllib.request.urlopen(adresse, timeout=120) as reponse, open("requetes.csv", "wb") as fichier:
    shutil.copyfileobj(reponse, fichier)

with open("requetes.csv", encoding="utf-8") as fichier:
    print(sum(1 for _ in fichier) - 1, "mesures dans requetes.csv")
```

```powershell onglet="PowerShell"
$ErrorActionPreference = "Stop"
$id = "7ZUayEpVtQ"
$periode = "yesterday"
$adresse = "$env:NTWRKPERF_URL/api/monitors/$id/export?range=$periode&tz=Europe/Paris"
Invoke-WebRequest $adresse -OutFile requetes.csv -UseBasicParsing
"$(@(Import-Csv requetes.csv).Count) mesures dans requetes.csv"
```

[Exporter les mesures en CSV](../export-csv/fr.md) décrit les colonnes du fichier. L’API accepte deux exports simultanés. Un script qui en lance davantage reçoit une erreur 429 et recommence après le délai de l’en-tête `Retry-After`.

## Lister les incidents

Le script affiche les incidents en cours. Son code de sortie convient à une tâche planifiée ou à un autre outil de supervision. Il vaut 0 sans incident, 1 si un incident est ouvert et 2 si l’appel échoue.

```bash onglet="curl et jq"
incidents=$(curl -sf "$NTWRKPERF_URL/api/incidents?status=open") || exit 2
echo "$incidents" | jq -r '.[] | "\(.started_at)  \(.kind)  \(.monitor_name)  \(.last_error)"'
[ "$(echo "$incidents" | jq length)" -eq 0 ]
```

```python onglet="Python"
import json
import os
import sys
import urllib.request

SITE = os.environ["NTWRKPERF_URL"].rstrip("/")

try:
    with urllib.request.urlopen(f"{SITE}/api/incidents?status=open", timeout=30) as reponse:
        incidents = json.load(reponse)
except OSError as erreur:
    print("Appel impossible :", erreur, file=sys.stderr)
    sys.exit(2)

for i in incidents:
    print(i["started_at"], i["kind"], i["monitor_name"], i["last_error"])

sys.exit(1 if incidents else 0)
```

```powershell onglet="PowerShell"
try {
  $incidents = Invoke-RestMethod "$env:NTWRKPERF_URL/api/incidents?status=open" -TimeoutSec 30
} catch {
  Write-Output "Appel impossible : $_"
  exit 2
}
$incidents | Select-Object started_at, kind, monitor_name, last_error | Format-Table -AutoSize
if (@($incidents).Count -gt 0) { exit 1 }
```

`kind` vaut `down` pour une panne et `slow` pour une lenteur. Pour lire les incidents d’une période, remplacez `status=open` par `range=yesterday&tz=Europe/Paris`. La [référence des incidents](../api-ref-incidents/fr.md) décrit les autres filtres.
