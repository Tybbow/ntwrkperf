# Périodes, zoom et disponibilité : bilan de la version 2.6.2

Travail mené sur une base jetable (PostgreSQL 17 dans un conteneur à part, sites fictifs en `.example`), sans toucher à la
production. Le dépôt de référence est le commit `ba13de2` (version 2.6.0).

## Ce qui a changé

| | Avant | Après |
|---|---|---|
| Période | cinq boutons (1 h, 6 h, 24 h, 7 j, 30 j) | un menu, 13 périodes de 15 min à 30 j, définies une seule fois dans `web/app/utils/ranges.ts` |
| Disponibilité et p95 hors de la fiche URL | les dernières 24 h, quelle que soit la période | la période choisie, la même dans toutes les vues |
| Changement de période | l'ancienne valeur restait affichée sous le nouveau libellé pendant la lecture | « … » pendant la lecture, « — » et un message en cas d'erreur |
| Graphique de latence d'une URL | toute la période | un glissement agrandit une plage, avec les statistiques de cette plage |
| Données brutes | de 1 h à 30 j, tous les points tracés | toutes les périodes, l'enveloppe exacte au-delà de 4 000 points à l'écran |

Captures (`docs/captures/periodes-zoom/`) : [liste sur 7 jours](captures/periodes-zoom/liste-7j.png),
[sélection en cours](captures/periodes-zoom/zoom-selection.png), [zoom en données brutes](captures/periodes-zoom/zoom-donnees-brutes.png),
[zoom en moyennes](captures/periodes-zoom/zoom-moyennes.png), [téléphone, période](captures/periodes-zoom/telephone-periode.png),
[téléphone, zoom](captures/periodes-zoom/telephone-zoom.png).

## Matrice de la disponibilité et du p95

### Anomalies confirmées, corrigées

| Vue | Ce qui restait sur 24 h | Maintenant |
|---|---|---|
| Liste et grille | colonnes, tris, aide de la page d'accueil, phrase de synthèse | période choisie, nommée dans l'en-tête |
| Ruche | pourcentage de la cellule, « sans données », libellé accessible | période choisie |
| Favicons | libellé accessible | période choisie |
| Infobulle d'un domaine | « 24 h » écrit en dur, p95 | période choisie |
| Groupes | un résultat de période rangé dans un champ nommé `uptime_24h` | champs de période, colonne nommée « Contrôles réussis » |
| Page d'un domaine | synthèse, moyenne des URL, tableau des URL | période choisie, avec les bornes lues quand elles diffèrent |
| Barre de gauche | « 24 h » en dur | période choisie |
| Détail des URL en difficulté | disponibilité et p95 | période choisie |

### Valeurs fixes légitimes, gardées et nommées

| Valeur | Pourquoi elle ne suit pas le menu |
|---|---|
| États (en ligne, en échec, lente), compteurs, carte | l'instant présent : la dernière mesure |
| Tableau de bord de l'administration (activité, incidents ouverts, mesures sur 24 h) | fenêtre d'exploitation fixe, écrite à l'écran |
| Santé de la plateforme | a son propre choix de fenêtre (1 h, 24 h, 7 j, 14 j) |
| Temps habituel d'une URL (alerte de lenteur) | référence sur 7 jours : une alerte ne dépend pas de l'écran |
| Rapports et exports | périodes calendaires ou choisies à l'export |
| `uptime_24h`, `uptime_urls_24h`, `p95_total_24h` de l'API | contrat des intégrations existantes, sens inchangé |

### Données de contrôle

| Cas | 24 h | 7 j | Affiché sur 7 j avant | Affiché sur 7 j maintenant |
|---|---|---|---|---|
| Domaine avec page d'accueil | 24 / 24 = 100 % | 132 / 168 = 78,57 % | 100 % | 78,6 % |
| Domaine sans page d'accueil (1 / 1 et 0 / 9) | aucun contrôle | moyenne des URL = 50 % (ratio pondéré : 10 %) | — | 50,0 % |
| Groupe contenant ce second domaine | aucun contrôle | contrôles réussis = 1 / 10 | 10,0 % | 10,0 %, sous l'intitulé « Contrôles réussis » |
| URL jamais contrôlée | — | — | — | — |

Un groupe affiche un **taux de contrôles réussis** : la somme des succès de ses membres sur la somme de leurs contrôles. Ce n'est pas
une disponibilité calculée selon sa règle ET / OU. La définition n'a pas changé, son intitulé le dit maintenant. Les comptes se
lisent sur les bornes de la période, et non plus en additionnant les tranches de l'historique.

## Zoom et statistiques de la sélection

- **Trois interactions** : sélectionner par glissement, « Retour », « Réinitialiser ». Une saisie au clavier double le glissement.
- **Local** : aucune lecture, ni l'adresse ni l'historique du navigateur ne changent. Les autres graphiques gardent la période.
- **Bornes** : des instants absolus, en `[début, fin[`. En mode moyenné, la plage s'aligne sur des tranches entières, parce qu'une
  tranche ne se coupe pas. Une actualisation garde la plage, la raccourcit si ses mesures les plus anciennes sortent de la période,
  et l'explique dans les deux cas.
- **Changement d'heure** : si le décalage diffère entre les deux bornes, chacune porte le sien (« 02:30 (UTC+2) », « 02:30 (UTC+1) »).
- **Population des durées** : `success AND NOT maintenance`, celle de l'API. Le filtre par code s'applique avant. Médiane et p95
  suivent `percentile_cont`. Sans contrôle retenu : « — ».
- **Mode moyenné** : seuls les nombres de contrôles sont exacts. Les durées affichent « Disponible en données brutes ».

