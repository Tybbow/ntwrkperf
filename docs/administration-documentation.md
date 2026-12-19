# Paramètres réorganisés, documentation et captures : bilan de la version 2.5.7

Travail mené sur une instance de démonstration isolée (base `monitoring_test`, sites fictifs en `.example`, aucun mail
configuré), sans toucher à la production.

## 1. Administration

La carte « Système et sécurité » est scindée en deux. Le sommaire compte maintenant six cartes. Sur grand écran, elles
forment deux rangées de trois, dans l'ordre de lecture (Surveillance, Notifications, Site public, puis Données, Accès et
sécurité, Exploitation). Elles passent sur deux colonnes quand la largeur le permet, puis sur une seule sur mobile. Mesuré
dans le navigateur : trois colonnes à 1 400 et 1 024 px, deux à 768 px, une à 360 px.

| Accès et sécurité | Exploitation |
|---|---|
| Accès à l'administration | Santé de la plateforme |
| Inscription et connexion | Journaux |
| Comptes | Version et état |
| Groupes d'utilisateurs | |
| Clés et chiffrement | |

- **Adresses inchangées.** Le classement est séparé du chemin : une carte peut déclarer son dossier d'adresse (`dir`) dans
  `web/app/utils/adminSettings.ts`. Les deux nouvelles cartes gardent `systeme`, donc `…/parametres/systeme/sante`,
  `…/journaux`, `…/version`, `…/comptes` et les autres répondent comme avant. Aucune redirection n'est nécessaire.
- **Droits inchangés.** Mêmes pages, mêmes routes d'API. Sans session d'administration, ces adresses affichent le
  formulaire de connexion et l'API répond 401.
- **Icône.** Exploitation a sa propre icône, un écran avec un tracé de signal, distincte du bouclier d'Accès et sécurité.
- **Menu latéral.** L'entrée de la page ouverte est ramenée dans la zone visible du menu. Avec 23 entrées, la carte
  Exploitation était hors de vue sur un écran de 900 px de haut. Ajout non demandé, constaté pendant les captures.
- **Test** (`web/tests/settingsMenu.test.ts`) : les six cartes dans l'ordre, chaque page une seule fois et à son adresse
  d'avant, chaque entrée avec son fichier et chaque fichier avec son entrée.
- **Vérification dans le navigateur.** Les 23 pages ont été ouvertes directement, par leur adresse, plus une adresse avec
  des paramètres de requête et une ancre. Pour chacune : réponse 200, titre, entrée active sous la bonne carte, 23 entrées
  sans doublon dans le menu, aucune erreur dans la console.
- **Textes.** Titres, résumés et textes de la page de présentation sont écrits dans les cinq langues, à partir du
  français. Les clés devenues inutiles (`menu.systeme.title`, `pres.adm.sysT`, `pres.adm.sysD`) sont retirées.

Aperçu : [avant](captures/administration/avant-parametres.png), [après, bureau](captures/parametres.png),
[après, mobile](captures/administration/apres-parametres-mobile.png).

## 2. Textes

Documents examinés : README.md, README.en.md, ADMIN.md, INSTALL.md, PRODUCT.md, cmd.md, docs/ (reprise, glossaire,
captures), la documentation et la présentation du site (`DocumentationFr.vue`, `DocumentationEn.vue`, `PresentationPage.vue`)
et les aides de l'interface. Les notes de version datées et les bilans passés (`docs/revision-editoriale.md`,
`docs/cartographie.md`, `docs/traductions.md`) ne sont pas réécrits.

### Documents modifiés

- **Chemins de navigation.** Chaque mention de « Système et sécurité » est corrigée selon sa destination, par exemple
  « Paramètres > Exploitation > Journaux » ou « Paramètres > Accès et sécurité > Comptes ». Les chemins incomplets sont
  complétés : « Paramètres > Valeurs par défaut » devient « Paramètres > Surveillance > Valeurs par défaut », « Envoi des
  mails » devient « Envoi des e-mails », comme dans l'interface. Sont concernés ADMIN.md, INSTALL.md, docs/reprise.md, la
  documentation du site et un texte d'aide de l'interface.
- **ADMIN.md**
  - Tableaux des thèmes refaits, en français et en anglais : six thèmes, avec les pages oubliées (Proxy, Alertes par
    groupe, Langue du site, Affichages).
  - Procédures pas à pas (objectif, droits, étapes, résultat attendu) pour Santé de la plateforme, Journaux (archive pour
    le support) et Version et état, chacune avec sa capture.
  - La partie anglaise disait « The interface is in French ». Elle cite désormais les libellés de l'interface anglaise
    (55 remplacements vérifiés sur `en.json`).
