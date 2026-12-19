# Cartographie des groupes : bilan de la version 2.5.6

Point d'entrée : `/fr/domaines?vue=carte&affichage=groupes`. Travail mené sur la version locale avec des données fictives
(base `monitoring_test`), sans accès à la production. Rien n'a été publié.

Deux lots, livrés ensemble dans la version 2.5.6 :

- **Lot A** : la carte hiérarchique devient lisible et explique ses états. Aucun changement de base.
- **Lot B** : dépendances fonctionnelles entre groupes, dans une couche facultative. Une table ajoutée, vide.

## Le cas de départ : racine rouge, groupes visibles verts

Ce cas a été reproduit sur les données fictives. La racine prend l'état le plus grave des domaines du lecteur, sans appliquer
les règles des groupes. Ce comportement était déjà celui du code avant ce travail, il n'a pas changé. Deux causes produisent
une racine rouge alors que les groupes visibles sont verts. Le panneau « Pourquoi cet état ? » les nomme toutes les deux :

1. **Un domaine en échec dans un groupe dont la règle n'est pas atteinte.** Exemple : « Chaînes TV » est en règle ET (tous
   ses membres doivent être en échec). france2.exemple est en échec, tf1 et arte sont en ligne : le groupe reste vert et la
   racine passe au rouge. Piège associé : une panne compte aussi comme une lenteur. Avec la règle de lenteur par défaut (OU),
   ce groupe était ambre et non vert. Le panneau du groupe affiche les deux règles.
2. **Un domaine en échec sans groupe**, masqué parce que « Domaines sans groupe » est décoché (choix par défaut).

Les filtres, les descendants repliés, les données périmées, la portée et la synchronisation des requêtes ont aussi été
vérifiés. Le dessin et l'explication se calculent sur la même réponse de l'API, il n'y a donc pas d'écart entre eux.
Un élément hors du périmètre du lecteur n'est jamais compté, ni dans l'état, ni dans les noms, ni dans les totaux.

## Lot A : hiérarchie et lisibilité

### Ce qui change à l'écran

| Élément | Avant | Après |
|---|---|---|
| Recherche (carte par groupe) | groupes seulement, à plat | groupes et domaines, avec les groupes qui situent le résultat, développés le temps de la recherche |
| « Anomalies uniquement » | échecs et lenteurs | échecs, lenteurs et données absentes ou périmées. L'aide liste les états inclus |
| « Domaines sans groupe » | case sans aide | aide : la case ajoute la branche, la racine compte ces domaines dans tous les cas |
| Branches | seuls les domaines se replient | groupes et domaines. Une branche réduite garde son nœud et sa synthèse |
| « Réduire les branches sans anomalie » | repliait les domaines en ligne | réduit les branches entièrement en ligne et garde développés les chemins vers une anomalie (y compris sous un groupe vert), une maintenance ou une pause |
| Symboles | couleur seule (pause et sans données identiques) | coche, point d'exclamation, croix, deux barres, point d'interrogation, horloge (mesures trop anciennes), clé bleue (maintenance) |
| Légende | trois phrases d'aide | légende repliable (choix retenu) et bouton « Comment utiliser la carte ? » |
| Explication | aucune | bouton « i » sur la racine et chaque groupe |
| Nouvelle anomalie sous une branche repliée | le domaine se dépliait et la carte bougeait | la branche reste repliée et affiche un cercle rouge avec « nouvelle anomalie ». Les lecteurs d'écran l'annoncent. La mention disparaît au rétablissement |
| Équivalent textuel | aucun | « Version texte » : la même arborescence en listes imbriquées |
| Actualisation en échec | rien | « L'état affiché est celui de la dernière réponse, reçue il y a… » |

