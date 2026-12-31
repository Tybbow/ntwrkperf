# Reprendre ntwrkperf

Pour un développeur qui reprend le projet : où vit chaque règle, comment la tester, comment livrer sans risque. Le reste est
ailleurs et n'est pas répété ici : l'installation dans [INSTALL.md](../INSTALL.md), l'administration et les métriques internes
dans [ADMIN.md](../ADMIN.md), les versions dans [CHANGELOG.md](../CHANGELOG.md), le vocabulaire dans [glossaire.md](glossaire.md),
les bornes des durées et les limites de l'instrumentation dans [mesure.md](mesure.md).

## Les pièces

| Pièce | Rôle | Fichiers d'entrée |
|---|---|---|
| `cmd/checker` | Planifie et fait les contrôles, écrit les résultats, ouvre et ferme les incidents, envoie les mails et les connecteurs, cumule et purge, inspecte le TLS, publie son état (battement) | `main.go`, `scheduler.go`, `incidents.go`, `notify.go`, `channels.go`, `certificates.go`, `tls.go`, `telemetry.go`, `network.go` |
| `cmd/api` | Sert l'API, surveille le checker (watchdog) et la santé de la plateforme | `main.go`, `watchdog.go`, `platform.go` |
| `internal/probe` | Une requête HTTP découpée en étapes et en phases, les redirections, la réponse attendue, la maintenance, l'inspection TLS | `probe.go`, `steps.go`, `step.go`, `redirect.go`, `assert.go`, `dns.go`, `tlsinspect.go` |
| `internal/db` | Toutes les requêtes SQL, le schéma (rejoué à chaque démarrage), les partitions, les cumuls, le plan de lecture | `schema.sql`, `queries.go`, `series.go`, `retention.go`, `tiers.go`, `populations.go`, `scopes.go`, `certs.go`, `partition.go` |
| `internal/model` | Les types partagés et les règles pures : état d'une URL, état des phases, périmètre d'une mesure, groupes ET / OU, parts de disponibilité | `model.go`, `status.go`, `phases.go`, `scope.go`, `group.go` |
| `internal/httpapi` | Les routes, les droits (clé d'API, compte, visiteur), les formats de sortie (JSON, CSV) | `server.go`, `actor.go`, `monitors.go`, `domains.go`, `export.go`, `platform.go` |
| `internal/telemetry` | L'autosurveillance : compteurs, créneaux, histogrammes, jugement de santé (pur, testable à horloge fixe) | `slots.go`, `hist.go`, `health.go` |
| `web/server` | Le serveur Nuxt : relais vers l'API (et ce que chaque niveau d'accès peut appeler), session d'administration, connexion | `utils/relay.ts`, `utils/admin.ts`, `routes/[espace]/_api/[...path].ts` |
| `web/app` | Les pages et composants ; types des réponses de l'API dans `utils/types.ts` | `pages/`, `components/`, `utils/` |
| Documentation du site | Un article Markdown par page, un menu, des adresses et une recherche tirés de l'arborescence, vérifiés et préparés à la construction | `web/documentation/` (`arborescence.yaml`, `routes.yaml`, `textes.yaml`, `articles/`), `web/modules/documentation/compile.ts` ; suivi et reprise dans [documentation/passation.md](documentation/passation.md) |
| Scripts de rapport | Export quotidien pour Power BI, en Python et en PowerShell, téléchargés depuis la page Rapport | `web/app/assets/scripts/rapport_ntwrkperf.{py,ps1}` |

## Le chemin d'une mesure

