# Français révisé et traductions : bilan (version 2.5.3)

Consigne : révision du français à partir du catalogue relu fourni, puis traduction dans toutes les langues du site. Base :
commit `21a584f` (2.5.2). Rien n'a été déployé.

## 1. Intégration du français révisé

Le catalogue fourni (`web/i18n/locales/fr.json` de la copie de travail) a été comparé clé par clé au commit `21a584f` :
mêmes 2 350 clés, mêmes variables, même nombre de formes plurielles. 444 textes réécrits et 205 changements d'apostrophes ont
été repris tels quels, après lecture de chacun dans son contexte. Corrections apportées :

| Clé | Problème | Correction |
|---|---|---|
| `help.mail.0.text` | le remplacement « mail → e-mail » avait touché un nom d'hôte : `pro1.e-mail.ovh.net` | `pro1.mail.ovh.net` |
| `help.abonnes.2.text` | « Le e-mail de confirmation » | « L'e-mail de confirmation » |
| `adx.sante.reason.timeouts` | une apostrophe droite restée | apostrophe typographique |
| `adm.form.jsonChecksHelp` | une espace insécable parasite dans `== !=` | espace ordinaire |
| 35 textes | espaces insécables perdues (« 40 jours », « {limit} ms ») | rétablies par la passe typographique |
| `adm.logs.levels.none`, `help.journaux.0.text` | « Aucun » ; l'aide décrivait encore « Aucun » | « Désactivé », aide alignée |
| `adx.sante.age`, `adx.sante.hint.*`, `adx.sante.reason.*` | « Âge des données : 3 s », « checker » | « Données mises à jour il y a 3 s » (c'est l'âge du dernier état publié par le service de collecte, pas une mesure), « service de collecte » avec la commande Docker |
| `help.sante.1.text` | exemple de couverture sans le classement des 503 | « Sur 60 contrôles prévus, 60 résultats ont été enregistrés, dont trois réponses HTTP 503. La couverture atteint donc 100 %. » puis, séparément, comment une 503 compte pour la disponibilité (échec, sauf code accepté ou mot de maintenance) |

**Interface** : sur la page Journaux, la note de « Désactivé » est supprimée (clé `adm.logs.levels.noneNote` retirée des cinq
langues) et les notes des autres niveaux, devenues des phrases, passent sous le libellé : plus de « Erreurs · Signale… ».
L'exemple du niveau Erreurs est vérifié : l'échec d'écriture d'une mesure est journalisé en erreur (`cmd/checker/scheduler.go`).

**Mêmes conventions ailleurs** : documentation, rapport et pages juridiques (texte affiché seulement, hors code) passent aux
apostrophes typographiques et à « e-mail ». Les mails (`internal/i18n/messages.go`) aussi, avec « 3 échecs consécutifs »,
« Service rétabli à 14:51 » et « e-mail » ; ces changements de structure sont reportés dans les cinq langues.

## 2. Traductions

Langues actives : français, anglais (britannique), allemand, espagnol (Espagne), portugais (Portugal), d'après
`shared/locales.ts` et les catalogues. Les traductions sont faites directement depuis le français final, avec les termes déjà
en place dans chaque interface : contrôle = check / Prüfung / comprobación / verificação, contrôle réussi = successful check /
erfolgreiche Prüfung / comprobación correcta / verificação bem-sucedida, couverture de la collecte = collection coverage /
Abdeckung der Erfassung / cobertura de la recogida / cobertura da recolha, disponibilité observée = observed availability /
beobachtete Verfügbarkeit / disponibilidad observada / disponibilidade observada.

| Langue | Textes retraduits | Corrigés en plus (structure, faits) | Restant à traiter | Blocages |
|---|---|---|---|---|
| Anglais | 516 | pluriels de la page Santé, unités, mails | 0 | voir « Messages de l'API » |
| Allemand | 518 | idem | 0 | idem |
| Espagnol | 517 | idem | 0 | idem |
| Portugais | 518 | idem | 0 | idem |

Méthode de comptage : clés dont la valeur diffère du commit `21a584f`. 532 textes français avaient changé depuis le dernier
alignement des traductions. Pour une quinzaine par langue, la traduction existante était déjà juste et n'a pas bougé. Les
~1 800 autres textes par langue, dont le français n'a pas changé, ont été contrôlés automatiquement (ci-dessous) mais pas
relus un par un.

**Exemples avant / après**

