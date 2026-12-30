---
description: Référence des appels qui planifient, modifient, suspendent et terminent les maintenances d’une URL.
tache: Planifier une maintenance avec l’API
synonymes: [maintenance, preview, occurrences, request_key, suspend, resume, stop, rule, duration_minutes, API maintenances]
verifie: 2.6.11
---

[Planifier une maintenance](../maintenance-planifier/fr.md) explique les mêmes réglages dans l’interface.

Une programmation, ponctuelle ou récurrente, s’appelle une série dans l’API. Chaque date où elle a lieu est une occurrence. Les tableaux [Champs d’une programmation](#champs-d-une-programmation) et [Règle de répétition](#regle-de-repetition) décrivent les données à envoyer.

```operation
get-api-monitors-id-maintenance
```

L’appel renvoie les programmations de l’URL, les prochaines occurrences et l’historique.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `before`, `before_id` | date et identifiant | début de l’historique | Page suivante de l’historique, avec les valeurs de `history_next` |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse, extrait"
{
  "planned": null,
  "active": [],
  "upcoming": [
    {
      "series_id": "Hk2bY6tQf9",
      "original_start": "2027-03-02T21:00:00Z",
      "starts_at": "2027-03-02T21:00:00Z",
      "ends_at": "2027-03-02T22:00:00Z",
      "mode": "suspend",
      "name": "Mise à jour du serveur",
      "status": "planned"
    }
  ],
  "series": [
    {
      "id": "Hk2bY6tQf9",
      "name": "Mise à jour du serveur",
      "mode": "suspend",
      "timezone": "Europe/Paris",
      "rule": {"kind": "weekly", "date": "2027-03-01", "time": "22:00", "duration_minutes": 60, "weekdays": [2]}
    }
  ],
  "history": [],
  "history_next": null
}
```

| Champ | Signification |
|---|---|
| `planned` | Plage en cours appliquée à l’URL, ou `null` |
| `active` | Occurrences en cours |
| `upcoming` | Cinq prochaines occurrences, toutes programmations confondues |
| `history` | Occurrences passées, par pages de 20, avec le nombre de contrôles (`checks`) et d’échecs (`failures`) |
| `history_next` | Valeurs à envoyer pour lire la page suivante, ou `null` à la dernière page |

```operation
get-api-maintenance-next
```

L’appel renvoie la prochaine plage de chaque URL qui en a une, sous la forme d’un objet dont les clés sont les identifiants des URL.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/maintenance/next" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "7ZUayEpVtQ": {
    "from": "2027-03-02T21:00:00Z",
    "to": "2027-03-02T22:00:00Z",
    "mode": "suspend"
  }
}
```

```operation
post-api-monitors-id-maintenance-preview
```

L’appel calcule les cinq prochaines dates d’une programmation sans rien enregistrer. Il accepte les mêmes champs que [Planifier une maintenance](#post-api-monitors-id-maintenance), et `replaces` pour désigner la série que vous modifiez.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/preview" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"timezone": "Europe/Paris", "rule": {"kind": "weekly", "date": "2027-03-01", "time": "22:00", "duration_minutes": 60, "weekdays": [2]}}'
```

```json titre="Réponse, extrait"
{
  "duration_minutes": 60,
  "slots": [
    {"date": "2027-03-02", "start": "2027-03-02T21:00:00Z", "end": "2027-03-02T22:00:00Z", "offset": "+01:00"}
  ],
  "overlaps": []
}
```

`overlaps` liste les plages déjà prévues au même moment. Un élément de `slots` avec le champ `skipped` désigne une date sans occurrence, parce que l’heure (`missing_hour`) ou le jour (`missing_day`) n’existe pas.

```operation
post-api-monitors-id-maintenance
```

L’appel crée une programmation. Remplacez les dates de l’exemple par des dates à venir.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{
    "name": "Mise à jour du serveur",
    "mode": "suspend",
    "timezone": "Europe/Paris",
    "rule": {"kind": "weekly", "date": "2027-03-01", "time": "22:00", "duration_minutes": 60, "weekdays": [2]},
    "request_key": "mise-a-jour-2027"
  }'
```

```json titre="Réponse, extrait"
{
  "id": "Hk2bY6tQf9",
  "monitor_id": "7ZUayEpVtQ",
  "name": "Mise à jour du serveur",
  "mode": "suspend",
  "timezone": "Europe/Paris",
  "rule": {"kind": "weekly", "date": "2027-03-01", "time": "22:00", "duration_minutes": 60, "weekdays": [2]},
  "created_at": "2026-12-30T08:20:00Z"
}
```

L’API répond 400 si un champ est refusé, par exemple `une série ne peut pas commencer dans le passé` ou `fuseau horaire inconnu`.

> [!NOTE]
> Envoyez toujours `request_key`. Un second appel avec la même clé renvoie la programmation déjà créée. Sans cette clé, relancer l’appel après une coupure peut créer une seconde programmation.

```operation
patch-api-monitors-id-maintenance-series
```

L’appel remplace une série à partir d’une date. La série d’origine s’arrête à `from` et une nouvelle série commence, avec son propre identifiant. Les occurrences déjà commencées ne changent pas.

Envoyez tous les [champs de la programmation](#champs-d-une-programmation), y compris `request_key`, et la date `from`.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `from` | date et heure | obligatoire | Début de la première occurrence à remplacer |

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{
    "from": "2027-03-16T21:00:00Z",
    "name": "Mise à jour du serveur",
    "mode": "suspend",
    "timezone": "Europe/Paris",
    "rule": {"kind": "weekly", "date": "2027-03-16", "time": "23:00", "duration_minutes": 60, "weekdays": [2]},
    "request_key": "mise-a-jour-2027-23h"
  }'
```

La réponse contient la nouvelle série. L’API répond 409 si `from` est passé.

```operation
patch-api-monitors-id-maintenance-series-occurrences-start
```

L’appel change une seule occurrence. `{start}` est son début d’origine, le champ `original_start`, écrit en secondes depuis le 1er janvier 1970. Avec GNU date, `date -d "2027-03-02T21:00:00Z" +%s` donne cette valeur.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `skip` | booléen | `false` | `true` ignore l’occurrence, sans autre champ à envoyer |

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9/occurrences/1804021200" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"skip": true}' -w "%{http_code}\n"
```

Pour déplacer l’occurrence, envoyez à la place les [champs de la programmation](#champs-d-une-programmation) avec la nouvelle date. Le code 204 confirme le changement. L’API répond 404 si l’occurrence n’existe pas et 409 si elle a commencé.

```operation
post-api-monitors-id-maintenance-series-suspend
```

L’appel suspend une série. Ses prochaines occurrences n’ont pas lieu tant qu’elle n’est pas reprise. L’intervention en cours continue.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9/suspend" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204 confirme la suspension. Suspendre une série déjà suspendue ne change rien.

```operation
post-api-monitors-id-maintenance-series-resume
```

L’appel reprend une série suspendue. Les occurrences tombées pendant la suspension restent ignorées.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9/resume" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

```operation
post-api-monitors-id-maintenance-series-stop
```

L’appel termine l’intervention en cours sans attendre la fin de la plage. Les contrôles et les alertes reprennent. L’historique garde l’heure de fin prévue et l’heure réelle.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9/stop" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204 confirme l’arrêt. L’API répond 409 avec `aucune intervention en cours` si aucune plage de cette série n’est commencée.

```operation
delete-api-monitors-id-maintenance-series
```

L’appel annule les occurrences à venir. L’historique et l’intervention en cours restent en place.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `from` | date et heure | maintenant | Première occurrence annulée, pour garder celles qui la précèdent |

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/maintenance/Hk2bY6tQf9" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204 confirme l’annulation. L’API répond 409 si `from` est passé ou illisible.

## Champs d’une programmation

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `name` | texte de 120 caractères au plus | obligatoire | Nom de l’intervention, jamais publié |
| `note` | texte de 2 000 caractères au plus | vide | Commentaire interne |
| `mode` | texte | `observe` | `observe` continue les contrôles sans alerte, `suspend` les arrête |
| `timezone` | nom IANA | obligatoire | Fuseau horaire des heures de `rule` |
| `rule` | objet | obligatoire | [Règle de répétition](#regle-de-repetition) |
| `immediate` | booléen | `false` | Commence maintenant une maintenance ponctuelle, sans date de début |
| `end_date`, `end_time` | texte | aucune | Date et heure de fin, à la place de `rule.duration_minutes` |
| `request_key` | texte de 64 caractères au plus | aucune | Clé choisie par le script pour éviter un doublon |

## Règle de répétition

| Champ | Type | Rôle |
|---|---|---|
| `kind` | texte | `once`, `daily`, `weekly` ou `monthly` |
| `date` | `AAAA-MM-JJ` | Jour de la plage, ou premier jour possible d’une série |
| `time` | `HH:MM` | Heure locale de début |
| `duration_minutes` | nombre | Durée, de 1 minute à 31 jours (44 640 minutes) |
| `weekdays` | liste | Jours d’une série hebdomadaire, de 1 (lundi) à 7 (dimanche) |
| `day` | nombre de 1 à 31 | Jour du mois d’une série mensuelle |
| `rank`, `weekday` | nombres | Autre choix pour une série mensuelle, le rang (1 à 4, ou -1 pour le dernier) et le jour de la semaine |
| `until` | `AAAA-MM-JJ` | Dernière date possible |
| `count` | nombre de 1 à 1 000 | Nombre d’occurrences, à la place de `until` |

Sans `until` ni `count`, la série n’a pas de fin.
