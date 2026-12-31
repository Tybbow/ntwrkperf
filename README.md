# ntwrkperf

**Français** · [English](README.en.md)

Un outil de supervision HTTP/HTTPS en temps réel, à héberger soi-même.

Chaque requête est découpée phase par phase (**DNS, connexion TCP, TLS, attente du serveur, téléchargement**) : quand un site ralentit, on voit tout de suite si la cause est le DNS, le réseau, le chiffrement ou le serveur lui-même.

![Liste des domaines : état, historique sur 24 h, p95 et disponibilité de chaque domaine](docs/captures/liste.png)

## Pourquoi cet outil

- **Simple.** Une URL, une fréquence, c'est parti. Pas de dizaines d'options à régler.
- **Détaillé.** Chaque requête mesure séparément :
  - le temps de résolution DNS,
  - le temps de connexion TCP,
  - le temps de chiffrement (négociation TLS),
  - le temps de réponse du serveur (TTFB, jusqu'au premier octet),
  - le temps de téléchargement des données.

  S'y ajoutent le code HTTP, la taille de la réponse, l'adresse IP contactée, le serveur DNS utilisé et la date d'expiration du certificat. Le temps total est chronométré à part. Il dépasse un peu la somme des phases, car l'envoi de la requête et les intervalles entre deux phases n'appartiennent à aucune d'elles.
- **Clair sur les redirections.** Vous choisissez ce que couvre la mesure : le parcours complet, redirections comprises, ou la requête finale uniquement. Le temps passé en redirections est enregistré à part dans les deux cas, et un test détaille la durée de chaque étape.
- **Alerté.** Par mail, chacun s'abonne aux domaines qui le concernent. Les alertes partent aussi vers Slack, Teams, Discord, Telegram, ntfy ou tout outil qui reçoit un webhook.
- **Lisible.** Les URL sont regroupées par domaine ou par groupe, avec cinq affichages : liste, grille, ruche, favicons et carte.
- **Protégé.** Tout le monde peut consulter. Ajouter, modifier ou supprimer une URL passe par un espace d'administration (adresse secrète et mot de passe).
- **Interne ou public.** Un réglage choisit l'accueil : la liste des domaines (outil d'entreprise) ou une page de présentation pour le web.
- **Léger.** Un service de collecte et une API en Go, PostgreSQL, une interface Nuxt. Le tout démarre avec Docker Compose.

## Fonctionnalités

**Mesure**

- Contrôles HTTP et HTTPS (`GET`, `HEAD`, `POST`, `PUT`, `PATCH`) : en-têtes modifiables, corps JSON, formulaire ou texte, IP imposée (comme `curl --resolve`, avec le bon `Host` et le bon certificat), IPv4 ou IPv6 imposé, certificat ignoré pour un serveur interne, authentification par identifiant chiffré (Basic, Bearer, en-tête).
- Réussite vérifiée : délai maximum, codes HTTP attendus (2xx/3xx par défaut, ou une liste, une classe, une plage : `200,204`, `2xx`, `200-299`), texte attendu ou interdit, expression régulière, conditions JSON (`$.status == "ok"`) et en-têtes de réponse attendus. Le texte attendu permet par exemple de surveiller une base de données à travers une page qui s'y connecte et répond « OK ».
- Requêtes présentées comme un navigateur (Chrome, HTTP/2) pour éviter les refus 403 ou 429 de certains sites.
- Serveur DNS au choix (Cloudflare, Google, celui de la machine pour les noms internes, ou une adresse IP), avec jusqu'à deux serveurs de secours.
- Bouton « Tester sans enregistrer » pour essayer une URL et lire le détail de ses redirections, et « Interroger maintenant » pour la mesurer tout de suite. Fréquence libre, en secondes (5 au minimum).

**Lecture**
- Cinq langues (français, anglais, allemand, espagnol, portugais) : la langue est dans l'adresse (`/fr/`, `/en/`…), avec un sélecteur dans l'en-tête et une langue par défaut réglée dans l'administration. Les mails partent dans la langue de l'abonné.