| Langue, clé | Avant | Après |
|---|---|---|
| en `adx.sante.reason.timeouts` | {count} request(s) timed out. | No request timed out. / One request timed out. / {count} requests timed out. |
| en `live.failed` | Data from {ago}, refresh failing | Refresh failed, last updated {ago} |
| de `adx.sante.reason.task_late` | „{task}“ war seit mehr als zwei Rhythmen nicht erfolgreich. | Seit mehr als zwei Ausführungsintervallen zuzüglich 15 Minuten war keine Ausführung der Aufgabe „{task}“ erfolgreich. |
| de `adm.logs.levels.debug` | Detailliertes Debug | Debug |
| es `adx.sante.age` | Antigüedad de los datos: {age} | Datos actualizados hace {age} |
| es `help.sante.1.text` | Un 503 guardado es un control realizado: no reduce la cobertura. | … de 60 comprobaciones previstas, se guardaron 60 resultados, de ellos tres respuestas HTTP 503. La cobertura es, por tanto, del 100 %. Para la disponibilidad, una respuesta 503 cuenta como fallo, salvo… |
| pt `mon.m.uptimeHint` | Parte das verificações disponíveis em {range}. … | Em {range}, a disponibilidade é a proporção de verificações classificadas como disponíveis. … |

## 3. Contrôles effectués

| Contrôle | Résultat |
|---|---|
| Clés identiques dans les cinq catalogues, aucune valeur vide (`npm test`, `locales.test.ts`) | ok, 2 349 clés par langue |
| Variables d'interpolation identiques au français, clé par clé | 0 écart dans les quatre langues |
| Nombre de formes plurielles | 5 écarts volontaires : adjectifs invariables en anglais et en allemand (`{n} selected`, `slow`), `dom.nUrls` au pluriel en anglais |
| Textes restés en français | aucun (les textes identiques au français sont des noms propres, adresses, `Notifications`, `Configuration`…) |
| Textes restés en anglais dans de, es, pt (masqués par la langue de repli) | aucun hormis `{domains} · {urls}` et `Error · ntwrkperf` (es, identique) |
| Compilation de chaque message avec le compilateur de Vue I18n | 11 745 messages, 0 erreur |
| `npm test`, `nuxi typecheck`, `vue-tsc --noUnusedLocals --noUnusedParameters`, `nuxi build` | ok (76 tests) |
| `go vet`, `gofmt`, `go test -p 1 -race -count=1 ./...` sur `monitoring_test` | ok, 17 paquets |

**Vérification visuelle** (Chrome sans écran, données fictives, base `monitoring_test`) : dans chacune des cinq langues, à
1 400 px et à 360 px, liste des domaines, fiche domaine, fiche URL, incidents, Mon compte (compte connecté), puis, en
administration, Santé de la plateforme (huit combinaisons motif / âge / recommandation), Journaux, ajout d'une URL, Envoi des
e-mails, Alertes. Résultats :

- aucune erreur dans la console, aucune ligne vide ni texte collé sur la page Santé (huit combinaisons, ordre motif, âge,
  recommandation respecté dans les cinq langues) ;
- le sélecteur de vues de la liste des domaines débordait à 360 px en anglais (1 px) et en espagnol (16 px) : ses libellés
  n'ont pas changé, le défaut existait. Il passe désormais à la ligne (`DomainsPage.vue`), vérifié dans les cinq langues ;
- débordements déjà présents avant la révision, non corrigés : tableau des erreurs de la fiche URL (390 à 400 px) et tableau des
  incidents (790 à 840 px) à 360 px, dans toutes les langues ;
- non vérifié à l'écran : les mails eux-mêmes (aucun envoi), les messages d'erreur de l'API, la carte, la fenêtre TLS (domaines
  fictifs sans DNS), le zoom à 200 % hors page Santé.

## 4. Incohérences à arbitrer

1. **Exemple de mail de la présentation** (`pres.mailDown`, `pres.causeDown`) : la cause affichée, « délai de résolution DNS
   dépassé », ne correspond pas à ce qu'écrit vraiment le mail (« timeout, bloqué à l'étape DNS »). Le reste de l'exemple suit
   maintenant le vrai mail. Gardé tel que vous l'avez écrit, traduit dans le même sens.
2. **Messages de l'API** : les messages d'erreur renvoyés par l'API (`writeErr`, 55 messages) sont en français et s'affichent
   tels quels dans toutes les langues. Il n'existe pas de mécanisme de traduction pour eux : ils restent à traiter.
3. **Libellé « Prévenir les alertes du système »** (`adx.sante.mode.notify`, inchangé) : la tournure est maladroite en français
   et l'est aussi dans les traductions (« Notify the system alerts »). À reformuler, par exemple « Avertir les destinataires des
   alertes système ».
4. **Disponibilité et maintenance des listes** et **fréquence annoncée au public** : points déjà signalés dans
   `docs/revision-editoriale.md`, toujours ouverts.
5. **Relecture par des locuteurs natifs** : l'aide de la page Langue le recommande déjà pour l'allemand, l'espagnol et le
   portugais. Ces traductions sont faites par une IA.
