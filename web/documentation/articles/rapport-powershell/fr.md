---
description: Lancez le script PowerShell sous Windows, suivez sa progression et repérez les exports en échec.
tache: Lancer le rapport sous Windows
synonymes: [PowerShell, rapport_ntwrkperf.ps1, Windows, ps1, progression, code de sortie, l’exécution de scripts est désactivée, execution policy, Unblock-File]
verifie: 2.6.11
---

Le script `rapport_ntwrkperf.ps1` fonctionne avec Windows PowerShell 5.1 et PowerShell 7. Il écrit les mêmes données que le [script Python](../rapport-python/fr.md).

## Prérequis et lancement

1. Téléchargez le script et `config.ini` depuis la page [Rapport de disponibilité et Power BI](../rapport/fr.md#scripts).
2. Renseignez `config.ini`. Voir [Configurer le fichier config.ini](../rapport-config/fr.md).
3. Lancez l’une des commandes suivantes.

```powershell titre="Commandes"
.\rapport_ntwrkperf.ps1                          # dossier indiqué dans config.ini
.\rapport_ntwrkperf.ps1 D:\rapports\donnees      # autre dossier
.\rapport_ntwrkperf.ps1 -Quiet                   # sans la progression
```

### Exécution de scripts désactivée

Windows peut refuser un script téléchargé. Lisez son contenu, puis autorisez-le pour cette seule exécution.

```powershell titre="Autoriser une exécution"
powershell -NoProfile -ExecutionPolicy Bypass -File .\rapport_ntwrkperf.ps1
```

Si une stratégie de groupe impose ce refus, adressez-vous à l’administrateur du poste.

## Suivre la progression

Le script affiche le domaine, l’URL et la période en cours.

```text titre="Extrait de la progression"
[07:40:10] [3/4] boutique.example — Récupération des URL…
[07:40:10]       3 URL retenues.
[07:40:10]       Hier · 29/12/2026
[07:40:10]       [3/3] Recherche — Récupération de la disponibilité…
[07:40:10]       [3/3] Recherche — 86,91 % sur 2 880 contrôles.
[07:40:10]       [3/3] Recherche — Téléchargement des mesures…
[07:40:10]       [3/3] Recherche — 2 880 mesures enregistrées en 0,0 s.
[07:40:10]       Export terminé · 3 URL · 8 640 mesures
```

`-Quiet` masque la progression. Les erreurs restent affichées.

## Lire le bilan et les erreurs

```text titre="Bilan d’une exécution"
[07:40:25] Terminé en 4,4 s · 4 domaines examinés · 4 retenus · 7 URL retenues
           8 exports créés · 0 archive conservée · 0 échec
           Domaines exportés : 4 · en échec : 0
```

Si l’export d’une URL échoue, le script affiche le domaine, la période, l’étape et la cause, puis passe au suivant.

```text titre="Export en échec"
ERREUR : boutique.example · Novembre 2026 · mesures · 1a9lrXRwQs : le serveur a répondu 429 (Des exports sont déjà en cours : réessayez dans un instant.)
```

Le domaine n’a alors aucun fichier pour cette période. Relancez le script, il ne refait que ce qui manque pour le mois.

| Code de sortie | Signification |
|---|---|
| 0 | Tous les exports ont abouti ou étaient déjà présents |
| 1 | Au moins un export a échoué, ou aucune URL n’a été lue |

```powershell titre="Tester le résultat"
.\rapport_ntwrkperf.ps1 -Quiet > resume.json
if ($LASTEXITCODE -ne 0) { Write-Warning "Rapport incomplet, voir resume.json" }
```

> [!NOTE]
> Avec Windows PowerShell 5.1, `>` écrit `resume.json` en UTF-16. Si un autre programme lit ce fichier, remplacez `>` par `| Out-File resume.json -Encoding utf8`.

Pour un lancement chaque nuit, voir [Planifier un rapport sous Windows](../rapport-windows/fr.md).
