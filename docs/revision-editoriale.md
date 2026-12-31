# Révision éditoriale du français : bilan (version 2.5.2)

Consigne : `features/prompt-ntwrkperf-revision-editoriale.md`. Base : branche `main` au commit `0fdc762` (2.5.1), avec le
travail 2.5.2 en cours (graphique brut plus rapide). Les corrections font partie de la même version 2.5.2 (`CHANGELOG.md`).

## En bref

- Le défaut de la page **Santé de la plateforme** est corrigé : la raison d'un état, l'âge des données et la recommandation
  s'affichent sur trois lignes distinctes, sans texte collé ni ligne vide, à 360 px, sur bureau et avec un zoom de 200 %.
  Un test compile le vrai composant et vérifie les huit combinaisons de présence.
- Le français de l'interface a été relu en entier (2 349 chaînes de `fr.json`), ainsi que la documentation, le rapport,
  les messages d'erreur de l'API et les textes écrits dans les composants. 283 chaînes ont été réécrites, 302 n'ont reçu que
  des espaces insécables.
- Quatre textes contredisaient le fonctionnement. Ils sont corrigés, et la contradiction est décrite plus bas avec le fichier
  et la fonction concernés.
- Rien n'a été déployé. Les données réelles (`localhost:3000`, base `monitoring`) n'ont pas été touchées. `docker-compose.yml`
  n'a pas changé.

## 1. Le défaut de la page Santé

**Capture d'origine** : « Dernier passage de « Cumuls » en échec.données d'il y a 3 sPiste : consultez les journaux du
checker pour cette tâche. »

**Cause.** Dans `web/app/pages/[espace]/parametres/systeme/sante.vue`, le bloc `.cwhy` juxtaposait trois `<span>` en ligne.
La règle `.sp-row .sp-note { display: block }` ne s'appliquait pas, car ces lignes ne sont pas dans un `.sp-row`. Les trois
textes se suivaient donc sans espace.

**Correctif.**

- Nouveau composant `web/app/components/PlatformWhy.vue` : trois éléments bloc dans une grille, chacun absent quand sa valeur
  manque. La copie donne trois lignes (`innerText` séparé par des retours à la ligne) et la lecture vocale trois éléments.
- Le préfixe `adx.sante.lead` (« Piste : ») est supprimé dans les cinq langues. Chaque recommandation devient une phrase
  autonome, avec une majuscule et un point final. Les recommandations qui expriment une hypothèse la gardent (« Le checker
  est peut-être surchargé : vérifiez… »).
- `age_seconds` est bien l'âge des données sur lesquelles repose l'état (le dernier battement du checker,
  `internal/telemetry/health.go`), et non la date de l'échec. Le texte devient « Âge des données : 3 s ». L'unité vient du
  formateur `fmtSeconds`, elle n'est pas répétée.
- Les raisons qui comptent quelque chose choisissent leur pluriel avec le nombre (`PLURAL_PARAM` dans `sante.vue`) :
  « Une requête a dépassé le délai imparti. », « 3 requêtes ont dépassé le délai imparti. ». Les raisons à plusieurs
  nombres sont écrites sous forme de libellés (« Créneaux manqués : 2. Contrôles écartés : 0… ») pour éviter « créneau(x) ».
- Les conditions exactes ont été relues dans `internal/telemetry/health.go` : une tâche est « en retard » ou « bloquée »
  au-delà de deux intervalles d'exécution plus 15 minutes (`TaskGrace`). Les textes le disent désormais.

**Rendu vérifié dans Chrome sans écran** (données fictives injectées par un relais local, les huit combinaisons) :

