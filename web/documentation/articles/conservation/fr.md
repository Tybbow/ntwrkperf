---
description: Choisissez combien de temps ntwrkperf garde les mesures et les pages reçues, et vérifiez l’effet sur les statistiques.
tache: Régler la durée de conservation des données
synonymes: [conservation des données, rétention, purge, 40 jours, durée, espace disque, pages gardées, combien de temps, historique conservé, data retention, how long, cumuls d’une heure, cumuls d’un jour, supprimer les anciennes mesures]
verifie: 2.6.11
---

ntwrkperf conserve chaque mesure pendant une durée limitée, puis garde des agrégats plus légers. Vous réglez chaque durée dans l’administration.

## Trois niveaux de mesures

| Niveau | Par défaut | Contenu |
|---|---|---|
| Mesures brutes | 40 jours | Une ligne par contrôle, avec ses phases, son code, son erreur et son adresse IP |
| Agrégats par heure | 183 jours | Une ligne par URL et par heure |
| Agrégats par jour | Sans limite | Une ligne par URL et par jour |

Chaque agrégat contient le nombre de contrôles, les moyennes par phase, le p95, le minimum et le maximum. Il est calculé avant la suppression des mesures brutes.

Les 40 jours par défaut permettent d’exporter le mois précédent en entier jusqu’au 9 du mois environ. Les incidents sont conservés sans limite.

## Changer une durée

1. Ouvrez « Paramètres > Données > Base de données ».
2. Dans « Conservation », modifiez les mesures brutes, les cumuls d’une heure ou les cumuls d’un jour. Le mot « cumuls » désigne les agrégats.
3. Enregistrez.

| Réglage | Règle |
|---|---|
| Mesures brutes | 2 jours au moins |
| Cumuls d’une heure | Au moins la durée des mesures brutes. La valeur 0 les désactive. |
| Cumuls d’un jour | Au moins la durée des cumuls d’une heure. La valeur 0 les garde sans limite. |

> [!WARNING]
> Raccourcir une durée supprime les données plus anciennes à la prochaine purge, qui a lieu chaque heure. Cette suppression est définitive. Exportez d’abord ce dont vous avez besoin.

Prolonger une durée ne récupère pas les mesures déjà supprimées. L’espace nécessaire est expliqué dans [Stockage et ressources PostgreSQL](../base-donnees/fr.md).

## Pages reçues

La page renvoyée par le serveur est conservée après un échec ou une maintenance détectée. Elle aide à comprendre ce que le serveur a répondu.

| Contrôle | Page conservée | Durée |
|---|---|---|
| En échec, ou en maintenance détectée | Toujours, si une réponse a été reçue | Autant que la mesure brute |
| Réussi | Seulement avec « Garder la page de chaque requête » | 48 heures par défaut |

La durée des contrôles réussis se règle dans « Paramètres > Données > Pages gardées », de 1 à 720 heures. Seul le premier Mio de chaque page est conservé, compressé.

> [!WARNING]
> En mode Public ou Interne, toute personne qui ouvre le site peut lire les pages conservées. Seules des valeurs d’en-têtes sont masquées, comme les cookies et les jetons. N’activez pas cette option pour une réponse qui contient des données privées.

## Effets sur les périodes longues

Quand les mesures brutes d’une période ont été supprimées, ntwrkperf utilise les agrégats.

| Indicateur | Avec les agrégats |
|---|---|
| Disponibilité, minimum, maximum | Exacts sur les intervalles couverts |
| p95 | Estimé, précédé du signe « ≈ » |
| Médiane, p99, filtre par code HTTP | Non disponibles |
| Liste des requêtes, erreurs, codes reçus | Non disponibles |

Voir [Agrégats et valeurs estimées](../agregats/fr.md).

Pour garder le détail d’un mois plus longtemps que la base, archivez les fichiers du rapport. Voir [Archiver les exports et reprendre après un échec](../rapport-reprise/fr.md).
