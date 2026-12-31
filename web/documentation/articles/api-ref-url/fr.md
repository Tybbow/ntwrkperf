---
description: Référence des appels qui listent, testent, ajoutent, modifient et suppriment les URL surveillées, avec les droits de chacun.
tache: Appeler /api/monitors
synonymes: [monitors, /api/monitors, probe, poll, favicon, interval_seconds, alert_enabled, fail_streak, failure_threshold, measure_scope, follow_redirects, steps, API URL]
verifie: 2.6.11
---

Les tableaux [Réglages d’une URL](#reglages-d-une-url) et [État d’une URL](#etat-d-une-url) regroupent les champs communs à plusieurs appels.

```operation
get-api-monitors
```

L’appel renvoie toutes les URL visibles avec l’accès utilisé, avec leurs réglages, leur état et leur dernière mesure. La réponse n’est pas découpée en pages. Avec la clé d’installation, `space_id` désigne l’espace d’une URL rendue publique et manque pour une URL du site. Les URL privées d’un espace ne sont pas renvoyées.

| Paramètre | Type | Défaut | Rôle |
|---|---|---|---|
| `domain_id` | identifiant | toutes les URL | Limite la liste aux URL d’un domaine |
| `enabled` | booléen | toutes les URL | `true` garde les URL actives, `false` les URL en pause |

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors?domain_id=FAz5q3b9Sx"
```

```json titre="Réponse, extrait"
[
  {
    "id": "7ZUayEpVtQ",
    "domain_id": "FAz5q3b9Sx",
    "domain": "boutique.example",
    "name": "Accueil",
    "url": "https://boutique.example/",
    "method": "GET",
    "interval_seconds": 60,
    "enabled": true,
    "status": "up",
    "fail_streak": 0,
    "uptime_24h": 100,
    "p95_total_24h": 412.6,
    "last_check": {
      "checked_at": "2026-12-30T08:15:07Z",
      "success": true,
      "status_code": 200,
      "total_ms": 187.4
    }
  }
]
```

Sans la clé de l’installation, les champs qui décrivent la façon d’interroger le serveur sont absents, notamment `headers`, `body`, `target_ip` et `credential_id`.

```operation
post-api-monitors
```

L’appel enregistre une URL et crée son domaine s’il n’existe pas encore. Le premier contrôle a lieu dans les secondes qui suivent. Seul `url` est obligatoire. Les autres [réglages](#reglages-d-une-url) sont facultatifs et quatre champs ne servent qu’à l’ajout.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `group_ids` | liste d’identifiants | aucun groupe | Groupes du site que le domaine rejoint |
| `space_id` | identifiant | espace personnel du compte, ou site pour un administrateur | Espace qui reçoit l’URL. L’auteur de l’appel doit en être administrateur |
| `is_public` | booléen | `false` | Rend visible de tous le domaine d’un espace |
| `fetch_icon` | booléen | `false` | Cherche l’icône du site pour un domaine d’espace |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://boutique.example/tarifs", "name": "Tarifs", "interval_seconds": 300}'
```

```json titre="Réponse, extrait"
{
  "id": "FuKP7dPweQ",
  "domain_id": "FAz5q3b9Sx",
  "domain": "boutique.example",
  "name": "Tarifs",
  "url": "https://boutique.example/tarifs",
  "interval_seconds": 300,
  "enabled": true,
  "last_check": null,
  "status": "nodata"
}
```

L’état `nodata` indique que le premier contrôle n’a pas encore eu lieu.

| Code | Cause | Que faire |
|---|---|---|
| 400 | Un réglage est refusé, par exemple `url invalide (http:// ou https:// et un hôte requis)` | Corrigez le champ nommé dans le message |
| 409 | `Cette URL est déjà surveillée`, suivi du nom et de l’identifiant de l’URL existante | Modifiez l’URL existante ou suivez [L’ajout d’une URL est refusé](../cas-409/fr.md) |
| 409 | `Ce domaine a déjà une page d'accueil`, suivi du nom de l’URL | Retirez `is_home` ou changez d’abord l’autre URL |

Vous pouvez relancer le même appel après une coupure. Si l’URL avait été enregistrée, l’API répond 409 et ne crée pas de doublon. Pour une liste d’URL, utilisez le [script d’import](../url-import-csv/fr.md).

```operation
post-api-probe
```

L’appel contrôle une URL et renvoie le résultat sans rien enregistrer. Il accepte les mêmes réglages que l’ajout, avec les mêmes valeurs par défaut. Seul `url` est obligatoire et `timeout_seconds` ne dépasse pas 60 secondes.

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/probe" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://boutique.example/", "expected_status": "200"}'
```

```json titre="Réponse, extrait"
{
  "checked_at": "2026-12-30T08:15:07Z",
  "success": true,
  "status_code": 200,
  "dns_ms": 5.411,
  "connect_ms": 11.2,
  "proxy_ms": 0,
  "tls_ms": 24.1,
  "ttfb_ms": 63.765,
  "download_ms": 1.3,
  "total_ms": 105.8,
  "size_bytes": 6878,
  "ip": "192.0.2.10",
  "redirects": 0,
  "measure_scope": "path",
  "response": {
    "proto": "HTTP/2.0",
    "title": "Boutique",
    "headers": [{"name": "Content-Type", "value": "text/html; charset=utf-8"}]
  },
  "steps": [
    {
      "step": 1,
      "method": "GET",
      "url": "https://boutique.example/",
      "status_code": 200,
      "proto": "HTTP/2.0",
      "ip": "192.0.2.10",
      "dns_ms": 5.411,
      "connect_ms": 11.2,
      "tls_ms": 24.1,
      "ttfb_ms": 63.765,
      "download_ms": 1.3,
      "total_ms": 105.8,
      "residual_ms": 0.024,
      "send_ms": 0.018,
      "tls_version": "TLS 1.3"
    }
  ]
}
```

`steps` contient une entrée par requête du parcours, la dernière comprise. Ce détail n’existe que dans l’essai. Un contrôle planifié garde le nombre et la durée des redirections.

| Champ de `steps` | Signification |
|---|---|
| `step`, `method`, `url` | Numéro de l’étape, méthode envoyée et adresse demandée |
| `status_code`, `location` | Code reçu, `0` sans réponse, et destination demandée par la réponse |
| `proto`, `ip`, `dns_server`, `via_proxy` | Protocole négocié, adresse contactée, serveur DNS utilisé et passage par un proxy |
| `dns_ms` à `total_ms` | Durées de cette étape seulement |
| `residual_ms` | `total_ms` moins la somme des phases. Une valeur négative signale un temps compté deux fois. |
| `send_ms` | Durée d’envoi de la requête, comprise dans `residual_ms` |
| `proxy_tls_ms`, `proxy_connect_ms` | Négociation TLS avec le proxy et réponse à la demande `CONNECT`, comprises dans `proxy_ms` |
| `phase_states`, `failed_phase`, `error` | État des phases, phase de l’arrêt et cause, comme dans une [mesure](../api-ref-mesures/fr.md#perimetre-et-etat-des-phases) |
| `skip_reasons` | Raison pour chaque phase non exécutée |
| `informational` | Codes des réponses provisoires reçues, par exemple `[103]` |
| `tls_version`, `cert`, `headers` | Version de TLS, certificat et en-têtes de la réponse |

Dans les adresses et les en-têtes, `[masqué]` remplace les cookies, les jetons et les valeurs des paramètres.

Un contrôle en échec renvoie aussi le code 200, avec `success` à `false` et la cause dans `error`. Avec la session d’un compte, l’essai suit les restrictions des [espaces personnels](../espaces/fr.md) et deux essais sont espacés d’au moins 5 secondes. Au-delà, l’API répond 429.

```operation
post-api-favicon
```

L’appel cherche l’icône d’un site ou vérifie l’adresse d’une image, sans rien enregistrer.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `url` | texte | obligatoire sans `icon_url` | Adresse du site dont l’icône est cherchée |
| `icon_url` | texte | aucune | Adresse d’une image à vérifier, sans recherche sur le site |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/favicon" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"url": "https://boutique.example/"}'
```

