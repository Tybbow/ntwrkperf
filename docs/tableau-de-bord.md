# Tableau de bord de l'administration : bilan de la version 2.5.8

Travail mené sur une instance de démonstration isolée (base `monitoring_test`, sites fictifs en `.example`, aucun mail configuré),
sans toucher à la production. Le dépôt de référence est le commit `9c103e8` (version 2.5.7). Guide : ADMIN.md, section « Tableau de
bord ».

## Ce qui a changé

| | Avant | Après |
|---|---|---|
| Sources | trois lectures du navigateur (`admin/stats`, `overview`, `settings/mail`) | une seule, `GET /api/admin/dashboard` (administration seule), calculée côté serveur |
| Titre de la barre | « Domaines par état » pour un compte d'URL | « URL par état ». Les domaines distincts sont un nombre à part |
| Collecte | un bandeau commun, rien sur la fraîcheur des chiffres | ligne d'état (dernière mesure, signal du service, actualisation de l'écran), bandeau avec l'heure du dernier résultat fiable, « Données anciennes » |
| Incidents | un compteur | liste à traiter (gravité, puis ancienneté), dernier constat, durée, action, signaux à surveiller à part |
| Maintenance | absente | maintenance détectée (mesure `maintenance`), jamais le mot configuré |
| Groupes | absents | groupes affectés (racines, sous-groupes), chemin, règle ET / OU, « Dépendance affectée » |
| Historique | aucun | incidents ouverts par heure (heure inconnue distincte de zéro), derniers rétablissements |
| « Voir les incidents » | `/incidents` : erreur 404 | `/fr/incidents?status=open` dans la langue de la page |

### Sources de chaque chiffre

| Chiffre | Source | Unité | Périmètre | Période | Si la source manque | Clic |
|---|---|---|---|---|---|---|
| URL surveillées, par état | `ListMonitors` + dernières mesures + `ComputeStatus` (la règle de `/api/overview`) | URL | tout le site (administration) | dernière mesure | section « urls » indisponible, « Réessayer » | liste des URL filtrée par état |
| Domaines distincts | `COUNT(domains)` | domaines | tout le site | état actuel | idem | |
| Dont en maintenance | dernière mesure récente d'une URL en ligne (`maintenance`) | URL | tout le site | dernière mesure | idem | liste des URL, filtre « En maintenance » |
| Groupes affectés | `groupOverviews` (règles ET / OU du moteur, sans « Sans groupe ») | groupes | tout le site | dernières mesures | section « groups » indisponible | liste des groupes à examiner |
| Incidents ouverts | tables `incidents` et `group_incidents` (non résolus) | incidents | tout le site | stock actuel | section « incidents » indisponible | liste des incidents à traiter (même total) |
| Ouverts sur 24 h | `started_at` des deux tables | incidents | tout le site | 24 h glissantes, résolus ou non | idem | page publique des incidents ouverts |
| Collecte | battement du service, `telemetry.Evaluate`, dernière mesure | état | tout le site | maintenant | « Collecte : état indisponible » | Santé de la plateforme |
| Activité | `started_at` par heure, mesures par heure | incidents | tout le site | 24 heures pleines, la dernière partielle | idem | |
| Exploitation | mesures 24 h, couverture, canaux, abonnés, taille de la base | divers | tout le site | divers | idem | Santé, Journaux, Base de données |

Aucune valeur n'est tirée de `/api/overview` ni du bandeau commun : un visiteur et un administrateur ne voient pas les mêmes ensembles,
et la synthèse administrative n'est jamais rapprochée d'une lecture publique. La configuration de la messagerie n'est plus lue : seul
« configuré ou non » sort.

### Décisions de conception

- **Un seul calcul** : les règles Go existantes (état d'une URL, d'un groupe, santé de la plateforme) servent telles quelles ; aucune
  règle n'est réécrite dans Vue. La synthèse est bornée (50 incidents, 50 groupes, 30 maintenances au plus ; 6 incidents, 5 maintenances et
  5 groupes affichés d'abord, le reste se déplie) et typée (`internal/model/dashboard.go`).
- **Fraîcheur** : l'état de la collecte se juge sur le signal du service (seuils de la santé de la plateforme : en retard après 45 s,
  arrêté après 3 min) et l'âge de la dernière mesure (trois fois la fréquence de l'URL la plus rapide, 2 minutes au moins, plus une
  minute). Une réponse neuve de l'API n'en dit rien.
- **Pas de bilan rassurant** : quand la collecte n'est pas en état, « Aucun incident ouvert » et « Aucun groupe n'est affecté » sont
  remplacés par « Aucune information fiable : les données sont anciennes », et chaque bloc porte « Données anciennes ».
