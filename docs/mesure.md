# Mesurer une requête et ses redirections

Pour qui reprend le moteur de mesure, ou doit savoir exactement ce que contient une durée. L'usage courant est décrit dans la
documentation du site (« Redirections HTTP », « Phases d'une requête », « Durée totale »).

Le code est dans `internal/probe/steps.go` (étapes et événements), `internal/model/phases.go` (états et encodage),
`internal/model/scope.go` (périmètres et comparaisons) et `internal/db/scopes.go` (lecture après un changement de périmètre).

## Principes

- Une **étape** est une requête du parcours : la première, puis une par redirection suivie. Chaque étape a son propre suivi. Un
  événement qui arrive après la fin de son étape est ignoré.
- Les événements de Go (`httptrace`) ne font que dater des débuts et des fins. Les durées, les états et l'endroit d'une panne en
  sont tirés une fois l'étape finie. Rien ne se déduit d'une durée positive ou nulle.
- Toutes les durées sont des différences d'instants d'une horloge monotone, arrondis à la microseconde. La somme des étapes fait
  donc exactement la durée du parcours.
- Aucune requête n'est ajoutée pour mesurer, et la réutilisation des connexions n'est pas modifiée.

## Bornes

| Intervalle | Début | Fin |
|---|---|---|
| Parcours complet | avant la préparation de la première requête | fin de la lecture de la dernière réponse, ou erreur |
| Étape | envoi de la requête par le client HTTP. La première commence avec le parcours : elle comprend sa préparation | début de l'étape suivante, ou fin du parcours |
| Redirections (`redirect_ms`) | début du parcours | début de la dernière étape |
| DNS | début de la résolution | réponse du résolveur |
| TCP | première tentative de connexion | connexion établie, ou échec de la dernière adresse |
| Proxy | connexion au proxy établie | fin des en-têtes de sa réponse à la demande CONNECT. Comprend la négociation TLS avec un proxy en https. Pour une adresse en http, seulement cette négociation |
| TLS | début de la négociation avec le site | fin de cette négociation |
| TTFB | requête remise au système | premier octet reçu |
| Téléchargement | premier octet reçu | fin de la lecture du corps. Pour une redirection, fermeture de sa réponse par le client HTTP |

Quand Go essaie plusieurs adresses (IPv6 puis IPv4), leurs tentatives se chevauchent : la phase TCP va de la première à celle qui
réussit, et ne compte qu'une fois. Quand Go recommence une requête sur une nouvelle connexion (HTTP/2), les phases de ces
connexions s'additionnent dans l'étape, et le TTFB est celui de la dernière.

### Temps non attribué

Temps non attribué = durée de l'étape − somme de ses phases. Il contient :

- la préparation de la requête ;
- l'envoi de la requête, **corps compris** (`send_ms`) : 94 ms pour 16 Mo lus en 120 ms par le serveur d'essai ;
- les intervalles entre la fin d'une phase et le début de la suivante, y compris l'attente du processeur.

Sans corps à envoyer et sur une machine au repos, il reste sous 0,5 ms par étape.

Il est affiché dans « Tester sans enregistrer » (`steps[].residual_ms`) et écrit au niveau Trace. Il n'est jamais ajouté à une
phase. Dans une mesure enregistrée, il se retrouve par `total_ms` moins la somme des six phases.

Un temps non attribué positif ne prouve pas que rien n'est compté deux fois : un double compte peut être masqué par un intervalle
non mesuré. Le chevauchement des phases est donc calculé à part, d'après leurs bornes (`overlap_ms` au niveau Trace), et les tests
exigent 0 à chaque passage.

## Nombre de requêtes

Un contrôle envoie une requête initiale, puis une par redirection suivie. Le nombre maximal de redirections (`max_redirects`, 9 par
défaut, de 1 à 10) est le même pour toutes les URL. Il est lu une fois au début du contrôle : un changement ne vaut que pour les
contrôles suivants. Le délai maximum couvre le parcours entier et ne repart pas à chaque étape.

| Situation | Requêtes envoyées | Arrêt enregistré | Message |
|---|---|---|---|
| N redirections, N au plus égal à la limite | N + 1 | aucun | |
| La réponse à la dernière redirection permise en demande une autre | limite + 1 | `redirect` | « le serveur a demandé une nouvelle redirection alors que la limite de 9 redirections avait été atteinte » |
| La même, quand une requête précédente du parcours avait déjà reçu cette redirection | limite + 1 | `redirect` | « une boucle de redirections a été détectée » |
| `Location` illisible, sans hôte, ou d'un autre protocole que http et https | celles déjà faites | `redirect` | « adresse de redirection invalide » |
| Corps à envoyer à une autre origine | celles déjà faites | `redirect` | « redirection 308 vers … non suivie … » |
| Adresse interne ou réservée, pour une URL de compte | celles déjà faites, sans connexion à cette adresse | `setup` | « la redirection mène à une adresse interne ou réservée : refusée pour une URL de compte » |
| Délai maximum dépassé | celles déjà parties | la phase en cours | `timeout` |

Dans tous les cas, `failed_step` donne l'étape, et les durées des étapes faites sont gardées.

**Une boucle n'arrête pas le parcours plus tôt.** Une adresse déjà demandée peut répondre autrement la fois suivante, et un arrêt à la
première répétition changerait le résultat d'URL qui fonctionnent. La limite borne déjà le nombre de requêtes, et la boucle ne sert
qu'à nommer la cause.

### Requêtes que Go renvoie de lui-même

| Protocole | Comportement | Conséquence |
|---|---|---|
| HTTP/1.1 | Go ne renvoie une requête que sur une connexion déjà utilisée. Un contrôle ouvre les siennes | jamais plus d'une requête par étape |
| HTTP/2 | un serveur peut refuser une requête avant de la traiter (`REFUSED_STREAM`, `GOAWAY`). Go la renvoie aussitôt sur une nouvelle connexion | plusieurs requêtes dans une même étape, que `redirects` ne compte pas |
| Proxy | une demande CONNECT par étape en https, adressée au proxy | le site n'en reçoit aucune |

En HTTP/2, seul le délai maximum borne ces renvois : un serveur d'essai local qui refuse tout en reçoit environ 1 000 en 2 secondes.
Un site qui refuse une requête puis accepte la suivante en reçoit deux.

## État d'une phase

| État (`phase_states`) | Sens | Durée |
|---|---|---|
| absent de la liste | mesurée | sa durée, qui peut valoir 0 après l'arrondi |
| `skipped` | n'a pas eu lieu : IP imposée, adresse en http, connexion réutilisée, étape arrêtée avant | 0 dans la colonne, « — » à l'écran |
| `interrupted` | coupée par le délai maximum | temps écoulé jusque-là |
| `failed` | terminée par une erreur | temps écoulé jusque-là |
| `unavailable` | a eu lieu, sans durée mesurable (TTFB quand la réponse commence avant la fin de l'envoi) | 0 dans la colonne, « — » à l'écran |

Sur plusieurs étapes, une phase a eu lieu si elle a eu lieu dans au moins une étape du périmètre. **Une phase réussie à la première
étape puis en échec à la seconde est en échec**, et sa durée est la somme des deux. Le détail par étape, dans « Tester sans
enregistrer », montre les deux séparément.

La requête peut aussi s'arrêter hors d'une phase chronométrée : `setup` (avant tout échange, y compris quand ntwrkperf refuse de se
connecter à une adresse interne), `send` (pendant l'envoi), `redirect` (réponse reçue, mais la redirection qu'elle demande ne peut pas
être suivie). `failed_phase` et `failed_step` donnent l'endroit et l'étape. La base, l'API, les pages, les alertes, les journaux et les
exports lisent tous cette information.

## Ce qui est enregistré

| Colonne de `checks` | Contenu | NULL |
|---|---|---|
| `redirects` SMALLINT | redirections suivies | mesure faite avant ces colonnes |
| `scope` SMALLINT | périmètre appliqué : 1 parcours complet, 2 requête finale, 3 première réponse | périmètre inconnu |
| `phases` SMALLINT | états des phases et arrêt (ci-dessous) | états inconnus |
| `redirect_ms` DOUBLE PRECISION | durée des redirections | aucune redirection suivie, ou mesure antérieure |

`total_ms` et les six phases portent sur le périmètre appliqué. L'autre durée se recalcule : parcours = finale + `redirect_ms`.
L'infobulle de l'historique fait ce calcul dans le navigateur (`web/app/utils/redirectTimes.ts`), sans appel ni requête de plus.

Une ligne par étape n'a pas été retenue. Sur une base d'essai, une mesure occupe 182 octets de table, 119 d'index et 406 de WAL.
Les quatre colonnes la portent au plus à 191, 119 et 422. Une table des étapes la portait à 741, 240 et 1 292 pour deux
redirections.

### Encodage de `phases`

| Bits | Valeur | Sens |
|---|---|---|
| 0 à 5 | 1, 2, 4, 8, 16, 32 | la phase a eu lieu : DNS, TCP, proxy, TLS, TTFB, téléchargement |
| 6 à 9 | arrêt × 64 | où la requête s'est arrêtée : 0 nulle part, 1 DNS, 2 TCP, 3 proxy, 4 TLS, 5 TTFB, 6 téléchargement, 7 `setup`, 8 `send`, 9 `redirect` |
| 10 | 1 024 | arrêt sur une erreur |
| 11 | 2 048 | arrêt sur le délai maximum |
| 12 | 4 096 | TTFB indisponible dans au moins une étape |
| 13 | 8 192 | redirection reçue et non suivie, comme réglé |
| 14 | 16 384 | libre, toujours 0 |
| 15 | signe | jamais utilisé |

| Exemple | Calcul | Valeur |
|---|---|---|
| https, réponse lue | 1 + 2 + 8 + 16 + 32 | 59 |
| https avec une IP imposée | 2 + 8 + 16 + 32 | 58 |
| https par un proxy | les six phases | 63 |
| nom introuvable | 1 + 1 × 64 + 1 024 | 1 089 |
| délai dépassé pendant la connexion | 1 + 2 + 2 × 64 + 2 048 | 2 179 |
| nom introuvable à la seconde étape, la première en https | 59 + 1 × 64 + 1 024 | 1 147 |
| redirection reçue, suivi désactivé, en http | 51 + 8 192 | 8 243 |

**Combinaisons possibles : 1 312.** Les autres n'existent pas et se lisent comme inconnues :

- une phase qui a arrêté la requête a forcément eu lieu ;
- une réponse lue, une redirection refusée, une redirection ignorée et un TTFB indisponible supposent que le téléchargement a
  commencé ;
- un arrêt a exactement un motif, erreur ou délai, et une réponse lue n'en a aucun ;
- le délai maximum ne coupe jamais le refus d'une redirection.

`NULL` désigne une mesure faite avant cette colonne. Rien ne permet de savoir si ses durées nulles étaient des phases absentes ou
trop courtes : elle garde la règle d'avant, et compte pour 0 dans la moyenne de chaque phase.

Un ajout futur prend le bit 14 ou une valeur d'arrêt de 10 à 15, sans changer le sens des valeurs existantes. Seul
`internal/model/phases.go` connaît cet encodage : les requêtes SQL prennent leurs masques dans ce fichier.

```sql
-- Les dernières mesures d'une URL arrêtées en route, avec la phase et l'étape.
SELECT checked_at, (phases >> 6) & 15 AS phase, redirects + 1 AS etape, (phases & 2048) <> 0 AS delai_depasse, total_ms
FROM checks WHERE monitor_id = 1 AND phases & 960 <> 0 ORDER BY checked_at DESC LIMIT 20;
```

### Certificats des destinations

Chaque étape en https donne le certificat reçu pendant sa négociation TLS, même si la vérification l'a refusé. Rien de plus n'est
demandé au serveur. Le certificat d'un proxy en https est écarté : ce n'est pas celui d'une destination.

Ces certificats ne sont pas dans `checks`. La table `monitor_certs` garde une ligne par URL, hôte et port, réécrite dès que le
certificat, son étape ou son refus change, et sinon une fois par heure pour dater sa dernière rencontre. Une destination que les
mesures n'ont plus rencontrée depuis 24 heures en est retirée. `checks.tls_expiry` reste la date du dernier site joint en https.

L'inspection (chaîne, versions, suites) ouvre ses propres connexions. Elle porte sur l'hôte des URL, une fois par jour et dès qu'une
mesure voit un autre certificat, jamais sur les hôtes où mènent les redirections.

## Comparer des mesures

Deux durées ne se comparent que si elles couvrent la même chose. Chaque mesure appartient à une classe.

| Classe | Mesures | Se compare |
|---|---|---|
| 1 directe | aucune redirection demandée | à tout périmètre : la durée est la même dans les trois |
| 2 parcours | redirections suivies, parcours complet | au périmètre « Parcours complet » |
| 4 finale | redirections suivies, requête finale | au périmètre « Requête finale uniquement » |
| 8 première | redirection reçue et non suivie | à l'URL qui ne suit pas les redirections |
| 16 inconnue | mesure faite avant l'enregistrement du périmètre | à toutes tant que l'URL n'a jamais changé de périmètre, puis seulement à son périmètre d'origine |

Une ancienne réponse 301 ne dit pas si l'URL suivait alors les redirections : elle reste de classe inconnue.

Le périmètre d'origine est enregistré au premier changement (`monitors.scope_origin`), et chaque changement dans `monitor_scopes`.
Une lecture garde les mesures comparables au dernier périmètre appliqué avant la fin de la période, ou de la tranche. Les autres
sont comptées comme écartées des durées (`excluded_checks`), jamais de la disponibilité.

### Après la suppression des mesures brutes

La ligne d'un résumé réunit toutes les mesures de sa tranche. Si elles sont de plusieurs classes, la colonne `parts` garde en plus
les durées de chaque classe. Le tri reste donc possible après la suppression des mesures brutes, quel que soit le sens du changement.
`TestScopeChangesBeforeAndAfterPurge` compare les lectures à un calcul indépendant pour neuf suites de changements, dont plusieurs
dans la même heure et dans la même journée, à quatre moments : mesures brutes, résumés calculés, mesures brutes supprimées, résumés
d'une heure supprimés.

Restent des limites, qu'une lecture ne peut pas lever :

- **p95 et moyenne tronquée** de plusieurs résumés : moyennes pondérées par le nombre de mesures, signalées par « ≈ », comme avant.
- **Tranche d'un changement** : toute la tranche prend le périmètre en vigueur à sa fin. Une heure ou un jour lu dans un résumé ne
  se découpe pas.
- **Seuils** : un résumé d'un jour garde le jugement des seuils en vigueur quand il a été calculé. Seuls les résumés d'une heure se
  recalculent, tant que les mesures brutes existent.
- **Mesures antérieures** : ni leur périmètre ni leur nombre de redirections ne sont connus.
- **Retour à la version précédente** : elle ignore ces colonnes. Les résumés qu'elle calcule ont un périmètre inconnu, et ceux
  qu'elle recalcule (seuil modifié, mesure en retard) gardent la répartition d'avant. Seules les URL qui ont changé de périmètre
  sont concernées. Essayé sur une base jetable avec la 2.6.11 : elle démarre et mesure sans erreur sur la base mise à jour, et après
  une nouvelle mise à jour les moyennes sont celles d'un calcul SQL à part, avant et après la suppression des mesures brutes.

## Limites de `httptrace`

Relevées dans les sources de Go 1.26 et vérifiées par des essais. Aucune n'empêche les mesures ci-dessus.

| Limite | Effet possible | Ce que fait le moteur |
|---|---|---|
| Une connexion en cours survit à la requête : avec un délai de 1 s dépassé pendant le DNS, la réponse DNS et la connexion TCP arrivent à 1,3 s | une phase d'une requête abandonnée s'ajoute à la suivante | ignore tout événement d'une étape finie |
| La fin de l'envoi peut être signalée après la réponse, et même après le retour de la requête | le TTFB d'une étape s'ajoute à la suivante, ou devient négatif | TTFB « indisponible » pour cette étape |
| La fin de l'envoi et le premier octet viennent de deux goroutines : ordre inversé une fois sur 2 000 avec un corps de 64 Kio | un ordre faux si l'on se fie à l'ordre des appels | compare les dates |
| La fin de l'envoi est la remise au système (HTTP/1.1 : à son tampon de 4 Kio), pas la réception par le serveur | la fin d'un gros envoi se retrouve dans le TTFB | documenté |
| HTTP/2 : le premier octet est signalé une fois le bloc d'en-têtes lu | TTFB plus long du temps de lecture des en-têtes | documenté |
| Les réponses intermédiaires arrêtent le TTFB (voir plus bas) | TTFB plus court que l'attente de la réponse définitive | documenté, codes affichés dans le détail du test |
| Une requête peut ouvrir plusieurs connexions (HTTP/2, refus avant traitement) | plusieurs connexions dans une étape | les additionne et garde le dernier envoi |
| La fin de la tentative IPv6 abandonnée arrive après la connexion IPv4 | une connexion réussie passe pour un échec | arrête la phase à la première réussite |
| Aucun événement pour la préparation, l'envoi du corps, la demande CONNECT, une connexion coupée sans réponse, le temps entre deux redirections | temps non attribué, ou phase d'arrêt inconnue | déduit l'arrêt du dernier événement de l'étape, et date lui-même la demande CONNECT et les étapes |
| Un événement est daté quand Go l'appelle, pas quand le paquet arrive | durées allongées si le processeur est saturé : + 68 ms sur 100 ms avec deux calculs sans fin par cœur | documenté. Le retard entre deux événements va au temps non attribué |
| Avec un serveur DNS de secours, la connexion au serveur DNS déclenche les événements TCP de la requête | une connexion TCP de trop dans le journal | résout avec un contexte sans suivi |

### Solutions de remplacement

`httptrace` suffit aux mesures de cette version. Si un besoin futur dépasse ses limites, trois solutions existent :

1. **Dater les lectures et les écritures de la connexion** (`net.Conn` enveloppée). Donne la vraie fin de l'envoi et l'arrivée des
   octets, sans remplacer le client. En https, ces lectures sont chiffrées, et en HTTP/2 elles mêlent plusieurs trames : le début de
   la réponse définitive reste à déduire. C'est la première solution à essayer.
2. **Horodatage par le noyau** (`SO_TIMESTAMPING`). Supprime l'effet d'un processeur saturé. Linux seulement, et un accès direct à la
   connexion que Go ne prévoit pas.
3. **Client HTTP propre**. Contrôle complet, mais il faut refaire les redirections, le proxy, HTTP/2 et leurs protections. Le risque
   dépasse le gain.

## Réponses intermédiaires (100, 102, 103)

Trois instants sont à distinguer : le premier octet reçu sur la connexion, le premier octet de la réponse définitive, et la fin du
téléchargement.

**Convention actuelle, inchangée** : le TTFB s'arrête au premier octet reçu, quel que soit le code. Avec un `103 Early Hints` à 30 ms
et un `200` à 100 ms, les essais relèvent un TTFB de 30 ms et un téléchargement de 70 ms, attente du `200` comprise. Le résultat est
le même avec `100 Continue`. La durée totale est juste dans tous les cas.

**Où cela arrive** : `103` vient de certains CDN et serveurs qui annoncent des ressources à l'avance. `100` ne vient que si la
requête a l'en-tête `Expect: 100-continue`, que ntwrkperf n'ajoute jamais. `102` est rare. Les codes reçus s'affichent dans le
détail de « Tester sans enregistrer » (`informational`).

**Proposition indépendante, non réalisée** : garder `ttfb_ms` tel quel et ajouter une durée distincte, « Attente de la réponse
définitive », de la fin de l'envoi à la fin des en-têtes de la réponse définitive. C'est le seul instant de cette réponse que Go
permet de dater. Elle dépasserait le TTFB du temps de lecture des en-têtes. Changer la définition du TTFB couperait l'historique de
toutes les URL pour un cas rare : ce n'est pas recommandé.

## Étude : une phase « Envoi »

Elle irait de la connexion prête à la remise de la requête au système, ce que contient aujourd'hui `send_ms`.

- **Sans corps** (`GET`, `HEAD`) : moins de 0,1 ms dans les essais. Une phase toujours vide dans les graphiques.
- **Avec un corps** : 94 ms pour 16 Mo. La valeur reste un minimum, car la fin de l'envoi est la remise au système. Le reste du
  corps, encore dans ses tampons, est compté dans le TTFB.
- **Coût** : une septième colonne dans `checks`, dans les résumés, les exports, les seuils, les graphiques et les scripts, et une
  rupture de la comparaison avec les mesures passées si le TTFB change.

Recommandation : ne pas l'ajouter. `send_ms` est déjà dans le détail du test et au niveau Trace. Si des URL envoient de gros corps,
la première solution de remplacement ci-dessus donnerait une vraie fin d'envoi.

## Tests

| Ce qui est vérifié | Test |
|---|---|
| 17 scénarios comparés à une référence extérieure (serveur d'essai, délais imposés, chronomètre, curl), avec leur tolérance justifiée | `TestMetrology` (`internal/probe/metrology_test.go`). `METROLOGY_REPORT=fichier.md` écrit le tableau des relevés |
| À chaque mesure : étapes contiguës, sommes exactes, aucun chevauchement | `verify`, appelé par tous ces tests |
| Une panne de chaque phase à la seconde étape, sans rien de la première | `TestFailureInEachPhaseOfTheSecondStep` (`steps_test.go`) |
| Événements tardifs, ordre inversé, connexions en parallèle | `late_events_test.go`, `TestSealedStepIgnoresEverything`, `TestOrderIsReadInTheDates`, `TestParallelConnectionsCountOnce` |
| Le délai maximum couvre le parcours, quel que soit le périmètre | `TestTimeoutCoversTheWholePath` |
| Le nombre de requêtes reçues par les serveurs d'essai, pour chaque limite, chaque code et chaque chemin (relatif, https, autre domaine, proxy, IP imposée, identifiant), et ce que la mesure en garde | `internal/probe/limit_test.go` |
| Le réglage de la limite : bornes, refus sans écriture, droits, contrôles planifiés et immédiats | `internal/httpapi/defaults_test.go`, `cmd/checker/max_redirects_test.go` |
| Les 1 312 combinaisons et les 65 536 valeurs de `phases`, et des valeurs fixées à la main | `internal/model/phases_test.go` |
| La règle de comparaison, la même en Go, en SQL et dans la page | `TestComparableTable`, `TestScopeSQLMatchesModel`, `web/tests/measureScope.test.ts` |
| Un changement de périmètre avant et après chaque suppression | `internal/db/scopes_test.go` |
| La même panne lue partout | `TestFailedPhaseReadsTheSameEverywhere` (`internal/httpapi`), `TestFailureDiagnosisIsTheSameEverywhere` (`cmd/checker`) |
| Un changement de périmètre n'est pas annoncé comme un retour à la normale | `cmd/checker/scope_incidents_test.go` |
| Le certificat de chaque destination, sans négociation TLS de plus, et jamais celui d'un proxy | `internal/probe/certs_test.go` |
