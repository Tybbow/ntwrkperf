---
description: Téléchargez les mesures d’une URL depuis sa page et repérez le sens et l’unité de chaque colonne.
tache: Télécharger les mesures d’une URL
synonymes: [export, csv, tableur, excel, colonnes, télécharger les mesures, récupérer mes données, télécharger mes données, extraire, historique, download data, résumé par jour, precision]
verifie: 2.6.11
---

La page d’une URL propose un export CSV de ses mesures. Vous pouvez obtenir chaque contrôle ou une ligne par heure ou par jour.

## Exporter depuis la page d’une URL

1. Ouvrez la page de l’URL et descendez jusqu’au tableau des requêtes.
2. Dans « Exporter », choisissez une période.
3. Choisissez « Exporter en CSV ».

| Période | Contenu du fichier |
|---|---|
| Dernière heure, 6 h ou 24 h | Une ligne par contrôle |
| 7 jours, 30 jours | Une ligne par heure |
| Mois précédent, 12 mois | Une ligne par jour |

Pour exporter plusieurs URL à la fois, utilisez les scripts de rapport. Voir [Produire un rapport de disponibilité](../rapport-generer/fr.md).

## Colonnes du fichier

### Une ligne par contrôle

| Colonne | Contenu |
|---|---|
| `heure_utc` | Heure de début du contrôle, en UTC |
| `succes` | `true` si le contrôle a réussi |
| `code` | Code HTTP reçu, 0 sans réponse |
| `erreur` | Cause de l’échec, avec la mention `[masqué]` à la place des valeurs des paramètres d’adresse |
| `dns_ms`, `connexion_ms`, `tls_ms`, `ttfb_ms`, `download_ms` | Durée de chaque phase, en millisecondes |
| `total_ms` | Durée totale dans le périmètre de la mesure, en millisecondes |
| `taille_octets` | Taille du corps reçu |
| `ip`, `serveur_dns` | Adresse contactée et serveur DNS utilisé |
| `proxy_ms`, `via_proxy` | Durée de l’échange avec le proxy, et `true` si la requête est passée par lui |
| `redirections`, `redirections_ms` | Nombre de redirections suivies, et leur durée cumulée |
| `parcours_ms`, `requete_finale_ms` | Durée du parcours complet et de la dernière requête, quel que soit le périmètre. Les deux sont égales sans redirection. |
| `perimetre` | `path` pour le parcours complet, `final` pour la requête finale, `first_response` pour la première réponse quand les redirections ne sont pas suivies |
| `etats_phases` | Phases sans mesure complète, par exemple `dns=skipped tls=failed`. Vide si toutes ont été mesurées. |
| `phase_echec`, `etape_echec` | Phase et étape où la requête s’est arrêtée |

`etats_phases` utilise quatre valeurs, décrites dans [Une requête, phase par phase](../requete-phases/fr.md#etat-d-une-phase).

| Valeur | État de la phase |
|---|---|
| `skipped` | Non exécutée. Sa durée vaut 0 dans le fichier. |
| `interrupted` | Interrompue par le délai maximum |
| `failed` | En erreur |
| `unavailable` | Durée indisponible |

Les colonnes de `redirections` à `etape_echec` sont vides pour les mesures enregistrées avant leur ajout.

### Une ligne par heure ou par jour

| Colonne | Contenu |
|---|---|
| `heure_utc` | Début de l’heure ou du jour, en UTC |
| `requetes`, `reussies` | Nombre de contrôles, et nombre de contrôles réussis |
| `depassements` | Nombre de contrôles lents |
| `dns_ms` à `total_ms` | Durées moyennes |
| `p95_ms`, `moyenne_tronquee_ms`, `min_ms`, `max_ms` | Autres valeurs calculées sur la durée totale |
| `taille_octets`, `proxy_ms` | Taille moyenne et durée moyenne de l’échange avec le proxy |
| `exclues` | Nombre de contrôles exclus des durées, car leur périmètre ne se compare pas à celui de la ligne |
| `perimetre` | Périmètre des durées de la ligne, avec les mêmes valeurs que dans le fichier par contrôle |

Ces durées sont celles du graphique. Elles comprennent les échecs dont une durée a été mesurée, alors que les indicateurs de la page ne retiennent que les contrôles réussis. Voir [Quelles mesures entrent dans les calculs ?](../population-latences/fr.md).

Dans ce fichier, une cellule vide signifie qu’aucune durée n’est disponible ou que la phase n’a eu lieu dans aucun contrôle. Elle ne vaut pas zéro.

## Mesures brutes ou agrégats

Les fichiers par contrôle ne remontent pas au-delà de la conservation des mesures brutes, 40 jours par défaut. Les fichiers par heure et par jour utilisent les agrégats, conservés plus longtemps. Voir [Conservation des mesures et des pages reçues](../conservation/fr.md).

> [!WARNING]
> Les jours sont comptés en UTC et seuls les jours entiers sont exportés. Depuis un fuseau en avance sur UTC, comme Paris, l’export du mois précédent par jour s’arrête à l’avant-dernier jour du mois. Pour un mois complet, utilisez les [scripts de rapport](../rapport-generer/fr.md) ou l’API avec `tz=UTC`.

L’heure et le jour en cours ne figurent pas dans les agrégats exportés.

## Ouvrir le fichier dans un tableur

Le fichier est encodé en UTF-8. Les colonnes sont séparées par des virgules et les nombres utilisent un point décimal. Dans Excel, importez-le avec « Données > À partir d’un fichier texte/CSV », puis choisissez UTF-8 et la virgule.

Une apostrophe précède les textes qui commencent par `=`, `+`, `-` ou `@`. Elle empêche le tableur de les exécuter comme des formules.

## Exporter par l’API

L’appel suivant télécharge toutes les mesures de la veille, sans pagination.

```bash titre="Mesures de la veille"
curl -fsS -OJ "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/export?range=yesterday&tz=Europe/Paris"
```

Ajoutez `precision=hour` ou `precision=day` pour obtenir des agrégats. Tous les paramètres sont décrits dans [Mesures et exports](../api-ref-mesures/fr.md).