- **Maintenance** : attribut transversal, pas un état. « Dont N en maintenance » ne s'additionne pas aux états, qui totalisent les
  URL. Une URL en pause ou sans mesure récente n'en est jamais une.
- **Signaux à surveiller** : une URL en échec dont l'incident n'est pas ouvert (échecs sous le seuil) ou dont les alertes sont
  coupées. À part, hors du compteur. La durée de la série vient de la première mesure en échec.
- **Durée d'un incident** : depuis son ouverture (le texte le dit). Aucune durée réelle de panne n'est supposée entre deux sondages.
- **Dépendance affectée** : un groupe en ligne dont une dépendance déclarée est touchée est signalé à part, avec le lien déclaré. Il ne
  compte pas parmi les groupes affectés, et aucun « causé par » n'est écrit.
- **Erreurs partielles** : chaque section se range indépendamment (`mergeDashboard`). Une section en échec garde son dernier état,
  le dit, et « Réessayer » ne relit que cette section (`?only=`). Une réponse plus ancienne que celle déjà affichée est ignorée.

## Recette

| Scénario | Vérification |
|---|---|
| 107 domaines, 153 URL (150 en ligne, 2 en échec, 1 en pause) | `TestAdminDashboardURLCounts` : 153 URL, 107 domaines distincts, 150 / 2 / 1 |
| Aucun incident, collecte fraîche | captures « nominal » : « Aucun incident ouvert », derniers rétablissements, « Collecte opérationnelle » |
| URL lente, panne de groupe, sous-groupe partagé | `TestAdminDashboardAPI` : racine et sous-groupe, chemin, domaine partagé compté une fois, incident d'URL rapproché du groupe |
| Réponse 200 avec maintenance, puis retour normal | `TestAdminDashboardAPI` (apparition puis retrait), navigateur : la maintenance disparaît après le retour à la normale, l'incident se résout |
| Fenêtre planifiée et URL en pause | pas de fenêtres planifiées dans ntwrkperf (limite documentée) ; l'URL en pause n'est jamais en maintenance (test) |
| Collecteur arrêté, API partiellement indisponible, historique incomplet | `TestCollectionOf` (huit états), navigateur : service arrêté puis « interrompu » après 3 min, réponse partielle simulée (« Réessayer » relit une section), API arrêtée (premier chargement et lecture suivante) |
| Incident ancien toujours ouvert | `TestAdminDashboardAPI` (ouvert depuis 30 h) ; navigateur : présent dans la liste du tableau de bord et dans la page publique |
| Français et autre langue, clavier, mobile | cinq langues à 1 440 et 360 px, 390 px, 820 px et 1 366 px : aucun débordement horizontal ; 25 éléments interactifs tous nommés, aucun `tabindex` positif, focus visible |

Tests ajoutés : `internal/httpapi/dashboard_test.go` (6 tests), `web/tests/dashboard.test.ts` (5), `web/tests/settingsMenu.test.ts` et
`web/tests/relay.test.ts` (liens de diagnostic, route réservée à l'administration).

## Le lien « Voir les incidents »

Reproduit sur l'ancienne version : le clic menait à `/incidents`, qui n'existe pas hors préfixe de langue (la page publique est
`/fr/incidents`) : « Page introuvable ». Corrigé avec `NuxtLinkLocale` (`{ path: '/incidents', query: { status: 'open' } }`), sans
`/fr` en dur. Vérifié après clic et après actualisation, avec un incident ouvert depuis plus de 24 h (la page publique garde les
incidents ouverts quelle que soit la période) ; le HTML de la page publique ne contient pas l'adresse de l'administration. Les raccourcis
vers les paramètres passent par `settingsLink`, qui s'appuie sur `settingsPath` : Santé de la plateforme et Journaux (carte
« Exploitation ») gardent le dossier `systeme`.

## Mesures