```json titre="Réponse, image abrégée"
{
  "icon_url": "https://boutique.example/favicon.ico",
  "preview": "data:image/png;base64,iVBORw0KGgo…",
  "reason": ""
}
```

Le code reste 200 quand aucune image n’est trouvée. `icon_url` et `preview` sont alors vides et `reason` donne la raison si elle est connue. L’image doit être au format PNG, ICO, SVG, GIF, JPEG ou WebP et peser 512 Ko au plus.

```operation
get-api-monitors-id
```

L’appel renvoie une seule URL, avec les mêmes champs que la liste et deux informations supplémentaires. `status_since` donne le début de l’état actuel. `baseline` décrit le temps habituel d’une URL dont les alertes de lenteur sont actives.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ"
```

```json titre="Réponse, extrait"
{
  "id": "7ZUayEpVtQ",
  "name": "Accueil",
  "status": "up",
  "status_since": "2026-11-20T07:00:07Z",
  "baseline": {
    "samples": 3526,
    "p50_ms": 187.3,
    "p95_ms": 412.6,
    "ready": true,
    "slow_after_ms": 863.2
  }
}
```

L’API répond 404 si l’identifiant n’existe pas ou si l’accès utilisé ne permet pas de voir cette URL.

```operation
get-api-monitors-id-settings
```

L’interface utilise cet appel pour remplir le formulaire de modification. La réponse contient tous les [réglages](#reglages-d-une-url) de l’URL, y compris ceux que la liste masque aux comptes. Dans un script, lisez plutôt [l’URL](#get-api-monitors-id) avec la clé de l’installation, qui renvoie les mêmes réglages.

```operation
patch-api-monitors-id
```

L’appel modifie seulement les [réglages](#reglages-d-une-url) envoyés. Un champ absent garde sa valeur. La valeur `null` efface un seuil de lenteur ou l’identifiant associé. `headers` fait exception et remplace tous les en-têtes enregistrés.

```bash titre="Appel"
curl -s -X PATCH "$NTWRKPERF_URL/api/monitors/FuKP7dPweQ" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"enabled": false, "interval_seconds": 120}'
```

```json titre="Réponse, extrait"
{
  "id": "FuKP7dPweQ",
  "name": "Tarifs",
  "interval_seconds": 120,
  "enabled": false,
  "status": "paused"
}
```

`{"enabled": false}` met l’URL en pause et `{"enabled": true}` reprend la surveillance. Les erreurs sont celles de l’ajout. Relancer le même appel n’a pas d’autre effet.

Pour une URL dont la requête contient un identifiant, des en-têtes ou un corps, `url`, `method`, `target_ip`, `ip_version`, `insecure_tls`, `credential_id`, `headers`, `browser_headers`, `body` et `body_type` ne se modifient qu’avec des droits d’administrateur. Pour un compte de niveau « Gestion », l’API refuse la demande et l’URL ne change pas. Il ne peut pas non plus ajouter ces éléments à une URL qui n’en a pas.

> [!NOTE]
> L’API accepte aussi `url`, `method` et `expected_status`, que l’interface ne permet pas de modifier. L’URL garde son identifiant et ses mesures. Si l’adresse change, l’historique réunit alors les mesures des deux adresses.

Un changement de `follow_redirects` ou de `measure_scope` s’applique aux contrôles suivants. Les [statistiques](../api-ref-mesures/fr.md#get-api-monitors-id-stats) ne mélangent pas les durées des deux périmètres et signalent le changement dans `scope_changes`.

```operation
delete-api-monitors-id
```

L’appel supprime l’URL, ses mesures, ses pages enregistrées et ses incidents, sans possibilité de retour. Le domaine disparaît avec sa dernière URL.

```bash titre="Appel"
curl -s -X DELETE "$NTWRKPERF_URL/api/monitors/FuKP7dPweQ" -H "X-API-Key: $API_KEY" -w "%{http_code}\n"
```

Le code 204, sans contenu, confirme la suppression. Un second appel répond 404. Pour arrêter les contrôles sans perdre l’historique, envoyez plutôt `{"enabled": false}`.

```operation
post-api-monitors-id-poll
```

L’appel contrôle l’URL sans attendre la prochaine échéance, enregistre la mesure et la renvoie. Il correspond au bouton « Interroger maintenant ».

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/poll" -H "X-API-Key: $API_KEY"
```

