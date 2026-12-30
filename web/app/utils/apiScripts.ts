// Scripts d'exemple de la documentation de l'API (String.raw : les antislashs restent tels quels).
// Les trois versions de chaque script ont été exécutées contre l'API.

export type Lang = 'curl' | 'python' | 'powershell'
export const LANGS: { value: Lang; label: string }[] = [
  { value: 'curl', label: 'curl + jq' },
  { value: 'python', label: 'Python' },
  { value: 'powershell', label: 'PowerShell' },
]

export interface ApiScript { id: string; title: string; intro: string; titleEn: string; introEn: string; code: Record<Lang, string> }

export const API_SCRIPTS: ApiScript[] = [
  {
    id: 'etat',
    title: 'État des domaines',
    intro: "Une ligne par domaine : état, disponibilité sur 24 h, nombre d'URL en panne et lentes.",
    titleEn: 'Domain states',
    introEn: 'One line per domain: state, 24 h availability, number of URLs down and slow.',
    code: {
      curl: String.raw`BASE=http://localhost:3000
curl -s "$BASE/api/domains" | jq -r '.[] | "\(.status)\t\(.name)\t\(.uptime_24h // "-")\t\(.counts.down) en panne\t\(.counts.degraded) lente(s)"'
`,
      python: String.raw`import json
import urllib.request

BASE = "http://localhost:3000"

def get(path):
    with urllib.request.urlopen(BASE + path, timeout=30) as r:
        return json.load(r)

for d in get("/api/domains"):
    dispo = "-" if d["uptime_24h"] is None else f'{d["uptime_24h"]:.1f} %'
    print(f'{d["status"]:9} {d["name"]:32} dispo 24 h {dispo:>8}  '
          f'{d["counts"]["down"]} en panne, {d["counts"]["degraded"]} lente(s)')
`,
      powershell: String.raw`$base = "http://localhost:3000"

$domaines = Invoke-RestMethod "$base/api/domains"
$domaines |
    Select-Object @{n = "Domaine"; e = { $_.name }},
                  @{n = "Etat"; e = { $_.status }},
                  @{n = "Dispo 24 h (%)"; e = { if ($null -ne $_.uptime_24h) { "{0:N1}" -f $_.uptime_24h } else { "-" } }},
                  @{n = "En panne"; e = { $_.counts.down }},
                  @{n = "Lentes"; e = { $_.counts.degraded }} |
    Format-Table -AutoSize
`,
    },
  },
  {
    id: 'alerte',
    title: 'URL en panne ou lentes, incidents en cours',
    intro: "Liste les URL à problème et les incidents ouverts. Le code de sortie vaut 1 s'il y a un problème, 0 sinon : à brancher sur une tâche planifiée (cron, planificateur de tâches) ou une supervision.",
    titleEn: 'URLs down or slow, open incidents',
    introEn: 'Lists the URLs with a problem and the open incidents. The exit code is 1 if there is a problem, 0 otherwise: to be plugged into a scheduled task (cron, task scheduler) or a monitoring tool.',
    code: {
      curl: String.raw`BASE=http://localhost:3000
bad=$(curl -s "$BASE/api/monitors" | jq -r '.[] | select(.status == "down" or .status == "degraded") | "\(.status)\t\(.domain)\t\(.name)\t\(.url)"')
if [ -n "$bad" ]; then
  echo "$bad"
  exit 1   # code 1 : utilisable par cron ou une supervision
fi
echo "Tout est en ligne"
`,
      python: String.raw`import json
import sys
import urllib.request

BASE = "http://localhost:3000"

def get(path):
    with urllib.request.urlopen(BASE + path, timeout=30) as r:
        return json.load(r)

problemes = [m for m in get("/api/monitors") if m["status"] in ("down", "degraded")]
for m in problemes:
    c = m["last_check"] or {}
    detail = c.get("error") or ", ".join(m["violations"])
    print(f'{m["status"]:9} {m["domain"]} / {m["name"]}  {detail}')

print("\nIncidents en cours :")
for i in get("/api/incidents?status=open"):
    print(f'  depuis {i["started_at"]}  {i["monitor_name"]} ({i["kind"]}) {i["last_error"]}')

sys.exit(1 if problemes else 0)   # code 1 : utilisable par cron ou une supervision
`,
      powershell: String.raw`$base = "http://localhost:3000"

$monitors = Invoke-RestMethod "$base/api/monitors"
$problemes = @($monitors | Where-Object { $_.status -in "down", "degraded" })
foreach ($m in $problemes) {
    "{0,-9} {1} / {2}  {3}" -f $m.status, $m.domain, $m.name, $m.url
}

""
"Incidents en cours :"
$incidents = Invoke-RestMethod "$base/api/incidents?status=open"
foreach ($i in $incidents) {
    "  depuis {0:yyyy-MM-dd HH:mm}  {1} ({2}) {3}" -f [datetime]$i.started_at, $i.monitor_name, $i.kind, $i.last_error
}

if ($problemes.Count -gt 0) { exit 1 }   # code 1 : utilisable par une tâche planifiée ou une supervision
`,
    },
  },
  {
    id: 'export',
    title: "Exporter les requêtes d'une URL en CSV",
    intro: "Récupère en un seul appel toutes les requêtes d'une période (remplacer l'identifiant, visible dans l'adresse de la page de l'URL). C'est l'API qui parcourt la base : le script n'a rien à paginer.",
    titleEn: 'Export the requests of a URL as CSV',
    introEn: 'Fetches all the requests of a period in a single call (replace the identifier, visible in the address of the URL page). The API walks through the database: the script has nothing to paginate.',
    code: {
      curl: String.raw`BASE=http://localhost:3000
ID=7ZUayEpVtQ
PERIODE=yesterday   # 24h, yesterday (hier) ou week (semaine en cours)
curl -s "$BASE/api/monitors/$ID/export?range=$PERIODE&tz=Europe/Paris" -o requetes.csv
echo "$(($(wc -l < requetes.csv) - 1)) requêtes écrites dans requetes.csv"
`,
      python: String.raw`import shutil
import urllib.parse
import urllib.request

BASE = "http://localhost:3000"
MONITOR_ID = "7ZUayEpVtQ"
PERIODE = "yesterday"   # 24h, yesterday (hier) ou week (semaine en cours)

url = f"{BASE}/api/monitors/{MONITOR_ID}/export?" + urllib.parse.urlencode({"range": PERIODE, "tz": "Europe/Paris"})
with urllib.request.urlopen(url, timeout=120) as reponse, open("requetes.csv", "wb") as fichier:
    shutil.copyfileobj(reponse, fichier)

with open("requetes.csv", encoding="utf-8") as fichier:
    print(f"{sum(1 for _ in fichier) - 1} requêtes écrites dans requetes.csv")
`,
      powershell: String.raw`$base = "http://localhost:3000"
$id = "7ZUayEpVtQ"
$periode = "yesterday"   # 24h, yesterday (hier) ou week (semaine en cours)

Invoke-WebRequest "$base/api/monitors/$id/export?range=$periode&tz=Europe/Paris" -OutFile requetes.csv
"$((Get-Content requetes.csv).Count - 1) requêtes écrites dans requetes.csv"
`,
    },
  },
]