| Largeur | Débordement horizontal | Lignes dans l'ordre motif, âge, recommandation | Ligne vide |
|---|---|---|---|
| 1 400 px | aucun | oui, pour les 8 combinaisons | aucune |
| 360 px | aucun (avant : 632 px pour 360) | oui | aucune |
| 640 px avec échelle 2 (zoom 200 % d'un écran de 1 280 px) | aucun | oui | aucune |

Le débordement à 360 px venait de `SettingsPanel.vue` : une carte de réglages prenait la largeur minimale de son tableau.
La règle `.sp-main > * { min-width: 0 }` laisse le tableau défiler dans sa carte. Elle vaut pour toutes les pages de réglages.

| | Bureau | Mobile (360 px) |
|---|---|---|
| Avant | ![Santé avant, bureau](captures/revision-editoriale/sante-avant-bureau.png) | ![Santé avant, mobile](captures/revision-editoriale/sante-avant-mobile.png) |
| Après | ![Santé après, bureau](captures/revision-editoriale/sante-apres-bureau.png) | ![Santé après, mobile](captures/revision-editoriale/sante-apres-mobile.png) |

**Test** : `web/tests/platformWhy.test.ts` compile `PlatformWhy.vue` avec le compilateur Vue, le rend côté serveur et vérifie
le cas de la capture, les huit combinaisons (âge de zéro seconde compris), l'absence de texte hors d'une ligne et le style
bloc. Il échoue sur l'ancien gabarit (vérifié en remettant l'ancien balisage).

## 2. Méthode et chiffres

**Inventaire.** `fr.json` (2 349 clés), puis les textes écrits dans les composants : `DocumentationFr.vue`,
`RapportFr.vue`, les pages juridiques (`cgu.vue`, `confidentialite.vue`, `mentions-legales.vue`), `PresentationPage.vue`
(entièrement traduite par `fr.json`), les gabarits qui assemblent des textes (recherche des valeurs collées à une note, des
séparateurs écrits en dur, des concaténations), les 55 messages d'erreur de l'API Go renvoyés par `writeErr`, et les
formateurs de `web/app/utils/format.ts`.

**Comptage.** Une chaîne est une valeur feuille d'un catalogue. Le décompte compare les catalogues copiés avant la révision
aux catalogues finaux, clé par clé. « Typographie seule » : la valeur ne diffère que par des espaces insécables.

| Catalogue | Clés avant / après | Modifiées | dont rédaction | dont typographie seule | Ajoutées | Retirées |
|---|---|---|---|---|---|---|
| fr | 2 349 / 2 350 | 585 | 283 | 302 | `adx.icon.fetchBtn`, `unit.gb` | `adx.sante.lead` |
| en | 2 349 / 2 350 | 17 | 17 | 0 | idem | idem |
| de, es, pt | 2 349 / 2 350 | 18 à 19 | 18 à 19 | 0 | idem | idem |

Dans les autres langues, seules les modifications de structure ont été reportées : recommandations de la page Santé sans
préfixe (majuscule initiale), âge des données en ligne autonome, unités binaires, nouveau bouton « Chercher le favicon »,
et l'erreur de fait sur les mails de lenteur (section 3). Leur style n'a pas été revu.

Hors catalogues : environ 65 passages réécrits dans `DocumentationFr.vue` et 188 segments de texte qui n'ont reçu que des
espaces insécables, 1 passage réécrit et 44 segments typographiques dans `RapportFr.vue`, typographie seule dans les pages
juridiques (8, 10 et 6 segments, version française uniquement), 5 messages de l'API Go reformulés sur 55 relus.

**Typographie appliquée** : espace insécable avant « : ? ! », à l'intérieur des guillemets, entre un nombre (ou une variable)
et son unité, dans les séparateurs de milliers. Les formateurs `fmtMs`, `fmtSeconds`, `fmtDuration`, `fmtBytes` et `fmtPct`
mettent désormais une espace insécable entre la valeur et l'unité, dans toutes les langues. Les commandes, adresses,
opérateurs (`!=`, `?range=`), blocs `<code>` et `<pre>` ne sont pas touchés. Les apostrophes droites sont conservées :
c'est la convention de tout le projet (interface, documentation Markdown, mails Go), et un mélange serait visible à l'écran.

**Unités.** `fmtBytes` divise par 1 024 mais affichait « Ko » et « Mo ». Les unités deviennent Kio, Mio, Gio (KiB, MiB, GiB
dans les autres langues). La page Journaux écrivait « Mo » et « Go » en dur : elle passe par `unit.mb` et `unit.gb`. La
documentation donne 10 Mio (taille lue, `10 << 20`) et 512 Kio (icône, `512 << 10`).

## 3. Textes qui contredisaient le fonctionnement