1. **Planification** : `Scheduler.sync` relit les URL actives toutes les 10 s et garde une boucle par URL (`scheduler.go`, `start`, `loop`). Un minuteur par URL ; une URL modifiée redémarre sa boucle après la fin de la mesure en cours.
2. **Contrôle** : `probe.RunTrace` (`internal/probe/probe.go`) fait la requête, vérifie la réponse attendue et repère la maintenance. L'enregistreur de `steps.go`, placé devant le transport, date les phases de chaque étape, puis en tire les durées du périmètre de l'URL, l'état des phases et l'endroit d'une panne.
3. **Garde-fou réseau** : un échec alors que le checker n'atteint plus Internet est écarté (`network.go`).
4. **Écriture** : `Store.InsertCheck` (`internal/db/queries.go`) dans la partition du jour (`partition.go`) ; la page reçue est gardée pour un échec ou une maintenance (`keepPage`). Les certificats rencontrés vont dans `monitor_certs`, seulement quand ils changent ou une fois par heure (`keepCerts`, `cmd/checker/certificates.go`).
5. **Incident** : `trackIncident` (`cmd/checker/incidents.go`) ouvre après N échecs de suite, ferme au premier contrôle réussi ; les incidents de groupe suivent (`groups.go`).
6. **Envois** : mails (`notify.go`, `accountnotify.go`, `groupnotify.go`), connecteurs et tickets (`channels.go`, `tickets.go`), chacun avec ses nouveaux essais.
7. **Cumuls et purge** : chaque heure, `RollupChecks` puis `PurgeChecks` (`internal/db/retention.go`).
8. **Lecture** : `MonitorStats`, `Series`, `domainSummaries` choisissent mesures brutes ou cumuls avec `planTiers` (`tiers.go`) et servent `/api/monitors/{id}/stats`, `/series`, `/api/domains`. Dans la période des mesures brutes, les heures déjà cumulées se lisent dans leur cumul quand il donne exactement le même résultat (`hourlyCut`, `series.go`) ; le p95 et la moyenne tronquée se calculent en Go sur les durées que la base envoie sans les trier (`percentileCont`, `trimmedMean`).
9. **Relais** : le serveur Nuxt transmet en filtrant par niveau d'accès (`web/server/utils/relay.ts`, et `internal/httpapi/actor.go` côté API).
10. **Affichage** : `web/app/pages/monitors/[id].vue`, `components/DomainsPage.vue`, `ImpactMap.vue`… ; textes dans `web/i18n/locales`.
11. **CSV** : `/api/monitors/{id}/export` (`internal/httpapi/export.go`), relu par les scripts de rapport qui écrivent `urls.csv`, `disponibilite_*.csv` et `mesures_*.csv`.

## Règles sensibles

