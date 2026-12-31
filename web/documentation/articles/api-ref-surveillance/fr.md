---
description: Référence des appels qui règlent les valeurs par défaut des nouvelles URL, la limite de redirections et les alertes communes.
tache: Régler les valeurs par défaut et les alertes communes avec l’API
synonymes: [settings, /api/settings, API réglages, API paramètres, defaults, alerts, follow_redirects, measure_scope, max_redirects, browser_headers, timeout_seconds, cert_warn_days, baseline_factor, network_guard, paramètres HTTP]
verifie: 2.6.11
---

Ces appels règlent ce que reçoit une nouvelle URL, ainsi que la limite de redirections et les règles d’alerte qui s’appliquent à toutes.

## Modifier un réglage sans en perdre un autre

Un `PUT` remplace le réglage entier. Un champ absent reprend sa valeur d’origine, pour les valeurs par défaut comme pour les alertes. Seul `max_redirects` garde alors sa valeur actuelle, car il s’applique aussi aux URL existantes.

1. Lisez le réglage avec `GET`.
2. Reprenez les champs du tableau de l’opération, avec leur valeur actuelle.
3. Changez le champ voulu, puis envoyez le tout avec `PUT`.

Retirez `stored` avant l’envoi. Ce champ sert à la lecture, et un champ inconnu est refusé avec « requête invalide ».

Les réglages s’appliquent sans redémarrage.

## Paramètres communs aux contrôles HTTP

L’API n’a pas de route propre aux paramètres HTTP. Ce tableau indique où chacun se règle et à quelles URL il s’applique.