Synthèse d'une branche réduite, par exemple « 3 domaines · 2 en ligne · 1 en échec ». Ce qui est compté est toujours
précisé : les domaines d'un groupe, chacun une seule fois même s'il est rangé dans plusieurs sous-groupes, ou les URL d'un
domaine. Chaque domaine entre dans une seule catégorie, selon son état, et la somme des catégories redonne le total. La
maintenance s'y ajoute en note (« dont 1 en maintenance ») au lieu d'être une catégorie. Sur un écran étroit, la synthèse
garde le total et les anomalies, le détail est dans l'infobulle et dans l'explication.

### Le panneau « Pourquoi cet état ? »

Pour un groupe, le panneau affiche :

- le verdict et l'heure du calcul ;
- les deux règles, au niveau du domaine puis du groupe ;
- les membres comptés et ceux qui sont touchés ;
- si la règle est atteinte (« La règle d'échec n'est pas atteinte : 1 membre en échec sur 3. ») ;
- la répartition des domaines ;
- une mention quand les alertes du groupe sont coupées ;
- la raison pour laquelle un élément touché n'est pas dessiné : branche réduite, filtre, recherche ou « Sans groupe ».

« Afficher » révèle seulement le chemin de cet élément, sans changer vos choix. « Restaurer ma vue » le masque de nouveau.
Si les données ne permettent pas d'expliquer l'état, le panneau affiche « Origine de l'état non déterminée », avec l'heure
de la dernière actualisation.

Les membres touchés viennent du calcul Go lui-même : `model.EvaluateGroups` garde désormais, pour chaque groupe, ses membres
en panne et lents selon la règle de domaine. `GET /api/groups/overview` les rend dans un nouveau champ `why`, limité au
périmètre du lecteur. Les règles ne sont pas réécrites dans Vue : l'interface lit le verdict de l'API et ne recalcule
aucune règle.

### Fichiers

- Go : `internal/model/group.go` (`Hits`, `MemberRef`, champs `Members`, `Down` et `Slow` du verdict, `VerdictOf`) et
  `internal/httpapi/groups.go` (champ `why`). Tests : `internal/model/group_test.go`, `internal/httpapi/groups_test.go` et
  `internal/httpapi/perimeter_test.go` (aucun identifiant hors périmètre dans `why`).
