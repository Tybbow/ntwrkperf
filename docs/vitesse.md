# Vitesse des séries et appels de l'interface (2.5.0, 2.5.1)

Ce rapport rend compte de la refonte des lectures de séries et de la suppression des appels redondants de la 2.5.0 : ce qui a
été mesuré, ce qui a changé, ce qui protège chaque changement, ce qui n'a pas été fait et pourquoi, et comment tout rejouer.
Toutes les mesures ont été faites sur une base PostgreSQL 17 jetable, avec des données synthétiques ; aucune base partagée n'a
été touchée. Une contre-expertise indépendante de la 2.5.0 a trouvé un défaut, corrigé en 2.5.1, et rectifié trois points de
ce rapport : voir la partie 12.

## 1. En bref

- **Aucun résultat ne change.** Chaque lecture réécrite est comparée à l'ancien code (gardé dans `internal/db/reference_test.go`)
  sur des cas difficiles : effectifs, instants, minimum, maximum, médiane et p95 identiques au bit près, moyennes à 1e-9 près
  (voir 4.3). Le JSON servi par l'API est identique, comparé champ par champ sur 16 adresses.
- **Séries sur 7 et 30 jours** : les historiques des listes et des groupes, et l'export par heure, se lisent dans les résumés
  par heure quand ils donnent exactement le même résultat. Sur 30 jours : historiques des domaines 271 → 12 ms, des groupes
  193 → 10 ms, export par heure 147 → 8 ms (API, médianes). La fiche d'une URL et la page d'un domaine gardent les mesures
  brutes (le p95 de plusieurs heures ne se déduit pas des p95 horaires) mais calculent leurs quantiles sans faire trier toutes
  les mesures par la base : série de la fiche 139 → 61 ms, statistiques 68 → 34 ms, page d'un domaine 475 → 340 ms.
- **Appels supprimés** : 7 appels de l'interface sans consommateur ou en double, démontrés puis supprimés, et 2 lectures SQL
  inutiles de l'API (voir 5), protégés par un test navigateur qui échoue sur l'ancien site et passe sur le nouveau. Pour un compte connecté, la session n'est plus vérifiée
  avant chaque appel relayé : 8 vérifications de moins par page, 12 de moins par cycle d'actualisation.
- **Coût** : une colonne de plus dans les résumés et un recalcul unique des résumés (4 s pour 460 000 mesures). Deux petites
  requêtes de plus pour une série lue dans les résumés.

## 2. Méthode

**Données.** 10 URL interrogées chaque minute, rangées en 4 domaines (4, 3, 2 et 1 URL), sur 31 jours jusqu'au moment de
l'essai : les 30 jours UTC complets qui précèdent minuit en comptent 432 000. 2 % de réponses 503, dont la moitié sans
durée ; une requête sur 23 est une page de maintenance en 200 ; une sur 11 passe par un proxy ; seuils de lenteur sur le
total et le premier octet. Les tests d'égalité ajoutent séparément : trous, URL muette, mesure écrite en retard, seuil changé,
mesures brutes purgées, résumés horaires purgés avec elles, mesures jusqu'à l'heure en cours. Les essais de l'interface
ajoutent trois groupes imbriqués (Production › Europe › Paris) et un domaine sans groupe.

**Machine.** Un poste de 16 cœurs qui fait tourner d'autres conteneurs : les temps sont bimodaux (un même appel prend tantôt
x, tantôt 2x). C'est pourquoi chaque chiffre est une médiane, donnée avec ses extrêmes, et que les variantes sont alternées.
PostgreSQL 17.12 en conteneur, `shared_buffers=160MB`, `work_mem=4MB` (valeurs par défaut de l'image), parallélisme par
défaut (2 processus par requête).

**Trois niveaux de mesure.**

| Niveau | Outil | Ce qu'il mesure |
|---|---|---|
| Base et Go | `internal/db/vitesse_test.go` (étiquette `vitesse`) | Chaque lecture, avant (ancien code) et après, 1 passage de chauffe puis 7 passages alternés ; requêtes SQL, temps d'exécution et de planification dans la base (`pg_stat_statements`), reste en Go et dans le pilote ; puis le tout pendant une ingestion simultanée (dix écritures à la suite puis 100 ms de pause, en continu : 84 écritures par seconde mesurées). Coût des résumés. |
| API | relais HTTP, deux API (ancienne et nouvelle) sur la même base | Chaque adresse, 1 chauffe puis 15 passages alternés, en visiteur ; octets ; requêtes SQL (minimum de 5 essais, pour écarter les tâches de fond) ; comparaison du JSON. |
| Interface | `scripts/appels-web.sh` : Chrome sans écran (protocole DevTools) et relais compteur devant l'API | Appels vus par le navigateur et appels arrivés à l'API (le rendu serveur compris, invisible dans le navigateur), par action, sur deux vrais cycles d'actualisation de 30 s ; octets ; travail cumulé de l'API et durée de bout en bout ; délai jusqu'à l'affichage des données. Écrans : 5 tours alternés. |

Le banc de la 2.2.1 (archive `essais-vitesse-ntwrkperf.zip`) a servi de repère : même jeu de données, mêmes repères « 10 URL
par heure sur 7 et 30 jours UTC ». Son générateur n'a pas été lancé : il transforme le texte de la 2.2.1, et les règles de
population ont changé depuis (la maintenance sort des durées en 2.4.0). Le banc actuel retrouve ses ordres de grandeur pour le
code d'avant (1 383 ms contre 1 525 ms sur 30 jours, 234 ms contre 333 ms sur 7 jours).

## 3. Référence : de l'écran à la requête SQL

Le pas d'une série vient du nombre de points demandé (`chooseStep`, pas « rond » donnant au plus ce nombre de points, jamais
plus fin que l'intervalle de l'URL ni que la résolution qui reste) : 48 points pour les listes et la page d'un domaine, 120
pour la fiche.