| Texte | Ce que fait le code | Correction |
|---|---|---|
| `adm.mail.intro` « Les lenteurs n'envoient rien. » et `pres.alertsL3` « Seules les pannes envoient un mail, pas les lenteurs. » | `cmd/checker/notify.go`, `notifyOnce` (tâche des abonnés) annonce aussi les incidents de lenteur quand la case Lenteur de l'URL est cochée (`AlertSlow`). La documentation le disait déjà. | « Une lenteur n'envoie un mail que si la case Lenteur de l'URL est cochée. » Corrigé dans les cinq langues. |
| `adx.pages.failedNote` « 30 jours : la page d'une panne reste consultable avec elle. » | `internal/db/traces.go`, `PurgeTraces` : la page d'un échec disparaît avec sa mesure brute (40 jours par défaut, réglable). | « La page d'un échec est supprimée avec sa mesure brute : elle reste consultable aussi longtemps que cette mesure. » |
| `about.howP2` « Chaque requête est enregistrée pendant 40 jours. » | `internal/model/model.go`, `DefaultRetention` : 40 jours est la valeur par défaut, réglable dans Paramètres > Données. | « Par défaut, chaque requête est conservée en détail pendant 40 jours. » |
| Documentation, Maintenance : « la requête reste comptée dans la disponibilité » | Les indicateurs d'une URL séparent disponibilité, indisponibilité et maintenance (`mon.m.uptimeHint`, champs `up_pct` et `maintenance_pct`). | « Dans les indicateurs d'une URL, la requête compte dans la part Maintenance : ni disponible, ni indisponible. » Voir aussi l'ambiguïté 1. |

Deux défauts d'assemblage ont aussi été trouvés : `live.failed` produisait « Données du il y a 3 min, actualisation en échec »
(la variable contient déjà « il y a »), et `adx.sante.waitingSince` produisait « en échec depuis il y a 3 min ». Ils deviennent
« Actualisation en échec, dernière mise à jour il y a 3 min » et « plus ancien échec il y a 3 min ».

## 4. Exemples avant / après

