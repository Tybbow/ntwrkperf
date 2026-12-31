---
description: Référence des appels qui listent les incidents d’URL et de groupes, avec leurs filtres par état, domaine et période.
tache: Lister les incidents avec l’API
synonymes: [incidents, status, open, resolved, kind, closed_reason, group_id, monitor_id, API incidents]
verifie: 2.6.11
---

Un incident s’ouvre et se ferme selon les règles d’[Ouverture et fermeture d’un incident](../incident-cycle/fr.md).

```operation
get-api-incidents
```

L’appel renvoie les incidents des URL, du plus récent au plus ancien.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `status` | texte | tous les incidents | `open` pour les incidents en cours, `resolved` pour les incidents terminés |
| `monitor_id` | identifiant | toutes les URL | Limite la liste à une URL |
| `domain_id` | identifiant | tous les domaines | Limite la liste à un domaine |
| `range`, `tz` | texte | aucune limite, `UTC` | Garde les incidents actifs pendant la [période](../api-periodes/fr.md#valeurs-de-range), même s’ils ont commencé avant |
| `limit` | nombre de 1 à 1 000 | `100` | Nombre d’incidents renvoyés |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/incidents?status=resolved&range=7d&limit=50"
```

```json titre="Réponse"
[
  {
    "id": "C3vK9sPx7d",
    "monitor_id": "FuKP7dPweQ",
    "monitor_name": "Tarifs",
    "url": "https://boutique.example/tarifs",
    "domain": "boutique.example",
    "domain_id": "FAz5q3b9Sx",
    "started_at": "2026-12-27T03:02:07Z",
    "resolved_at": "2026-12-27T03:12:07Z",
    "last_error": "statut 503",
    "kind": "down"
  }
]
```

| Champ | Signification |
|---|---|
| `kind` | `down` pour une panne, `slow` pour une lenteur |
| `resolved_at` | Fin de l’incident, ou `null` s’il est en cours |
| `last_error` | Dernière erreur relevée pendant l’incident |
| `closed_reason` | `scope_changed` si le suivi d’une lenteur s’est arrêté après un changement du périmètre de la mesure, sans retour à la normale constaté. Absent sinon. Voir [Suivi interrompu](../incident-cycle/fr.md#suivi-interrompu). |

Une valeur inconnue dans `status` renvoie tous les incidents. Un identifiant mal écrit dans `monitor_id` ou `domain_id` donne une erreur 400. La liste n’a pas de page suivante. Pour remonter plus loin, augmentez `limit` ou limitez la liste à un domaine.

```operation
get-api-groups-incidents
```

L’appel renvoie les incidents ouverts par les règles d’un groupe, du plus récent au plus ancien.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `status` | texte | tous les incidents | `open` ou `resolved` |
| `group_id` | identifiant | tous les groupes | Limite la liste à un groupe |
| `range`, `tz` | texte | aucune limite, `UTC` | Garde les incidents actifs pendant la période |
| `limit` | nombre de 1 à 1 000 | `100` | Nombre d’incidents renvoyés |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/groups/incidents?range=30d"
```

```json titre="Réponse"
[
  {
    "id": "Gw5jR1uMe6",
    "group_id": "1a9lrXRwQs",
    "group_name": "Production",
    "kind": "down",
    "started_at": "2026-12-27T03:02:07Z",
    "resolved_at": "2026-12-27T03:12:07Z",
    "detail": "1 domaine sur 2 : boutique.example"
  }
]
```

`detail` compte et nomme les domaines et les sous-groupes à l’origine de l’incident. `closed_reason` a le même sens que pour une URL. Un groupe n’a d’incident que si ses [alertes](../regles-et-ou/fr.md) sont activées.
