---
description: Retrouvez le fichier d’un domaine et d’une période, et reliez la disponibilité aux mesures de chaque URL.
tache: Comprendre les fichiers du rapport
synonymes: [manifeste, colonnes, url_id, domaine_id, disponibilite.csv, mesures.csv, un dossier par domaine, CSV columns, manifest, dossier.json, urls.csv, layout flat]
verifie: 2.6.11
---

Le rapport contient un dossier par domaine, avec deux fichiers CSV et un manifeste par période. La date figure dans le nom de chaque fichier.

## Repérer le dossier du domaine

```text titre="Contenu du dossier"
rapport/
├── urls.csv                             toutes les URL de la dernière exécution
├── boutique.example/
│   ├── dossier.json                     rattache le dossier à son domaine
│   ├── disponibilite_2026-12-29.csv     la veille
│   ├── mesures_2026-12-29.csv
│   ├── manifeste_2026-12-29.json
│   ├── disponibilite_2026-11.csv        le mois précédent
│   ├── mesures_2026-11.csv
│   └── manifeste_2026-11.json
└── intranet.example/
    └── …
```

Un nom avec un jour, comme `2026-12-29`, désigne la veille. Un nom avec un mois, comme `2026-11`, désigne un mois entier.

Si deux domaines portent le même nom dans deux espaces, l’identifiant est ajouté au nom du dossier.

## Associer disponibilité et mesures

| Fichier | Contenu |
|---|---|
| `urls.csv` | Une ligne par URL, avec son domaine, son nom et son adresse |
| `disponibilite_….csv` | Une ligne par URL, avec les totaux et les moyennes de la période |
| `mesures_….csv` | Une ligne par contrôle |
| `manifeste_….json` | La période, les URL, le nombre de lignes et l’empreinte des deux fichiers |

Le manifeste est écrit en dernier. Sa présence confirme que les deux fichiers CSV sont complets. Si `complet` vaut `false`, une partie des mesures avait déjà été supprimée du serveur.

## Identifier les clés et les unités

`domaine_id` et `url_id` relient les trois fichiers. Traitez-les comme du texte de 10 caractères, pas comme des nombres.

| Colonnes de `disponibilite` | Contenu |
|---|---|
| `debut`, `fin` | Bornes de la période, avec le décalage du fuseau |
| `requetes`, `reussies` | Nombre de contrôles, et nombre de contrôles comptés comme disponibles |
| `disponibilite_pct` | `reussies` ÷ `requetes` × 100 |
| `dns_ms`, `connexion_ms`, `tls_ms`, `ttfb_ms`, `download_ms` | Moyenne de chaque phase, en millisecondes |
| `total_moyen_ms`, `total_p95_ms`, `total_max_ms` | Durée totale moyenne, p95 et maximum |
| `page_accueil` | `True` si l’URL est la page d’accueil du domaine |
| `exclues` | Nombre de contrôles exclus des durées après un changement du périmètre de la mesure |
| `perimetre` | Périmètre des durées, `path`, `final` ou `first_response` |
| `perimetre_depuis` | Date du dernier changement de périmètre pendant la période. Vide sans changement. |

Les colonnes de `mesures` sont celles de l’export par contrôle, précédées de `domaine_id` et `url_id`. Voir [Exporter les mesures en CSV](../export-csv/fr.md).

```csv titre="Extrait de mesures_2026-12-29.csv"
domaine_id,url_id,heure_utc,succes,code,erreur,dns_ms,connexion_ms,tls_ms,ttfb_ms,download_ms,total_ms,taille_octets,ip,serveur_dns,proxy_ms,via_proxy,redirections,redirections_ms,parcours_ms,requete_finale_ms,perimetre,etats_phases,phase_echec,etape_echec
FAz5q3b9Sx,1a9lrXRwQs,2026-12-28T23:03:37.966079Z,false,503,statut 503,3.531,0.072,2.15,120.513,0.1,126.539,102,192.0.2.10,192.0.2.53,0,false,0,,126.539,126.539,first_response,,,
```

L’heure des mesures est en UTC. Dans cet exemple, la première heure du 29 décembre à Paris apparaît à la date du 28.

Les fichiers sont en UTF-8 avec BOM, avec une virgule comme séparateur et un point décimal. Une cellule vide signifie qu’aucune mesure n’est disponible.

De nouvelles colonnes peuvent s’ajouter à la fin d’un fichier lors d’une mise à jour de ntwrkperf. L’ordre des autres ne change pas. Les fichiers déjà écrits gardent leurs colonnes d’origine.

## Changement de périmètre dans les fichiers

Si le périmètre de la mesure change pendant la période, les durées de `disponibilite` portent sur les contrôles comparables au dernier. Le script l’annonce par une ligne « ATTENTION ».

`mesures` contient tous les contrôles, avec leur périmètre. Filtrez la colonne `perimetre` avant de calculer une durée, ou utilisez `parcours_ms` et `requete_finale_ms`, qui gardent le même sens pour toutes les URL. Voir [Suivre les redirections HTTP](../redirections-http/fr.md).

## Maintenances dans les fichiers

Les fichiers n’ont pas de colonne pour les maintenances.

| Cas | `disponibilite` | `mesures` |
|---|---|---|
| Page de maintenance reconnue | Comptée dans `reussies`, exclue des durées | `succes` vaut `true` |
| Échec pendant une maintenance planifiée | Compté dans `reussies` | `succes` vaut `false` |

Un taux ou un p95 recalculé à partir de `mesures` peut donc différer de `disponibilite`. Utilisez `disponibilite` pour les chiffres officiels et `mesures` pour analyser un écart.

## Fichiers communs des versions précédentes

Avec `layout=flat`, le script écrit des fichiers communs à tous les domaines, à la racine du dossier. Ce format sert aux requêtes Power BI déjà construites. Passer d’un format à l’autre ne déplace et ne supprime aucun fichier.
