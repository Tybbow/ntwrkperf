# Écarts relevés pendant la migration

Différences entre l’application, ses textes et les guides du dépôt, constatées sur la version 2.6.11. Les écarts traités sont réunis dans
« Corrigé », en fin de page. Pour les autres, les articles décrivent le comportement réel de l’application. Les codes ne sont jamais réutilisés.

« Mesuré » signifie que le cas a été reproduit sur une installation d’essai. « Lu » signifie qu’il vient de la lecture du code.

## À traiter en premier

| Code | Constat | Conséquence | Correction proposée |
|---|---|---|---|
| E1 | Sans HTTPS, le site refuse toute connexion à une autre adresse que `PUBLIC_URL` (`sameOrigin`, `web/server/utils/admin.ts`). Par défaut, le port 3000 est ouvert au réseau et `PUBLIC_URL` vaut `http://localhost:3000`. Mesuré pour l’administration, un compte et une invitation. | Depuis un autre poste, une installation neuve affiche « Le service est momentanément indisponible. Réessayez dans un instant. », sans indiquer la cause. | Nommer la cause dans le message de l’administration. Dans `install.sh` et `install.ps1`, préciser que l’adresse sert aussi à la connexion, et pas seulement aux « liens des mails ». |
| E2 | Le mode choisi dans `install.sh` ou `install.ps1` n’est appliqué que si le script démarre lui-même les services. Lu. | Une installation voulue en mode Privé démarre en mode Interne, lisible sans compte, si les services sont lancés à la main. Le script ne le signale pas. | Afficher un rappel à la fin du script, ou enregistrer le choix dans `.env`. |
| E3 | La page « Connexion » conseille de demander une nouvelle invitation en cas de mot de passe oublié. L’API la refuse pour un compte actif (`resendInvite`, `internal/httpapi/users.go`). Mesuré. | La seule solution est de supprimer le compte, avec son espace et ses mesures. | Permettre l’envoi d’une nouvelle invitation à un compte actif. |
| E4 | L’export par jour coupe les journées à minuit UTC et écarte la dernière (`exportSummaries`, `internal/httpapi/export.go`). Mesuré. | Depuis Paris, l’export du mois de novembre contient 29 jours. Celui de la veille est vide. | Couper les journées selon le fuseau demandé, ou refuser l’appel avec un message. |
| E5 | Sans HTTPS, « Copier » affiche « Copié » alors que le lien d’invitation n’est pas copié (`comptes.vue`). Mesuré. Les boutons de `CodeBlock.vue` et d’`AccountKeys.vue` ne font rien et n’affichent rien. | L’administrateur colle un autre texte sans le savoir. | Reprendre la solution des articles, qui sélectionnent le texte et indiquent le raccourci (`DocsProse.vue`). |

## E30 : la disponibilité diffère entre le rapport et l’interface après une maintenance

**État** : ouvert. La phrase corrigée de la page Rapport signale la différence, elle ne supprime pas l’écart entre les calculs.

Une maintenance est planifiée, ou détectée grâce au terme de maintenance de l’URL. Trois calculs coexistent. Mesuré avec 100 contrôles sur
une journée : 90 réussis, 3 pages de maintenance détectées, 4 réponses 503 pendant une maintenance planifiée et 3 réponses 503 hors maintenance.

| Où | Calcul | Résultat |
|---|---|---|
| Page d’une URL (`up_pct`) | Contrôles réussis hors maintenance ÷ tous les contrôles | 90 %, avec 7 % de maintenance et 3 % d’indisponibilité |
| Listes, page d’un domaine, barre de gauche (`uptime_pct`) | La maintenance compte comme disponible, même en échec si elle est planifiée | 97 % |
| `disponibilite_….csv` et résumé JSON des scripts de rapport, mesure DAX de Power BI | Le même calcul, repris de `uptime_pct` et de `successes` | 97 %, `reussies` = 97 |
| `mesures_….csv` et export par contrôle | Le résultat brut de chaque contrôle | 93 lignes sur 100 avec `succes` à `true` |
| Export par heure ou par jour | Le total des résultats bruts | `reussies` = 93, alors que la colonne du même nom vaut 97 dans le rapport |

- **Conséquences** : pour la même URL et la même période, un rapport remis à un client annonce 97 %, la page de l’URL 90 %, et un calcul refait
  à partir des mesures du même rapport 93 %. Un échec pendant une maintenance planifiée est un échec dans un fichier et une réussite dans l’autre.
