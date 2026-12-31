---
description: Chargez les fichiers du rapport dans Power BI sans compter deux fois les mêmes contrôles.
tache: Construire un rapport Power BI
synonymes: [Power BI, export Power BI, exporter vers Power BI, Power Query, DAX, relations, tableau de bord Power BI, load into Power BI, importer des données dans Power BI, modèle de données]
verifie: 2.6.11
---

Power BI lit le dossier produit par les scripts de rapport. Le modèle suivant est un point de départ, à adapter à vos besoins.

Produisez d’abord un rapport. Voir [Produire un rapport de disponibilité](../rapport-generer/fr.md).

## Charger les dossiers

1. Dans Power BI Desktop, choisissez « Obtenir les données », puis « Dossier ». Sélectionnez le dossier `rapport`. Les sous-dossiers sont lus aussi.
2. Créez une table `urls` à partir du seul fichier `urls.csv`.
3. Créez une table `disponibilite`. Filtrez l’extension sur `.csv` et le nom sur le préfixe `disponibilite_`.
4. Créez une table `mesures` de la même façon, avec le préfixe `mesures_`.
5. Dans les deux dernières tables, écartez les chemins qui contiennent `_secours`.
6. Gardez les jours ou les mois, jamais les deux dans la même table.
7. Au moment de combiner les fichiers, choisissez un fichier récent comme exemple. Les plus anciens peuvent avoir moins de colonnes, et Power BI ignore celles que l’exemple ne contient pas.

> [!WARNING]
> `mesures_2026-11-15.csv` et `mesures_2026-11.csv` contiennent les mêmes contrôles. Les réunir compterait deux fois le 15 novembre. Le nom d’un fichier mensuel compte trois caractères de moins.

Si d’anciens fichiers communs sont encore à la racine du dossier, écartez-les aussi.

## Définir les types et les relations

Dans Power Query, choisissez les types suivants.

| Colonnes | Type |
|---|---|
| `domaine_id`, `url_id`, `perimetre`, `etats_phases`, `phase_echec` | Texte |
| `succes`, `page_accueil`, `via_proxy` | Vrai/Faux |
| `heure_utc`, `debut`, `fin`, `perimetre_depuis` | Date/Heure/Fuseau horaire |
| `redirections`, `etape_echec`, `exclues` | Nombre entier |
| Durées et pourcentages | Nombre décimal, avec les paramètres régionaux « Anglais (États-Unis) » |

Sans ces paramètres régionaux, Power BI en français peut mal lire les décimales, écrites avec un point.

Reliez ensuite `urls[url_id]` à `disponibilite[url_id]` et à `mesures[url_id]`, avec une relation un à plusieurs. Utilisez `urls[domaine]` pour regrouper par domaine, ou `urls[domaine_id]` si deux domaines portent le même nom.

## Créer les premières mesures

```dax titre="Mesures DAX"
Disponibilité = DIVIDE(SUM(disponibilite[reussies]), SUM(disponibilite[requetes]))

Requêtes en échec = CALCULATE(COUNTROWS(mesures), mesures[succes] = FALSE())

p95 total (ms) = CALCULATE(PERCENTILE.INC(mesures[total_ms], 0.95), mesures[succes] = TRUE())
```

`PERCENTILE.INC` utilise la même méthode de calcul que ntwrkperf. Ne calculez pas la moyenne des p95 de plusieurs jours, car elle ne donne pas le p95 de la période. Voir [Comprendre le p95](../p95/fr.md).

`total_ms` dépend du périmètre de chaque URL. Pour comparer des URL qui suivent des redirections, remplacez-la par `parcours_ms`, la durée du parcours complet, ou par `requete_finale_ms`, celle de la dernière requête. Ces deux colonnes sont vides pour les mesures enregistrées avant leur ajout.

> [!NOTE]
> Si une URL a été en maintenance, ces mesures peuvent différer du site. Voir [Comprendre les dossiers et les fichiers CSV](../rapport-fichiers/fr.md#maintenances-dans-les-fichiers).

## Organiser le rapport

| Page | Contenu |
|---|---|
| Synthèse | Disponibilité, p95, nombre d’échecs et domaines sous l’objectif |
| Disponibilité | Une barre par domaine et une ligne par jour |
| Performances | Durée de chaque phase, en barres empilées par URL, et part de `redirections_ms` dans `parcours_ms` |
| Échecs | Codes HTTP et erreurs les plus fréquents, par domaine et par heure |
| Détail d’une URL | Mesures et p95 de l’URL, ouverts depuis les autres pages |

## Vérifier les totaux et actualiser

1. Comparez le nombre de lignes de `mesures` pour une période avec la somme de la colonne `requetes` de `disponibilite`. Les deux doivent être égaux, sauf si le manifeste indique `complet` à `false`.
2. Comparez la disponibilité d’une URL avec celle du site.
3. Actualisez le modèle après une nouvelle exécution du script.

Pour une actualisation automatique, placez le dossier dans SharePoint ou OneDrive, ou installez une passerelle de données.

## Limiter le volume

Une URL contrôlée chaque minute produit 1 440 lignes par jour, soit environ 43 200 par mois. Pour 100 URL, comptez 4,3 millions de lignes par mois. Si l’actualisation devient trop lente, limitez la table `mesures` aux jours récents ou utilisez des [agrégats par heure](../export-csv/fr.md).
