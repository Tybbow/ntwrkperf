# Journalisation : suivre un contrôle, une requête ou une tâche

Version 2.6.9. Ce document est destiné à qui exploite ntwrkperf.

## Activer le niveau Trace, puis revenir

1. **Paramètres > Exploitation > Journaux**.
2. Choisissez **Trace**, puis **Enregistrer**. Aucun redémarrage : les services relisent le réglage toutes les 10 secondes.
3. Reproduisez le problème, ou attendez l'exécution suivante.
4. Remettez **Informations** (ou **Débogage**) et enregistrez.

Trace vaut pour toute la plateforme. Il n'a ni filtre par URL ou par incident, ni expiration : il reste actif après un
redémarrage jusqu'à ce que vous changiez de niveau. Prévoyez le volume (voir « Ce que cela coûte »).

Par l'API : `PUT /api/settings/logs` avec `{"level":"trace"}`.

| Niveau | Ce qui s'écrit (chaque niveau contient les précédents) |
|---|---|
| Aucun | rien |
| Erreurs | les erreurs internes des services (base, envoi, tâche). Une cible qui répond 503 n'en est pas une |
| Avertissements | les anomalies : DNS de secours, purge suspendue, incident ouvert, certificat proche de sa fin, espace disque |
| Informations (défaut) | démarrages, arrêts, changements de configuration, incidents, alertes |
| Débogage | une synthèse par contrôle (`check.finished`) et par appel applicatif (`request.finished`) |
| Trace | chaque étape, sa durée et les décisions. La synthèse reste écrite une seule fois |

## Retrouver une exécution

Chaque ligne d'une exécution porte le même identifiant, et `seq` donne son rang.

```sh
# Les fichiers sont dans le volume « logs » (ou téléchargez l'archive depuis l'administration).
docker run --rm -v <projet>_logs:/l:ro alpine sh -c "grep -h ' run_id=<id> ' /l/*.log* | sort"
# Sans fichiers : la sortie des conteneurs.
docker compose logs --no-log-prefix api checker web | grep ' run_id=<id> ' | sort
```

- **D'une URL à ses contrôles** : cherchez `monitor_id=<id>`, l'identifiant qui figure dans l'adresse de sa page (`/monitors/<id>`).
- **D'un contrôle à son incident** : `check.finished` donne `incident=opened|resolved|…`, et `incident.opened` donne `incident_id`.
- **D'un incident à ses envois** : cherchez `incident_id=<id>` et, pour les envois groupés, `<id>` dans `incident_ids=`. Chaque envoi
  a son `job_id` et son `delivery_id`.