| Règle | Source de vérité | Consommateurs | Tests |
|---|---|---|---|
| État d'une URL (en échec = dernier contrôle échoué, lent = N fois au-delà d'un seuil) | `model.ComputeStatus` (`internal/model/status.go`) | listes, domaines, groupes, carte | `internal/model/status_test.go` (caractérisation), `internal/db/store_test.go` |
| Incident après N échecs de suite, maintenance ignorée | `cmd/checker/incidents.go` | mails, connecteurs, page Incidents | `incidents_test.go`, `alerts_test.go` |
| Phase en échec : donnée par le moteur d'après les événements de l'étape, jamais déduite d'une durée ni d'un texte d'erreur | `recorder.finish` (`internal/probe/steps.go`), `Check.Failed` (`internal/model/phases.go`) | API, pages, alertes, tickets, journaux, exports, autosurveillance | `internal/probe/steps_test.go`, `late_events_test.go`, `internal/httpapi/scope_test.go`, `cmd/checker/diagnosis_test.go` |
| Encodage de `checks.phases` : un seul fichier le connaît, une valeur enregistrée ne change jamais de sens, NULL et une valeur impossible se lisent comme inconnus | `internal/model/phases.go` | `populations.go` (masques SQL), API, exports | `internal/model/phases_test.go` |
| Périmètre : deux durées ne se comparent que si elles couvrent la même chose. Après un changement, une lecture garde le dernier périmètre de la période et dit combien de mesures elle écarte. La disponibilité les garde toutes | `Scope.Comparable` (`internal/model/scope.go`), `internal/db/scopes.go`, table `monitor_scopes` | statistiques, séries, p95 des listes, cumuls (`classes`, `parts`), seuils, temps habituel, scripts de rapport | `internal/model/scope_test.go`, `internal/db/scopes_test.go`, `web/tests/measureScope.test.ts` |
| Une lenteur qui se ferme parce que le périmètre a changé n'est pas un retour à la normale (`closed_reason = scope_changed`, « Suivi interrompu ») | `cmd/checker/incidents.go`, `groups.go` | mails, connecteurs, tickets, page Incidents | `cmd/checker/scope_incidents_test.go` |
| Moyenne d'une phase : sur les mesures où elle a eu lieu. Une mesure sans état enregistré compte dans chaque phase, même à 0, comme avant | `populations.go`, `retention.go` (`ran`, `ok_runs`) | indicateurs, graphiques, exports | `internal/db/scopes_test.go`, `internal/httpapi/scope_test.go` (`TestShapeStatsMatchesShapedChecks`) |
| Populations de latence (réussis hors maintenance / chronométrés hors maintenance) | `internal/db/populations.go` | statistiques, p95 des listes, graphiques, cumuls, temps habituel | `retention_test.go` (`TestMaintenanceStaysOutOfDurations`, `TestRollupStatsKeepSuccessOnlyDurations`) |
| Maintenance : réussite technique sans durée (ses temps, gardés à part dans `maint`, ne servent qu'à la courbe), part à part dans les 100 % | `probe.inMaintenance`, `model.Stats.FillShares` | disponibilité, incidents, statistiques | `internal/probe/maintenance_test.go`, `retention_test.go` |
| Maintenance planifiée : intervalles [début, fin[, jugés au départ du contrôle, suspension prioritaire, historique jamais réécrit, une mesure faite pendant une plage compte en maintenance même en échec | `internal/maintenance` (calcul des occurrences), `model.PlannedAt`, `db/maintenance.go`, `cmd/checker/maintenance.go` | checker, API, listes, barres d'historique | `internal/maintenance`, `cmd/checker/maintenance_test.go`, `httpapi/maintenance_test.go`, `db/maintenance_series_test.go` |
| Cumuls : tranches UTC, lus en entier, version et recalcul une fois | `retention.go` (`rollupVersion`), `tiers.go` (`planTiers`) | statistiques, séries, export par heure ou jour | `retention_test.go`, `series_test.go`, `coverage_test.go` |
| Période demandée et période analysée | `tierPlan.coverage` (`tiers.go`) | `/stats`, bouton « Période de calcul » | `coverage_test.go`, `httpapi/series_test.go` |
| Un cumul d'une heure à la place de ses mesures brutes : comptes de toute tranche entière, tranche d'une heure d'une URL ; seulement s'il est complet, aux seuils actuels (colonne `limits`, v ≥ 5) et non purgé | `hourlyCut` (`series.go`), marques des mesures en retard (`insertCheck`, `refreshLate`, `store.go` ; table `rollup_dirty`), `refreshMarked` et `refreshLimits` (`retention.go`) | historiques des listes et des groupes, export par heure | `equality_test.go` (contre l'ancien code, `reference_test.go`), `late_test.go` (écritures en retard pendant une publication) |
| Une adresse n'est lue que si l'affichage s'en sert (ni au chargement, ni au changement de période, ni à l'actualisation) | `listReads` (`web/app/utils`), option `enabled` de `useApi` | liste des domaines et des groupes, carte | `web/tests/listReads.test.ts`, `scripts/appels-web.sh` (navigateur) |
| Groupes ET / OU, trois niveaux | `model.EvaluateGroups`, `db.SetGroupParent` | état des groupes, alertes de groupe, carte | `internal/model/group_test.go`, `internal/db/subgroups_test.go` |
| Battement : 15 s, périmé à 45 s, arrêté à 3 min | `telemetry.BeatEvery`, `BeatStale`, `BeatStopped` | checker, watchdog, bandeau des pages, santé de la plateforme | `cmd/api/watchdog_test.go`, `internal/telemetry` |
| Créneaux et rapprochement de la collecte | `telemetry.Slots`, `SlotCounts.Reconciled` | santé de la plateforme | `internal/telemetry`, `cmd/checker/telemetry_test.go` |
| Un abonnement par mail n'est pas une permission : les droits de l'adresse se relisent juste avant chaque envoi, sans droits lus rien ne part, une alerte retenue ne part jamais plus tard. Seule l'autorisation d'un administrateur est enregistrée (`granted`, `all_granted`) | `db.SubscriberRights` (`internal/db/subscriber_rights.go`), `accountDomains` (`perimeter.go`) pour ce que voit un compte | envois (`notify.go`, `groupnotify.go`), création d'un abonnement (`maySubscribe`), page « Abonnés », page des liens des mails | `cmd/checker/subscriber_access_test.go`, `subscriber_rights_test.go`, `internal/httpapi/subscription_access_test.go`, `internal/db/subscriber_rights_test.go` |
| Un secret enregistré (SMTP, proxy, connecteurs) ne sert que pour la destination et le compte où il a été saisi : même protocole, même serveur, même port, même identifiant, et pour un connecteur même adresse entière, même conversation, même projet ou même table. Pour une autre configuration, l'API demande une nouvelle saisie avant toute connexion et sans rien écrire | `secrets.Keep`, appliqué par `KeepMailPassword` et `KeepProxyPassword` (`internal/db`) et par `channel.Config.Merge` ; ce qui identifie chaque réglage : `mail.Config.SameAccount`, `proxy.Config.SameAccount`, `channel.Config.target` | enregistrement et essai des réglages et des connecteurs, formulaires (`web/app/utils/savedPassword.ts`) | `internal/httpapi/saved_password_test.go`, `channel_config_test.go`, `internal/channel/merge_test.go`, `web/tests/savedPassword.test.ts` |
| Après une redirection, ce qui est saisi pour une URL (en-têtes, identifiant, corps) ne va qu'à son origine : même protocole, même hôte, même port. Une redirection qui demanderait d'envoyer le corps ailleurs est refusée | `redirector` (`internal/probe/redirect.go`) | chaque contrôle, essai compris | `internal/probe/redirect_test.go` |
| Valeurs par défaut d'une nouvelle URL : une seule source. Un champ absent prend la valeur enregistrée par l'administrateur, sinon celle d'origine. Un champ présent l'emporte, même `false` | `defaultMonitor` (`internal/httpapi/monitors.go`), `builtinDefaults` et `newMonitorBase` (`settings.go`), renvoyées aux espaces par `GET /api/spaces`. Le site en garde une copie, `ORIGINAL_DEFAULTS` (`web/app/utils/alertForm.ts`) | formulaires de l'administration et de « Mes URL », API, import CSV, essais | `internal/httpapi/defaults_test.go`, `web/tests/newUrlDefaults.test.ts` (le fichier `web/tests/fixtures/defaults.json` est comparé des deux côtés) |
| Nombre maximal de redirections : le même pour toutes les URL, 9 par défaut, jamais plus de 10, même écrit à la main dans la base. Lu une fois au début de chaque contrôle | `probe.SetMaxRedirects`, `redirector.follow`, `model.TopMaxRedirects`. `db.ProbeSettings` le lit avec le serveur DNS, en une requête | contrôles planifiés et immédiats, essais | `internal/probe/limit_test.go`, `internal/httpapi/defaults_test.go`, `cmd/checker/max_redirects_test.go` |
| Une erreur, une adresse ou un en-tête de réponse ne montre jamais un identifiant, une valeur de paramètre ou un cookie. La même règle s'applique à l'écriture et à la lecture | `internal/redact`, appelé par `cleanErr` et `headerList` (`internal/probe`), par `safeError` (`internal/db`) et `DecodeTrace` | API, exports, alertes, pages, journaux | `internal/redact/redact_test.go`, `internal/probe/safe_errors_test.go`, `internal/httpapi/safe_errors_test.go` (lit toutes les routes GET) |
| Certificats : chaque destination https d'un parcours compte, jamais un proxy. La synthèse garde l'échéance la plus proche et son hôte. Une alerte par certificat, par seuil et par domaine. Elle appartient au domaine : si l'URL qui la porte est supprimée ou change de domaine, une autre la reprend | `recorder.certs` (`internal/probe/steps.go`), `internal/db/certs.go`, `AddCertAlerts` et `leaveCertAlerts` (`internal/db/alerts.go`), `certSummaries` (`internal/httpapi/monitors.go`) | cadenas, pages, alertes, connecteurs | `certs_test.go` (`internal/probe`, `internal/db`, `internal/httpapi`), `cmd/checker/certificates_test.go`, `web/tests/tlsHosts.test.ts` |
| Inspection TLS : une par hôte surveillé et par jour, aussitôt après un changement de certificat. Elle ne se montre que dans un domaine dont une URL surveille cet hôte | `tlsWatch`, `tlsOnce` (`cmd/checker/tls.go`), `domainTLS` (`internal/httpapi/domains.go`) | fenêtre du cadenas | `cmd/checker/certificates_test.go`, `internal/httpapi/certs_test.go` |
| Qui peut appeler quoi | `web/server/utils/relay.ts` (`allowed`) et `internal/httpapi/actor.go` | toutes les pages | `web/tests/relay.test.ts`, `internal/httpapi/perimeter_test.go` |
| Clé d’API personnelle : lecture seule, périmètre du compte, même pour un administrateur ; la base n’en garde que l’empreinte | `serveKey` et `keyReads` (`actor.go`), `keyAllowed` (`relay.ts`) | scripts des comptes | `internal/httpapi/apikeys_test.go`, `web/tests/relay.test.ts` |
| Documentation : chaque route de l'API a une page ou une raison d'absence, chaque lien interne existe, un identifiant de page ne change jamais | `arborescence.yaml` et `routes.yaml`, `compileDocs` (une erreur arrête la construction) | menu, recherche, plan du site, anciens liens | `web/tests/documentation.test.ts` (routes comparées à `server.go`, droits comparés à `relay.ts`) |
| Forme des réponses JSON | les structs de `internal/model` | `web/app/utils/types.ts` | `internal/model/contract_test.go` + `web/tests/contracts.test.ts` |
| Colonnes des rapports Power BI | `export.go`, scripts Python et PowerShell | Power BI | `web/tests/reportScripts.test.ts` |
| Fichiers, archives et manifestes des rapports, les mêmes dans les deux scripts | scripts Python et PowerShell | les archives des utilisateurs, Power BI | `web/tests/reportScriptsRun.test.ts` |
| Journaux : seuls les champs prévus sortent, jamais une valeur saisie ou reçue, une synthèse par contrôle sur toute sortie | `internal/logging/fields.go` (et `web/server/utils/log.ts`) | les trois services, archive de support | `callsites_test.go` (tout champ écrit dans le code est dans la liste), `cmd/checker/journal_test.go`, `httpapi/journal_test.go`, `web/tests/logs.test.ts` |

Une nouvelle ligne de journal passe par `logging.Info(ctx, …)` (ou `Trace`, `Debug`, `Warn`, `Error`) avec un nom d'événement, et
un champ nouveau s'ajoute à la liste avec sa forme. Voir [journalisation.md](journalisation.md).

## Installer et contrôler

Prérequis : Go 1.26, Node 22 ou 24, Docker (pour PostgreSQL 17). En production, seule la voie Docker Compose est prise en
charge (Linux, ou Windows et macOS avec Docker Desktop) : voir INSTALL.md.

```sh
scripts/check.sh          # tout : gofmt, vet, tests Go -race sur une base jetable, tests web, typage strict, construction
scripts/check.sh --go     # Go seulement
scripts/check.sh --web    # web seulement
```

Sans `TEST_DATABASE_URL`, le script démarre une base PostgreSQL jetable dans Docker et la supprime à la fin. Avec, il utilise
la base donnée, **jamais celle de production** : les tests y écrivent et y suppriment des lignes. Les paquets partagent la base,
d'où `-p 1` ; un test qui s'ignore faute de base fait échouer le script (sans base, 86 tests Go s'ignorent). La CI
(`.github/workflows/ci.yml`) lance le même script, sans rien déployer.

Après un changement voulu de la forme des réponses : `go test ./internal/model -run TestJSONContracts -update`, puis mettre à
jour `web/app/utils/types.ts` jusqu'à ce que `npm test` passe.

Vitesse et appels (voir [vitesse.md](vitesse.md)) : le banc des lectures de séries (`go test -tags vitesse`, il vide la base :
seulement une base jetable) et le test navigateur des appels par écran (`scripts/appels-web.sh`, sur une API de test). Ni l'un ni
l'autre n'est lancé par `scripts/check.sh` : ils demandent un jeu de données, Chrome et plusieurs minutes.

## Sauvegarder, restaurer, revenir en arrière

Vérifié sur une base jetable (une base 2.2.1 avec des mesures, passée à la version actuelle, sauvegardée et restaurée) :

- **Sauvegarde** : `docker compose exec -T db pg_dump -U monitoring monitoring | gzip > sauvegarde.sql.gz` (INSTALL.md).
- **Restauration des données** : dans une base vide, `gunzip -c sauvegarde.sql.gz | docker compose exec -T db psql -U monitoring -d monitoring -v ON_ERROR_STOP=1`. Mesures, sommes et maintenance identiques ; l'API redémarre dessus (le schéma rejoué ne change rien).
- **Retour du binaire** : une version antérieure (2.2.1 vérifiée) démarre sur une base passée à la version actuelle ; elle ignore les tables et colonnes qu'elle ne connaît pas, et recalcule les cumuls à sa propre version tant que les mesures brutes existent.
- **Migration inverse** : il n'y en a pas. Les ajouts au schéma restent en place (sans gêne) ; pour revenir exactement à l'état d'avant, restaurer la sauvegarde faite avant la mise à jour.

## Diagnostic de départ

- **Checker silencieux** : Paramètres > Exploitation > Santé de la plateforme (battement, créneaux démarrés, dernier résultat). Puis `docker compose logs --tail=100 checker`. Battement présent mais aucun créneau démarré : planificateur bloqué.
- **Trous dans l'historique** : créneaux manqués (mesures plus longues que l'intervalle), mesures écartées (réseau du checker interrompu), écritures perdues (base) : les trois se lisent dans la santé de la plateforme. Une période ancienne sans cumul : mesures brutes purgées avant d'être cumulées.
- **Statistique inattendue** : vérifier la population (réussis hors maintenance pour les indicateurs, chronométrés échecs compris pour les graphiques), le « ≈ » (lu dans les cumuls) et le bouton « Période de calcul » (bornes déplacées).
- **Session indisponible** : la page affiche que la connexion ne peut pas être vérifiée (le serveur web n'a pas joint l'API) ; les sessions d'administration sont signées avec une clé tirée au démarrage du serveur web, donc un redémarrage les ferme toutes (`web/server/utils/admin.ts`).

## Décisions

- **Deux populations de latence, pas une** : les indicateurs décrivent le service quand il répond (réussis hors maintenance) ; les graphiques montrent ce qui s'est passé (échecs chronométrés compris). Les fusionner ferait mentir l'un ou l'autre.
- **Maintenance réussie mais sans durée** : elle ne doit ni ouvrir d'incident ni compter comme panne, et sa page rapide fausserait le p95.
- **Pas de ligne par étape en base** : elle triplerait la place d'une mesure avec deux redirections, pour un détail que « Tester sans enregistrer » donne à la demande. Quatre colonnes suffisent aux statistiques.
- **Une ancienne mesure garde un périmètre inconnu** : un code 301 ne dit pas si l'URL suivait les redirections. Rien n'est reconstitué.
- **Pas d'arrêt anticipé sur une boucle de redirections** : une adresse déjà demandée peut répondre autrement la fois suivante. La limite borne le nombre de requêtes, et le message nomme la boucle.
- **Le temps non attribué est montré, pas réparti** : l'ajouter à une phase ferait une somme juste avec une durée fausse.
- **Pas d'inspection TLS pour les destinations de redirection** : leur certificat, déjà reçu pendant la mesure, suffit aux alertes. Une inspection ouvrirait une dizaine de connexions de plus chez un tiers.
- **Tranches UTC** : un cumul est le même pour tous les fuseaux ; le jour local n'est pas un cumul (il se lit en heures).
- **Un cumul se lit en entier** : on ne sait pas répartir ses requêtes ; les bornes réellement lues sont dites (`coverage`).
- **Contrat JSON par exemples plutôt que génération de types** : les types TypeScript portent des commentaires et des unions que la génération perdrait ; le test compare les réponses réelles aux types, sans nouvel outil.
- **`envOr` en double** (cmd/api, cmd/checker) : six lignes, deux programmes ; un paquet de plus coûterait davantage.
- **staticcheck n'est pas lancé** : son installation n'a pas pu se faire ici ; `go vet` et la recherche de code mort par les sources le remplacent. À ajouter à `scripts/check.sh` quand il est disponible.
