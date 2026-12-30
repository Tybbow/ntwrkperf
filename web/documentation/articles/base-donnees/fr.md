---
description: Ajustez la mémoire de PostgreSQL au nombre d’URL, suivez la place occupée par les mesures et réduisez-la si le disque se remplit.
tache: Donner plus de mémoire à la base ou libérer de l’espace
synonymes: [PostgreSQL, DB_MEMORY, shared_buffers, tables, lenteur des pages, taille de la base, espace disque, disque plein, partitions, work_mem, database size]
verifie: 2.6.11
---

ntwrkperf enregistre ses mesures dans PostgreSQL. La mémoire de la base influence la vitesse d’affichage des longues périodes. La place occupée sur le disque dépend surtout des mesures brutes.

## Changer la mémoire

PostgreSQL dispose de 1 Go par défaut. Augmentez cette valeur si les pages sur 7 ou 30 jours deviennent lentes avec beaucoup d’URL.

1. Dans le fichier `.env`, modifiez `DB_MEMORY`.

   ```ini
   DB_MEMORY=2g
   ```

2. Relancez la base.

   ```bash
   docker compose up -d db
   ```

3. Vérifiez les réglages retenus.

   ```bash
   docker compose logs db | grep tune.sh
   ```

La dernière ligne doit mentionner la nouvelle mémoire.

```text titre="Résultat"
tune.sh : 2048 Mo -> shared_buffers=512MB effective_cache_size=1433MB work_mem=20MB maintenance_work_mem=128MB
```

La base est indisponible pendant quelques secondes. Les contrôles terminés à ce moment ne peuvent pas être enregistrés.

## Réglages calculés

PostgreSQL ne tient pas compte de la mémoire accordée à son conteneur. Au démarrage, le script `db/tune.sh` la lit et calcule les réglages.

| Paramètre | Calcul | Rôle |
|---|---|---|
| `shared_buffers` | 25 % de la mémoire | Cache de PostgreSQL |
| `effective_cache_size` | 70 % de la mémoire | Estimation du cache total, utilisée pour choisir la façon d’exécuter une requête |
| `work_mem` | 40 % de la mémoire divisés par 40, entre 4 et 64 Mo | Mémoire d’un tri, utile aux calculs de p95 |
| `maintenance_work_mem` | 1/16 de la mémoire, entre 32 et 512 Mo | Entretien des tables et création des index |
| `max_connections` | 40 | Connexions de l’API et du service de collecte, avec une réserve |

| `DB_MEMORY` | `shared_buffers` | `work_mem` |
|---|---|---|
| `512m` | 128 Mo | 5 Mo |
| `1g` | 256 Mo | 10 Mo |
| `2g` | 512 Mo | 20 Mo |
| `4g` | 1 024 Mo | 40 Mo |

Le script règle aussi `random_page_cost` et `effective_io_concurrency` pour un disque SSD, et active la compression du journal de transactions.

## Taille des tables

Ouvrez « Paramètres > Données > Base de données ». La page affiche la taille de la base, le nombre de mesures et la liste des tables par taille.

| Table | Contenu | Ce qui la fait grandir |
|---|---|---|
| `checks` | Mesures brutes, réparties en une partition par jour | Le nombre d’URL, leur fréquence et la durée de conservation |
| `check_traces` | Pages reçues | Les échecs, et l’option « Garder la page de chaque requête » |
| `checks_hourly`, `checks_daily` | Agrégats par heure et par jour | Le nombre d’URL et la durée de conservation |
| `incidents` | Incidents, conservés sans limite | Le nombre d’incidents |
| `platform_samples` | Relevés de la page Santé, conservés 14 jours | Rien, leur nombre est stable |

Une mesure brute occupe environ 300 octets, index compris. Pour 100 URL contrôlées chaque minute, comptez 43 Mo par jour et 1,7 Go pour 40 jours.

## Réduire la place occupée

Dans l’ordre, du plus simple au plus contraignant :

1. Désactivez « Garder la page de chaque requête » sur les URL qui n’en ont plus besoin.
2. Raccourcissez la conservation des mesures brutes. Voir [Conservation des mesures et des pages reçues](../conservation/fr.md).
3. Espacez les contrôles des URL les moins importantes.

La purge supprime chaque heure les partitions dont toutes les mesures ont expiré. L’espace est rendu au disque sans autre opération.

> [!WARNING]
> Ne supprimez pas de lignes directement dans la base. Les agrégats, les incidents et les mesures ne seraient plus cohérents.