- **D'un appel de l'interface à la base** : `request_id` est le même dans les lignes du serveur web et de l'API.
- **Un chargement en plusieurs pages** (mesures brutes d'une longue période) : `load_id`, avec `page` = 1, 2, 3…

Les identifiants de types différents (URL, mesure, incident) peuvent avoir le même texte : c'est le nom du champ qui dit lequel.

**Une suite est incomplète** si elle ne commence pas à `seq=1` ou saute un rang (rotation, espace disque, file pleine). Un
processus arrêté brutalement laisse un début sans `check.finished`.

## Exemple réel : une panne au deuxième échec

Lignes produites par un essai local (cible fictive qui répond 503, seuil d'incident à 2), niveau Trace :

```text
time=2026-12-31T07:29:28.072311Z level=TRACE msg="Contrôle planifié démarré" service=worker event=check.started run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=1 origin=scheduled scheduled_at=2026-12-31T07:29:28.071650Z interval_s=5 queue_ms=0.66
time=2026-12-31T07:29:28.072414Z level=TRACE msg="Requête HTTP lancée" service=worker event=http.started run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=2 method=GET scheme=http proxy=false timeout_ms=5000 follow_redirects=true browser_headers=true forced_ip=false insecure_tls=false auth=false assertions_total=0
time=2026-12-31T07:29:28.072455Z level=TRACE msg="Connexion TCP lancée" service=worker event=tcp.started run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=3 family=ipv4 step=1
time=2026-12-31T07:29:28.072561Z level=TRACE msg="Connexion TCP établie" service=worker event=tcp.connected run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=4 duration_ms=0.106 family=ipv4 step=1
time=2026-12-31T07:29:28.072606Z level=TRACE msg="Requête envoyée" service=worker event=http.request_sent run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=5 step=1
time=2026-12-31T07:29:28.103132Z level=TRACE msg="Premier octet de la réponse reçu" service=worker event=http.first_byte run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=6 ttfb_ms=30.522 step=1
time=2026-12-31T07:29:28.103168Z level=TRACE msg="En-têtes de réponse reçus" service=worker event=http.headers_received run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=7 http_status=503 protocol=HTTP/1.1 content_type=text/html reused=false step=1
time=2026-12-31T07:29:28.103262Z level=TRACE msg="Étape terminée" service=worker event=http.step_completed run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=8 duration_ms=30.844 residual_ms=0.1 overlap_ms=0 http_status=503 send_ms=0.037 step=1
time=2026-12-31T07:29:28.103266Z level=TRACE msg="Téléchargement terminé" service=worker event=http.completed run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=9 http_status=503 bytes_read=79 truncated=false download_ms=0.116 probe_ms=30.844 measure_scope=path redirects=0
time=2026-12-31T07:29:28.103270Z level=TRACE msg="Réponse non conforme aux règles du contrôle" service=worker event=check.evaluated run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=10 http_status=503 expected_status=false maintenance=false assertions_passed=0 assertions_total=0 failed_rule=status
time=2026-12-31T07:29:28.103371Z level=TRACE msg="Enregistrement de la mesure dans PostgreSQL" service=bdd event=db.check.started run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=11 table=checks
time=2026-12-31T07:29:28.105790Z level=TRACE msg="Mesure enregistrée" service=bdd event=db.check.completed run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=12 table=checks check_id=HwWtb7URQy rows=1 raw_write=confirmed attempt=1 db_write_ms=2.418
time=2026-12-31T07:29:28.107982Z level=TRACE msg="Page reçue conservée" service=worker event=trace.stored run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=13 size_bytes=168 truncated=false
time=2026-12-31T07:29:28.112880Z level=WARN msg="incident ouvert" service=worker event=incident.opened run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=14 incident_id=74xbo6oMwg kind=down threshold=2 since=2026-12-31T07:29:23.071959Z
time=2026-12-31T07:29:28.112957Z level=TRACE msg="Incident ouvert" service=worker event=incident.evaluated run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=15 decision=opened reason=threshold_reached kind=down threshold=2 incident_id=74xbo6oMwg consecutive_failures=2
time=2026-12-31T07:29:28.112992Z level=DEBUG msg="Contrôle terminé" service=worker event=check.finished run_id=3e1074d410a5023f monitor_id=K3xCXNOFIO seq=16 target_result=unexpected_status raw_write=confirmed incident=opened check_id=HwWtb7URQy http_status=503 connect_ms=0.106 ttfb_ms=30.522 download_ms=0.116 measure_scope=path probe_ms=30.88 db_write_ms=2.467 pipeline_ms=40.605
```

Ce qu'on en lit : la cible a répondu 503 en 31 ms, dont 30,5 ms avant le premier octet, la mesure a été écrite, c'était le
deuxième échec de suite, l'incident a été ouvert.

## Exemple réel : un parcours avec deux redirections

Chaque ligne d'une requête porte `step`, le numéro de son étape. Extrait d'un contrôle qui suit deux redirections (cible
fictive qui répond après 150, 250 et 100 ms) :

```text
time=2026-12-31T07:29:22.623183Z level=TRACE msg="Redirection suivie" service=worker event=http.redirect run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=7 redirect_index=1 http_status=301 same_origin=false scheme=https step=1
time=2026-12-31T07:29:22.623261Z level=TRACE msg="Étape terminée" service=worker event=http.step_completed run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=8 duration_ms=151.243 residual_ms=0.283 overlap_ms=0 http_status=301 send_ms=0.05 step=1
time=2026-12-31T07:29:22.877276Z level=TRACE msg="Redirection suivie" service=worker event=http.redirect run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=15 redirect_index=2 http_status=302 same_origin=false scheme=https step=2
time=2026-12-31T07:29:22.877342Z level=TRACE msg="Étape terminée" service=worker event=http.step_completed run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=16 duration_ms=254.084 residual_ms=0.165 overlap_ms=0 http_status=302 send_ms=0.076 step=2
time=2026-12-31T07:29:22.981444Z level=TRACE msg="Étape terminée" service=worker event=http.step_completed run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=24 duration_ms=104.087 residual_ms=0.075 overlap_ms=0 http_status=200 send_ms=0.021 step=3
time=2026-12-31T07:29:22.981450Z level=TRACE msg="Téléchargement terminé" service=worker event=http.completed run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=25 http_status=200 bytes_read=55 truncated=false download_ms=0.348 probe_ms=509.414 measure_scope=path redirects=2 redirect_ms=405.327 path_ms=509.414
time=2026-12-31T07:29:22.985946Z level=DEBUG msg="Contrôle terminé" service=worker event=check.finished run_id=bb7214c337139168 monitor_id=5Wy5dXDh1q seq=32 target_result=success raw_write=confirmed incident=ongoing exceeded=ttfb check_id=7EJMeQNe0g http_status=200 connect_ms=0.255 tls_ms=4.583 ttfb_ms=503.705 download_ms=0.348 measure_scope=path redirects=2 redirect_ms=405.327 probe_ms=509.45 db_write_ms=3.322 pipeline_ms=513.953
```

`http.step_completed` donne la durée de chaque étape. `residual_ms` est le temps qu'aucune phase ne couvre, et `overlap_ms` le
temps que deux phases couvriraient à la fois : 0 attendu. `http.completed` donne la durée des redirections (`redirect_ms`) et
celle du parcours complet (`path_ms`).

Quand une étape échoue, `phase` et `step` disent où la requête s'est arrêtée. Ici, la première étape a répondu 302 et le nom
de la destination est introuvable :

```text
time=2026-12-31T07:29:23.132747Z level=TRACE msg="Redirection suivie" service=worker event=http.redirect run_id=6668354ea092ea8c monitor_id=IsfSB7G5vf seq=7 redirect_index=1 http_status=302 same_origin=false scheme=http step=1
time=2026-12-31T07:29:23.145772Z level=TRACE msg="Résolution DNS en échec" service=worker event=dns.failed run_id=6668354ea092ea8c monitor_id=IsfSB7G5vf seq=10 duration_ms=12.898 err_code=dns_not_found step=2
time=2026-12-31T07:29:23.145788Z level=TRACE msg="Étape interrompue" service=worker event=http.step_failed run_id=6668354ea092ea8c monitor_id=IsfSB7G5vf seq=11 duration_ms=12.966 residual_ms=0.067 overlap_ms=0 phase=dns step=2
time=2026-12-31T07:29:23.145823Z level=TRACE msg="Requête HTTP en échec" service=worker event=http.failed run_id=6668354ea092ea8c monitor_id=IsfSB7G5vf seq=12 phase=dns kind=failed step=2 err_code=dns_not_found probe_ms=73.808
time=2026-12-31T07:29:23.148606Z level=DEBUG msg="Contrôle terminé" service=worker event=check.finished run_id=6668354ea092ea8c monitor_id=IsfSB7G5vf seq=17 target_result=no_response raw_write=confirmed incident=ongoing check_id=JggNWcgfOa err_code=dns_not_found dns_ms=12.899 connect_ms=0.199 ttfb_ms=59.996 download_ms=0.133 phase=dns measure_scope=path step=2 redirects=1 redirect_ms=60.842 probe_ms=73.864 db_write_ms=2.23 pipeline_ms=76.836
```

## Exemples réels : ce que la base a refusé

Lignes produites par les essais automatiques sur une base jetable (les erreurs sont provoquées par des déclencheurs) :

```text
time=2026-12-24T20:46:18.513545Z level=INFO msg="partition du jour absente : création puis nouvelle tentative" service=bdd event=db.partition.missing run_id=b447c85f68bfd21e monitor_id=3a3suVUhPn seq=2 table=checks err_code=db_error sqlstate=23514 attempt=1
time=2026-12-24T20:46:18.586917Z level=WARN msg="mesure enregistrée, mais son cumul en retard n'a pas pu être recalculé : la maintenance le refera" service=bdd event=db.rollup_late.failed run_id=0b3c09594a1083b3 monitor_id=3a3suVUhPn seq=4 raw_write=confirmed rollup=failed resolution=hour from_utc=2026-12-22T20:00:00.000000Z err_code=db_error sqlstate=40P01
time=2026-12-24T20:46:18.594423Z level=ERROR msg="calcul des agrégats en échec" service=bdd event=rollup.failed job_id=8098779d3a408cec task=maintenance seq=6 table=checks_hourly resolution=hour from_utc=2026-12-22T20:00:00.000000Z to_utc=2026-12-24T20:00:00.000000Z err_code=db_error sqlstate=40P01 duration_ms=2.578 attempt=1
time=2026-12-24T20:46:18.594455Z level=WARN msg="Purge suspendue après l'échec du calcul des agrégats" service=bdd event=purge.skipped job_id=8098779d3a408cec task=maintenance seq=8 reason=rollup_failed next_in_s=3600
time=2026-12-24T20:46:18.599280Z level=ERROR msg="écriture de la mesure en échec" service=bdd event=db.check.failed run_id=4e67937576a636ba monitor_id=3a3suVUhPn seq=2 table=checks err_code=db_error sqlstate=23502 raw_write=failed attempt=1 db_write_ms=0.715
```

`raw_write=confirmed rollup=failed` : la mesure est bien là, seul son cumul reste à refaire. `40P01` est un interblocage de
PostgreSQL : le journal ne dit pas quel autre traitement était en cause.

## Trois questions courantes

**Pourquoi cette URL a-t-elle un incident ?** Cherchez `event=incident.opened` avec son `monitor_id` : `kind` (panne ou lenteur),
`threshold`, `since`. Le `run_id` de la ligne mène au contrôle : `target_result`, `http_status`, `err_code`, `failed_rule`.

**Pourquoi manque-t-il une mesure ?** Autour de l'heure voulue, avec son `monitor_id` :

| Ligne | Cause |
|---|---|
| `check.missed reason=previous_run_too_long` | le contrôle précédent durait encore : aucune requête n'est partie |
| `check.discarded reason=network_down` | le service de collecte n'atteignait plus Internet |
| `check.discarded reason=reconfigured` ou `shutdown` (Trace) | URL modifiée ou service arrêté pendant la mesure |
| `db.check.failed raw_write=failed` | PostgreSQL a refusé l'écriture (`sqlstate`) |
| `raw_write=unknown` | pas de réponse de la base : l'écriture a pu être faite |
| `monitor.stopped` | URL mise en pause ou supprimée |
| rien, et pas de `check.started` en Trace | service arrêté, ou journaux perdus (voir `log.lines_lost`) |

**Pourquoi un résultat est-il enregistré malgré une erreur HTTP ?** Une réponse en erreur est une mesure comme une autre :
`check.finished target_result=unexpected_status raw_write=confirmed`. La disponibilité la compte comme un échec.

## Champs

| Champ | Sens |
|---|---|
| `time` | UTC, à la microseconde (à la milliseconde pour le serveur web) |
| `level`, `msg`, `service`, `event` | niveau, phrase, `api` · `worker` · `web` · `bdd`, nom stable de l'événement |
| `run_id` · `job_id` · `request_id` | une exécution de contrôle · un passage d'une tâche · une requête de l'application |
| `seq` | rang de la ligne dans l'opération, à partir de 1 |
| `parent_id` | la requête qui a demandé un contrôle manuel ou un test |
| `load_id`, `page` | un chargement de l'interface fait de plusieurs requêtes, et leur rang |
| `monitor_id`, `domain_id`, `group_id`, `incident_id`, `channel_id`, `account_id`, `subscriber_id`, `check_id`, `delivery_id` | identifiants stables. `check_id` n'apparaît qu'après une écriture confirmée |
| `scheduled_at`, `queue_ms` | départ prévu, retard du départ |
| `dns_ms`, `connect_ms`, `proxy_ms`, `tls_ms`, `ttfb_ms`, `download_ms` | phases de la mesure, en millisecondes, dans le périmètre appliqué. Absente : la phase n'a pas eu lieu, ou n'a pas pu être mesurée. Une phase plus courte que la microseconde s'écrit 0 |
| `phase`, `kind` | phase où la requête s'est arrêtée (`dns`, `connect`, `proxy`, `tls`, `ttfb`, `download`, ou `setup` avant tout échange ou pour une adresse interne refusée, `send` pendant l'envoi, `redirect` pour une redirection qui ne peut pas être suivie : limite atteinte, boucle, adresse invalide, corps à envoyer à une autre origine). `kind` : `failed` (erreur) ou `interrupted` (délai dépassé) |
| `step` | étape du parcours : 1 pour la première requête, puis une de plus par redirection suivie. Dans `check.finished`, celle où la requête s'est arrêtée |
| `measure_scope` | périmètre appliqué à la mesure : `path` (parcours complet), `final` (requête finale), `first_response` (redirections non suivies) |
| `redirects`, `redirect_ms`, `path_ms` | redirections suivies, leur durée cumulée, durée du parcours complet |
| `max_redirects` | dans `http.started`, redirections que ce contrôle peut suivre (0 : l'URL ne les suit pas). Dans `config.redirects_changed`, la nouvelle limite |
| `residual_ms`, `overlap_ms`, `send_ms` | dans une étape : temps qu'aucune phase ne couvre, temps couvert par deux phases à la fois, durée d'envoi de la requête (compris dans `residual_ms`) |
| `probe_ms` · `db_write_ms` · `pipeline_ms` | durée de la requête · de l'écriture (partition comprise) · de l'exécution entière. Elles se recouvrent : ne pas les additionner |
| `duration_ms` | durée de l'opération de la ligne |
| `http_status`, `proxy_status` | code de la cible, code du proxy à la demande CONNECT. Sans réponse, pas de `http_status` |
| `target_result` | `success`, `unexpected_status`, `check_failed`, `interrupted`, `no_response`, `maintenance`, `discarded` |
| `raw_write` | `confirmed`, `failed`, `unknown`, `not_attempted` |
| `incident` / `decision` | `opened`, `resolved`, `ongoing`, `deferred`, `unchanged`, `skipped`, `failed` |
| `exceeded` | les phases au-dessus de leur seuil, par exemple `ttfb+total` |
| `err_code`, `sqlstate`, `error_type` | catégorie stable de l'erreur, code PostgreSQL, type Go quand la catégorie est inconnue. Le texte libre de l'erreur n'est jamais écrit |
| `route`, `method`, `bytes` | route sans identifiant, méthode, taille de la réponse |

La liste complète des champs autorisés est dans `internal/logging/fields.go` (et `web/server/utils/log.ts` pour le serveur web).
Tout autre champ est retiré, et la ligne le signale par `fields_dropped`.

## Événements

| Étape | Événements (niveau) |
|---|---|
| Planification | `check.started` (T), `check.missed` (D), `check.discarded` (T, ou W si réseau coupé), `monitor.started` · `restarted` · `stopped` (I), `sync.completed` (T), `sync.failed` (E) |
| Préparation | `http.started` (T), `http.not_sent` (T), `config.credential_unreadable` (E) |
| DNS | `dns.started`, `dns.completed`, `dns.failed`, `dns.fallback` (T), `dns.fallback_used` (W) |
| Connexion | `tcp.started` · `connected` · `failed`, `tcp.barred` (adresse interne ou réservée, aucune connexion tentée), `proxy.dial_started` · `connected` · `failed`, `proxy.connect_started` · `connect_completed` · `connect_refused`, `tls.started` · `completed` · `failed`, `proxy.tls_started` · `tls_completed` · `tls_failed` (T) |
| Requête et réponse | `http.request_sent`, `send_failed`, `first_byte`, `redirect`, `redirect_refused`, `redirect_ignored`, `headers_received`, `step_completed`, `step_failed`, `completed`, `interrupted`, `failed` (T ; `step_failed`, `interrupted` et `failed` donnent `phase`) |
| Interprétation | `check.evaluated` (T), `proxy.measure_failed` (W), `cert.expiring` (W, une fois par alerte nouvelle, avec l'étape du parcours dans `step`), `cert.save_failed` · `alert_failed` (E), `tls.recheck_requested` (T) |
| Écriture | `db.check.started` · `completed` (T), `db.check.failed` (E), `db.partition.missing` (I), `db.rollup_late.failed` (W), `db.query` (T), `db.query_failed` (T), `db.request_failed` (E) |
| Page gardée | `trace.stored`, `trace.skipped` (T), `trace.failed` (E) |
| Incident | `incident.evaluated` (T), `incident.opened` (W), `incident.resolved` (I), `incident.*_failed` (E), `group.incident_opened` (W), `group.incident_resolved` (I). Avec `reason=scope_changed`, l'incident de lenteur se ferme parce que le périmètre de la mesure a changé, pas parce que le site a repris |
| Alertes | `notify.started`, `skipped`, `delivery_started` (T), `delivery_accepted` (D ou I), `delivery_failed` (E), `disabled` (D ou W), `mails`, `group_mails`, `tickets`, `ticket_opened`, `ticket_resolved` (I), `mail.send_started` (T), `mail.accepted` (I), `mail.send_failed` (E) |
| Droits des abonnés | `notify.withheld` (I) : alerte retenue faute de droit. `subscription.suspended`, `resumed` (I) après un changement de droits, `subscription.authorized`, `authorization_removed` (I), `subscription.refused` (I pour un compte, D pour un visiteur), `subscription.review_failed` (E). Au démarrage de l'API, `subscription.suspended` (W) donne le nombre d'abonnements suspendus |
| Synthèse | `check.finished` (D) |
| Application | `request.started` (T), `request.finished` (D), `relay.started` · `finished` (T, serveur web), `config.changed` · `refused` (I), `config.redirects_changed` (I, le service de collecte applique une autre limite de redirections), autres `config.*` (I, E), `data.checks`, `data.series` (T), `export.failed` (E), `auth.admin_refused` (W) |
| Maintenance planifiée | `window.created`, `updated`, `cancelled`, `skipped`, `series_suspended`, `series_resumed`, `stopped`, `started`, `ended`, `notification_suppressed` (I), `schedule_failed`, `read_failed` (E), `check.suspended` (T) |
| Tâches | `maintenance.started` (T) · `finished` (D), `task.started` · `completed` (T), `task.failed` (E), `rollup.started` · `completed` (T), `rollup.failed` (E), `purge.completed` (I), `purge.partition_dropped` (T), `purge.skipped` (W), `db.migration.*` (I), `expiry.*`, `icons.*`, `tls.inspection_*`, `heartbeat.*` |
| Services | `service.started` · `stopped` (I), `service.start_failed` · `failed` (E), `platform.degraded` (W) · `recovered` (I), `watchdog.*`, `log.config` (I), `log.disk_low` (W) · `disk_ok` (I), `log.lines_lost` (W) |

T : Trace, D : Débogage, I : Informations, W : Avertissements, E : Erreurs.

« Accepté » (`delivery_accepted`) veut dire que le serveur d'envoi ou le connecteur a pris le message, pas qu'il a été reçu.
De même, `request.finished` dit que l'API a répondu, pas que le graphique s'est affiché.

## Ce qui ne s'écrit jamais

Ni URL complète, chaîne de requête, adresse IP, nom de domaine ou d'hôte, nom saisi, adresse e-mail, en-tête, cookie, secret,
corps de requête, contenu de page, motif de recherche, paramètre SQL ni chaîne de connexion. La liste de champs s'applique avant
toute sortie : sortie des conteneurs, fichiers, aperçu et archive. Les messages sont bornés à 200 caractères et tiennent sur une
ligne. Il n'existe pas d'option pour contourner ces règles, même en Trace.

Les fichiers écrits **avant la 2.6.9** peuvent contenir ces valeurs : ils disparaissent avec la rotation. L'anonymisation de
l'archive les masque d'ici là.

## Ce que cela coûte

Mesuré en local : 16 cœurs, 15 Gio, PostgreSQL 17 dans Docker (`fsync` et `synchronous_commit` actifs), cible HTTPS locale qui
renvoie 2 Kio. 7 passes de 300 contrôles par niveau après 100 contrôles de chauffe, niveaux alternés. Médiane [minimum ; maximum]
des passes. La 2.6.4 est mesurée avec le même programme (banc temporaire, non versionné).

| Par contrôle | 2.6.4 Info | 2.6.9 Info | 2.6.4 Débogage | 2.6.9 Débogage | 2.6.9 Trace |
|---|---|---|---|---|---|
| Lignes | 0 | 0 | 1 | 1 | 15 |
| Octets | 0 | 0 | 137 | 367 | 3 428 |
| CPU (ms) | 3,00 [2,93 ; 3,09] | 3,21 [3,17 ; 3,30] | 3,07 [3,02 ; 3,16] | 3,47 [3,43 ; 3,64] | 4,39 [3,97 ; 4,46] |
| Durée totale, médiane (ms) | 5,09 | 5,12 | 5,14 | 5,28 | 5,35 |
| Durée de la requête mesurée (ms) | 2,44 | 2,49 | 2,47 | 2,48 | 2,03 |
| Allocations | 1 229 | 1 252 | 1 248 | 1 353 | 2 174 |
| Mémoire allouée (Kio) | 194 | 198 | 197 | 233 | 340 |

En alternant les deux versions au niveau Informations (3 fois chacune), l'écart de CPU est de **+0,1 ms** et +21 allocations par
contrôle, sans écart de durée : une partie du +0,2 ms du tableau vient de l'ordre des passes. Le processeur mesuré comprend la
cible d'essai, lancée dans le même programme.

La durée de la requête mesurée ne s'allonge pas en Trace : la valeur plus basse n'a pas d'explication établie, ne la lisez pas
comme un gain. Écrire les fichiers en plus de la sortie d'erreur ne change rien de mesurable en Trace (CPU 4,39 contre 4,32 ms,
durée 5,35 contre 5,40 ms).

**Depuis la mesure par étape** : un contrôle sans redirection écrit une ligne de plus au niveau Trace, `http.step_completed`, et le
numéro d'étape. Médiane de 4 contrôles, comparée à la 2.6.11 sur la même cible :

| | Trace, 2.6.11 | Trace, mesure par étape | Synthèse, 2.6.11 | Synthèse, mesure par étape |
|---|---|---|---|---|
| Sans redirection | 14 lignes, 3 255 octets | 15 lignes, 3 587 octets | 356 octets | 376 octets |
| Deux redirections | 28 lignes, 5 933 octets | 31 lignes, 6 927 octets | 385 octets | 435 octets |

Les tableaux qui suivent datent de la 2.6.9 : comptez environ 10 % de plus en Trace et 6 % de plus en Débogage.

**Charge** : 50 URL toutes les secondes pendant 30 s (1 425 intervalles), une passe par niveau.

| | Info | Débogage | Trace |
|---|---|---|---|
| Créneaux manqués | 0 | 0 | 0 |
| Retard de planification, 95 % des départs sous (ms) : 2.6.4 → 2.6.9 | 0,79 → 0,75 | 0,77 → 0,70 | — → 1,09 |
| CPU sur 30 s (s) : 2.6.4 → 2.6.9 | 6,70 → 6,48 | 6,88 → 6,73 | — → 8,06 |
| Mémoire vive au plus haut (Mio) : 2.6.4 → 2.6.9 | 2,9 → 3,4 | 2,7 → 3,3 | — → 4,1 |
| Lignes perdues | 0 | 0 | 0 |

**Volume par jour**, pour 100 URL contrôlées chaque minute (144 000 contrôles) :

| Niveau | Volume des contrôles | Durée couverte, 5 fichiers de 10 Mio (défaut) | 5 fichiers de 15 Mio |
|---|---|---|---|
| Débogage (2.6.4) | 20 Mo | 2 à 2,7 jours | 3 à 4 jours |
| Débogage | 53 Mo | 19 à 24 h | 1,2 à 1,5 jour |
| Trace | 494 Mo | 2 à 2,5 h | 3 à 3,8 h |

La fourchette va de « le fichier courant vient de tourner » à « il est plein ». Ces durées valent pour un seul fichier. Avec un
fichier par service, chaque service a sa propre rotation : les contrôles restent plus longtemps.

Ajoutez les appels de l'application : en Trace, un appel passé par le serveur web écrit environ 12 lignes et 2,5 Ko (26 lignes et
5 Ko pour la vue d'ensemble). Un onglet qui en fait 3 toutes les 30 s ajoute de l'ordre de 20 Mo par jour (calcul, non mesuré).

**Pour un incident à relire le lendemain**, Trace laissé actif ne suffit pas avec les réglages par défaut : augmentez la taille ou
le nombre de fichiers, ou restez en Débogage et passez en Trace le temps de reproduire.

## Ce qui reste invisible

- Les lignes propres à Node (« Listening on… »), les arrêts brutaux du moteur Go et les journaux de PostgreSQL
  (`docker compose logs db`) ne passent pas par notre liste de champs. Les journaux de PostgreSQL peuvent contenir des valeurs.
- Pas d'étape par étape pour l'inspection TLS, la recherche d'icônes, l'expiration des noms de domaine ni les requêtes vers les
  connecteurs : un début, une fin et l'erreur.
- Les écritures sont en validation automatique : il n'y a pas de ligne « COMMIT ».
- Les événements de la requête sont écrits hors du fil de la mesure, par une file de 256 lignes par exécution. File pleine :
  lignes perdues et annoncées (`log.lines_lost`). Les autres lignes sont écrites sur le moment : si la sortie d'erreur du
  conteneur se bloque, le service attend, comme avant.
- Au démarrage, le serveur web retient ses lignes (500 au plus) tant qu'il n'a pas lu le niveau. Sans réponse de l'API au bout
  d'une minute, il applique Informations.
- Le compteur « Lignes non écrites » de l'administration ne porte que sur l'API. Les autres services l'annoncent par
  `log.lines_lost`.