| Clé ou composant | Avant | Après |
|---|---|---|
| `adx.sante.reason.task_failed` | Dernier passage de « {task} » en échec. | La dernière exécution de la tâche « {task} » a échoué. |
| `adx.sante.reason.task_late` | « {task} » n'a pas réussi depuis plus de deux rythmes. | La tâche « {task} » n'a pas réussi depuis plus de deux intervalles d'exécution, plus 15 minutes de marge. |
| `adx.sante.reason.timeouts` | {count} requête(s) au délai dépassé. | Aucune requête… / Une requête a dépassé le délai imparti. / {count} requêtes ont dépassé le délai imparti. |
| `adx.sante.hint.check_db` | vérifiez que PostgreSQL tourne (…) | Vérifiez que le service PostgreSQL est en cours d'exécution (…) et que le disque n'est pas plein. |
| `adx.sante.hint.coverage` | voyez quelle ligne des créneaux grossit : … | Repérez dans le tableau des créneaux le nombre qui augmente : manqués (…), écartés (…) ou écritures perdues (…). |
| `adx.sante.intro` | …le checker tourne-t-il, … ? Relu toutes les 15 secondes. | …cette page indique si le checker fonctionne, … Les données affichées sont actualisées toutes les 15 secondes. |
| `adx.sante.coverageNote` | Part des créneaux finis dont le résultat est en base. Les échecs des sites mesurés ne la diminuent pas. | Part des créneaux terminés dont le résultat a été enregistré en base. Un contrôle en échec (code HTTP, délai, DNS…) compte comme enregistré : la couverture ne mesure pas la disponibilité des sites. |
| `help.sante.1.text` (aide Créneaux) | Une URL active a un créneau par intervalle. Un créneau manqué n'a jamais démarré (la mesure précédente débordait). Un 503 enregistré est un contrôle réalisé : il ne baisse pas la couverture. | Pour chaque URL active, un contrôle est prévu à chaque intervalle : c'est un créneau. Un créneau manqué n'a jamais démarré, car le contrôle précédent était encore en cours. La couverture est la part des créneaux terminés dont le résultat a été enregistré : un contrôle qui reçoit une réponse 503 compte dès que son résultat est enregistré. |
| `help.base.2.text` (Tables) | La place prise par chaque table, index compris, de la plus grosse à la plus petite. … | Espace disque occupé par chaque table, index compris, de la plus grande à la plus petite. Le nombre de lignes est une estimation de PostgreSQL, remplacée par un comptage exact pour une table de moins de 64 Mio. … |
| `adm.settings.modePublicHelp` | La page d'accueil est la page de présentation du site, pour se faire connaître sur internet. La liste des domaines se trouve alors à l'adresse /domaines. | En mode public, la page d'accueil présente ntwrkperf et ses fonctionnalités. La liste des domaines reste accessible à l'adresse /domaines. |
| `adx.pages.space` | Place prise | Espace occupé |
| `adm.dashboard.lastCheckLate` | Le checker tourne-t-il ? Aucune requête récente. | Aucune requête récente. Vérifiez que le service checker est en cours d'exécution. |
| `adx.signup.minInterval` | Fréquence minimale (secondes entre deux mesures) | Intervalle minimal (secondes entre deux contrôles) |
| `mon.exp.24h` | 24 h dernières, chaque requête | Dernières 24 h, chaque requête |
| `tile.label` (texte d'accessibilité) | …, {down} en échec, {slow} lente(s) | … URL en échec : {down}. URL lentes : {slow}. |
| `IconField.vue` | bouton « Fetch favicon » écrit en anglais dans le code | `adx.icon.fetchBtn` : « Chercher le favicon » (traduit dans les cinq langues) |
| `ImpactMap.vue` (infobulle de la carte) | séparateur « : » écrit en dur, aussi en anglais | `lang.colon` de la langue de la page |
| `DocumentationFr.vue` | …indique où ça coince… / Le premier dit « à quel point ça peut être lent »… | …indique où la requête s'est bloquée… / Le premier indique jusqu'où le temps de réponse peut monter, la seconde le temps de réponse habituel. |
| `internal/httpapi/monitors.go` | Cette URL attend sa réponse jusqu'à %d s : trop long pour une mesure immédiate (%d s au plus). La prochaine mesure planifiée la fera. | Le délai maximum de cette URL est de %d s : c'est trop long pour un contrôle immédiat (%d s au plus). Le prochain contrôle planifié mesurera l'URL. |

## 5. Écrans couverts

« Relu » : textes lus dans le catalogue ou le composant. « Vérifié » : écran affiché dans Chrome sans écran, sur une base
de test avec des données fictives (domaines `example.org`, `example.net`, `example.com`, compte `compte-essai@exemple.org`).

| Famille | Relu | Modifié | Vérifié dans le navigateur |
|---|---|---|---|
| Liste des domaines, fiche domaine, fiche URL, incidents | oui | oui | bureau et 360 px (visiteur) |
| Documentation, rapport, mentions légales, à propos | oui (CGU et confidentialité : motifs et typographie seulement) | oui | bureau et 360 px |
| Présentation (mode public) | oui | oui | bureau et 360 px |
| Mon compte, Mes URL, Mes abonnements, Notifications | oui | oui | bureau et 360 px (compte connecté) |
| Administration : tableau de bord, URL surveillées, ajout et modification d'une URL | oui | oui | bureau et 360 px |
| Paramètres : Santé, Journaux, Pages gardées, Base de données, Envoi des mails, Alertes, Mode du site, Version et état | oui | oui | bureau et 360 px, Santé aussi à 200 % |
| Autres paramètres (identifiants, DNS, proxy, connecteurs, abonnés, groupes, comptes, inscription, clés, accès, affichages, langue, adresse) | oui | oui | non |
| Messages d'erreur de l'API Go | oui (55) | 5 | non |
| Mails envoyés | cohérence vérifiée sur les lenteurs (`notify.go`) | non | non, aucun envoi |

**Débordements trouvés à 360 px, déjà présents avant la révision** (comparés au site construit avant les changements) :
Incidents (tableau, 811 px), fiche URL (tableau des erreurs, 407 px), Notifications (2 px), Rapport (code long, 374 px avant,
382 px après : un « : » insécable suit désormais ce code). Ils ne sont pas corrigés.

## 6. Points ambigus

1. **Maintenance et disponibilité des listes.** L'API documente `uptime_pct` comme « réussies sur requêtes, la maintenance
   y compte comme réussie », alors que la fiche d'une URL sépare la maintenance. Il reste à confirmer si la disponibilité
   des listes et des domaines (`uptime_24h`) compte la maintenance comme disponible. La documentation ne parle plus que des
   indicateurs d'une URL.
2. **Fréquence annoncée au public.** `about.howP1` (« d'une minute à une heure ») et `pres.faq.4.a` (« de 1 minute à 1 heure »)
   ne correspondent pas aux bornes du formulaire (5 à 86 400 secondes). Ces textes décrivent peut-être les réglages d'une
   instance publique : non modifiés.
3. **Messages des connecteurs.** `adm.channels.intro` dit « un message par domaine concerné », `help.connecteurs.0` dit
   « un message par passage, qui regroupe les URL d'un même domaine ». Le regroupement réel de plusieurs domaines n'a pas
   été vérifié.
4. **Checker « actif ».** `help.version.1` : « moins de trois fois la fréquence de l'URL la plus rapide ». Le tableau de bord
   utilise `max(3 × intervalle, 120 s) + 60 s`. La règle de la page Version et état n'a pas été relue.
5. **Libellé « Download ».** La phase s'appelait « Download » à l'écran, et « téléchargement » dans le glossaire et les
   aides. Elle s'appelle maintenant « Téléchargement » partout, et la phase de connexion « TCP ».
6. **Messages de proxy dans les mails.** L'interface traduit désormais « destination refusée par les règles de filtrage du
   proxy (403) », alors que les mails reprennent le message brut du checker. Le sens est le même.
7. **`/compte` sans préfixe de langue** répond « Page introuvable », `/fr/compte` fonctionne. Constaté pendant les essais,
   non comparé au site d'avant.
8. **Mentions légales.** Aucune ambiguïté de fond relevée, mais les CGU et la politique de confidentialité n'ont pas été
   relues phrase par phrase : seules la typographie et une recherche de tournures ont été faites.
9. Les scripts d'exemple (`apiScripts.ts`) affichent « lente(s) » : c'est du code, non modifié.

## 7. Non vérifié à l'écran

L'état « Actualisation en échec » (il faut couper l'API pendant que la page est ouverte), l'actualisation à 15 secondes de la
page Santé (les captures sont prises après le premier chargement), la fenêtre du certificat TLS (les domaines fictifs ne
résolvent pas), la carte, les fenêtres d'alertes de groupe, les connexions Google et Microsoft, les messages d'erreur de l'API
et les mails. Le zoom de 200 % n'a été vérifié que sur la page Santé.

## 8. Tests

| Commande | Résultat |
|---|---|
| `go vet ./...`, `gofmt -l .` | aucun écart |
| `go test -p 1 -race -count=1 ./...` (base `monitoring_test`) | 17 paquets, tous `ok` |
| `npm test` (web) | 76 tests, 0 échec (dont 4 nouveaux dans `platformWhy.test.ts`) |
| `npx nuxi typecheck`, `vue-tsc --noUnusedLocals --noUnusedParameters` | aucune erreur |
| `npx nuxi build` | réussi |

## Fichiers modifiés

- Catalogues : `web/i18n/locales/{fr,en,de,es,pt}.json`.
- Interface : `web/app/components/PlatformWhy.vue` (nouveau), `SettingsPanel.vue`, `IconField.vue`, `ImpactMap.vue`,
  `DocumentationFr.vue`, `DocumentationEn.vue` (unités MiB et KiB seulement), `RapportFr.vue`, `web/app/pages/[espace]/parametres/systeme/sante.vue`, `…/systeme/journaux.vue`,
  `web/app/pages/{cgu,confidentialite,mentions-legales}.vue`, `web/app/utils/format.ts`.
- Test : `web/tests/platformWhy.test.ts` (nouveau).
- API : `internal/httpapi/{accounts,admin,monitors,traces,users}.go`, `internal/probe/trace.go` (textes des messages).
- Documentation : `ADMIN.md` (page Santé, unités des journaux), `CHANGELOG.md`, `internal/version/version.go` (2.5.2), ce
  rapport et ses captures (`docs/captures/revision-editoriale/`).
