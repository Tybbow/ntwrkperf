---
description: Lancez le script Python, utilisez son mode silencieux et exploitez son résumé JSON dans une automatisation.
tache: Lancer le rapport avec Python
synonymes: [Python, rapport_ntwrkperf.py, mode silencieux, résumé JSON, code de sortie, exit code, quiet mode, echecs]
verifie: 2.6.11
---

Le script `rapport_ntwrkperf.py` fonctionne avec Python 3.8 ou plus, sans module à installer. Il écrit les mêmes données que le [script PowerShell](../rapport-powershell/fr.md).

## Prérequis et lancement

1. Téléchargez le script et `config.ini` depuis la page [Rapport de disponibilité et Power BI](../rapport/fr.md#scripts).
2. Renseignez `config.ini`. Voir [Configurer le fichier config.ini](../rapport-config/fr.md).
3. Lancez l’une des commandes suivantes.

```bash titre="Commandes"
python3 rapport_ntwrkperf.py                          # dossier indiqué dans config.ini
python3 rapport_ntwrkperf.py /srv/rapports/donnees    # autre dossier
python3 rapport_ntwrkperf.py --quiet > resume.json    # résumé dans un fichier, sans progression
```

Le résumé en JSON est écrit seul sur la sortie standard. La progression et les erreurs vont sur la sortie d’erreur.

## Comprendre le mode silencieux

`--quiet` masque la progression pour une tâche planifiée. Les erreurs, les avertissements et le résumé restent écrits. Une ligne « ATTENTION » signale par exemple une URL dont le [périmètre de la mesure](../rapport-fichiers/fr.md#changement-de-perimetre-dans-les-fichiers) a changé pendant la période. Le même réglage existe dans `config.ini` avec `progress=false`.

## Exploiter le bilan JSON

```json titre="Extrait du résumé"
{
  "acces": "visiteur",
  "fuseau": "Europe/Paris",
  "periodes": {
    "yesterday": {
      "debut": "2026-12-29T00:00:00+01:00",
      "domaines": {
        "boutique.example": {
          "requetes": 8640,
          "reussies": 8263,
          "urls": [
            {
              "url": "https://www.boutique.example/recherche",
              "requetes": 2880,
              "reussies": 2503,
              "disponibilite_pct": 86.90972222222223
            }
          ],
          "disponibilite_pct": 95.637
        }
      }
    }
  },
  "dossier": "/srv/rapports/rapport"
}
```

| Clé | Contenu |
|---|---|
| `acces` | `visiteur` sans clé, `cle_api` avec une clé |
| `periodes.yesterday`, `periodes.last_month` | La veille et le mois précédent |
| `domaines` | Une entrée par domaine. Le calcul additionne les contrôles de toutes ses URL. |
| `filtre` | Présent si un filtre est défini. Voir [Limiter le périmètre du rapport](../rapport-filtre/fr.md). |
| `echecs` | Présent si un export a échoué |

Un domaine en échec est absent de la période concernée et figure dans `echecs`.

```json titre="Export en échec"
{
  "echecs": [
    {
      "domaine": "boutique.example",
      "periode": "last_month",
      "etape": "mesures",
      "identifiant": "1a9lrXRwQs",
      "cause": "le serveur a répondu 429 (Des exports sont déjà en cours : réessayez dans un instant.)"
    }
  ]
}
```

| Code de sortie | Signification |
|---|---|
| 0 | Tous les exports ont abouti ou étaient déjà présents |
| 1 | Au moins un export a échoué, ou aucune URL n’a été lue |
| 130 | Exécution interrompue avec Ctrl+C. Les fichiers déjà terminés sont conservés. |

```bash titre="Prévenir en cas d’échec"
if ! python3 rapport_ntwrkperf.py --quiet > resume.json; then
  echo "Rapport incomplet, voir resume.json" >&2
fi
```

Pour un lancement chaque nuit, voir [Planifier un rapport avec cron](../rapport-cron/fr.md).
