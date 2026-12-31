---
description: Lancez un premier rapport, choisissez les URL à inclure et contrôlez la période couverte par les fichiers.
tache: Produire un rapport pour la direction ou un client
synonymes: [rapport mensuel, rapport de la veille, mois précédent, rapport SLA, bilan, direction, monthly report, daily report, contrat de service, reporting, preuve de disponibilité]
verifie: 2.6.11
---

Un script télécharge la disponibilité et les mesures de vos URL dans des fichiers CSV. Il fournit deux périodes terminées, la veille et le mois précédent.

## Avant de commencer

- Une machine qui peut ouvrir le site ntwrkperf, avec Python 3.8 ou plus, Windows PowerShell 5.1 ou PowerShell 7. Rien d’autre n’est à installer.
- Une clé d’API personnelle si vos domaines ne sont pas visibles sans connexion. Voir [Créer et révoquer une clé personnelle](../api-cle-personnelle/fr.md).

## Lancer un premier rapport

1. Téléchargez le script de votre choix et `config.ini` depuis la page [Rapport de disponibilité et Power BI](../rapport/fr.md#scripts). Placez-les dans le même dossier.
2. Dans `config.ini`, saisissez l’adresse du site à la ligne `url`. Voir [Configurer le fichier config.ini](../rapport-config/fr.md).
3. Lancez le script depuis ce dossier.

```bash titre="Python" onglet="Python"
python3 rapport_ntwrkperf.py
```

```powershell titre="PowerShell" onglet="PowerShell"
.\rapport_ntwrkperf.ps1
```

Les fichiers se trouvent dans le sous-dossier `rapport`, avec un dossier par domaine. Le script affiche sa progression, puis un résumé en JSON.

## Choisir le périmètre et le fuseau

| Réglage | Effet |
|---|---|
| Aucun filtre | Toutes les URL visibles avec l’accès utilisé |
| `domainIds`, `urlIds` | Seulement les domaines et les URL indiqués. Voir [Limiter le périmètre du rapport](../rapport-filtre/fr.md). |
| `timezone` | Le fuseau qui décide où commence et finit chaque jour, `Europe/Paris` par défaut |

Choisissez le fuseau avant le premier rapport et ne le changez plus. Deux rapports faits dans des fuseaux différents n’ont pas les mêmes bornes.

## Exporter la veille et le mois précédent

Chaque exécution traite les deux périodes. Elles sont terminées, donc deux personnes qui lisent le même rapport voient les mêmes chiffres.

| Période | Bornes | Usage |
|---|---|---|
| Veille | De minuit à minuit | Suivi quotidien |
| Mois précédent | Du premier au dernier jour | Rapport mensuel, contrat de service |

Le mois précédent n’est téléchargé qu’une fois. Les exécutions suivantes le conservent s’il est complet.

> [!NOTE]
> Lancez le premier rapport avant le 9 du mois. Avec la conservation par défaut, les premières mesures du mois précédent commencent ensuite à disparaître. Le script signale alors les mesures manquantes.

## Contrôler les bornes et les résultats

1. Lisez la dernière ligne de la progression. Elle doit indiquer « 0 échec ».
2. Ouvrez `disponibilite_AAAA-MM.csv` et vérifiez les colonnes `debut` et `fin`.
3. Comparez le nombre de requêtes avec la fréquence de l’URL. Une URL contrôlée chaque minute donne 1 440 contrôles par jour.
4. Comparez la disponibilité d’une URL avec celle de la liste des domaines ou de sa page, sur la même période.

Un nombre de requêtes trop faible signale des contrôles manquants, pas une panne. Voir [Couverture des mesures](../couverture/fr.md).

| Écart constaté | Explication |
|---|---|
| La disponibilité du domaine diffère de celle du site | Le résumé additionne les contrôles de toutes les URL. Le site affiche celle de la page d’accueil, si elle est définie. |
| La disponibilité d’une URL est plus élevée que sur sa page | Une maintenance a eu lieu. Le rapport la compte comme disponible, la page la compte à part. Voir [Disponibilité](../disponibilite/fr.md). |
| Les durées d’une URL changent nettement d’un rapport à l’autre | Son périmètre de mesure a peut-être changé. Comparez les colonnes `perimetre` et `perimetre_depuis`. |

## Aller plus loin

- [Comprendre les dossiers et les fichiers CSV](../rapport-fichiers/fr.md)
- [Importer les rapports dans Power BI](../rapport-powerbi/fr.md)
- Lancer le rapport chaque nuit, [sous Windows](../rapport-windows/fr.md) ou [avec cron](../rapport-cron/fr.md)