| Période | 48 points (listes, groupes, domaine) | 120 points (fiche) | Export « par heure » |
|---|---|---|---|
| 24 h | 30 min | 15 min | — |
| 7 j | 6 h | 2 h | 1 h |
| 30 j | 24 h | 6 h | 1 h |

Aucun écran ne demande un pas d'une heure : seul l'export par heure (fiche, « 7 j par heure », « 30 j par heure », et les
scripts qui l'appellent) lit des tranches d'une heure. Le repère « 31 ms » de l'archive (10 URL, pas d'une heure) ne concerne
donc que lui.

| Écran (composant) | Déclencheur | Adresse | Gestionnaire Go | Lecture | Champs consommés |
|---|---|---|---|---|---|
| Liste des domaines (`DomainsPage.vue`) | rendu serveur | `/api/domains` | `listDomains` → `domainSummaries` | `ListDomains` (disponibilité et p95 sur 24 h), `ListMonitors`, `RecentChecks`, `Stats24h`, icônes, TLS | tout le résumé de chaque domaine |
| | montage, période, 30 s | `/api/domains/series?fields=counts&points=48` | `allDomainsSeries` → `seriesPerStep` | `SeriesCounts` par domaine | `checks`, `successes`, `violations` (barres, tri par historique, infobulles) |
| | montage, 30 s | `/api/overview` (partagé avec l'en-tête, la barre de gauche, le bandeau) | `overview` | états, `OverviewCounts` | décomptes, disponibilité 24 h |
| | rendu serveur, 30 s | `/api/groups` (partagé avec l'en-tête) | `listGroups` | `ListGroups` | arbre, filtre par groupe |
| Affichage par groupe | mode groupes, 30 s | `/api/groups/overview` | `groupsOverview` | état de chaque URL, incidents de groupe | état, décomptes de chaque groupe |
| | mode groupes, période, 30 s | `/api/groups/series?points=48` | `groupsSeries` | `SeriesCounts` des domaines de tous les groupes, sommés | `checks`, `successes`, `violations` |
| Carte (`ImpactMap.vue`) | vue carte, 30 s | `/api/monitors` | `listMonitors` | URL et leur état | arbre jusqu'aux URL |
| Page d'un domaine (`domains/[id].vue`) | rendu serveur, 30 s | `/api/domains/{id}` | `getDomain` | `domainSummaries(id)` | tout |
| | montage, période, 30 s | `/api/domains/{id}/series?points=48` | `domainSeries` | `Series` complète, une par URL | `p95_total_ms` (courbes), `checks`, `successes`, `violations` (barres, bandes) |
| Fiche d'une URL (`monitors/[id].vue`) | montage, période, 30 s | `/api/monitors/{id}/stats` | `monitorStats` | `MonitorStats` | disponibilité, parts, médiane, p95, p99, moyenne tronquée, moyennes par phase |
| | montage, période, 30 s | `/api/monitors/{id}/series?points=120` (et `&status=` avec un filtre) | `monitorSeries` | `Series` complète | moyennes par phase, min, max, p95, moyenne tronquée, taille, comptes |
| | données brutes | `/api/monitors/{id}/checks` par fenêtres d'un jour, 6 en parallèle | `listChecks` | `ListChecks` | chaque mesure |
| | export « par heure » | `/api/monitors/{id}/export?precision=hour` | `exportSummaries` | `Series` au pas d'une heure | tout |

**Droits.** Le serveur web relaie chaque appel avec la clé d'API et, selon l'appelant, l'en-tête visiteur ou le jeton du compte ;
l'API calcule alors le périmètre (domaines visibles) et chaque lecture le respecte (`ListDomains`, `ListMonitors` et la nouvelle
`DomainNames` filtrent sur lui). Les mesures ont été faites en visiteur (le cas public le plus fréquent) ; le parcours « compte »
du test navigateur vérifie qu'un compte garde ses droits.

**Bornes.** Une série aligne son début sur son pas (`from.Truncate(step)`) : ses tranches sont entières, et la première peut
commencer avant la période demandée. Les statistiques gardent les bornes exactes [de, à[ et disent la période réellement
analysée quand des résumés entrent en jeu (`coverage`, 2.4.0).

## 4. Lectures de séries

### 4.1 Ce qui coûtait

`EXPLAIN (ANALYZE, BUFFERS, SETTINGS, TIMING OFF)` sur la base jetable :

- **Série complète (ancien code)** : pour la moyenne tronquée, une fenêtre `row_number() OVER (PARTITION BY gid, t ORDER BY NOT
  measured, total_ms)` triait toutes les mesures de la période, avec toutes leurs colonnes et les seuils de l'URL (132 octets
  par ligne). Le tri débordait sur disque : 5 Mo pour une URL sur 30 jours (153 ms d'exécution), 15 à 23 Mo par processus pour
  10 URL (888 ms). Le p95 (`percentile_cont`) triait ensuite chaque tranche une deuxième fois.
- **Statistiques** : une première requête avec médiane, p95 et p99 (trois agrégats ordonnés), puis une seconde qui relisait
  toutes les mesures réussies et les triait pour la moyenne tronquée.
- **Comptes** (`SeriesCounts`) : déjà sobres (une agrégation par hachage, en parallèle), mais ils relisent toutes les mesures
  brutes de la période : 432 000 lignes pour 10 URL sur 30 jours (55 à 97 ms d'exécution, 10 à 24 ms de planification sur 31
  partitions).
- **Contrôles du plan** (`planTiers`) : 4 à 8 petites requêtes par lecture, dont un comptage des mesures d'un jour entier ; une
  dizaine de millisecondes au plus. Inchangés.

Variantes essayées et écartées : tout en SQL avec un tableau trié et une fonction de moyenne tronquée (1 188 ms au lieu de
880 : un agrégat ordonné interdit l'agrégation parallèle) ; une sous-requête `OFFSET 0` pour réduire la largeur des lignes avant
le tri (perd le parallélisme : 187 à 379 ms) ; une requête étroite limitée au p95 pour la page d'un domaine (135 à 162 ms, pas
mieux : le coût restant est la lecture de 172 000 lignes brutes, pas le tri).

### 4.2 Ce qui a changé

1. **Lecture brute** (`rawBuckets`, `series.go`) : la base agrège en parallèle sans trier les mesures (`array_agg` non ordonné
   des durées mesurées) ; Go trie les durées de chaque tranche et calcule le p95 avec la formule de `percentile_cont`
   (interpolation linéaire, mêmes arrondis : une conversion empêche Go de fusionner multiplication et addition) et la moyenne
   tronquée en additionnant de la plus petite à la plus grande, comme le faisait la requête. Le dépassement de seuil est
   calculé avant le tri, sans transporter les seuils.
2. **Statistiques** (`MonitorStats`, `queries.go`) : une requête au lieu de deux ; médiane, p95, p99 et moyenne tronquée en Go,
   même méthode.
3. **Résumés horaires à la place des mesures brutes** (`hourlyCut`, `series.go`). Une heure entière de la période des mesures
   brutes se lit dans son résumé :
   - pour des **comptes** (requêtes, réussies, au-delà d'un seuil) : ils s'additionnent, quelle que soit la tranche (2 h, 6 h,
     24 h) et que la série soit par URL ou par domaine ;
   - pour **toute une tranche** quand elle dure une heure et porte sur une URL (export par heure) : le p95 et la moyenne
     tronquée sont alors ceux de l'heure, calculés sur ses mesures brutes.

   Jamais pour le p95 ou la moyenne tronquée de plusieurs heures ou de plusieurs URL. Et seulement si le résumé donne exactement
   le résultat des mesures brutes :
   - l'heure a été traitée par le calcul habituel (avant le dernier résumé fait, et finie depuis au moins 10 minutes) ; une
     heure traitée sans ligne pour une URL est une heure sans mesure, sauf si la purge des résumés y a laissé un trou (alors
     tout se lit en brut) ;
   - le résumé a été calculé avec les seuils actuels de l'URL : nouvelle colonne `limits`, résumés en version 5. Un seul résumé
     aux anciens seuils (ou d'une version plus ancienne) et toute la période se lit en brut ;
   - aucun filtre par code HTTP (les résumés n'en gardent pas le détail).

   Pour que cela reste vrai : une mesure enregistrée plus de 5 minutes après la fin de son heure (normalement impossible, une
   heure n'est résumée que 10 minutes après sa fin et une mesure s'enregistre au plus 5 minutes et 5 secondes après son départ)
   marque son heure et son jour dans la même requête qu'elle (`rollup_dirty`, `insertCheck`, `store.go`, depuis la 2.5.1) ; tant
   qu'une heure est marquée, les séries la lisent en brut ; le passage horaire refait la tranche et retire la marque, sauf si
   une autre mesure l'a renouvelée entre-temps (`refreshMarked`, `retention.go`). Le résumé déjà publié est aussi refait tout
   de suite, en raccourci (`refreshLate`). Une mesure à l'heure ne coûte rien de plus. Après un changement de seuil, le passage
   horaire refait les résumés concernés, seulement sur les heures déjà résumées (`refreshLimits`, `retention.go`).
4. **Lectures inutiles retirées des gestionnaires** : `/api/domains/series`, `/api/groups/series`, `/api/domains/{id}/series`,
   `/api/domains/{id}/tls` et les abonnements d'un compte appelaient `ListDomains` (disponibilité et p95 sur 24 h de tous les
   domaines, deux parcours des mesures du jour) pour n'en garder que les identifiants ; `/api/groups/overview` appelait en plus
   `domainSummaries` (p95 sur 24 h de chaque URL, icônes, TLS) pour n'en garder que l'état de chaque URL. Ils lisent désormais
   `DomainNames` (identifiants et noms, même périmètre) et l'état des URL seul.

### 4.3 Exactitude

`internal/db/equality_test.go` compare `Series`, `SeriesCounts` et `MonitorStats` à l'ancien code, par URL et par domaine, aux
pas de 15 min, 1 h, 2 h, 6 h et 24 h, sur trois fenêtres (jusqu'à maintenant avec l'heure en cours, de 00 h 30 à 03 h 30, et
une fenêtre qui commence avant les mesures), après chaque événement : résumés à jour, mesure écrite en retard, seuil changé,
résumés recalculés, mesures purgées (et l'heure de la purge entamée), résumés horaires purgés avec elles. Un second test vérifie
qu'un changement de seuil ne fait jamais résumer une heure pas encore résumable. `internal/db/late_test.go` (2.5.1) couvre les
mesures écrites en retard pendant la publication d'un résumé (partie 12). Le banc compare de même chaque passage.

- **Exacts** : instants, nombre et ordre des tranches, requêtes, réussies, au-delà d'un seuil, minimum, maximum, médiane, p99,
  p95 (au bit près ; aussi le p95 lu dans le résumé d'une heure, calculé par `percentile_cont` sur les mêmes mesures).
- **À 1e-9 près (relatif)** : les moyennes par phase, la moyenne tronquée lue dans un résumé, et le p95 d'une tranche faite de
  plusieurs résumés (mesures purgées, moyenne pondérée déjà approchée avant). Une somme de nombres à virgule dépend de l'ordre
  des additions, et cet ordre dépend du plan de la base (tri, agrégation parallèle, plan générique après cinq exécutions) :
  l'ancien code ne donnait pas toujours le même dernier chiffre d'un appel à l'autre. Écarts relevés : de l'ordre de 1e-15.
- **JSON** : identique sur les 16 adresses du banc HTTP. Les instants des tranches sont désormais toujours écrits en UTC ; ils
  l'étaient déjà dans les conteneurs (image sans fuseau), mais une API lancée hors conteneur avec un fuseau écrivait les
  tranches lues en brut avec ce fuseau et les tranches vides en UTC.

Fenêtre de 00 h 30 à 03 h 30 : une série ne garde pas ces bornes exactes, elle les aligne sur son pas (de 00 h à 04 h au pas
d'une heure) ; l'heure de 03 h, si elle n'est pas finie, se lit en brut, les heures entières déjà résumées dans leurs
résumés. Les statistiques, elles, gardent les bornes exactes et ne lisent des résumés que pour les mesures purgées (règle de
la 2.4.0, inchangée). Chaque mesure compte une fois : résumés et mesures brutes se lisent sur des intervalles [début, fin[
qui ne se recouvrent pas.

**Règles métier vérifiées, sans écart** : p95 « nominal » des statistiques sur les requêtes réussies hors maintenance ; p95
des graphiques sur les requêtes chronométrées hors maintenance (503 avec durée comprise, 503 sans durée exclue) ; maintenance
en 200 comptée dans la disponibilité mais pas dans les durées ; tranche sans mesure présente avec zéro requête ; tranche en
cours omise si elle est vide. Une seule règle diffère selon la source, et elle n'est pas nouvelle : les violations d'un résumé
dont les mesures brutes sont purgées gardent les seuils de son calcul (documentée depuis la 2.2).

### 4.4 Où les mesures brutes restent nécessaires

- Le p95 et la moyenne tronquée d'une tranche de plusieurs heures (fiche à 2 h et 6 h, page d'un domaine à 6 h et 24 h) ou de
  plusieurs URL : ils ne se déduisent pas des p95 horaires. Une représentation exacte demanderait de garder dans chaque résumé
  toutes les durées de l'heure (60 valeurs par URL et par heure, soit la taille des mesures brutes pendant toute la
  conservation des résumés) : non fait.
- Les moyennes de ces tranches seraient exactes depuis les résumés (sommes et poids), mais la requête brute les calcule de toute
  façon pour le p95 : les lire à part n'économiserait rien.
- Les pas plus fins qu'une heure (vue 24 h), l'heure en cours et les 10 minutes qui suivent la fin d'une heure.
- Un filtre par code HTTP, un résumé calculé avec d'anciens seuils (jusqu'au passage horaire suivant), une version de résumé
  antérieure (jusqu'au recalcul), un trou de purge.

## 5. Appels supprimés

| Appel supprimé | Déclencheur | Consommateur | Test qui protège |
|---|---|---|---|
| `/api/domains/series` en affichage par groupe (chargement, changement de période, chaque cycle) | requête réactive de `useApi` et rappel `r3` dans `useLive` | aucun : l'affichage par groupe montre les historiques des groupes | `appels-web` : « groupes, 7 j puis 30 j », « carte par groupe » ; `listReads.test.ts` |
| `/api/domains/series` sur la carte (chaque cycle) | rappel `r3` dans `useLive` | aucun : la carte ne montre pas d'historique | « bascules d'affichage » |
| `/api/groups/series` sur la carte par groupe (chargement, chaque cycle) | `onMounted(refreshGroups)`, `refreshGroups` dans `useLive` | aucun | « carte par groupe » |
| `/api/groups/overview` au changement de période | watcher `[inGroups, range]` → `refreshGroups` | l'état des groupes ne dépend pas de la période | « groupes, 7 j puis 30 j » |
| `/api/monitors` pendant le rendu serveur de la carte ouverte directement | `watch(view, …, { immediate: true })` exécuté aussi sur le serveur, sans attendre sa réponse | selon le moment : si la réponse arrivait avant la fin du rendu, le navigateur la reprenait (1 lecture, faite par le serveur) ; sinon il relisait (2 lectures). La contre-expertise n'a observé que le premier cas ; notre banc, le second. Après : toujours 1 lecture, par le navigateur | « carte par groupe » |
| `/api/monitors/{id}/checks` pendant le rendu serveur de la fiche en données brutes : autant de lectures que le navigateur en fait (14 sur notre jeu de 7 jours, 15 sur celui de la contre-expertise : le nombre dépend des données et de la pagination) | watcher immédiat `[rawOn, range, id]` exécuté aussi sur le serveur | aucun : le navigateur relisait tout | « fiche en données brutes » |
| `/api/auth/me` avant chaque appel relayé d'un compte connecté (8 par page, 12 par cycle) | `currentUser` dans le relais public | aucun : l'API vérifie elle-même le jeton transmis | « compte connecté » |
| Lectures SQL de `ListDomains` (24 h) dans les séries, la page TLS d'un domaine et les abonnements | gestionnaires Go | seulement les identifiants servaient | JSON identique (banc HTTP), tests `httpapi` existants |
| `domainSummaries` (p95 24 h par URL, icônes, TLS) dans l'état des groupes | `groupsOverview` | seulement l'état de chaque URL servait | JSON identique, `groups_test.go` |

Une adresse qui redevient utile est relue tout de suite (retour de la carte à la liste, passage du mode groupes au mode
domaines), sans attendre le cycle suivant. Les lectures servies par le rendu serveur pour le référencement (`/api/domains`,
`/api/groups`, page d'un domaine) sont gardées.

Vérifiés et **sans doublon** : `/api/groups`, lu par l'en-tête et la liste, ne part qu'une fois (rendu serveur, même clé) ;
`/api/overview`, lu par quatre composants, une fois par cycle ; une réponse tardive (7 j retardée de 2,5 s, puis 30 j) n'écrase
pas la dernière sélection (chaque période a sa propre entrée) ; la grille réutilise les données de la liste.

## 6. Tableaux avant / après

### 6.1 Par requête et résolution

Base et Go (banc `vitesse_test.go`), médiane de 7 passages [min – max], en millisecondes ; « brut » : la nouvelle lecture
brute seule, sans résumés.

| Lecture | Pas | 7 j avant | 7 j après | 30 j avant | 30 j après |
|---|---|---|---|---|---|
| Repère de l'archive : 10 URL, 30 j UTC complets, série complète | 1 h | 234 [176–313] | 7,3 [6,8–10] | 1 383 [974–1 392] | 23 [17–33] |
| — même lecture, brut seul | 1 h | | 203 [102–206] | | 931 [472–946] |
| Repère : 10 URL, comptes | 1 h | 69 [35–74] | 6,1 [4,4–8,1] | 287 [146–312] | 21 [16–24] |
| Export par heure, 1 URL | 1 h | 20 [19–35] | 4,7 [3,6–5,8] | 146 [82–153] | 4,5 [3,3–9,6] |
| Fiche : série, 1 URL | 2 h / 6 h | 20 [19–35] | 12 [12–22] | 143 [81–146] | 95 [44–106] |
| Fiche : statistiques, 1 URL | — | 20 [15–25] | 15 [9,7–17] | 92 [67–97] | 51 [49–55] |
| Page d'un domaine : série, 4 URL | 6 h / 24 h | 77 [73–135] | 43 [42–91] | 563 [437–592] | 359 [344–367] |
| Liste : comptes des 4 domaines | 6 h / 24 h | 26 [26–63] | 4,8 [4,5–7,4] | 259 [84–494] | 18 [17–21] |

Les lectures d'écran portent sur « maintenant moins 7 ou 30 jours » jusqu'à maintenant, avec des mesures avant le début de la
période (chemin complet de `planTiers`). Pendant une ingestion simultanée (dix écritures à la suite puis 100 ms de pause,
3 230 mesures écrites pendant les lectures ; mesuré ensuite en 2.5.1 : 84 écritures par seconde), les médianes sur 30 jours restent du même ordre : comptes de la liste 246 → 17 ms, page d'un domaine
552 → 318 ms, export 137 → 4,7 ms, série de la fiche 139 → 90 ms, statistiques 89 → 49 ms.

Répartition d'un appel sur 30 jours (moyenne de 5 appels) : requêtes SQL, exécution et planification dans la base, reste
(Go, pilote, réseau local).

| Lecture | Requêtes avant → après | Exécution SQL avant → après | Planification | Go et pilote avant → après |
|---|---|---|---|---|
| Repère 10 URL, série 1 h | 5 → 6 | 1 192 → 17 | 2,7 → 2,4 | 9,3 → 9,2 |
| Repère 10 URL, comptes 1 h | 5 → 6 | 139 → 11 | 1,6 → 1,6 | 4,2 → 4,9 |
| Export par heure | 5 → 6 | 79 → 3,8 | 1,6 → 1,7 | 2,7 → 1,7 |
| Fiche : série | 5 → 5 | 81 → 63 | 1,6 → 2,3 | 2,4 → 3,5 |
| Fiche : statistiques | 9 → 8 | 64 → 29 | 2,6 → 2,2 | 4,7 → 13 |
| Page d'un domaine | 8 → 8 | 417 → 347 | 3,0 → 3,4 | 5,9 → 6,7 |
| Liste : comptes | 8 → 10 | 96 → 15 | 6,1 → 4,4 | 4,0 → 3,6 |

Le travail passé de la base à Go reste petit : 13 ms pour trier et parcourir les 43 000 durées des statistiques d'un mois.

API (relais HTTP, en visiteur), médiane de 15 passages [min – max] en millisecondes, octets de la réponse (inchangés), requêtes
SQL d'un appel :

| Adresse | 7 j avant | 7 j après | 30 j avant | 30 j après | SQL avant → après |
|---|---|---|---|---|---|
| `/api/domains/series?fields=counts&points=48` | 57 [40–88] | 7,0 [4,6–17] | 271 [148–332] | 12 [9,3–18] | 9 → 11 (7 j), 12 → 14 (30 j) |
| `/api/groups/series?points=48` | 42 [40–78] | 6,8 [4,1–8,3] | 193 [144–278] | 10 [9,4–20] | 10 → 12, 13 → 15 |
| `/api/domains/{id}/series?points=48` | 103 [79–143] | 73 [42–107] | 475 [240–585] | 340 [168–363] | 9 → 9, 12 → 12 |
| `/api/monitors/{id}/series?points=120` | 21 [20–35] | 11 [11–22] | 139 [81–178] | 61 [45–95] | 9 → 9 |
| `/api/monitors/{id}/stats` | 23 [14–26] | 10 [9,0–15] | 68 [50–98] | 34 [30–52] | 12 → 11 |
| `/api/monitors/{id}/export?precision=hour` | 34 [21–39] | 3,4 [2,5–5,1] | 147 [84–181] | 8,4 [4,6–8,9] | 8 → 9 |
| `/api/groups/overview` | 29 [14–50] | 3,1 [2,0–5,6] | | | 9 → 6 |

`/api/domains`, `/api/groups` et `/api/overview` (code inchangé) restent dans le bruit de la machine (14 à 24 ms, 0,5 ms,
5 à 7 ms selon les séries). Les deux requêtes SQL de plus d'une série lue dans les résumés sont la recherche du dernier
résumé fait et la lecture des résumés ; elles coûtent moins d'une milliseconde.

**Coût des résumés** (10 URL, 30 jours) : création complète 2,4 à 4,1 s ; passage horaire habituel 89 à 143 ms ; recalcul unique
en version 5, 3,6 à 4,2 s (environ 10 s par million de mesures) ; une URL dont un seuil a changé, 30 jours recalculés en 390 à
420 ms au passage suivant ; une mesure écrite à l'heure 1,5 à 2,3 ms (inchangé : aucune requête de plus), une mesure écrite en
retard dans une heure déjà résumée 12 à 23 ms (le résumé de son heure et de son jour est refait).

### 6.2 Par écran et action

Appels arrivés à l'API, rendu serveur compris (le navigateur seul en voit moins), en visiteur sauf mention. Les relectures de
`/api/site` par le serveur web (voir 7) sont comptées à part.

| Écran et action | Appels à l'API avant → après | Octets avant → après | Détail |
|---|---|---|---|
| Carte par groupe, ouverture directe | 10 → 7 | 55,6 → 16,3 Kio | − séries des domaines, − séries des groupes, − la seconde lecture de `/api/monitors` quand elle avait lieu (voir 5 ; la contre-expertise compte 9 → 7) |
| Carte par groupe, deux cycles de 30 s | 18 → 14 | 86,8 → 35,6 Kio | − 2 séries des domaines, − 2 séries des groupes |
| Groupes, ouverture à 7 j | 8 → 7 | 21,9 → 13,1 Kio | − séries des domaines |
| Groupes, passage de 7 j à 30 j | 3 → 1 | 20,7 → 9,6 Kio | seule la série des groupes |
| Liste, passage à la carte puis un cycle | 7 → 6 | 28,0 → 16,2 Kio | − séries des domaines |
| Carte, retour à la liste | 0 → 1 | 0 → 13,7 Kio | la série, redevenue utile, est relue aussitôt |
| Fiche ouverte en données brutes (7 j) | 38 → 24 | 5 209 → 2 627 Kio | − les lectures de mesures du rendu serveur (14 ici, 15 pour la contre-expertise) |
| Compte connecté, ouverture de la liste | 16 → 9 | 18,2 → 16,8 Kio | − 7 vérifications de session |
| Compte connecté, un cycle | 24 → 12 | 34,8 → 32,4 Kio | − 12 vérifications de session |
| Compte connecté, page Incidents | 21 → 12 | 17,2 → 15,4 Kio | − 9 vérifications de session |
| Liste des domaines, ouverture ; deux cycles | 6 ; 12 | inchangés | aucun doublon trouvé |
| Panne de la série (503) pendant deux cycles | 8 → 8 | inchangés | reprises gardées (voir 7) |

Écrans ouverts à 7 et 30 jours, 5 tours alternés, médianes [min – max] : appels à l'API, travail cumulé de l'API (somme des
durées des appels, en parallèle), durée de bout en bout (du premier départ à la dernière réponse) et délai jusqu'à l'affichage
des données (depuis la navigation), en millisecondes.

| Écran | Appels | Travail de l'API avant → après | Bout en bout avant → après | Données affichées avant → après |
|---|---|---|---|---|
| Liste des domaines, 7 j | 7 → 7 | 92 [85–113] → 57 [43–75] | 330 → 277 | 398 [338–440] → 366 [321–388] |
| Liste des domaines, 30 j | 7 → 7 | 352 [299–410] → 89 [66–131] | 464 → 162 | 532 [431–545] → 235 [225–243] |
| Liste des groupes, 7 j | 9 → 8 | 209 [172–235] → 64 [55–103] | 196 → 146 | 251 [186–316] → 203 [161–227] |
| Liste des groupes, 30 j | 9 → 8 | 627 [600–669] → 90 [84–111] | 421 → 157 | 449 [395–559] → 235 [157–258] |
| Page d'un domaine, 7 j | 7 → 7 | 149 [96–154] → 69 [65–96] | 236 → 148 | 354 [297–378] → 204 [182–248] |
| Page d'un domaine, 30 j | 7 → 7 | 426 [294–468] → 193 [119–236] | 477 → 268 | 547 [461–692] → 352 [303–385] |
| Fiche d'une URL, 7 j | 11 → 11 | 143 [114–200] → 164 [117–183] | 155 → 184 | 236 [216–351] → 329 [225–366] |
| Fiche d'une URL, 30 j | 12 → 11 | 335 [308–480] → 281 [252–298] | 289 → 194 | 376 [279–433] → 342 [296–351] |

La fiche à 7 jours ne montre pas de gain de bout en bout : ses 11 appels partent ensemble, et sous cette concurrence les
écarts suivent la charge de la machine (un appel au code inchangé, `/api/monitors/{id}`, y passe de 16 à 30 ms d'un tour à
l'autre). Mesurés seuls, sa série et ses statistiques gagnent 8 et 5 ms. Gain non acquis à ce niveau, donc non présenté comme
tel.

## 7. Ce qui n'a pas été changé

- **`/api/site` relu par le serveur web** : `readSite` garde le mode du site 15 s ; quand ce délai expire pendant un cycle,
  chaque appel relayé à ce moment le relit (jusqu'à 6 lectures identiques par cycle). La seule correction serait de partager
  la lecture en cours, ce que la consigne exclut (ni cache, ni mutualisation des requêtes en vol). Antérieur à la 2.5.0.
- **Reprises après erreur** : une lecture qui reçoit une 5xx est retentée une fois par le navigateur et une fois par le serveur
  web (comportement d'`ofetch`), soit 4 appels à l'API par lecture en échec. Ce sont des reprises, gardées telles quelles ; il
  n'y a pas de relance en boucle (test « panne et reprise »).
- **Index partiel des erreurs** (`ON checks(monitor_id, checked_at) WHERE NOT success`, essai de l'archive : 21 → 1,7 ms pour
  `ErrorGroups` sur 30 jours) : non retenu. PostgreSQL 17 ne le crée pas `CONCURRENTLY` sur une table partitionnée : au
  démarrage de l'API, il bloquerait les écritures du checker le temps de parcourir toutes les partitions, au risque de perdre
  des mesures (délai d'écriture de 5 s) sur une grande base. Le gain absolu (20 ms sur la fiche) ne le justifie pas.
- **Contrôles de `planTiers`** (4 à 8 petites requêtes par lecture) : gardés, ils établissent ce qui se lit en brut et en
  résumés ; une dizaine de millisecondes au plus.
- **Documentation du site** (`Documentation*.vue`) : rien de visible ne change pour l'utilisateur (mêmes chiffres, mêmes
  adresses) ; ADMIN.md décrit la lecture des résumés, la mise à jour et le retour arrière.

## 8. Limites

- Données synthétiques, régulières (une mesure par minute, valeurs calculées) ; 10 URL. Sur une grande installation, les gains
  des lectures de résumés croissent avec le nombre d'URL (le brut grandit avec les mesures, les résumés avec les heures) ; ceux
  de la lecture brute restent ceux d'une lecture de toutes les lignes.
- Machine partagée, temps bimodaux : seules les médianes et leurs extrêmes ont un sens, les écarts de moins de 30 % entre deux
  écrans ne sont pas significatifs.
- `work_mem` par défaut (4 Mo) : la lecture brute de la page d'un domaine trie encore sur disque ; une base mieux dotée en
  mémoire irait plus vite avant comme après.
- Les résumés ne suivent pas une modification faite à la main dans la base (tables `checks`, `checks_hourly`, `checks_daily`) :
  les historiques des heures touchées peuvent alors différer des mesures brutes. L'application elle-même n'écrit les mesures que
  par `InsertCheck` et ne les modifie jamais.
- Une écriture en retard n'est reconnue que par l'horloge de l'écrivain : un décalage d'horloge de plus de 5 minutes entre l'API
  ou le checker et le calcul des résumés lui échapperait (le délai de 10 minutes des résumés suppose déjà ces horloges
  d'accord).
- Délai d'affichage : mesuré dans un Chrome local, sans réseau ni limitation du processeur ; c'est la part du serveur qu'il
  montre, pas l'expérience d'un poste distant.
- Concurrence : un appelant à la fois. Plusieurs visiteurs en même temps n'ont pas été simulés, sauf l'ingestion simultanée du
  banc Go.

## 9. Fichiers modifiés

| Fichier | Changement |
|---|---|
| `internal/db/series.go` | lecture brute sans tri en base (`rawBuckets`), quantiles en Go (`percentileCont`, `trimmedMean`), résumés horaires à la place du brut (`hourlyCut`) |
| `internal/db/queries.go` | `MonitorStats` en une requête ; `DomainNames` |
| `internal/db/retention.go` | résumés v5 avec `limits`, `refreshLimits`, filtre par URL de `rollupRange` |
| `internal/db/store.go` | `InsertCheck` refait le résumé d'une heure déjà résumée (`refreshLate`) ; en 2.5.1, une mesure en retard marque ses tranches (`rollup_dirty`) |
| `internal/db/retention.go` (2.5.1) | `refreshMarked` : le passage horaire refait les tranches marquées |
| `internal/db/schema.sql` | colonne `limits` des deux tables de résumés ; table `rollup_dirty` (2.5.1) |
| `internal/httpapi/views.go`, `groups.go`, `domains.go`, `accounts.go` | `DomainNames` au lieu de `ListDomains` ; état des groupes sans `domainSummaries` |
| `web/app/components/DomainsPage.vue`, `web/app/utils/listReads.ts`, `web/app/composables/useApi.ts` | lectures conditionnées à l'affichage (`enabled`) |
| `web/app/pages/monitors/[id].vue` | pas de lecture des données brutes pendant le rendu serveur |
| `web/server/api/[...path].ts`, `web/server/utils/userSession.ts`, `web/server/utils/relay.ts` | jeton transmis sans vérification préalable, repli en visiteur sur refus |
| Tests | `internal/db/equality_test.go`, `reference_test.go`, `vitesse_test.go`, `late_test.go` (2.5.1) ; `web/tests/listReads.test.ts` ; `scripts/appels-web.sh`, `appels-web.mjs`, `compteur-api.py` |
| Documentation | `CHANGELOG.md`, `ADMIN.md`, `docs/reprise.md`, ce rapport ; `internal/version/version.go` |

## 10. Retour arrière

1. Revenir au code de la 2.4.2 (image ou `git checkout` de l'étiquette) et redémarrer. La base n'a rien à défaire : la colonne
   `limits` est ignorée par la 2.4.2, qui recalcule ses propres résumés en version 4 au passage horaire suivant (mêmes chiffres
   qu'avant la mise à jour) ; les lectures reviennent toutes au brut.
2. Pour retirer aussi la colonne : `ALTER TABLE checks_hourly DROP COLUMN limits; ALTER TABLE checks_daily DROP COLUMN limits;`
   (sans effet sur la 2.4.2).
3. Revenir ensuite à la 2.5.0 refait le recalcul en version 5, une fois.
4. La table `rollup_dirty` (2.5.1) est ignorée par les versions antérieures ; `DROP TABLE rollup_dirty` la retire. Une 2.5.0
   remise en place ne relit pas ses marques : une heure marquée et pas encore refaite y redeviendrait lisible dans son résumé
   (cas qui suppose une écriture en retard, voir partie 12).

Le serveur web et l'API peuvent revenir séparément : une API 2.4.2 derrière un serveur web 2.5.0 vérifie toujours les jetons
qu'on lui transmet ; un serveur web 2.4.2 devant une API 2.5.0 refait les vérifications de session d'avant, sans autre effet.

## 11. Rejouer

Base jetable (jamais celle de production, jamais `DATABASE_URL` du projet) :

```sh
docker run --rm -d --name ntwrkperf-vitesse -e POSTGRES_USER=lab -e POSTGRES_PASSWORD=lab -e POSTGRES_DB=lab \
  -p 127.0.0.1:55492:5432 postgres:17-alpine -c shared_preload_libraries=pg_stat_statements \
  -c pg_stat_statements.track=all -c pg_stat_statements.track_planning=on
docker exec ntwrkperf-vitesse psql -U lab -d lab -c 'CREATE EXTENSION pg_stat_statements'
```

Égalité avec l'ancien code (fait partie de `scripts/check.sh`) :

```sh
TEST_DATABASE_URL='postgres://lab:lab@127.0.0.1:55492/lab?sslmode=disable' \
  go test -count=1 -run 'TestSeriesAndStatsMatchReference|TestRefreshLimitsKeepsUnfinishedHours' -v ./internal/db
```

Banc de vitesse (vide la base ; 2 minutes environ) :

```sh
NTWRK_VITESSE=jetable TEST_DATABASE_URL='postgres://lab:lab@127.0.0.1:55492/lab?sslmode=disable' \
  go test -tags vitesse -run '^TestVitesse$' -count=1 -v ./internal/db
```

Appels par écran, dans un navigateur (API de test démarrée sur la base du banc, avec au moins un groupe ; site construit ;
5 minutes environ avec les vrais cycles de 30 s, `--rapide` pour les simuler) :

```sh
cd web && NODE_OPTIONS=--max-old-space-size=1800 npx nuxi build && cd ..
API_KEY=<clé de l'API de test> [APPELS_EMAIL=… APPELS_MOT_DE_PASSE=…] scripts/appels-web.sh http://127.0.0.1:<port de l'API>
```

Pour comparer à une version précédente, construire son API et son site dans un dossier à part (`git archive <version>`), les
lancer sur la même base, et passer chaque site à `scripts/appels-web.mjs` derrière son propre relais (`scripts/compteur-api.py`).

## 12. Contre-expertise de la 2.5.0 et correctif 2.5.1

Une contre-expertise indépendante (sources des étiquettes v2.4.2 et v2.5.0, bases jetables, données synthétiques) a confirmé
l'exactitude des tests d'égalité, retrouvé les ordres de grandeur du banc et les appels supprimés, et trouvé un défaut.

**Défaut.** Une mesure écrite en retard pendant la toute première publication du résumé de son heure (le calcul a déjà lu les
mesures, il n'a pas encore publié) n'était comptée nulle part : `refreshLate` ne voyait pas encore de résumé à refaire, le
calcul ne la voyait plus, et les passages suivants repartent de la dernière heure publiée. Le résumé de l'heure restait à
1 contrôle pour 2 mesures brutes, et la série servie le reprenait (100 % de réussite au lieu de 50 % sur cette tranche). La
reproduction impose l'ordre des événements avec un déclencheur de laboratoire ; aucun symptôme en production n'est établi, la
fenêtre suppose une écriture plus de 10 minutes après la fin de son heure.

**Correctif (2.5.1).** La correction proposée par la contre-expertise : une mesure en retard marque ses tranches dans la même
requête qu'elle (`rollup_dirty`), même si le résumé est encore invisible ; une heure marquée se lit en brut ; le passage horaire
refait les tranches marquées et retire chaque marque seulement si sa génération n'a pas changé pendant le recalcul ; un
recalcul en échec garde les marques (et la purge n'a pas lieu) ; une tranche purgée n'est pas recréée ; sans résumés d'une
heure, les marques des heures sont seulement retirées. Les insertions courantes ne changent pas : une seule requête, sans
verrou.

**Réception.** Le test de la contre-expertise, rejoué tel quel sur le code corrigé : 2 contrôles et 1 succès pour H dès la
première lecture, H+2 conservé, 3 contrôles au jour, mêmes résultats après deux passages ; ses deux témoins (mesure après la
publication, seule ou avec une autre en même temps) restent conformes. `internal/db/late_test.go` reprend ces cas et ajoute
le résumé du jour, une heure d'abord vide et un recalcul en échec ; les quatre premiers échouaient sur la 2.5.0. Le banc
reste identique à la référence, aux mêmes temps.

**Points du rapport rectifiés.** La charge du banc pendant les lectures n'était pas « 10 URL chaque seconde » mais dix
écritures à la suite puis 100 ms de pause (84 écritures par seconde mesurées). La seconde lecture de `/api/monitors` sur la
carte dépendait du moment où la réponse du rendu serveur arrivait (voir 5). Le nombre de lectures de mesures économisées sur
la fiche en données brutes dépend des données (14 ou 15). La contre-expertise confirme aussi qu'aucun gain stable n'apparaît
sur la fiche à 7 jours (médianes appariées tantôt +57 ms, tantôt −24 ms) ; elle mesure en revanche, en rafales locales sur
`/api/monitors/{id}/stats?range=30d`, 331 → 233 ms à 10 appels simultanés et 430 → 353 ms à 25, sans erreur.

## 13. Tracé des données brutes de la fiche (2.5.2)

Un diagnostic externe a montré que le délai entre la dernière page de mesures brutes et le graphique venait surtout du client :
pour chaque point, le graphique refiltrait les phases affichées (et relisait leur libellé traduit), triait toutes les valeurs
pour n'en garder que le maximum, et reconstruisait tous les points à chaque surbrillance. Son correctif a été appliqué tel
quel (`LatencyChart.vue`, `useChartColors.ts`, `monitors/[id].vue`) ; le manifeste de Nuxt, mis en cause au départ, n'y est
pour rien et reste en place.

**Mêmes points.** Les deux versions construites, sur une base jetable et les mêmes données, les points donnés à ECharts lus
dans le composant (empreinte par série : dates, valeurs, absences, points isolés) : identiques en données brutes 1 h, 6 h,
7 jours et 30 jours, en moyennes 24 h, avec une phase isolée et avec le filtre 5xx. Seules les moyennes par phase sur 30 jours
diffèrent au dernier chiffre, et l'ancienne version diffère autant d'elle-même d'un chargement à l'autre (moyennes de l'API,
voir 4.3).

**Délai.** Chrome sans écran, 5 passages alternés après une chauffe, de la fin de la dernière réponse de mesures au dernier
tracé dans le graphique, médiane [min – max] :

| Période | Pages de mesures | Avant | Après | Plus longue tâche avant → après |
|---|---:|---:|---:|---:|
| 7 jours | 15 | 527 [322–563] ms | 145 [109–187] ms | 533 → 148 ms |
| 30 jours | 61 | 1 642 [1 210–2 085] ms | 716 [609–785] ms | 1 652 → 725 ms |

**Reste lent.** Survoler une entrée de la légende met une série en surbrillance : ECharts redessine alors tous les points.
En données brutes, 1,9 s sur 7 jours et 13 s sur 30 jours, avant comme après (le correctif ne prépare plus les tableaux, mais
le tracé d'ECharts domine). À traiter à part si besoin (par exemple sans changement de style au survol au-delà d'un nombre de
points).