- Disponibilité par site (page d'accueil) et par URL, médiane, moyenne tronquée, p95 et p99.
- Graphiques de latence par phase, sur 13 périodes de 15 minutes à 30 jours, en moyennes ou en données brutes (une requête, un point). Un glissement sur le graphique agrandit une plage et en donne les statistiques (minimum, moyenne, maximum, médiane, p95). Au survol, un point marque la mesure et l'infobulle donne la date et toutes les valeurs. Un bouton « ? » explique le graphique.
- Carte : le site, ses groupes, ses domaines et ses URL en arbre. Un bouton explique l'état de la racine et de chaque groupe (règle appliquée, membres en cause, éléments masqués), et une couche facultative montre les dépendances déclarées entre groupes et leur impact potentiel.
- Vue « Favicons » : l'icône de chaque site, cherchée automatiquement à l'ajout d'une URL (la plus nette est gardée) ou saisie à la main.
- Journaux réglables (niveau, un fichier ou un par service, rotation, espace libre minimum) et archive anonymisée à joindre à une demande de support.
- Proxy de sortie (adresse, identifiants chiffrés, hôtes exclus) avec trois affichages de ses temps, et un ticket Jira ou ServiceNow par incident, dans l'administration.
- Groupes de domaines (« Production », « Clients »…) : on verse les domaines d'un groupe avec deux rectangles et des flèches, dans l'administration. La liste des domaines se filtre ensuite par groupe, ou s'affiche par groupe, et un groupe peut alerter quand il est entièrement en panne ou lent (règles ET / OU).
- Détection des doublons (`www.` compris).

**Alertes**

- Incidents de panne et de lenteur, ouverts et fermés automatiquement. La lenteur se règle par seuils, phase par phase, ou par rapport au temps habituel de l'URL (médiane et écart des 7 derniers jours), sans seuil à régler.
- Expiration des certificats, redirections comprises, et des noms de domaine : alerte au seuil orange puis rouge (30 et 7 jours par défaut).
- Par mail (abonnement confirmé, un mail par domaine pour plusieurs URL tombées ensemble, phase où la requête s'est arrêtée, avertissement quand une grande partie des domaines tombe d'un coup) et vers les connecteurs (webhook signé, Slack, Discord, Teams, Telegram, ntfy).
- Maintenance planifiée par URL, ponctuelle ou récurrente : les contrôles continuent sans alerte ou sont suspendus, et les vues passent au violet.
- Maintenance détectée : un mot à saisir dans « Réponse attendue ». Si la réponse le contient, ni incident ni alerte.
- Fiabilité : un garde-fou ignore les échecs quand c'est le réseau du service de collecte qui est tombé, et l'API prévient si le service de collecte s'arrête ou perd son réseau.

**Données**

- Conservation en trois niveaux, réglable : mesures brutes 40 jours (de quoi relever le mois précédent avec `range=last_month`), résumés par heure 6 mois, résumés par jour sans limite. Les mesures brutes sont partitionnées par jour.
- Export CSV ou JSON de chaque requête, ou des résumés par heure et par jour pour les périodes plus anciennes.
- API JSON pour vos propres scripts : lecture libre, écriture avec la clé d'API, et des clés personnelles en lecture seule pour que chaque compte relève ses propres données.
- Page **Rapport** : deux scripts (Python et PowerShell) qui relèvent par l'API la disponibilité et les mesures de tous les domaines, hier et le mois précédent, en CSV pour Power BI, un dossier par domaine.

**Administration**
- Comptes (facultatifs) : invitations, groupes d'utilisateurs avec droits par groupe de domaines, mode Privé, espaces personnels où chacun surveille ses propres sites (privés ou publics), inscription libre, connexion Google et Microsoft, alertes par mail par compte. Voir [ADMIN.md](ADMIN.md).

- Espace d'administration : tableau de bord, gestion des URL, paramètres rangés par thème. Session de 8 heures, essais de mot de passe limités.
- Mode public : une page de présentation avec ses balises de référencement (titre, description, Open Graph, données structurées, `sitemap.xml`).

| Ruche | Favicons |
|---|---|
| ![Vue ruche : un hexagone par domaine, coloré selon son état](docs/captures/ruche.png) | ![Vue favicons : l'icône de chaque site, sur un fond qui suit son état](docs/captures/favicons.png) |

| Carte | Paramètres |
|---|---|
| ![Carte par groupe : le site, ses groupes, ses domaines et ses URL en arbre](docs/captures/carte.png) | ![Paramètres de l'administration : six cartes](docs/captures/parametres.png) |

| Page d'un domaine | Page d'une URL |
|---|---|
| ![Page d'un domaine : ses URL, le détail de leurs phases et leur historique](docs/captures/domaine.png) | ![Détail d'une URL, données brutes](docs/captures/url.png) |

## Démarrage rapide

Il faut Docker et Docker Compose.

```sh
git clone https://github.com/Tybbow/ntwrkperf.git
cd ntwrkperf
./install.sh             # Windows : powershell -ExecutionPolicy Bypass -File .\install.ps1
```

Le script demande le mode du site (Interne, Public ou Privé), crée le fichier `.env` avec des secrets aléatoires, démarre les conteneurs et affiche l'adresse de l'administration. Le site répond sur <http://localhost:3000>. Pour tout régler à la main, copiez `.env.example` en `.env`. Le guide [INSTALL.md](INSTALL.md) reprend chaque étape, jusqu'à la mise en ligne en HTTPS.

## Documentation

| Document | Contenu |
|---|---|
| [INSTALL.md](INSTALL.md) | Installation pas à pas, mise en ligne en HTTPS, mise à jour, sauvegarde, tous les réglages du `.env` et la mémoire de PostgreSQL. |
| [ADMIN.md](ADMIN.md) | L'espace d'administration : paramètres par thème, alertes, mails et abonnés, connecteurs, fiabilité de la surveillance, conservation des données, modes public et interne, clé d'API. |
| Page **Documentation** du site | Les mesures, les états, les indicateurs, les graphiques et la liste complète de l'API. |
| Page **Rapport** du site | Les scripts Python et PowerShell, et la marche à suivre pour faire un rapport Power BI. |
| [CHANGELOG.md](CHANGELOG.md) | Les nouveautés de chaque version. |

## Architecture

```
navigateur ──► web (Nuxt, :3000) ──► api (Go, :8080) ──► PostgreSQL 17
                                                            ▲
                                      checker (Go) ─────────┘
                                      interroge les URL, enregistre les mesures
                                      et envoie les alertes (mails, connecteurs)
```

- `cmd/checker` : planifie et exécute les requêtes, ouvre les incidents, envoie les alertes, résume et purge les mesures.
- `cmd/api` : API JSON lue par l'interface et par les scripts.
- `internal/probe` : la mesure phase par phase (`net/http` + `httptrace`).
- `internal/db` : la base (mesures partitionnées par jour, résumés par heure et par jour, réglages).
- `internal/mail` et `internal/channel` : l'envoi des mails (SMTP, SSL ou STARTTLS) et des connecteurs.
- `internal/rdap` : la date de fin des noms de domaine.
- `web/` : l'interface Nuxt 4.

Tests : une base PostgreSQL réservée aux essais (jamais celle des vraies mesures, les tests la vident), en UTF-8 avec une
locale comme `en_US.utf8` ou `fr_FR.utf8`. Les paquets partagent cette base : lancez-les l'un après l'autre (`-p 1`).

```sh
scripts/check.sh   # tout, sur une base jetable (Docker) si TEST_DATABASE_URL n'est pas défini
TEST_DATABASE_URL="postgres://monitoring:…@127.0.0.1:5432/monitoring_test?sslmode=disable" go test -p 1 ./...
cd web && npm test && npx nuxi typecheck
```

Pour reprendre le code (chemin d'une mesure, règles sensibles et leurs tests, sauvegarde et restauration vérifiées,
diagnostic) : [docs/reprise.md](docs/reprise.md).

Pour suivre un contrôle ou une requête dans les journaux (niveau Trace, événements, volumes) :
[docs/journalisation.md](docs/journalisation.md).

## Limites de cette version

- **Un seul mot de passe d'administration.** L'espace d'administration s'ouvre avec `ADMIN_PASSWORD`. Les comptes, facultatifs, donnent des droits par groupe de domaines et par espace (voir [ADMIN.md](ADMIN.md)). Hors mode Privé, la consultation est libre pour tous ceux qui atteignent le site. Sur Internet, placez-le derrière HTTPS (voir [INSTALL.md](INSTALL.md)).
- **Contrôles HTTP et HTTPS seulement** : pas de ping, de TCP brut ni de base de données interrogée en direct.
- **Un seul point de mesure** : toutes les requêtes partent de la machine qui héberge le service de collecte.
- **Données brutes très denses** : à une requête toutes les 10 secondes, 30 jours en données brutes font 259 000 points. Ils se chargent en une vingtaine de secondes et le graphique réagit avec plusieurs secondes de retard. Le mode moyenné reste fluide sur toutes les périodes.

## Licence

Copyright (C) 2026 Tybbow. Publié sous licence [GNU AGPL 3.0](LICENSE).

Vous pouvez utiliser ntwrkperf, l'installer chez vous ou dans une entreprise, le modifier et le redistribuer. Si vous distribuez une version modifiée, ou si vous la proposez comme service en ligne à d'autres personnes, vous devez publier son code source complet sous la même licence, en indiquant ce que vous avez modifié. Les versions publiées jusqu'à la 1.6.3 incluse restent sous licence MIT.

Le nom « ntwrkperf » et son logo ne font pas partie de la licence : une version modifiée doit porter un autre nom.