| Paramètre | Où le régler | Portée |
|---|---|---|
| Fréquence, délai maximum, redirections, périmètre de la mesure, en-têtes d’un navigateur | [Valeurs par défaut](#put-api-settings-defaults) | Les prochaines URL. Les URL existantes gardent leurs valeurs. |
| Nombre maximal de redirections | [`max_redirects`](#put-api-settings-defaults) | Toutes les URL qui suivent les redirections, y compris les URL existantes |
| Serveur DNS | [`/api/settings/dns`](../api-ref-reseau/fr.md#put-api-settings-dns) | Toutes les URL, sauf celles qui ont une adresse IP imposée |
| Proxy de sortie | [`/api/settings/proxy`](../api-ref-reseau/fr.md#put-api-settings-proxy) | Toutes les URL, sauf les hôtes de `no_proxy`, les URL des espaces personnels et celles qui ont une adresse IP imposée |
| Vérification du réseau de mesure | [`network_guard` et `network_targets`](#put-api-settings-alerts) | Toutes les URL |

Pour changer un paramètre d’une URL existante, utilisez [`PATCH /api/monitors/{id}`](../api-ref-url/fr.md#patch-api-monitors-id).

```operation
get-api-settings-defaults
```

L’appel renvoie les valeurs que reçoit une nouvelle URL quand l’ajout ne les précise pas, et le nombre maximal de redirections de toutes les URL.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/defaults" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "interval_seconds": 300,
  "timeout_seconds": 10,
  "follow_redirects": true,
  "measure_scope": "path",
  "max_redirects": 9,
  "browser_headers": true,
  "alert_enabled": true,
  "alert_slow": false,
  "failure_threshold": 3,
  "max_dns_ms": null,
  "max_connect_ms": null,
  "max_tls_ms": null,
  "max_ttfb_ms": null,
  "max_download_ms": null,
  "max_total_ms": null,
  "stored": false
}
```

`stored` vaut `false` tant qu’aucune valeur n’a été enregistrée. La réponse contient alors les valeurs d’origine, qui sont celles de l’API et des formulaires du site.

```operation
put-api-settings-defaults
```

L’appel enregistre les valeurs des prochaines URL. Les URL existantes ne changent pas, mais `max_redirects` limite aussi leurs contrôles. Un champ absent reprend la valeur du tableau, sauf `follow_redirects`, `measure_scope` et `max_redirects`, qui gardent la valeur enregistrée.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `interval_seconds` | nombre de 5 à 86 400 | `300` | Fréquence des contrôles |
| `timeout_seconds` | nombre de 1 à 300 | `10` | Délai maximum d’un contrôle |
| `follow_redirects` | booléen | `true` | Suit les redirections |
| `measure_scope` | texte | `path` | Requêtes comprises dans les durées quand les redirections sont suivies, `path` ou `final`. Voir [Suivre les redirections HTTP](../redirections-http/fr.md). |
| `max_redirects` | nombre de 1 à 10 | `9` | Redirections qu’un contrôle peut suivre, pour toutes les URL. Voir [Nombre maximal de redirections](../redirections-http/fr.md#nombre-maximal-de-redirections). |
| `browser_headers` | booléen | `true` | Envoie les en-têtes d’un navigateur |
| `alert_enabled` | booléen | `true` | Active les alertes de panne |
| `alert_slow` | booléen | `false` | Active les alertes de lenteur |
| `failure_threshold` | nombre de 1 à 20 | `3` | Échecs consécutifs avant l’ouverture d’un incident |
| `max_dns_ms`, `max_connect_ms`, `max_tls_ms`, `max_ttfb_ms`, `max_download_ms`, `max_total_ms` | nombre ou `null` | `null` | Seuil de lenteur de chaque phase et du temps total, en millisecondes |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/defaults" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"interval_seconds": 120, "timeout_seconds": 15, "alert_slow": true}'
```

La réponse contient les valeurs enregistrées, avec `stored` à `true`. Un nombre hors limites est refusé avec le code 400 et le nom du champ, sans modifier aucune valeur. [Valeurs par défaut des nouvelles URL](../valeurs-defaut/fr.md) décrit l’usage dans l’interface.

```operation
delete-api-settings-defaults
```

L’appel efface les valeurs enregistrées et renvoie les valeurs d’origine. Le nombre maximal de redirections revient donc à 9 pour toutes les URL.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/defaults" -H "X-API-Key: $API_KEY"
```

```operation
get-api-settings-alerts
```

L’appel renvoie les réglages communs à toutes les alertes.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/settings/alerts" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse"
{
  "cert_alerts": true,
  "cert_warn_days": 30,
  "cert_crit_days": 7,
  "baseline_factor": 3,
  "baseline_floor_ms": 300,
  "domain_alerts": true,
  "domain_warn_days": 30,
  "domain_crit_days": 7,
  "network_guard": true,
  "network_targets": "",
  "system_email": "",
  "stored": false
}
```

```operation
put-api-settings-alerts
```

L’appel remplace ces réglages.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `cert_alerts`, `domain_alerts` | booléen | `true` | Active les alertes d’expiration des certificats et des noms de domaine |
| `cert_warn_days`, `domain_warn_days` | nombre de 1 à 365 | `30` | Jours avant l’échéance pour la première alerte |
| `cert_crit_days`, `domain_crit_days` | nombre de 1 à 365 | `7` | Jours avant l’échéance pour l’alerte urgente. La valeur reste inférieure à la précédente. |
| `baseline_factor` | nombre de 1 à 20 | `3` | Rapport au temps habituel à partir duquel une réponse est lente |
| `baseline_floor_ms` | nombre de 0 à 600 000 | `300` | Écart minimum avec le temps habituel, en millisecondes |
| `network_guard` | booléen | `true` | Écarte les échecs quand le réseau de mesure est coupé |
| `network_targets` | texte | trois adresses publiques | Jusqu’à 5 adresses `hôte:port` séparées par des virgules |
| `system_email` | texte | vide | Jusqu’à 5 adresses e-mail pour les alertes du système |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/settings/alerts" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"cert_warn_days": 45, "cert_crit_days": 10, "system_email": "claire@boutique.example"}'
```

Une valeur hors limites ou une adresse mal formée est refusée avec le code 400. Le message cite le réglage concerné. Voir [Régler les seuils de lenteur](../seuils/fr.md), [Expiration des certificats et des noms de domaine](../certificats-domaines/fr.md) et [Alertes du système et panne du réseau de mesure](../alertes-systeme/fr.md).

```operation
delete-api-settings-alerts
```

L’appel revient aux valeurs d’origine et les renvoie.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/settings/alerts" -H "X-API-Key: $API_KEY"
```