- **Fichiers et fonctions** : `availableSQL` et `maintenanceSQL` (`internal/db/populations.go`), `MonitorStats` et `addRollupStats`
  (`internal/db/queries.go`), `Stats.FillShares` (`internal/model/model.go`), `exportSummaryRow` (`internal/httpapi/export.go`),
  `ligne_disponibilite` et `ajouter` (`rapport_ntwrkperf.py`), leurs équivalents dans `rapport_ntwrkperf.ps1`.
- **Reproduction** : planifier une maintenance sur une URL, y provoquer un échec, attendre la fin de la journée, puis comparer
  `GET /api/monitors/{id}/stats?range=yesterday`, la page de l’URL et les deux fichiers du rapport.
- **Correction proposée** : ajouter `maintenance`, `indisponibles` et `disponibilite_hors_maintenance_pct` à `disponibilite_….csv`, et une colonne
  `maintenance` aux exports, sans changer les colonnes existantes. Choisir ensuite la valeur mise en avant dans l’interface et dans le rapport.
- **Décision à prendre** : une maintenance planifiée est-elle retirée du calcul, comptée comme disponible ou comptée à part ? La réponse dépend de
  l’engagement de service.
- **Tests à prévoir** : un même jeu de contrôles, avec les deux sortes de maintenance, lu par la page, les listes, les trois exports et les deux scripts.

## Comportement de l’application

| Code | Constat | Ce que dit la documentation |
|---|---|---|
| E6 | `PUT /api/settings/accounts` accepte `invites_per_day` à 0, mais la valeur est relue comme 20 (`withDefaults`, `internal/db/account_settings.go`). Mesuré. | La référence donne une plage de 1 à 1 000. |
| E7 | `PUT /api/settings/site` enregistre les affichages avant de contrôler les autres champs (`internal/httpapi/admin.go`). Un appel refusé peut donc avoir changé `views`. Mesuré. | La référence le signale. |
| E9 | Les erreurs du proxy ne sont jamais traduites. `errorText.ts` les attend en début de phrase, alors qu’elles suivent `Get "https://…":`. Mesuré. La boucle de redirections l’est depuis que son message est enregistré seul. | Les articles citent le message tel qu’il s’affiche. |
| E10 | `PATCH …/maintenance/{series}` sans `request_key` répond « donnez un nom à l’intervention », même si le nom est présent (`replaceMaintenance`). Mesuré. | La référence demande d’envoyer tous les champs, `request_key` compris. |
| E11 | Une période `range` illisible ou de plus de 365 jours est remplacée par 24 heures, sans erreur. `from` et `to` sont ignorés hors des mesures brutes. Mesuré. | « Choisir une période et parcourir les résultats » le précise. |
| E12 | À l’adresse du site, une lecture refusée devient « Requête invalide » et ne nomme plus le paramètre en cause (`web/server/utils/relay.ts`). Mesuré. | « Erreurs et limites de l’API » conseille de comparer les paramètres avec la référence. |
| E13 | `HTTP_PROXY`, `HTTPS_PROXY` et `NO_PROXY` n’ont aucun effet depuis `.env` : `docker-compose.yml` ne les transmet pas. ADMIN.md et l’aide de la page « Proxy » disent le contraire. Lu. | L’article renvoie au réglage de l’administration. |
| E14 | Quand PostgreSQL est figé sans être arrêté, l’API et les pages ne répondent pas pendant 15 secondes au moins. Mesuré. | L’article « Santé de la plateforme » demande un délai maximum à l’outil de surveillance. |
| E15 | En développement, `nuxi dev` refuse le texte `adm.form.jsonChecksHelp`, qui contient « < ». La construction de production l’accepte. Mesuré. | Sans objet. |

## Textes de l’interface

| Code | Texte | Écart |
|---|---|---|
| E16 | Légende et aide de la ruche | Le fond reste vert pour un domaine en échec. Seul le contour devient rouge. |
| E17 | Aide des noms de domaine (`adx.alertes.domainNote`) | La date de fin est recherchée pour tous les domaines qui ont une URL active, pas seulement pour ceux dont l’alerte de panne est activée. |
| E18 | « Cumuls d’une heure », « Cumuls d’un jour » et « Cumuls » | Les graphiques et l’aide disent « agrégats ». |
| E20 | Aide et résumé du mode du site | Le mode Privé n’est pas décrit. |
| E21 | `help.dns.0`, `help.i3`, `help.i8` | Le bouton s’appelle « Tester sans enregistrer ». Les périodes commencent à 15 minutes, et non 1 heure. La lenteur est jaune, et non orange. |
| E22 | Aide de la page Santé (`help.sante.4`) et ADMIN.md | Ils conseillent de surveiller `/health` depuis une autre machine. L’installation fournie ne l’expose pas. L’article propose `/api/site` ou une règle nginx. |
| E23 | Aide des dépendances (`adm.deps.help`) et ADMIN.md | Les dépendances sont annoncées en violet. La couleur appliquée est un bleu-vert, le violet étant réservé à la maintenance. |