Navigateur Chrome sans écran, 1 440 × 900, cinq passes (médiane), serveur de démonstration sans compression (les tailles
« transférées » sont donc les tailles brutes ; l'estimation gzip est calculée à part). Rien de simulé ici n'est une mesure de
production.

| | Avant | Après |
|---|---|---|
| Lectures de l'API au chargement | 4 (`session`, `admin/stats`, `overview`, `settings/mail`) | 2 (`session`, `admin/dashboard`) |
| Fichiers JavaScript, à froid | 64 | 56 |
| JavaScript transféré, à froid | 614 Kio | 603 Kio |
| JavaScript, estimation gzip -9 des mêmes fichiers | 209 Kio | 204 Kio |
| Requêtes totales, à froid | 102 | 86 |
| Premier rendu / contenu chargé, à froid | 196 ms / 211 ms | 183 ms / 230 ms |
| Premier rendu / contenu chargé, à chaud | 94 ms / 114 ms | 108 ms / 143 ms |
| Premier clic (« Gérer les URL ») | 1 fichier JS, 3 Kio | 4 fichiers JS, 31 Kio |

La première version de la page préchargeait les fiches d'URL (et leurs graphiques, 553 Kio) dès l'ouverture : tous ses liens se
préchargent maintenant à l'interaction (`prefetch-on`), ce qui ramène le total sous celui de l'ancienne page. Contrepartie : le
premier clic coûte 28 Kio de plus que l'ancien (ce clic de test est programmé, sans survol qui aurait préchargé la destination).

Latence de la nouvelle route (médiane de 5 à 7 appels directs, sans le relais web) :

| URL | `admin/dashboard` | réponse | ancienne lecture (`admin/stats` + `overview`) |
|---|---|---|---|
| 64 (61 domaines) | 13 ms | 4,6 Kio | 4 ms + 7 ms |
| 514 (511 domaines) | 29 ms | 8,3 Kio | 3 ms + 11 ms |
| 2 014 (2 011 domaines) | 82 ms | 13,2 Kio | 4 ms + 35 ms |
| 153 URL, 220 000 mesures sur 24 h | 36 ms | | 25 ms + ~10 ms |

La seule lecture proportionnelle aux mesures est le décompte horaire sur 24 h, qui remplace celui de l'ancien `admin/stats` : même
parcours, groupé par heure. Aucune requête par groupe, par URL ou par carte.

## Captures (données fictives)

- Guide : [tableau de bord](captures/tableau-de-bord.png) et [en anglais](captures/en/tableau-de-bord.png).
- Avant / après, situation avec incident, groupe affecté et maintenance :
  [avant](captures/tableau-de-bord/avant-incident-bureau.png), [après](captures/tableau-de-bord/apres-incident-bureau.png).
- Avant / après, situation nominale :
  [avant](captures/tableau-de-bord/avant-nominal-bureau.png), [après](captures/tableau-de-bord/apres-nominal-bureau.png).
- Collecte arrêtée : [bureau](captures/tableau-de-bord/apres-collecte-arretee-bureau.png), [mobile](captures/tableau-de-bord/apres-collecte-arretee-mobile.png).
- 1 366 × 768 : [après](captures/tableau-de-bord/apres-incident-1366.png) (la collecte, les compteurs et les premières anomalies sont
  visibles sans défilement).
- Mobile : [avant](captures/tableau-de-bord/avant-incident-mobile.png), [après](captures/tableau-de-bord/apres-incident-mobile.png) ;
  tablette : [après](captures/tableau-de-bord/apres-incident-tablette.png).

## Fichiers

- Go : `internal/model/dashboard.go`, `internal/db/dashboard.go`, `internal/httpapi/dashboard.go` (+ test), route dans
  `internal/httpapi/server.go`, `web/server/utils/relay.ts`.
- Web : `app/pages/[espace]/index.vue` (réécrite), `app/components/dash/*` (neuf composants), `app/composables/useAdminDashboard.ts`,
  `app/utils/dashboard.ts`, `app/utils/dashKey.ts`, `app/utils/adminSettings.ts` (`settingsLink`, `settingsLabel`),
  `app/utils/types.ts`, `app/pages/[espace]/urls/index.vue` (filtre « En maintenance »).
- Textes : 154 clés `adm.dash.*` dans les cinq langues, traduites depuis le français ; les clés de l'ancien tableau de bord, devenues
  inutiles, sont retirées. Documentation : ADMIN.md, `DocumentationFr.vue`, `DocumentationEn.vue`. Outils : `scripts/captures/` (capture
  du tableau de bord, faux site rejouable à chaud par `overrides.json`).

## Limites et points à arbitrer

- **Pas de maintenance planifiée** : ntwrkperf n'a ni fenêtres ni calendrier. Le tableau de bord n'en montre pas, aucun bouton inactif ;
  la planification est un chantier séparé.
- **Mode privé** : la page publique des incidents demande une connexion de compte. Un administrateur sans compte ne peut pas l'ouvrir ;
  la liste des incidents du tableau de bord (50 au plus, même total que le compteur) lui suffit.
- **Un seul thème** : le site n'a que le thème sombre, donc un seul a été vérifié.
- **Dernier constat d'un groupe** : les membres touchés sont ceux d'aujourd'hui, pas ceux de l'ouverture de l'incident.
- **Heures inconnues** : une heure est « inconnue » quand aucune mesure n'a été reçue pendant l'heure ; elle ne distingue pas une
  installation récente d'une interruption de la collecte.
- **Traductions** : faites par une IA depuis le français, à relire par des locuteurs natifs.
- **Contrôles non faits** : zoom à 200 % ; navigation au clavier réelle touche par touche (l'audit lit les éléments interactifs, leurs
  noms et le focus, sans simuler la touche Tab).