## Évolution de l'API

Deux lectures ajoutées, rien de modifié ni de retiré, aucun changement du schéma PostgreSQL :

- `GET /api/domains/stats?range=[&fields=counts]` : disponibilité et p95 de tous les domaines visibles, en une réponse.
- `GET /api/domains/{id}/stats?range=` : le même calcul pour un domaine et chacune de ses URL.

Le p95 vaut `null` quand une partie des mesures brutes de la période a été purgée : il ne se déduit pas des p95 de chaque heure.
Sur 24 h, le site réutilise les champs déjà chargés et n'appelle pas ces routes.

## Recette

| Contrôle | Résultat observé |
|---|---|
| Tests Go (`-race`, 17 paquets), tests web (126), typage strict, 13 335 messages compilés, construction | passent |
| Séquence 7 j → 18 h → 2 h → 17 min → Retour → Retour → Réinitialiser, dans les deux sens de glissement | bornes exactes à chaque étape, aucun appel |
| Statistiques de la sélection contre PostgreSQL (mêmes bornes, avec et sans filtre) | identiques, à l'arrondi d'affichage près |
| Trou de mesures, mesure isolée, zoom vertical, infobulle | 9 contrôles sur 9 |
| Actualisation pendant un zoom (plage gardée, raccourcie, perdue) | 28 sur 28 |
| Cohérence des vues (liste, grille, ruche, favicons, groupes, page d'un domaine, tris, infobulles) | 19 sur 19 |
| Doigt : glissement horizontal choisit une plage, glissement vertical fait défiler la page | vérifié à 390 px |
| Clavier : menu des périodes, saisie d'une plage, refus expliqué, « Retour », focus | 15 sur 15 |
| Cinq langues à 1 440 et 360 px, français à 320 px | aucun débordement, aucune erreur de console |
| Réponse lente de 7 ou 30 jours arrivée après une période plus courte | jamais affichée |
| Appels par écran (`scripts/appels-web.sh`) | au plus deux lectures de plus par changement de période (comptes, puis p95), quel que soit le nombre de domaines |

### Mesures

Chrome sans écran et **sans carte graphique**, site et base sur la même machine. Le dessin du graphique y passe par le processeur :
c'est le cas défavorable.

| Points bruts | Calcul des statistiques (tout / un dixième) | Chargement et premier affichage | Zoom, du relâchement à l'image | Volume, lectures |
|---|---|---|---|---|
| 10 080 (7 j, une par minute) | 1,3 / 0,1 ms | 0,6 s | 28 à 101 ms | 4,7 Mo, 15 |
| 43 200 (30 j, une par minute) | 3,9 / 0,3 ms | 0,9 s | 64 à 167 ms | 13,7 Mo, 61 |
| 259 200 (30 j, une toutes les 10 s) | 27,8 / 2,2 ms | 3,5 s | 519 à 813 ms | 72,1 Mo, 271 |

À 259 200 points, le code prend 50 à 110 ms par zoom, le reste est le dessin. Quand tous les points étaient tracés, chaque survol de ce
jeu prenait environ 15 s, sur la version précédente aussi. L'enveloppe garde le minimum et le maximum réels de chaque
colonne : aucun pic ne disparaît, et les statistiques lisent toujours toutes les mesures.

Côté API, sur 5,15 millions de contrôles :

| Période | Disponibilité (`fields=counts`) | p95 en plus |
|---|---|---|
| 24 h | 10 ms | 31 ms |
| 7 j | 40 ms | 190 ms |
| 14 j | non mesuré | 450 ms |
| 30 j | 110 ms | 830 ms |

Le p95 est donc lu à part. Au-delà de 7 jours, l'actualisation automatique ne le relit qu'une fois sur dix.

## Fichiers touchés

- **Go** : `internal/model/period.go`, `internal/db/period.go`, `internal/httpapi/periodstats.go` (nouveaux), `server.go`, `actor.go`.
- **Web, nouveaux** : `RangeSelect.vue`, `ZoomBar.vue`, `SelectionStats.vue`, `utils/ranges.ts`, `zoom.ts`, `selectionStats.ts`,
  `periodRates.ts`.
- **Web, modifiés** : `LatencyChart.vue`, `HistoryStrip.vue`, `ChartHelp.vue`, `AppHeader.vue`, `AppSidebar.vue`, `DomainsPage.vue`,
  `HoneycombView.vue`, `FaviconWall.vue`, `DomainTip.vue`, `DomainIssues.vue`, les pages d'un domaine, d'une URL et des incidents,
  `useApi.ts`, `useRange.ts`, `format.ts`, `listReads.ts`, `types.ts`, `relay.ts`, les cinq langues.
- **Tests** : `period_test.go` (modèle et base), `periodstats_test.go`, `ranges`, `zoom`, `selectionStats`, `periodRates`,
  `format`, `listReads` et `relay` (`.test.ts`). `scripts/appels-web.mjs` choisit la période dans le menu.

## Limites

- La liste ouverte du menu est dessinée par le système : Chrome sans écran ne peut pas la photographier. Ses 13 options et ses deux
  groupes ont été vérifiés dans la page.
- Le lecteur d'écran n'a pas été essayé en vrai : seuls les noms, le focus et le parcours au clavier ont été contrôlés.
- Le zoom existe sur la fiche d'une URL, pas encore sur la page d'un domaine.
- Le bas de l'infobulle de la ruche peut être coupé quand il y a très peu de cellules. Ce défaut existait déjà.
- Les textes anglais, allemands, espagnols et portugais sont à relire par des locuteurs natifs.