- **README.md et README.en.md**
  - Cinq affichages (la carte manquait) et une ligne sur la carte.
  - La limite « un seul administrateur, pas de comptes ni de rôles » était fausse depuis les comptes. Elle est remplacée
    par « un seul mot de passe d'administration », avec le renvoi vers les comptes.
  - En anglais : l'interface, la documentation et le rapport ne sont plus annoncés « en français seulement ».
- **Interface** (ajouts non demandés, constatés sur des écrans illustrés)
  - Le libellé « Poll » était en dur, en anglais, sur la fiche d'une URL. Il devient « Fréquence » dans les cinq langues.
  - L'aide de Version et état décrivait l'ancien critère (l'âge de la dernière mesure) au lieu du signal de présence. Elle
    est corrigée dans les cinq langues.
  - Le chemin cité par le texte de la couche des dépendances ne correspondait pas aux libellés allemand, espagnol et
    portugais. Il est aligné.
- **Présentation** : les vues annoncées incluent la carte (cinq langues).

### Non modifié, à signaler

- `cmd.md` est une note de trois lignes avec une commande qui efface tous les domaines (`delete from domains`) : elle n'est
  ni documentée ni liée.
- L'image de partage `web/public/og.png` est un visuel composé, en français. Elle ne reprend pas l'interface et reste
  exacte.

## 3. Images

Outil reproductible : `scripts/captures/captures.sh`, documenté dans [docs/captures.md](captures.md) (commande, prérequis,
données de démonstration, destinations). Il lance une instance complète de démonstration : DNS et HTTPS locaux, API, checker
et site compilé. La santé, les certificats, les icônes et les mesures en direct sont donc réels. Les captures sont prises
sans retouche, puis l'instance est arrêtée.

| | Nombre | Fichiers |
|---|---|---|
| Renouvelées (même nom) | 6 | `docs/captures/{liste,ruche,favicons,domaine,url,parametres}.png` |
| Ajoutées, guides en français | 4 | `docs/captures/{carte,sante,journaux,version}.png` |
| Ajoutées, guides en anglais | 10 | `docs/captures/en/*.png` (les dix écrans, interface anglaise) |
| Site, cinq langues | 20 | `web/public/captures/{fr,en,de,es,pt}/{liste,ruche,favicons,parametres}.webp` |
| Retirées (remplacées, plus référencées) | 4 | `web/public/captures/{liste,ruche,favicons}.webp`, `web/public/captures/parametres.png` |
| Restant à traiter | 0 | |

Le site sert désormais l'image de la langue de la page : présentation, onglets des vues et documentation. Les PNG des guides
sont en 256 couleurs, sans tramage : environ 2,5 fois plus légers, texte net. Les captures de pages entières prennent la
hauteur de la page, ce qui montre le menu des paramètres en entier. Textes alternatifs et légendes sont mis à jour : la
légende de la page d'un domaine ne promet plus l'abonnement par mail, puisqu'aucun serveur de mail n'est configuré sur
l'instance de démonstration.

## 4. Contrôles exécutés

- Go : `go vet`, `gofmt`, `go test -p 1 -race ./...` sur `monitoring_test`. Les 17 paquets passent.
- Web :
  - `npm test` : 91 tests ;
  - `nuxi typecheck` et `vue-tsc --noUnusedLocals --noUnusedParameters` : 0 erreur ;
  - 12 450 messages compilés avec Vue I18n, 0 erreur ;
  - `nuxi build` : réussi.
- Liens : 78 liens relatifs des documents Markdown, fichiers et ancres compris (casse des chemins vérifiée), 0 en défaut.
- Site compilé, en mode public : les quatre images de la présentation chargées dans chacune des cinq langues, et celle de
  la documentation en français et en anglais (largeur et hauteur réelles lues dans le navigateur).
- Captures : aucune erreur dans la console sur les 40 écrans, relecture visuelle de chaque type d'écran, aucune donnée
  réelle (domaines `.example`, clés tirées au hasard).

## Limites

- **Thèmes** : le site n'a qu'un thème, sombre, donc un seul a été vérifié.
- **Images à l'écran Journaux** : on y lit le dossier temporaire de l'instance de démonstration (`/tmp/tmp.…/logs`). Ce
  chemin n'est pas sensible, mais une installation Docker affiche `/var/log/ntwrkperf`.
- **Mobile** : un seul parcours mobile diffère du bureau (le menu des paramètres replié), et il n'a pas de capture dédiée
  dans les guides. L'aperçu mobile du sommaire est dans ce bilan.
- **Traductions** : les nouveaux textes sont traduits par une IA depuis le français. Une relecture par des locuteurs natifs
  reste conseillée.
