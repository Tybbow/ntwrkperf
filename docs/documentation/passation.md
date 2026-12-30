# Documentation : passation

Chantier en quatre étapes : portail, migration du français et API REST, illustrations, traductions. Ce fichier décrit l’état à la fin de
l’étape 2, le 30 décembre 2026. Révision examinée : version 2.6.11, commit `b59b96c`, branche `main`. Dans le code Go, seuls des messages
d’alerte ont changé (`internal/i18n/messages.go`, terme « service de collecte »).

- [matrice.md](matrice.md) : chaque page avec sa source, ses essais et ce qui reste à vérifier, chaque ancienne section, chaque route.
- [ecarts.md](ecarts.md) : différences constatées entre l’application, ses textes et les guides du dépôt.
- [ressources.md](ressources.md) : fichiers chargés par quatre pages avant et après la migration, avec leur taille et leur utilité.

## Où se trouvent les choses

| Chemin | Contenu |
|---|---|
| `web/documentation/arborescence.yaml` | Menu, titres, adresses, sources, mots de la recherche, opérations de l’API, anciens liens |
| `web/documentation/routes.yaml` | Les 145 routes, leurs droits, et la raison des 18 exclusions |
| `web/documentation/textes.yaml` | Textes communs aux pages (droits, figures, encadrés), en cinq langues |
| `web/documentation/articles/<id>/fr.md` | Un article. Les fichiers à télécharger sont dans le même dossier |
| `web/modules/documentation/` | Lecture, contrôle et mise en forme à la construction. `compile.ts` décrit en tête les blocs Markdown |
| `web/shared/docs/` | Types et moteur de recherche, exécuté dans le navigateur |
| `web/app/layouts/documentation.vue`, `web/app/components/docs/`, `web/app/pages/documentation/` | Interface du portail |
| `web/app/middleware/docs.ts` | Anciens liens et langues sans texte |

Un identifiant de page ne change jamais. Une adresse publiée ne change plus sans redirection.

La référence de l’API a une page par domaine. Les 34 opérations des réglages et des identifiants sont réparties sur cinq pages :
`api-ref-plateforme`, `api-ref-reseau`, `api-ref-donnees`, `api-ref-surveillance` et `api-ref-identifiants`.

## Commandes

```sh
cd web && node --test tests/documentation.test.ts tests/importScripts.test.ts
cd web && NODE_OPTIONS=--max-old-space-size=1800 npx nuxi build
cd web && NUXT_API_BASE=http://127.0.0.1:8080 NUXT_API_KEY=… PORT=3001 node .output/server/index.mjs     # aperçu
scripts/check.sh --web                       # tests, types et construction. Une erreur de contenu arrête la construction
node docs/documentation/matrice.ts           # à relancer après un changement de page, de source ou de suivi.yaml
```

Avec `nuxi dev`, les fichiers de langue répondent par une erreur 500 tant que l’écart E15 n’est pas corrigé. L’aperçu passe donc par le site construit.

## Ajouter ou modifier un article

1. Déclarez la page dans `arborescence.yaml` : `id`, `fr`, `en`, `acces`, `sources`, `alias`, `voir`.
2. Écrivez `articles/<id>/fr.md`. L’en-tête contient `description`, `tache`, `synonymes` et `verifie` (version contrôlée).
3. N’écrivez pas de titre de niveau 1. La description s’affiche au-dessus du premier paragraphe, qui ne doit pas la répéter.
4. Donnez à un lien le titre exact de la page visée : `[Comprendre le p95](../p95/fr.md)`. Une opération s’adresse par son ancre : `../api-ref-reseau/fr.md#put-api-settings-dns`.
5. Vérifiez les liens vers une section avant de changer son titre, car l’ancre change avec lui.
6. Lancez les tests. Un nouveau texte peut passer devant un autre dans la recherche, et `web/tests/fixtures/recherches.txt` contient 152 demandes à conserver. Ajoutez-y celles du nouvel article.

Les espaces insécables sont ajoutées à la construction. Une nouvelle route de l’API doit avoir une page ou une raison d’absence dans
`routes.yaml`, sinon `documentation.test.ts` échoue.

## Résultats

| Contrôle | Résultat |
|---|---|
| Contenu | 148 pages, aucune erreur, aucun lien mort |
| Tests web | 174 réussis, dont 16 propres à la documentation et aux scripts d’import |
| Recherche | 152 demandes en français, la bonne page dans les trois premières réponses |
| Séparation des réglages en cinq pages | 34 opérations conservées sur 34. Un seul bloc a changé, où un renvoi à « l’opération précédente » est devenu un lien. Chacune s’ouvre par le menu, la recherche et son adresse directe |
| Types, contrôle strict, construction de production et image Docker | Aucune erreur |
| Tests Go, une base jetable par paquet | 289 réussis, aucun ignoré |
| Adresses (codes, titre unique, adresse canonique, langues, plan du site, anciens liens) | 1 609 contrôles réussis |
| Parcours dans Chromium (recherche, menu, tiroir mobile, clavier, langues, copie sans HTTPS, réseau lent) | 89 réussis |
| Pages affichées à 360, 768, 1 024 et 1 440 px | 596 affichages, aucun débordement |
| Contraste | 6 828 textes, aucun sous 4,5:1 |
| Droits affichés pour chaque opération | 127 sur 127 conformes à `routes.yaml` |
| Dégradations volontaires (lien mort, route oubliée, droit erroné…) | 10 sur 10 détectées par les tests |
| Scripts de rapport en Python et en PowerShell | 1 298 042 valeurs comparées, aucune différence |
| Import de 100 URL par les deux scripts | Mêmes sorties, mêmes URL créées, reprise après interruption correcte |