## Guides du dépôt

| Code | Fichier | Écart |
|---|---|---|
| E24 | ADMIN.md | Menu « ⋯ » qui n’existe plus, « quatre affichages » au lieu de cinq, chemin en anglais dans la partie française, règle des doublons sans la version IP. `docker compose ps` ne montre pas un service arrêté, il faut ajouter `--all`. |
| E25 | INSTALL.md | L’en-tête `Host` ne contrôle plus l’origine des modifications dès que `PUBLIC_URL` a une valeur. L’adresse du serveur est proposée sans parler de `PUBLIC_URL` (E1). |
| E27 | `docs/cartographie.md`, `docs/glossaire.md` | Clé de maintenance annoncée en bleu au lieu de violet. « Résumés » au lieu d’« agrégats ». |
| E28 | `.env.example`, `docker-compose.yml`, `install.sh`, `install.ps1`, `internal/logging/config.go`, `internal/httpapi/logs.go`, `internal/i18n/messages.go` | Chemin « Paramètres > Système », remplacé par « Exploitation » et « Accès et sécurité ». Page « Envoi des mails » au lieu de « Envoi des e-mails ». |

## Anomalies de l’API relevées à l’étape 1

Elles restent ouvertes et feront l’objet d’un chantier séparé. Le détail (reproduction, correction, tests) est dans
`features/portail-documentaire/anomalies-api-documentation.md`, un dossier de travail qui n’est pas versionné.

| N° | Anomalie | Conséquence principale | À corriger |
|---|---|---|---|
| 1 | Les prochaines maintenances sont refusées aux comptes (`GET /api/maintenance/next`) | Le message demande la clé de l’installation à un simple compte | Code et texte |
| 2 | Les réglages d’une URL sont introuvables avec la clé de l’installation | Erreur 404 pour une URL qui existe | Code et texte |
| 3 | Un refus de lecture devient une erreur 503 | Le lecteur croit le service en panne | Code |
| 4 | Le site répond 200 après une création | Un script qui attend 201 conclut à un échec | Code |
| 5 | `PATCH` modifie l’adresse, la méthode et le code attendu d’une URL | Un domaine peut perdre ses abonnés et son groupe | Code ou texte, après une décision |
| 6 | La règle du code 409 est incomplète | Le lecteur ne sait pas quoi changer | Texte, corrigé dans la nouvelle documentation |
| 7 | L’état `maintenance` manque dans la liste des états | Une maintenance peut passer pour une panne | Texte, corrigé dans la nouvelle documentation |
| 8 | Hors de Docker, les dates suivent le fuseau de la machine | Décalage d’une ou deux heures dans certains scripts | Code |

## Corrigé

| Code | Correction |
|---|---|
| E8 | Sans valeurs par défaut enregistrées, le formulaire ne suivait pas les redirections, alors qu’une URL créée par l’API les suivait. L’administration, « Mes URL », l’API, l’import CSV et « Tester sans enregistrer » partent maintenant des mêmes valeurs, qui suivent les redirections à l’origine. Un choix enregistré par l’administrateur est conservé. |
| E19 | « Checker », « Réseau de la sonde », « service de mesure » et « Vérificateur de mesures » deviennent « service de collecte » dans l’interface, les messages des alertes du système et les guides, en cinq langues. `checker` reste le nom du conteneur, du programme et des champs de l’API. |
| E24, en partie | ADMIN.md donne toutes les valeurs de `status` d’un webhook. |
| E26 | README.md, README.en.md, PRODUCT.md et la page de présentation dans les cinq langues ne disent plus que la somme des phases « fait toujours le temps total ». Le temps non attribué s’affiche dans « Tester sans enregistrer ». Le périmètre de la mesure se choisit par URL, et chaque étape d’une redirection est mesurée à part. Les bornes et les limites sont dans [mesure.md](../mesure.md). |
| E27, en partie | `docs/glossaire.md` définit « Service de collecte ». |
| E29 | Les exemples de l’ancienne documentation utilisent un identifiant de dix caractères. Les trois versions du script d’export ont été exécutées avec un identifiant réel. |
| E30, texte seulement | La page Rapport indiquait que la disponibilité du fichier est celle de l’interface. La phrase est corrigée en français et en anglais (`RapportFr.vue`, `RapportEn.vue`). Le calcul reste à trancher. |