- Web :
  - `app/utils/mapTree.ts`, nouveau. Arbre, synthèses, visibilité, réduction et explications, sans affichage.
  - `app/components/ImpactMap.vue`, réécrit.
  - Trois nouveaux composants : `MapGlyph.vue`, `MapWhy.vue` et `MapTextTree.vue`.
  - Modifiés : `DomainsPage.vue` (recherche, âge de l'état), `utils/types.ts` et `assets/css/main.css` (`--maint`).
  - Test : `tests/mapTree.test.ts`.
- Textes : 83 clés dans les cinq langues, traduites directement depuis le français. La clé `map.helpLabel`, qui ne servait
  plus, est supprimée. Documentation : `DocumentationFr.vue`, `DocumentationEn.vue` et `ADMIN.md`.

## Lot B : dépendances entre groupes

- **Déclaration** (administration, Groupes > Dépendances entre groupes) : groupe, « dépend de », libellé facultatif, case
  « Indispensable ». Le libellé et cette case se modifient en place, chaque relation se supprime. Sont refusés, côté serveur :
  - un groupe qui dépendrait de lui-même ;
  - un doublon ;
  - un groupe inconnu ;
  - une boucle, chemin à l'appui : « cette dépendance formerait une boucle : Authentification → Boutique → API →
    Authentification ».

  Un verrou consultatif (727278) empêche deux ajouts simultanés de former une boucle. Un groupe supprimé emporte ses
  dépendances. Chaque écriture réussie est une ligne d'information du journal de l'API.
- **Carte** : la case « Afficher les dépendances » apparaît dans l'affichage par groupe, sauf si la couche est coupée. Elle
  dessine des flèches violettes (tirets : indispensable, pointillés : facultative) par la gauche des points, pour ne pas
  barrer les noms. Une seconde légende s'affiche, avec la convention « A → B signifie A dépend de B. L'impact potentiel se
  propage de B vers A. » Un losange violet et une mention signalent l'impact potentiel, sans jamais remplacer l'état mesuré.

  | Groupe | Observation | Présentation obtenue |
  |---|---|---|
  | Authentification | contrôles en échec | En échec |
  | API | nominal, dépend de l'authentification | En ligne · ◆ risque lié à Authentification |
  | Boutique | lente, dépend de l'API | Lent · ◆ dépendance indirecte à examiner |
  | Paiement | aucune relation | En ligne |

  L'explication de la Boutique : « Des lenteurs sont observées. Une dépendance indirecte est en échec : Authentification.
  Chemin : Boutique → API → Authentification. Un lien déclaré oriente l'investigation. Il ne prouve pas la cause. » Celle de
  l'Authentification : « Impact potentiel sur : API (direct), Boutique (indirect). » « Seulement celles du groupe expliqué »
  limite les flèches au groupe sélectionné.
- **Calcul** (`model.DependencyImpacts`) : un parcours en largeur par groupe, chaque groupe visité une fois. Un groupe touché
  ne compte qu'une fois, même en diamant : le chemin retenu est le plus court, un chemin entièrement indispensable de même
  longueur l'emporte. Le calcul tient sur une boucle héritée écrite à la main dans la base. Une dépendance facultative
  signale un impact sans déclarer le groupe indisponible. Aucune règle de redondance n'est déduite.
- **Sans effet sur les mesures** : le test `TestDependenciesAPI` vérifie que l'état des groupes et le nombre d'incidents de
  groupe sont identiques avant et après l'ajout de dépendances. Aucune donnée brute, disponibilité, p95, alerte ni
  notification n'est touchée.
- **Périmètre** : un compte ordinaire ne voit que les dépendances dont les deux groupes sont dans son périmètre. L'impact
  n'est calculé que sur ces groupes, aucun nom privé ne peut donc apparaître dans un chemin. Les écritures sont refusées
  (403) à tout autre qu'un administrateur.
- **Désactivation et retour arrière** : Paramètres > Site public > Affichages coupe la couche, les dépendances restent
  enregistrées. La table `group_dependencies` est créée au démarrage, `IF NOT EXISTS`, vide. Une version antérieure l'ignore.
  Pour tout effacer : `DROP TABLE group_dependencies;` puis `DELETE FROM app_settings WHERE key = 'map_dependencies';`.

Fichiers :

- Go :
  - `internal/model/dependency.go` (+ test) ;
  - `internal/db/dependencies.go` et `internal/db/schema.sql` ;
  - `internal/httpapi/dependencies.go` (+ test), `admin.go` (réglage), `server.go` et `actor.go` (routes) ;
  - `internal/model/model.go` (`SiteInfo.Dependencies`) ;
  - `internal/httpapi/perimeter_test.go`.
- Web :
  - `AdminDependencies.vue`, nouveau, inclus dans `AdminGroups.vue` ;
  - `parametres/site/affichages.vue` ;
  - `ImpactMap.vue`, `MapWhy.vue` et `MapTextTree.vue` ;
  - `utils/mapTree.ts` (`depNoteOf`, `impactedBy`, `depArrows`) ;
  - `server/utils/relay.ts`, avec son test dans `tests/relay.test.ts` ;
  - `--impact` dans `main.css`.
- Textes : 60 clés dans les cinq langues.

## Recette

| Scénario | Vérification |
|---|---|
| 1. Racine rouge, branches vertes, domaine autorisé masqué, cas sans cause, élément privé | `mapTree.test.ts` (scénario 1), navigateur (« Afficher » sur ancien-portail.exemple), compte au périmètre restreint en mode privé : 4 domaines, aucun nom privé, pas d'impact vers un groupe invisible |
| 2. Parent vert, descendant en échec sous le seuil | `group_test.go`, `groups_test.go`, `mapTree.test.ts`, navigateur (Chaînes TV) |
| 3. Branche en ligne, maintenance, pause, périmé, groupe vide, recherche sans résultat | `mapTree.test.ts`, navigateur |
| 4. Trois niveaux, domaine partagé, rétablissement sous un nœud replié | `mapTree.test.ts`. Navigateur : panne puis rétablissement injectés dans la base pendant l'actualisation automatique, branche immobile, annonce lue |
| 5. Certificat en avertissement, HTTP en ligne, cadenas | navigateur : la fenêtre du certificat s'ouvre, le nombre de nœuds reste identique (33 → 33) |
| 6. Dépendances directe, indirecte, multiple, en diamant, boucle refusée, suppression | `dependency_test.go`, `dependencies_test.go`, `mapTree.test.ts`, navigateur (boucle refusée en notification) |
| 7. Actualisation, filtre et restauration, lien direct, mobile, clavier, autorisations | navigateur : Entrée sur un point garde le focus et inverse `aria-expanded`. Captures à 360 px. Autorisations testées sur l'API (`perimeter_test.go`) et dans le relais (`relay.test.ts`) |
| 8. Vues Liste, Grille, Ruche, Favicons | texte rendu identique avant et après, sur la même base, pour les quatre vues |

## Mesures

Jeux fictifs ajoutés aux 28 domaines de recette :

- une URL par domaine ;
- un groupe pour dix domaines, sur trois niveaux ;
- 10 % des domaines dans deux groupes (sous-graphes partagés) ;
- une ou deux dépendances par groupe, en chaînes et en diamants ;
- 5 % des URL en échec et 5 % lentes.

Médiane de cinq appels directs à l'API (sans le relais web). Rendu mesuré dans Chrome sans écran, sur ce poste.

| Domaines (URL, groupes, dépendances) | `/api/domains` | `/api/monitors` | `/api/groups/overview` | `/api/groups/dependencies` | Rendu initial | « Tout développer » | Afficher les dépendances |
|---|---|---|---|---|---|---|---|
| 78 (82, 18, 4) | 6 ms, 27 Kio | 3 ms, 98 Kio | 4 ms, 9 Kio | 3 ms, 1 Kio | 441 ms, 111 nœuds | 51 ms, 187 nœuds | 65 ms, 6 flèches |
| 528 (532, 63, 72) | 18 ms, 181 Kio | 15 ms, 637 Kio | 12 ms, 42 Kio | 11 ms, 70 Kio | 669 ms, 695 nœuds | 225 ms, 1 222 nœuds | 305 ms, 74 flèches |
| 2 028 (2 032, 213, 297) | 69 ms, 697 Kio | 43 ms, 2 434 Kio | 44 ms, 151 Kio | 85 ms, 1 101 Kio | 1 946 ms, 2 645 nœuds | 865 ms, 4 672 nœuds | 467 ms, 299 flèches |

Le navigateur fait 5 requêtes à l'API au chargement, quelle que soit la taille : vue d'ensemble, incidents, incidents de
groupe, état des groupes et URL. Les domaines et les groupes arrivent avec le rendu serveur. Aucune requête n'est faite par
nœud. Les dépendances ne sont lues qu'une fois la couche affichée. À 2 000 domaines, leur réponse pèse 1,1 Mio, parce que
chaque groupe y liste tous les groupes touchés qu'il atteint, avec le chemin.

## Captures (données fictives)

- Avant : [bureau](captures/cartographie/avant-bureau.png) et [mobile](captures/cartographie/avant-mobile.png).
- Après :
  - [branches réduites](captures/cartographie/apres-branches-reduites.png) ;
  - [pourquoi la racine est rouge](captures/cartographie/apres-pourquoi-racine.png) ;
  - [pourquoi Chaînes TV reste vert](captures/cartographie/apres-pourquoi-groupe.png) ;
  - [dépendances](captures/cartographie/apres-dependances.png) ;
  - [mobile](captures/cartographie/apres-mobile.png) ;
  - [version texte](captures/cartographie/apres-version-texte.png) ;
  - [administration des dépendances](captures/cartographie/apres-admin-dependances.png).

## Guide court

1. **Une couleur surprend ?** Cliquez sur « i » à côté de la racine ou du groupe. Le panneau donne la règle, les membres en
   cause et ce que l'affichage masque. « Afficher » montre l'élément sans toucher à vos réglages, « Restaurer ma vue »
   revient en arrière.
2. **Trop de branches ?** « Réduire les branches sans anomalie » replie tout ce qui est entièrement en ligne. Le point d'un
   groupe ou d'un domaine le replie ou le déplie. Une branche repliée affiche son contenu en résumé.
3. **Chercher** : la recherche de la page trouve un groupe ou un domaine et affiche les groupes qui le situent.
4. **Clavier ou lecteur d'écran** : « Version texte » présente la même carte en listes.
5. **Dépendances** : déclarez-les dans Groupes > Dépendances entre groupes, puis cochez « Afficher les dépendances » sur la
   carte. Le violet signale un risque, il ne change jamais l'état mesuré.

## Points à arbitrer

- **Règle de la racine** : elle reste « l'état le plus grave des domaines », comme avant. Elle peut donc être rouge alors que
  tous les groupes sont verts. Vous pourriez préférer une règle globale (OU ou ET sur les groupes de premier niveau). Ce
  choix changerait le sens de la pastille d'en-tête : je n'y ai pas touché.
- **« Sans groupe »** est jugé avec les règles par défaut (OU), sans réglage possible. Comportement inchangé.
- **Dépendance entre un groupe et son propre sous-groupe** : elle est acceptée, aucune règle ne l'interdit aujourd'hui.
- **Choix d'un groupe dans l'administration** : c'est une liste déroulante (saisie des premières lettres), sans champ de
  recherche libre. Suffisant jusqu'à quelques centaines de groupes.
- **Poids des dépendances à grande échelle** : 1,1 Mio pour 213 groupes et 297 dépendances. Il est possible de limiter les
  impacts rendus par groupe (les plus proches seulement) si cela gêne.

## Limites et vérifications non faites

- La mention « L'actualisation a échoué » n'a pas été provoquée dans le navigateur. La logique est simple : erreur de
  l'adresse des URL ou de l'état des groupes, avec des données déjà reçues. Comportement antérieur conservé : une erreur sur
  `/api/overview` ou `/api/domains` remplace toujours la page par le message d'erreur.
- Le zoom à 200 % n'a pas été vérifié. La navigation dans le dessin se fait à la tabulation : points, noms, cadenas et
  boutons « i » ont un nom et une cible tactile élargie. Les flèches du clavier ne déplacent pas le focus de nœud en nœud,
  la version texte sert d'alternative.
- Les préférences de la carte (sans groupe, légende, version texte, dépendances) sont gardées dans le navigateur, comme
  avant, et non dans le compte.
- Les traductions des nouveaux textes sont faites par une IA, à partir du français. Une relecture par des locuteurs natifs
  est conseillée.
- Corrigé au passage : la largeur des noms se mesurait avec une police générique (variable CSS `--font-sans` inexistante).

## Contrôles exécutés

- Go : `go vet ./...`, `gofmt`, puis `go test -p 1 -race -count=1 ./...` sur `monitoring_test`. Les 17 paquets passent.
- Web :
  - `npm test` : 88 tests ;
  - `nuxi typecheck` et `vue-tsc --noUnusedLocals --noUnusedParameters` : 0 erreur ;
  - 12 430 messages compilés avec Vue I18n, 0 erreur ;
  - `nuxi build` : réussi.
- Navigateur (Chrome sans écran, 1 400 et 360 px) : visiteur, compte au périmètre restreint en mode privé, administration.
  Aucune erreur dans la console, aucun débordement de page.