Les appels à l’API de chaque page sont les mêmes qu’avant la migration. Les fichiers chargés sont détaillés dans [ressources.md](ressources.md).

La construction garde tous les articles en mémoire. Les fichiers `.map` du serveur les y gardaient plusieurs fois, d’où la ligne `$production` de `web/nuxt.config.ts`.

| Construction du site, limite Node de 1 800 Mio | Durée | Pic de mémoire | Plus petite limite essayée qui passe |
|---|---|---|---|
| Avant la migration | 18 à 19 s | 2 200 à 2 320 Mio | 640 Mio |
| Après, avec les fichiers `.map` du serveur | 22 à 23 s | 2 580 à 2 750 Mio | 768 Mio |
| Après, sans eux (état actuel) | 19 à 20 s | 1 940 à 2 150 Mio | 640 Mio |
| Essai avec cinq langues, sans eux | 24 s | non mesuré | 1 024 Mio, échec à 640 Mio |

## Cas non couverts

- Windows PowerShell 5.1, Planificateur de tâches Windows et `docker compose cp` sous Windows. Les scripts ont été essayés avec PowerShell 7.6.6.
- Import dans Power BI Desktop.
- Vrais services Jira, ServiceNow, Slack, Teams, Discord et Telegram, connexion avec Google et Microsoft.
- Certbot et Caddy.
- Firefox et Safari.

## Étape 3 : illustrer

La colonne « À illustrer » de la matrice propose 36 captures ou figures. Sept pages en ont déjà une.

- **Figures** : le bloc ` ```figure ` accepte `cascade`, `comparaison`, `proxy` et `p95`. Une nouvelle figure s’ajoute dans `render.ts`, avec ses textes en cinq langues dans `textes.yaml`.
- **Captures** : `scripts/captures/captures.sh` les prend sur des sites de démonstration, voir [captures.md](../captures.md). `ajouter-une-url.webp` a été prise à la main et reste à ajouter à ce script.
- **En premier** : la vie d’un incident, la répartition de la disponibilité, la lecture du graphique de latence et les cinq affichages. Ce sont les notions les plus reprises par les autres pages.
- **À reprendre** : trois captures montrent les anciens libellés du service de collecte. Ce sont `parametres`, `sante` et `version`, dans `docs/captures/`, `docs/captures/en/` et, pour la première, `web/public/captures/<langue>/`.
- Une image demande un texte de remplacement et ne doit pas porter seule une information.

## Étape 4 : traduire

- L’arborescence ne contient que les titres et les adresses en français et en anglais. Il faut ajouter ceux des trois autres langues, puis compléter `TITLED` dans `compile.ts`.
- Une langue s’ouvre en l’ajoutant à `langues`, quand toutes ses pages sont écrites. Les adresses de ses articles cessent alors de renvoyer à l’ancienne page.
- À retirer ensuite : `DocumentationFr.vue`, `DocumentationEn.vue`, `apiScripts.ts`, la page provisoire `documentation/ancienne-version.vue` et son segment dans `web/server/utils/log.ts`.
- Mesurez la construction avec chaque nouvelle langue. Sans réglage, Node se limite à environ la moitié de la mémoire sur un petit serveur.
- Chaque langue ouverte demande sa propre liste de recherches, comme `web/tests/fixtures/recherches.txt`.
- L’article `langue-site` indique que la documentation est en français. Cette phrase devra changer.

## Décisions prises

| Sujet | Décision |
|---|---|
| Adresse canonique | Chaque installation annonce ses propres adresses, à partir de `PUBLIC_URL`. |
| Langues | Les cinq langues restent prévues. L’allemand, l’espagnol et le portugais affichent l’anglais jusqu’à l’étape 4. |
| Référence de l’API | Cinq pages au lieu d’une pour les réglages et les identifiants. |
| Adresses | Huit adresses reprennent maintenant le titre de leur page. `ouvrir-l-administration` est conservée, car elle dit la même chose que son titre. `api-exploitation` devient `api-sante-statistiques-et-journaux`, pour ne pas être confondue avec « Exploitation et conservation des données ». Aucune n’avait été publiée, donc aucune redirection n’est nécessaire. |
| Vocabulaire | « Service de collecte » partout. `checker` désigne seulement le conteneur, le programme et les champs de l’API. |

## À chaque version publiée

Complétez l’article `versions`, puis `verifie` dans les articles dont le sujet a changé et a été contrôlé.