```json titre="Réponse, extrait"
{
  "id": "Bq4nZ8rTy1",
  "monitor_id": "7ZUayEpVtQ",
  "checked_at": "2026-12-30T08:16:42Z",
  "success": true,
  "status_code": 200,
  "total_ms": 123.791
}
```

| Code | Cause | Que faire |
|---|---|---|
| 400 | Le délai maximum de l’URL dépasse 60 secondes | Attendez le prochain contrôle périodique |
| 409 | Une maintenance planifiée suspend les contrôles | Attendez la fin de la plage |
| 429 | Un contrôle immédiat a eu lieu il y a moins de 10 secondes | Attendez le délai de l’en-tête `Retry-After` |

```operation
get-api-monitors-id-alert
```

L’appel renvoie seulement les réglages d’alerte de l’URL.

```bash titre="Appel"
curl -s "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/alert"
```

```json titre="Réponse"
{
  "alert_enabled": true,
  "alert_slow": true,
  "failure_threshold": 3,
  "max_dns_ms": null,
  "max_connect_ms": null,
  "max_tls_ms": null,
  "max_ttfb_ms": null,
  "max_download_ms": null,
  "max_total_ms": 1500
}
```

La valeur `null` signifie qu’aucun seuil n’est fixé pour cette phase. Le tableau des [réglages](#reglages-d-une-url) décrit chaque champ.

```operation
put-api-monitors-id-alert
```

L’appel remplace tous les réglages d’alerte de l’URL. Un champ absent reprend sa valeur d’origine et un seuil absent est effacé. Pour changer un seul réglage, préférez [Modifier une URL](#patch-api-monitors-id).

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `alert_enabled` | booléen | `true` | Active les alertes de panne |
| `alert_slow` | booléen | `false` | Active les alertes de lenteur |
| `failure_threshold` | nombre de 1 à 20 | `3` | Échecs consécutifs avant l’ouverture d’un incident |
| `max_dns_ms`, `max_connect_ms`, `max_tls_ms`, `max_ttfb_ms`, `max_download_ms`, `max_total_ms` | nombre ou `null` | `null` | Seuil de lenteur de chaque phase et du temps total, en millisecondes |

```bash titre="Appel"
curl -s -X PUT "$NTWRKPERF_URL/api/monitors/7ZUayEpVtQ/alert" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"alert_enabled": true, "alert_slow": true, "failure_threshold": 2, "max_total_ms": 1500}'
```

La réponse a la même forme que celle de la lecture. Un compte change ces réglages avec [Modifier une URL](#patch-api-monitors-id).

```operation
post-api-monitors-alerts
```

L’appel active ou coupe les alertes de plusieurs URL du site en une fois. Il ne change ni les seuils ni le nombre d’échecs avant alerte. Les URL des espaces gardent leurs réglages, même si leur identifiant est dans la liste : elles se règlent une par une avec [Modifier une URL](#patch-api-monitors-id).

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `ids` | liste d’identifiants | obligatoire | URL à régler, de 1 à 10 000 |
| `alert_enabled` | booléen | inchangé | Active ou coupe les alertes de panne |
| `alert_slow` | booléen | inchangé | Active ou coupe les alertes de lenteur |

```bash titre="Appel"
curl -s -X POST "$NTWRKPERF_URL/api/monitors/alerts" \
  -H "X-API-Key: $API_KEY" -H "Content-Type: application/json" \
  -d '{"ids": ["7ZUayEpVtQ", "FuKP7dPweQ"], "alert_enabled": true, "alert_slow": false}'
```

```json titre="Réponse"
{"updated": 2, "ignored": 0}
```

`updated` compte les URL dont un réglage a changé, `ignored` les URL d’espace laissées telles quelles. L’API répond 400 si la liste est vide ou si aucun des deux réglages n’est envoyé. [Opérations en masse](../api-masse/fr.md) compare cet appel aux modifications une par une.

## Réglages d’une URL

Ces champs s’utilisent à l’ajout, à l’essai et à la modification. À l’ajout et à l’essai, un champ absent prend la valeur indiquée ici, sauf si l’administrateur a enregistré d’autres [valeurs par défaut](../valeurs-defaut/fr.md). Un champ inconnu est refusé.

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `url` | texte | obligatoire | Adresse complète, en `http://` ou `https://` |
| `name` | texte | l’adresse | Nom affiché |
| `enabled` | booléen | `true` | `false` met l’URL en pause |
| `is_home` | booléen | `false` | Désigne la page d’accueil du domaine |
| `icon_url` | texte | recherche automatique | Adresse de l’icône du domaine |
| `interval_seconds` | nombre de 5 à 86 400 | `300` | Fréquence des contrôles |
| `timeout_seconds` | nombre de 1 à 300 | `10` | Délai maximum d’un contrôle |

Requête envoyée :

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `method` | texte | `GET` | `GET`, `HEAD`, `POST`, `PUT` ou `PATCH` |
| `headers` | objet | `{}` | En-têtes ajoutés à la requête. Après une redirection, voir [Ce que reçoit chaque étape](../redirections-http/fr.md#ce-que-recoit-chaque-etape) |
| `body` | texte | vide | Corps envoyé avec `POST`, `PUT` ou `PATCH` |
| `body_type` | texte | vide | Format du corps, `json`, `form` ou `text` |
| `browser_headers` | booléen | `true` | Envoie les en-têtes d’un navigateur |
| `credential_id` | identifiant ou `null` | `null` | Identifiant à utiliser, décrit dans [Surveiller une URL protégée](../url-authentification/fr.md) |
| `follow_redirects` | booléen | `true` | Suit les redirections |
| `measure_scope` | texte | `path` | Requêtes comprises dans les durées quand les redirections sont suivies, `path` pour le parcours complet ou `final` pour la requête finale. Voir [Suivre les redirections HTTP](../redirections-http/fr.md). |
| `target_ip` | texte | vide | Adresse IP à contacter sans résolution DNS, comme l’explique [Imposer une adresse IP de destination](../ip-imposee/fr.md) |
| `ip_version` | texte | vide | `4` ou `6` pour imposer une famille d’adresses |
| `insecure_tls` | booléen | `false` | Accepte un certificat non valide |

Validation de la réponse :

| Champ | Type | Défaut | Rôle |
|---|---|---|---|
| `expected_status` | texte | vide, soit 2xx et 3xx | Codes acceptés, par exemple `200,204`, `2xx` ou `200-299` |
| `expected_body` | texte | vide | Texte présent dans la réponse |
| `body_not_contains` | texte | vide | Texte absent de la réponse |
| `body_regex` | texte | vide | Expression régulière à trouver dans la réponse |
| `json_checks` | texte | vide | Conditions sur une réponse JSON, une par ligne |
| `expected_headers` | texte | vide | En-têtes attendus, un par ligne |
| `maintenance_word` | texte de 200 caractères au plus | vide | Terme qui signale une page de maintenance |
| `max_body_bytes` | nombre de 1 à 104 857 600 | `10485760` | Taille lue au maximum, en octets |
| `trace_all` | booléen | `false` | Garde aussi la page des contrôles réussis |

Les réglages d’alerte sont décrits avec [Régler les alertes d’une URL](#put-api-monitors-id-alert). Les limites d’un [espace personnel](../espaces/fr.md) s’appliquent en plus à ses URL.

## État d’une URL

La liste et la fiche d’une URL ajoutent ces champs aux réglages.

| Champ | Type | Signification |
|---|---|---|
| `status` | texte | `up`, `degraded`, `down`, `maintenance`, `nodata` ou `paused`, décrits dans [États d’une URL, d’un domaine et d’un groupe](../etats-url/fr.md) |
| `last_check` | objet ou `null` | Dernière mesure, avec les champs d’une [mesure brute](../api-ref-mesures/fr.md#champs-d-une-mesure) |
| `violations` | liste | Phases au-delà de leur seuil lors de la dernière mesure, parmi `dns`, `connect`, `tls`, `ttfb`, `download` et `total` |
| `fail_streak` | nombre | Échecs consécutifs, 20 au plus |
| `uptime_24h` | nombre ou `null` | Disponibilité sur 24 heures, de 0 à 100 |
| `p95_total_24h` | nombre ou `null` | p95 du temps total sur 24 heures, en millisecondes |
| `status_since` | date ou `null` | Début de l’état actuel, dans la fiche seulement |
| `planned` | objet, absent sinon | Maintenance planifiée en cours |
| `tls` | objet, absent sinon | Synthèse des certificats, redirections comprises. `not_after` donne l’échéance la plus proche et `host` l’hôte concerné, avec son port s’il n’est pas 443. `findings` compte les constats de l’inspection. `worst` vaut `crit` pour un défaut ou un certificat refusé par un contrôle, `warn` pour une faiblesse et reste vide sinon. |
| `scope_origin` | texte, absent sinon | Périmètre d’origine d’une URL dont le réglage a changé, `path`, `final` ou `first_response` |
| `icon_v` | nombre | Version de l’icône du domaine, `0` sans icône |
| `created_at`, `updated_at` | date | Création et dernière modification |
