# Ressources chargées depuis la migration de la documentation

Relevé du 30 décembre 2026, avant et après la migration, sur la même base et avec un navigateur neuf pour chaque page (Chromium, 1 440 × 900).
Les requêtes sont comptées à l’arrivée sur le serveur du site. Les tailles sont en Kio, sans compression puis avec gzip. Le contenu de chaque
fichier vient des cartes de source. Aucune optimisation n’a été faite à la suite de ce relevé.

## En bref

- Les pages font 4 à 9 requêtes de plus et chargent 80 à 216 Kio de moins. L’ancienne page tenait dans un seul fichier de 211 Kio.
- Aucune page ne charge l’index de recherche (526 Kio, 153 Kio avec gzip). Il arrive à la première ouverture de la recherche.
- Aucune page ne charge un article d’avance. Chaque article est un fichier à part, demandé à son ouverture.
- Hors de la documentation, chaque page précharge 55 Kio qui ne lui servent pas (14 Kio avec gzip). Avant la migration, c’était 220 Kio.
- Les appels à l’API sont les mêmes, donc les requêtes SQL aussi : 118 appels dans les deux versions pour l’ensemble du relevé.

| Page | Requêtes | Volume | Différence |
|---|---|---|---|
| Documentation, accueil | 82 → 91 | 1 583 → 1 367 | 9 requêtes de plus, 216 Kio de moins |
| Rapport | 81 → 88 | 1 552 → 1 472 | 7 requêtes de plus, 80 Kio de moins |
| Fiche d’une URL | 101 → 105 | 2 109 → 1 952 | 4 requêtes de plus, 157 Kio de moins |
| Mes domaines | 91 → 95 | 2 193 → 2 035 | 4 requêtes de plus, 157 Kio de moins |

Les premiers chiffres du chantier (82 → 99 pour la documentation, par exemple) comptaient deux fois un fichier préchargé puis relu dans le
cache du navigateur. Ce tableau les remplace.

## Fichiers ajoutés

« Utile » : la page en a besoin pour s’afficher. « Préchargé » : le fichier prépare une page que le visiteur ouvrira peut-être.

| Fichier, d’après son contenu | Nature | Taille | gzip | Documentation | Rapport | Fiche d’une URL, Mes domaines |
|---|---|---|---|---|---|---|
| Adresses des 148 pages et liste de leurs fichiers (`documentation/index.mjs`, `useDocs.ts`) | script | 29,1 | 6,7 | utile | utile | préchargé |
| Menu du portail (`fr/menu.mjs`) | script | 27,5 | 6,3 | utile | utile | absent |
| Mise en page, menu et moteur de recherche (`layouts/documentation.vue`, `DocsMenu.vue`, `DocsSearch.vue`, `search.ts`) | script | 17,0 | 6,8 | utile | utile | absent |
| Contenu de l’accueil (`fr/pages/accueil.mjs`) | script | 6,5 | 2,0 | utile | absent | absent |
| Affichage d’un article (`[article].vue`, `DocsProse.vue`, `DocsToc.vue`) | script | 6,4 | 2,6 | préchargé | préchargé | absent |
| Page d’accueil de la documentation (`documentation/index.vue`) | script | 2,9 | 1,5 | utile | préchargé | préchargé |
| Chargement des modules à la demande (outil de Vite) | script | 1,6 | 0,8 | utile | utile | utile |
| Anciens liens et langues (`middleware/docs.ts`) | script | 0,6 | 0,4 | utile | utile | préchargé |
| Icônes du portail (`DocsIcon.vue`) | script | 0,4 | 0,3 | utile | utile | préchargé |
| Exemples de scripts de l’ancienne page (`apiScripts.ts`) | script | 5,4 | 2,1 | inutile | absent | absent |
| Styles de l’ancienne page en anglais (`DocumentationEn.css`) | style | 4,7 | 1,2 | inutile | absent | absent |

Deux fichiers changent de taille : les styles de la documentation (`documentation.css`, 9,4 → 22,2) et les textes de l’interface
(`messages.json`, 338,7 → 341,4). Le script principal passe de 127,2 à 130,9, à cause des nouvelles adresses du site.

Deux fichiers ne sont plus chargés : l’ancienne page (210,8, ou 67,8 avec gzip) et, sur l’accueil, la police italique (18,8).

## Ce qui est chargé sans servir à la page affichée

| Où | Fichiers | Taille | Origine |
|---|---|---|---|
| Toutes les pages du site hors documentation | Adresses, page d’accueil, icônes, anciens liens et styles de la documentation | 55,2 | Nuxt précharge la page visée par chaque lien visible. Le lien « Documentation » de l’en-tête est sur toutes les pages. L’ancienne page était préchargée de la même façon, avec ses textes en français et en anglais (220,2). |
| Accueil de la documentation, en français | `apiScripts.ts`, `DocumentationEn.css`, et les composants de l’ancienne page (blocs de code, cascade, couleurs des phases) | 21,9 | L’accueil appelle aussi l’ancienne page, affichée dans les quatre autres langues. Nuxt annonce ses fichiers d’avance dans la page. |

Ces fichiers sont demandés avec la priorité la plus basse, après ceux de la page. Ils restent ensuite dans le cache du navigateur.

## Pistes pour plus tard

1. Retirer l’ancienne page à l’étape 4 supprime les 21,9 Kio de l’accueil.
2. Séparer la table des adresses de la liste des fichiers, ou ne précharger la documentation qu’au survol du lien, retire l’essentiel des 55,2 Kio.
   Le premier clic sur « Documentation » serait alors un peu plus lent.
