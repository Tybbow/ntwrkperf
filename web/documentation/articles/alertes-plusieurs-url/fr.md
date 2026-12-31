---
description: Activez ou coupez en une fois les alertes de panne et de lenteur de toutes les URL affichées dans la liste.
tache: Activer ou couper les alertes de plusieurs URL
synonymes: [bulk, actions en masse, en lot, panne, lenteur, tout cocher, trop d’alertes, couper les alertes, désactiver les notifications, mute alerts, too many alerts]
verifie: 2.6.11
---

Réglez les alertes de plusieurs URL depuis l’en-tête de la liste « URL surveillées ». L’action s’applique à toutes les URL du site que la recherche et le filtre retiennent.

## Filtrer la liste

1. Dans l’administration, ouvrez « URL surveillées ».
2. Saisissez un nom, une adresse ou un domaine dans « Rechercher une URL ou un domaine ».
3. Au besoin, choisissez aussi un état, comme « En échec » ou « Lentes ».

La phrase au-dessus du tableau indique combien d’URL seront modifiées. Ce nombre comprend les URL des pages suivantes de la liste. Il ne comprend pas les URL des espaces : leurs alertes décident des e-mails que reçoivent leurs membres, et elles se règlent une par une. La phrase indique alors combien d’URL sont dans ce cas.

> [!WARNING]
> Sans recherche ni filtre, l’action porte sur toutes les URL du site.

## Cocher « Panne » ou « Lenteur » en tête de liste

| Case d’en-tête | Signification |
|---|---|
| Vide | Aucune URL affichée n’a cette alerte. |
| Tiret | Certaines URL l’ont, d’autres non. |
| Cochée | Toutes l’ont. |

Cochez la case pour activer l’alerte sur toutes les URL retenues, ou décochez-la pour la couper. Le changement est enregistré aussitôt et le service de collecte l’applique en une dizaine de secondes. Les cases de chaque ligne modifient une seule URL.

## Effet sur les incidents

Couper une alerte n’arrête pas les contrôles. L’état et la disponibilité de l’URL restent calculés.

| Alertes de l’URL | Pannes | Lenteurs |
|---|---|---|
| Panne et Lenteur | Incident et alerte | Incident et alerte |
| Panne seule | Incident et alerte | Incident si un seuil est dépassé, sans alerte |
| Lenteur seule | Ni incident ni alerte | Incident et alerte |
| Aucune | Ni incident ni alerte | Ni incident ni alerte |

Si vous coupez l’alerte « Panne » pendant une panne, l’incident ouvert se ferme au contrôle suivant, même si l’URL échoue encore. Pour une intervention prévue, une [maintenance planifiée](../maintenance-planifier/fr.md) évite d’avoir à réactiver les alertes ensuite.

Les alertes d’un groupe ne dépendent pas de ces cases. Voir [Règles ET / OU et alertes d’un groupe](../regles-et-ou/fr.md).

## Faire la même action par l’API

Un seul appel règle les alertes de 10 000 URL au plus. Il demande la clé d’API de l’installation et la liste des identifiants.

```bash titre="Couper les alertes de lenteur de deux URL"
curl -X POST "$NTWRKPERF_URL/api/monitors/alerts" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"ids": ["7ZUayEpVtQ", "FuKP7dPweQ"], "alert_slow": false}'
```

[Opérations en masse](../api-masse/fr.md) explique comment sélectionner les URL d’un domaine et lire la réponse.
