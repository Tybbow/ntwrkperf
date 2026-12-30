---
description: Lancez le rapport chaque nuit sous Linux avec des chemins absolus et gardez une trace des erreurs.
tache: Automatiser le rapport sous Linux
synonymes: [cron, crontab, Linux, tâche planifiée, automatiser un rapport, tous les jours, scheduled report, erreurs.log]
verifie: 2.6.11
---

Une ligne dans `cron` suffit pour produire le rapport chaque nuit. Vérifiez d’abord que le script fonctionne à la main. Voir [Exécuter le rapport avec Python](../rapport-python/fr.md).

## Chemins absolus et environnement

`cron` utilise un environnement réduit et un autre dossier de départ que votre terminal. Écrivez donc le chemin complet de Python, du script et des fichiers de sortie.

Le script trouve `config.ini` dans son propre dossier. Il n’a besoin d’aucune variable d’environnement.

Créez un compte dédié, propriétaire du dossier, et réservez-lui la lecture de `config.ini`.

## Planification et fuseau

Ouvrez la table du compte avec `crontab -e`, puis ajoutez cette ligne.

```bash titre="Chaque nuit à 0 h 15"
15 0 * * *  /usr/bin/python3 /srv/rapports/rapport_ntwrkperf.py --quiet > /srv/rapports/resume.json 2>> /srv/rapports/erreurs.log
```

Deux fuseaux interviennent.

| Fuseau | Effet |
|---|---|
| Celui de la machine | Décide de l’heure de lancement |
| Celui de `config.ini` | Décide des bornes de la veille et du mois |

Lancez le script après minuit dans le fuseau de `config.ini`. Sur une machine réglée en UTC, 0 h 15 correspond à 1 h 15 ou 2 h 15 à Paris, ce qui convient.

Si la date change pendant l’exécution, le script s’arrête avec le message « la période a changé pendant l’exécution ». Prévoyez quelques minutes après minuit.

## Conserver les erreurs

Avec la ligne précédente, `resume.json` contient le dernier résumé et `erreurs.log` accumule les erreurs. Chaque message commence par l’heure, sans la date.

Pour être prévenu d’un échec, testez le code de sortie dans un petit script.

```bash titre="/srv/rapports/lancer.sh"
#!/bin/sh
cd /srv/rapports || exit 1
if ! /usr/bin/python3 rapport_ntwrkperf.py --quiet > resume.json 2> erreurs.log; then
  mail -s "Rapport ntwrkperf incomplet" exploitation@entreprise.example < erreurs.log
fi
```

Ici, `erreurs.log` ne garde que les erreurs de la dernière exécution. L’exemple suppose qu’une commande `mail` est configurée sur la machine.

## Vérifier le résultat

Le lendemain, vérifiez que chaque dossier de domaine contient un fichier `manifeste_` à la date de la veille. En cas d’échec, voir [Archiver les exports et reprendre après un échec](../rapport-reprise/fr.md).
